// The shim: translate an adb argv into Tango (WebUSB ADB) calls.
//
// This is the entire browser-side replacement for forking the adb binary. The Go code
// compiled into WASM builds exactly the same argv it builds on the desktop and hands it
// here; nothing in adb/commands.go knows the difference.
//
// Only three verbs appear in that argv across all ~30 call sites — `shell`, `install`
// (and `install-multiple`), and `devices` — so those are the three implemented below.
// Anything else throws loudly rather than silently succeeding, which is how we find out
// if the Go side grows a dependency the browser cannot honour.

import { Adb, AdbDaemonTransport, escapeArg } from "@yume-chan/adb";
import AdbWebCredentialStore from "@yume-chan/adb-credential-web";
import { AdbDaemonWebUsbDeviceManager } from "@yume-chan/adb-daemon-webusb";
import {
  PackageManager,
  PackageManagerInstallSession,
} from "@yume-chan/android-bin";
import { ReadableStream } from "@yume-chan/stream-extra";

/** The connected device, or null. */
let adb = null;

/**
 * APKs the page holds in memory, keyed by the token handed to the Go side.
 *
 * The desktop writes the embedded APK to a temp file and passes a path. There is no
 * filesystem here, so callers register bytes and get an opaque token back. commands.go
 * forwards that string to `adb install -r` without ever interpreting it as a path,
 * which is the only reason the install path needs no Go changes.
 */
const blobs = new Map();
let blobSeq = 0;

export function registerBlob(name, bytes) {
  const token = `webadb://blob/${blobSeq++}/${name}`;
  blobs.set(token, { name, bytes });
  return token;
}

function resolveBlob(token) {
  const blob = blobs.get(token);
  if (!blob) {
    throw new Error(
      `no APK registered under ${token} — call registerBlob() before installing`,
    );
  }
  return blob;
}

function streamOf(bytes) {
  return new ReadableStream({
    start(controller) {
      controller.enqueue(bytes);
      controller.close();
    },
  });
}

// --- connection ---------------------------------------------------------------

export function isSupported() {
  return AdbDaemonWebUsbDeviceManager.BROWSER !== undefined;
}

export async function connect() {
  const manager = AdbDaemonWebUsbDeviceManager.BROWSER;
  if (!manager) {
    throw new Error(
      "WebUSB is unavailable — this build needs a Chromium-based browser",
    );
  }

  const device = await manager.requestDevice();
  if (!device) {
    return null; // user dismissed the picker
  }

  // If a local adb server is running it already holds the USB interface and this
  // throws. That is the single most common failure for any WebUSB ADB tool, so it
  // gets its own message rather than surfacing a bare DOMException.
  let connection;
  try {
    connection = await device.connect();
  } catch (cause) {
    throw new Error(
      "could not claim the phone over USB. If an adb server is running on this " +
        "machine, stop it with `adb kill-server` and try again.",
      { cause },
    );
  }

  const transport = await AdbDaemonTransport.authenticate({
    serial: device.serial,
    connection,
    credentialStore: new AdbWebCredentialStore("Nepsis"),
  });

  adb = new Adb(transport);
  return adb.serial;
}

export async function disconnect() {
  if (adb) {
    await adb.close();
    adb = null;
  }
}

export function connectedSerial() {
  return adb ? adb.serial : null;
}

// --- the three verbs ----------------------------------------------------------

/**
 * Runs one adb command.
 *
 * Returns `{ output, exitCode }` rather than throwing on a non-zero exit, because the
 * Go side reproduces Runner.Run's contract: combined output, and an error built from
 * the exit status. Rejecting is reserved for the shim itself failing.
 */
export async function run(args) {
  const argv = Array.from(args, String);
  const verb = argv[0];

  // `devices` has to work with nothing connected — it is what the poller calls to
  // discover a phone in the first place.
  if (verb === "devices") {
    return devices();
  }

  if (!adb) {
    throw new Error("no device connected");
  }

  switch (verb) {
    case "shell":
      return shell(argv.slice(1));
    case "install":
      return install(argv.slice(1), false);
    case "install-multiple":
      return install(argv.slice(1), true);
    default:
      throw new Error(`adb ${verb}: not implemented by the WebUSB shim`);
  }
}

async function devices() {
  const lines = ["List of devices attached"];
  if (adb) {
    lines.push(`${adb.serial}\tdevice`);
  } else {
    // Devices the user has already granted permission to but that are not
    // authenticated yet. Reporting them as "offline" keeps ParseDevices — which
    // only accepts the literal state "device" — from treating them as usable.
    const manager = AdbDaemonWebUsbDeviceManager.BROWSER;
    if (manager) {
      for (const d of await manager.getDevices()) {
        lines.push(`${d.serial}\toffline`);
      }
    }
  }
  return { output: lines.join("\n"), exitCode: 0 };
}

async function shell(argv) {
  // Tango joins an argv with plain spaces and does no quoting of its own, so the
  // escaping has to happen here. Real adb quotes each argument the same way; skipping
  // it would work for every current call site and then break the first time a package
  // name or blocked domain contained a shell metacharacter.
  const command = argv.map(escapeArg);

  const { shellProtocol, noneProtocol } = adb.subprocess;
  if (shellProtocol?.isSupported) {
    const { stdout, stderr, exitCode } =
      await shellProtocol.spawnWaitText(command);
    return { output: stdout + stderr, exitCode };
  }

  // Shell protocol v2 arrived in Android 7. Older devices cannot report an exit
  // status at all — neither can real adb against them — so report success and let
  // the Go side fall back to parsing output, which is what it already does.
  const output = await noneProtocol.spawnWaitText(command);
  return { output, exitCode: 0 };
}

async function install(argv, multiple) {
  // `-r` is the only flag the Go side passes. Session-based installs replace an
  // existing package by default, so it has no separate option in Tango and is
  // dropped here rather than silently mismapped.
  const tokens = argv.filter((a) => !a.startsWith("-"));
  if (tokens.length === 0) {
    throw new Error("adb install: no APK given");
  }

  const pm = new PackageManager(adb);
  try {
    if (!multiple && tokens.length === 1) {
      const { bytes } = resolveBlob(tokens[0]);
      await pm.installStream(bytes.byteLength, streamOf(bytes));
    } else {
      const session = await PackageManagerInstallSession.create(pm);
      try {
        for (const token of tokens) {
          const { name, bytes } = resolveBlob(token);
          await session.addSplitStream(name, bytes.byteLength, streamOf(bytes));
        }
        await session.commit();
      } catch (err) {
        await session.abandon();
        throw err;
      }
    }
  } catch (err) {
    return { output: String(err?.message ?? err), exitCode: 1 };
  }

  // InstallAPK checks for the literal string "Success" in adb's output, so the shim
  // has to speak adb's dialect back at it.
  return { output: "Success", exitCode: 0 };
}

// --- bridge installation ------------------------------------------------------

/**
 * Installs the global the WASM module looks for. Must run before the module starts —
 * adb.NewJSRunner fails fast if the bridge is missing.
 */
export function installBridge() {
  globalThis.nepsisAdb = { run, registerBlob };
}
