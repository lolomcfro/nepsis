// Drives the compiled WASM device layer against a fake ADB bridge.
//
// The point is not to test the phone — it is to prove the seam. The Go code builds an
// argv, JSRunner hands it across, and this harness asserts the argv that arrives is
// exactly what the desktop's Runner would have passed to the adb binary. If those two
// ever diverge, the browser build is quietly talking to a different device API than the
// desktop build, and every Go test would still pass.
//
// Run: node test/bridge_test.mjs   (after ./build.sh)

import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const here = path.dirname(fileURLToPath(import.meta.url));
const publicDir = path.join(here, "..", "web", "public");

// wasm_exec.js is a classic script that assigns globalThis.Go.
new Function(fs.readFileSync(path.join(publicDir, "wasm_exec.js"), "utf8"))();

// --- the fake device ----------------------------------------------------------

/** Every argv the Go side emitted, in order. */
const calls = [];

// Files the "phone" exposes through the exchange directory. LIST_APPS and
// GET_BLOCKED_DOMAINS write here and the desktop polls with `shell cat`.
const exchange = new Map();

const RECEIVER = "com.sober.admin/.CommandReceiver";

function respond(argv) {
  const line = argv.join(" ");

  if (argv[0] === "devices") {
    return {
      output: "List of devices attached\nFAKESERIAL\tdevice",
      exitCode: 0,
    };
  }

  // getprop
  if (line === "shell getprop ro.product.model") return ok("Pixel 7a");
  if (line === "shell getprop ro.build.version.release") return ok("14");

  // Device Owner probes
  if (line === "shell dpm list-owners") {
    return ok(
      "Device Owner:\n  admin=ComponentInfo{com.sober.admin/.AdminReceiver}",
    );
  }
  if (line === "shell dumpsys package com.sober.admin") {
    return ok(
      "Package [com.sober.admin]\n    versionCode=13 minSdk=26 targetSdk=34",
    );
  }
  if (line === "shell dumpsys account") return ok("Accounts: 0");

  // Ordered-broadcast reads answer through result data.
  if (line.includes("com.sober.GET_INSTALLS_BLOCKED")) {
    return ok(
      'Broadcasting: Intent { }\nBroadcast completed: result=0, data="true"',
    );
  }
  if (line.includes("com.sober.GET_GIF_BLOCK")) {
    return ok(
      'Broadcasting: Intent { }\nBroadcast completed: result=0, data="false"',
    );
  }

  // Collection reads go through a file on the phone.
  if (line.includes("com.sober.LIST_APPS")) {
    exchange.set(
      "sober_apps.json",
      JSON.stringify([
        {
          package: "com.instagram.android",
          label: "Instagram",
          icon: "",
          hidden: true,
        },
        {
          package: "com.android.chrome",
          label: "Chrome",
          icon: "",
          hidden: false,
        },
      ]),
    );
    return ok("Broadcasting: Intent { }\nBroadcast completed: result=0");
  }
  if (line.includes("com.sober.GET_BLOCKED_DOMAINS")) {
    exchange.set(
      "sober_blocked_domains.json",
      JSON.stringify(["media.giphy.com"]),
    );
    return ok("Broadcasting: Intent { }\nBroadcast completed: result=0");
  }

  // The return channel itself.
  if (argv[0] === "shell" && argv[1] === "cat") {
    const name = path.basename(argv[2]);
    if (!exchange.has(name))
      return { output: `cat: ${argv[2]}: No such file`, exitCode: 1 };
    return ok(exchange.get(name));
  }
  if (argv[0] === "shell" && argv[1] === "rm") {
    exchange.delete(path.basename(argv[argv.length - 1]));
    return ok("");
  }

  // Fire-and-forget broadcasts.
  if (line.startsWith("shell am broadcast")) {
    return ok("Broadcasting: Intent { }\nBroadcast completed: result=0");
  }

  if (argv[0] === "install") return ok("Success");

  throw new Error(`fake device has no scripted response for: adb ${line}`);
}

const ok = (output) => ({ output, exitCode: 0 });

globalThis.nepsisAdb = {
  run(args) {
    const argv = Array.from(args, String);
    calls.push(argv);
    // Async on purpose: it is what forces JSRunner through the promise-await path
    // and would expose the deadlock if the work were not on its own goroutine.
    return Promise.resolve().then(() => respond(argv));
  },
  registerBlob: (name) => `webadb://blob/0/${name}`,
};

// --- boot ---------------------------------------------------------------------

const go = new Go();
const wasm = fs.readFileSync(path.join(publicDir, "main.wasm"));
const { instance } = await WebAssembly.instantiate(wasm, go.importObject);
go.run(instance); // parks in select{}; never awaited

assert.equal(
  globalThis.nepsisReady,
  true,
  `WASM did not start: ${globalThis.nepsisError}`,
);
const n = globalThis.nepsis;

// --- assertions ---------------------------------------------------------------

let failures = 0;
async function check(name, fn) {
  calls.length = 0;
  try {
    await fn();
    console.log(`  ok   ${name}`);
  } catch (err) {
    failures++;
    console.log(`  FAIL ${name}\n       ${err.message}`);
  }
}

console.log(
  "\nargv fidelity — the Go side must emit exactly what real adb expects\n",
);

await check("devices -> ParseDevices finds the serial", async () => {
  const serials = JSON.parse(await n.listDevices());
  assert.deepEqual(serials, ["FAKESERIAL"]);
  assert.deepEqual(calls, [["devices"]]);
});

await check("deviceInfo issues two getprop reads", async () => {
  const info = JSON.parse(await n.deviceInfo());
  assert.deepEqual(info, { model: "Pixel 7a", androidVersion: "14" });
  assert.deepEqual(calls, [
    ["shell", "getprop", "ro.product.model"],
    ["shell", "getprop", "ro.build.version.release"],
  ]);
});

await check("isDeviceOwnerInstalled greps dpm list-owners", async () => {
  assert.equal(await n.isDeviceOwnerInstalled(), true);
  assert.deepEqual(calls, [["shell", "dpm", "list-owners"]]);
});

await check("installedAdminVersion parses dumpsys", async () => {
  assert.equal(await n.installedAdminVersion(), 13);
});

await check(
  "hideApp sends HIDE_APP with the package as an --es extra",
  async () => {
    await n.hideApp("com.instagram.android");
    assert.deepEqual(calls, [
      [
        "shell",
        "am",
        "broadcast",
        "-a",
        "com.sober.HIDE_APP",
        "-n",
        RECEIVER,
        "--es",
        "package",
        "com.instagram.android",
      ],
    ]);
  },
);

await check("setGifBlock sends a --ez boolean, not a string", async () => {
  await n.setGifBlock(true);
  assert.deepEqual(calls, [
    [
      "shell",
      "am",
      "broadcast",
      "-a",
      "com.sober.SET_GIF_BLOCK",
      "--ez",
      "enabled",
      "true",
      "-n",
      RECEIVER,
    ],
  ]);
});

await check(
  "getGifBlockEnabled reads the ordered-broadcast result data",
  async () => {
    assert.equal(await n.getGifBlockEnabled(), false);
  },
);

await check(
  "getInstallsBlocked reads the ordered-broadcast result data",
  async () => {
    assert.equal(await n.getInstallsBlocked(), true);
  },
);

await check("listApps drives the full return channel", async () => {
  const apps = JSON.parse(await n.listApps());
  assert.equal(apps.length, 2);
  assert.equal(apps[0].package, "com.instagram.android");
  assert.equal(apps[0].hidden, true);

  // The sequence matters: owner pre-check, clear any stale file, broadcast, poll
  // for the file, delete it again.
  const verbs = calls.map((c) => c.slice(0, 3).join(" "));
  assert.deepEqual(verbs, [
    "shell dpm list-owners",
    "shell rm -f",
    "shell am broadcast",
    "shell cat /sdcard/Android/data/com.sober.admin/files/sober_apps.json",
    "shell rm -f",
  ]);
  // And the file really is read out of the external files dir, never via run-as.
  assert.equal(
    calls[3][2],
    "/sdcard/Android/data/com.sober.admin/files/sober_apps.json",
  );
  assert.ok(
    !JSON.stringify(calls).includes("run-as"),
    "run-as must never appear",
  );
});

await check("getBlockedDomains drives the return channel", async () => {
  const domains = JSON.parse(await n.getBlockedDomains());
  assert.deepEqual(domains, ["media.giphy.com"]);
});

await check("addBlockedDomain passes the domain as --es", async () => {
  await n.addBlockedDomain("tenor.googleapis.com");
  assert.deepEqual(calls, [
    [
      "shell",
      "am",
      "broadcast",
      "-a",
      "com.sober.ADD_BLOCKED_DOMAIN",
      "--es",
      "domain",
      "tenor.googleapis.com",
      "-n",
      RECEIVER,
    ],
  ]);
});

await check("installAPK forwards the blob token unchanged", async () => {
  await n.installAPK("webadb://blob/0/sober-admin.apk");
  assert.deepEqual(calls, [
    ["install", "-r", "webadb://blob/0/sober-admin.apk"],
  ]);
});

await check("a device-side failure becomes a Go error", async () => {
  exchange.clear();
  await assert.rejects(
    // cat on a missing file exits 1; ListApps polls, then times out.
    (async () => {
      exchange.delete("sober_apps.json");
      const orig = globalThis.nepsisAdb.run;
      globalThis.nepsisAdb.run = (args) => {
        const argv = Array.from(args, String);
        calls.push(argv);
        if (argv.join(" ").includes("LIST_APPS")) {
          return Promise.resolve({ output: "", exitCode: 0 });
        }
        return Promise.resolve().then(() => respond(argv));
      };
      try {
        await n.listApps();
      } finally {
        globalThis.nepsisAdb.run = orig;
      }
    })(),
    /timed out/,
  );
});

console.log(
  failures === 0 ? "\nall checks passed\n" : `\n${failures} check(s) failed\n`,
);
process.exit(failures === 0 ? 0 : 1);
