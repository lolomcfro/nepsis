// Harness for the prototype. Not a UI — just enough wiring to drive the exported Go
// device API from a browser and watch what the shim translates.

import {
  connect,
  disconnect,
  installBridge,
  isSupported,
  registerBlob,
} from "./adb-shim.js";

const log = (msg) => {
  const el = document.getElementById("log");
  el.textContent += `${msg}\n`;
  el.scrollTop = el.scrollHeight;
};

async function boot() {
  // The bridge has to exist before the module starts: NewJSRunner checks for it and
  // treats its absence the way the desktop treats adb missing from PATH.
  installBridge();

  if (!isSupported()) {
    log("WebUSB unavailable — use a Chromium-based browser.");
    return false;
  }

  const go = new Go();
  const { instance } = await WebAssembly.instantiateStreaming(
    fetch("main.wasm"),
    go.importObject,
  );
  // Deliberately not awaited: main() parks in select{} so the exports stay alive.
  go.run(instance);

  if (!globalThis.nepsisReady) {
    log(`WASM failed to start: ${globalThis.nepsisError ?? "unknown"}`);
    return false;
  }
  log("WASM device layer ready.");
  return true;
}

// Wraps a Go export so results and errors both land in the log.
function action(name, fn) {
  const btn = document.getElementById(name);
  if (!btn) return;
  btn.addEventListener("click", async () => {
    btn.disabled = true;
    try {
      log(`> ${name}`);
      const result = await fn();
      if (result !== undefined && result !== null) {
        log(
          typeof result === "string" ? result : JSON.stringify(result, null, 2),
        );
      }
      log("ok");
    } catch (err) {
      log(`error: ${err?.message ?? err}`);
    } finally {
      btn.disabled = false;
    }
  });
}

const ready = await boot();
if (ready) {
  const n = globalThis.nepsis;

  action("connect", async () => {
    const serial = await connect();
    return serial ? `connected: ${serial}` : "cancelled";
  });
  action("disconnect", async () => {
    await disconnect();
    return "disconnected";
  });

  action("listDevices", () => n.listDevices());
  action("deviceInfo", () => n.deviceInfo());
  action("isDeviceOwnerInstalled", () => n.isDeviceOwnerInstalled());
  action("installedAdminVersion", () => n.installedAdminVersion());
  action("countGoogleAccounts", () => n.countGoogleAccounts());
  action("listApps", async () => {
    const apps = JSON.parse(await n.listApps());
    // Icons are base64 PNGs; printing them would bury the log.
    return `${apps.length} apps: ${apps
      .slice(0, 10)
      .map((a) => a.package)
      .join(", ")}${apps.length > 10 ? " …" : ""}`;
  });
  action("getBlockedDomains", () => n.getBlockedDomains());
  action("getGifBlockEnabled", () => n.getGifBlockEnabled());
  action("getInstallsBlocked", () => n.getInstallsBlocked());
  action("getPrivateDnsBypassing", () => n.getPrivateDnsBypassing());

  action("hideApp", () => n.hideApp(document.getElementById("pkg").value));
  action("showApp", () => n.showApp(document.getElementById("pkg").value));
  action("addBlockedDomain", () =>
    n.addBlockedDomain(document.getElementById("domain").value),
  );
  action("removeBlockedDomain", () =>
    n.removeBlockedDomain(document.getElementById("domain").value),
  );

  // The install path: bytes in, token out, token straight through the Go code.
  action("installAPK", async () => {
    const file = document.getElementById("apk").files?.[0];
    if (!file) return "choose an APK first";
    const bytes = new Uint8Array(await file.arrayBuffer());
    const token = registerBlob(file.name, bytes);
    log(`registered ${file.name} (${bytes.byteLength} bytes) as ${token}`);
    await n.installAPK(token);
    return "installed";
  });
}
