<!-- desktop/frontend/src/App.svelte -->
<script lang="ts">
  import { onMount } from "svelte";
  import {
    getConnectionStatus,
    isDeviceOwnerInstalled,
    onConnectionChange,
    onAdminVersionMismatch,
    updateAdmin,
    getDeviceInfo,
    getAdbStatus,
    onAdbStatus,
    retryAdbServer,
  } from "./lib/wails";
  import type { ConnectionStatus, AdbStatus } from "./lib/wails";
  import Sidebar from "./components/Sidebar.svelte";
  import StatusBar from "./components/StatusBar.svelte";
  import SetupTab from "./components/SetupTab.svelte";
  import AppsTab from "./components/AppsTab.svelte";
  import InstallTab from "./components/InstallTab.svelte";
  import DocsTab from "./components/DocsTab.svelte";

  let activeTab = "apps";
  let connected = false;
  let serial = "";
  let deviceModel = "";
  let androidVersion = "";
  let deviceOwnerInstalled = false;

  let versionMismatch: {
    installedVersion: number;
    bundledVersion: number;
  } | null = null;
  let updateState: "idle" | "updating" | "success" | "error" = "idle";
  let updateError = "";

  // Starts null rather than "ready", so the banner cannot flash on launch before the
  // first real answer arrives.
  let adb: AdbStatus | null = null;
  let adbRetrying = false;

  async function handleAdbRetry() {
    adbRetrying = true;
    try {
      await retryAdbServer();
    } catch (e: any) {
      // Render the rejection rather than waiting for an adb:status event. Not every
      // failure emits one: when there is no runner at all — an unsupported OS, or adb
      // never unpacked — the retry cannot change any state, so nothing is emitted and the
      // click would otherwise look like it did nothing.
      adb = { ready: false, error: e?.message ?? String(e) };
    } finally {
      adbRetrying = false;
    }
  }

  async function handleUpdate() {
    updateState = "updating";
    try {
      await updateAdmin();
      updateState = "success";
      setTimeout(() => {
        versionMismatch = null;
        updateState = "idle";
      }, 2000);
    } catch (e: any) {
      updateError = e?.message ?? String(e);
      updateState = "error";
    }
  }

  function handleSetupComplete() {
    // Installs are already blocked device-wide by RunInstall's
    // ApplyRestrictions call — no per-app action needed for stores here.
    deviceOwnerInstalled = true;
    activeTab = "apps";
  }

  function handleResetComplete() {
    deviceOwnerInstalled = false;
  }

  onMount(async () => {
    // Subscribe before the first read: the bring-up runs concurrently with mount, so
    // reading first would race a status change into the gap and lose it. The flag keeps
    // the in-flight read from then overwriting a fresher event with what it captured.
    let sawAdbEvent = false;
    onAdbStatus((status: AdbStatus) => {
      sawAdbEvent = true;
      adb = status;
    });
    const initialAdb = await getAdbStatus();
    if (!sawAdbEvent) adb = initialAdb;

    const status = await getConnectionStatus();
    connected = status.connected;
    serial = status.serial;

    if (connected) {
      const [doInstalled, info] = await Promise.all([
        isDeviceOwnerInstalled(),
        getDeviceInfo(),
      ]);
      deviceOwnerInstalled = doInstalled;
      deviceModel = info.model;
      androidVersion = info.androidVersion;
      activeTab = deviceOwnerInstalled ? "apps" : "setup";
    }

    onAdminVersionMismatch((info) => {
      versionMismatch = info;
      updateState = "idle";
    });

    onConnectionChange(async (status: ConnectionStatus) => {
      connected = status.connected;
      serial = status.serial;
      if (connected) {
        const [doInstalled, info] = await Promise.all([
          isDeviceOwnerInstalled(),
          getDeviceInfo(),
        ]);
        deviceOwnerInstalled = doInstalled;
        deviceModel = info.model;
        androidVersion = info.androidVersion;
        activeTab = deviceOwnerInstalled ? "apps" : "setup";
      } else {
        deviceOwnerInstalled = false;
        deviceModel = "";
        androidVersion = "";
      }
    });
  });
</script>

<div class="app">
  <Sidebar {activeTab} on:navigate={(e) => (activeTab = e.detail)} />

  <div class="main">
    <!-- Ranked above the update banner: if adb cannot run, nothing else in the window
         can work, and offering an update the app is unable to install would only
         mislead.

         Keyed on the message, not on ready: the bring-up is still in flight for the
         first fraction of a second, and ready is false throughout it. Gating on ready
         alone would flash this banner on every launch. Every failure sets a message,
         so a message is the honest signal that something actually went wrong. -->
    {#if adb && !adb.ready && adb.error}
      <div class="adb-banner">
        <span class="adb-text">
          {adb.error}
        </span>
        <button on:click={handleAdbRetry} disabled={adbRetrying}>
          {adbRetrying ? "Retrying…" : "Retry"}
        </button>
      </div>
    {/if}

    {#if versionMismatch}
      <div class="update-banner">
        {#if updateState === "idle"}
          SoberAdmin update available (v{versionMismatch.installedVersion} → v{versionMismatch.bundledVersion})
          <button on:click={handleUpdate}>Update</button>
          <button class="dismiss" on:click={() => (versionMismatch = null)}
            >✕</button
          >
        {:else if updateState === "updating"}
          Updating SoberAdmin…
        {:else if updateState === "success"}
          SoberAdmin updated successfully.
        {:else if updateState === "error"}
          Update failed: {updateError}
          <button on:click={handleUpdate}>Retry</button>
          <button class="dismiss" on:click={() => (versionMismatch = null)}
            >✕</button
          >
        {/if}
      </div>
    {/if}

    <div class="content">
      {#if activeTab === "setup"}
        <SetupTab
          {connected}
          {deviceOwnerInstalled}
          on:setupcomplete={handleSetupComplete}
          on:resetcomplete={handleResetComplete}
        />
      {:else if activeTab === "apps"}
        <AppsTab {connected} />
      {:else if activeTab === "install"}
        <InstallTab {connected} />
      {:else if activeTab === "docs"}
        <DocsTab />
      {/if}
    </div>

    <StatusBar {connected} {serial} {deviceModel} {androidVersion} />
  </div>
</div>

<style>
  .app {
    display: flex;
    height: 100vh;
    background: var(--bg-app);
    overflow: hidden;
  }

  .main {
    flex: 1;
    display: flex;
    flex-direction: column;
    overflow: hidden;
  }

  .content {
    flex: 1;
    overflow-y: auto;
    background: var(--bg-content);
    display: flex;
    flex-direction: column;
  }

  .adb-banner {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 10px 16px;
    background: var(--color-error-bg);
    border-bottom: 1px solid var(--color-error-border);
    font-size: 13px;
    color: var(--color-error-text);
    flex-shrink: 0;
  }
  /* adb's own errors are multi-line and can be long; keep them readable rather than
     letting one clip the Retry button off the edge. */
  .adb-text {
    flex: 1;
    min-width: 0;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }
  .adb-banner button {
    padding: 4px 10px;
    border: 1px solid var(--color-error-border);
    border-radius: 4px;
    background: var(--bg-btn-secondary);
    color: var(--color-error-text);
    cursor: pointer;
    font-size: 12px;
    flex-shrink: 0;
  }
  .adb-banner button:disabled {
    opacity: 0.6;
    cursor: default;
  }

  .update-banner {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 10px 16px;
    background: var(--color-info-bg);
    border-bottom: 1px solid var(--color-info-border);
    font-size: 13px;
    color: var(--color-info-text);
    flex-shrink: 0;
  }
  .update-banner button {
    padding: 4px 10px;
    border: 1px solid var(--color-info-border);
    border-radius: 4px;
    background: var(--bg-btn-secondary);
    color: var(--accent);
    cursor: pointer;
    font-size: 12px;
  }
  .update-banner button:hover {
    opacity: 0.85;
  }
  .update-banner button.dismiss {
    border-color: var(--border);
    color: var(--text-muted);
    margin-left: auto;
  }
</style>
