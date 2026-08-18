<script lang="ts">
  import {
    getApps,
    getKnownStores,
    hideApp,
    showApp,
    disableStore,
    enableStore,
    setProfileBlock,
    getProfileBlockEnabled,
    getInstallsBlocked,
    setGifBlock,
    getGifBlockEnabled,
    getPrivateDnsBypassing,
    addBlockedDomain,
    removeBlockedDomain,
    getBlockedDomains,
    getBuiltinBlockedDomains,
    uninstallApp,
  } from "../lib/wails";
  import type { App } from "../lib/wails";

  export let connected: boolean;

  let apps: App[] = [];
  let knownStores = new Set<string>();
  // Install-blocking is a single device-wide restriction, not a per-app
  // property, so all store rows share this one piece of state.
  let installsBlocked = false;
  let loading = false;
  let error = "";
  let search = "";
  let acting = new Set<string>();
  let storeActing = false;
  // Site filter — a single device-wide on/off, like install-blocking.
  let gifBlockEnabled = false;
  let gifActing = false;
  // Android 9 only: a Private DNS provider the app has no API to clear, which makes the
  // filter silently inert. Tracked separately from gifBlockEnabled because the filter
  // genuinely is on — it just cannot see anything.
  let privateDnsBypassing = false;
  // Profile blocking — opt-in, since it also stops guest and work profiles.
  let profileBlockEnabled = false;
  let profileActing = false;
  // The user's own blocked sites, stored on the phone, plus the always-on
  // built-ins the APK ships with (shown for clarity, not removable).
  let blockedDomains: string[] = [];
  let builtinDomains: string[] = [];
  let domainInput = "";
  let domainError = "";
  let addingDomain = false;
  let removingDomain = "";
  let confirmDelete: App | null = null;
  let deleting = false;

  $: storeApps = apps.filter((a) => knownStores.has(a.package));
  $: regularApps = apps.filter((a) => !knownStores.has(a.package));

  $: filteredStoreApps = storeApps.filter(
    (a) =>
      a.label.toLowerCase().includes(search.toLowerCase()) ||
      a.package.toLowerCase().includes(search.toLowerCase()),
  );
  $: filteredRegularApps = regularApps.filter(
    (a) =>
      a.label.toLowerCase().includes(search.toLowerCase()) ||
      a.package.toLowerCase().includes(search.toLowerCase()),
  );

  $: totalFiltered = filteredStoreApps.length + filteredRegularApps.length;

  let visibilityFilter: "all" | "visible" | "hidden" = "all";

  $: visibleFilteredRegularApps = filteredRegularApps.filter((a) => {
    if (visibilityFilter === "visible") return !a.hidden;
    if (visibilityFilter === "hidden") return a.hidden;
    return true;
  });

  $: visibleFilteredStoreApps = filteredStoreApps.filter(() => {
    if (visibilityFilter === "visible") return !installsBlocked;
    if (visibilityFilter === "hidden") return installsBlocked;
    return true;
  });

  function cycleFilter() {
    if (visibilityFilter === "all") visibilityFilter = "visible";
    else if (visibilityFilter === "visible") visibilityFilter = "hidden";
    else visibilityFilter = "all";
  }

  async function load() {
    if (!connected) return;
    loading = true;
    error = "";
    try {
      const [fetchedApps, stores] = await Promise.all([
        getApps(),
        getKnownStores(),
      ]);
      apps = fetchedApps;
      knownStores = new Set(stores);
      if (stores.length > 0) {
        installsBlocked = await getInstallsBlocked();
      }
      // Guarded: an older admin without GET_GIF_BLOCK shouldn't break the tab.
      try {
        gifBlockEnabled = await getGifBlockEnabled();
      } catch {}
      // Same guard — an admin predating GET_PRIVATE_DNS_BYPASS just reports nothing,
      // which is the right default since the phone is then almost certainly not on 9.
      try {
        privateDnsBypassing = await getPrivateDnsBypassing();
      } catch {}
      // Likewise for profile blocking, added after the filter.
      try {
        profileBlockEnabled = await getProfileBlockEnabled();
      } catch {}
      // Likewise for the block list — an admin predating it just shows nothing.
      try {
        [blockedDomains, builtinDomains] = await Promise.all([
          getBlockedDomains(),
          getBuiltinBlockedDomains(),
        ]);
      } catch {}
    } catch (e: any) {
      error = e?.message ?? String(e);
    } finally {
      loading = false;
    }
  }

  async function hide(app: App) {
    if (acting.has(app.package)) return;
    acting = new Set([...acting, app.package]);
    error = "";
    try {
      await hideApp(app.package);
      app.hidden = true;
      apps = [...apps];
    } catch (e: any) {
      error = `Failed to hide ${app.label}: ${e?.message ?? e}`;
    } finally {
      acting = new Set([...acting].filter((p) => p !== app.package));
    }
  }

  async function show(app: App) {
    if (acting.has(app.package)) return;
    acting = new Set([...acting, app.package]);
    error = "";
    try {
      await showApp(app.package);
      app.hidden = false;
      const fresh = await getApps();
      const updated = fresh.find((a) => a.package === app.package);
      if (updated) app.icon = updated.icon;
      apps = [...apps];
    } catch (e: any) {
      error = `Failed to show ${app.label}: ${e?.message ?? e}`;
    } finally {
      acting = new Set([...acting].filter((p) => p !== app.package));
    }
  }

  async function toggleProfileBlock() {
    if (profileActing) return;
    profileActing = true;
    error = "";
    try {
      await setProfileBlock(!profileBlockEnabled);
      profileBlockEnabled = !profileBlockEnabled;
    } catch (e: any) {
      const verb = profileBlockEnabled ? "allow" : "block";
      error = `Failed to ${verb} new user profiles: ${e?.message ?? e}`;
      // Re-read the real device state on failure.
      try {
        profileBlockEnabled = await getProfileBlockEnabled();
      } catch {}
    } finally {
      profileActing = false;
    }
  }

  async function toggleGifBlock() {
    if (gifActing) return;
    gifActing = true;
    error = "";
    try {
      await setGifBlock(!gifBlockEnabled);
      gifBlockEnabled = !gifBlockEnabled;
      // Turning the filter on is what tries to clear Private DNS, so this is the moment
      // the bypass either goes away or turns out to be unfixable. Re-read it either way.
      try {
        privateDnsBypassing = await getPrivateDnsBypassing();
      } catch {}
    } catch (e: any) {
      const verb = gifBlockEnabled ? "turn off" : "turn on";
      error = `Failed to ${verb} the distraction filter: ${e?.message ?? e}`;
      // Re-read the real device state on failure.
      try {
        gifBlockEnabled = await getGifBlockEnabled();
      } catch {}
    } finally {
      gifActing = false;
    }
  }

  // The Go side normalizes a pasted URL down to a bare host and rejects anything
  // that can't be blocked, so it returns the domain actually stored.
  async function addDomain() {
    if (addingDomain) return;
    addingDomain = true;
    domainError = "";
    try {
      const domain = await addBlockedDomain(domainInput);
      if (!blockedDomains.includes(domain)) {
        blockedDomains = [...blockedDomains, domain].sort();
      }
      domainInput = "";
    } catch (e: any) {
      domainError = e?.message ?? String(e);
    } finally {
      addingDomain = false;
    }
  }

  async function removeDomain(domain: string) {
    if (removingDomain) return;
    removingDomain = domain;
    domainError = "";
    try {
      await removeBlockedDomain(domain);
      blockedDomains = blockedDomains.filter((d) => d !== domain);
    } catch (e: any) {
      domainError = `Failed to unblock ${domain}: ${e?.message ?? e}`;
    } finally {
      removingDomain = "";
    }
  }

  async function toggleStoreInstalls() {
    if (storeActing) return;
    storeActing = true;
    error = "";
    try {
      if (installsBlocked) {
        await enableStore();
      } else {
        await disableStore();
      }
      installsBlocked = !installsBlocked;
    } catch (e: any) {
      const verb = installsBlocked ? "allow" : "block";
      error = `Failed to ${verb} installs: ${e?.message ?? e}`;
      // Re-read the real device state on failure instead of assuming the
      // toggle didn't apply.
      try {
        installsBlocked = await getInstallsBlocked();
      } catch {}
    } finally {
      storeActing = false;
    }
  }

  async function doDelete() {
    if (!confirmDelete || deleting) return;
    deleting = true;
    error = "";
    const app = confirmDelete;
    try {
      await uninstallApp(app.package);
      apps = apps.filter((a) => a.package !== app.package);
      confirmDelete = null;
    } catch (e: any) {
      error = `Failed to delete ${app.label}: ${e?.message ?? e}`;
    } finally {
      deleting = false;
    }
  }

  $: if (connected) load();
</script>

<div class="apps-tab">
  <div class="tab-hero">
    <div class="hero-title">Manage Apps</div>
    <div class="hero-controls">
      <div class="search-wrap">
        <svg
          class="search-icon"
          width="12"
          height="12"
          viewBox="0 0 12 12"
          fill="none"
        >
          <circle
            cx="5"
            cy="5"
            r="3.5"
            stroke="currentColor"
            stroke-width="1.3"
          />
          <path
            d="M8 8l2 2"
            stroke="currentColor"
            stroke-width="1.3"
            stroke-linecap="round"
          />
        </svg>
        <input
          class="search-input"
          type="text"
          placeholder="Search apps…"
          bind:value={search}
        />
      </div>
      <button class="filter-pill" on:click={cycleFilter}>
        {visibilityFilter === "all"
          ? "All"
          : visibilityFilter === "visible"
            ? "Visible"
            : "Hidden"}
      </button>
      <button
        class="refresh-btn"
        on:click={load}
        disabled={loading || !connected}
      >
        {loading ? "Loading…" : "Refresh"}
      </button>
    </div>
  </div>

  {#if error}
    <div class="error-banner">
      {error}
      <button on:click={load}>Retry</button>
    </div>
  {/if}

  {#if loading}
    <p class="hint">Loading apps from phone…</p>
  {:else if apps.length === 0}
    <p class="hint">No apps found.</p>
  {:else}
    {#if visibleFilteredStoreApps.length > 0}
      <div class="section-header">App Stores</div>
      <p class="section-note">
        Blocking installs stops new apps from being installed. The store stays
        open and running so apps that verify their install (e.g. via Play Store)
        keep working — it shows an admin-blocked screen on install.
      </p>
      <ul class="app-list">
        {#each visibleFilteredStoreApps as app (app.package)}
          <li class="app-row" class:hidden-app={installsBlocked}>
            <div class="app-icon-placeholder">
              {app.label.charAt(0).toUpperCase()}
            </div>
            <span class="app-name">{app.label}</span>
            <span class="store-tag">Store</span>
            <span
              class="badge"
              class:badge-visible={!installsBlocked}
              class:badge-hidden={installsBlocked}
            >
              {installsBlocked ? "Installs Blocked" : "Installs Allowed"}
            </span>
            {#if installsBlocked}
              <button
                class="btn-show"
                disabled={storeActing}
                on:click={toggleStoreInstalls}
              >
                {storeActing ? "…" : "Allow"}
              </button>
            {:else}
              <button
                class="btn-hide"
                disabled={storeActing}
                on:click={toggleStoreInstalls}
              >
                {storeActing ? "…" : "Block"}
              </button>
            {/if}
          </li>
        {/each}
      </ul>
    {/if}

    <div class="section-header">User Profiles</div>
    <p class="section-note">
      A second user profile on the phone starts fresh: hidden apps come back,
      installs are allowed again, and the site filter does not apply there.
      Blocking new profiles closes that route — guest users, work profiles, and
      Private Space on Android 15. Leave it off if you rely on any of those.
      Profiles that already exist are not affected either way.
    </p>
    <ul class="app-list">
      <li class="app-row" class:hidden-app={profileBlockEnabled}>
        <div class="app-icon-placeholder">U</div>
        <span class="app-name">Block new user profiles</span>
        <span
          class="badge"
          class:badge-visible={!profileBlockEnabled}
          class:badge-hidden={profileBlockEnabled}
        >
          {profileBlockEnabled ? "Profiles Blocked" : "Profiles Allowed"}
        </span>
        {#if profileBlockEnabled}
          <button
            class="btn-show"
            disabled={profileActing}
            on:click={toggleProfileBlock}
          >
            {profileActing ? "…" : "Allow"}
          </button>
        {:else}
          <button
            class="btn-hide"
            disabled={profileActing}
            on:click={toggleProfileBlock}
          >
            {profileActing ? "…" : "Block"}
          </button>
        {/if}
      </li>
    </ul>

    <div class="section-header">Distraction Filter</div>
    <p class="section-note">
      Blocks websites and in-app GIF pickers with an on-device network filter (a
      local VPN — no Nepsis server, no account). GIF providers (<strong
        >Giphy</strong
      >, <strong>Tenor</strong>, and
      <strong>Signal's content proxy</strong>) are always blocked; Signal
      messaging, calls, and attachments are unaffected. Add your own sites
      below.
    </p>
    <ul class="app-list">
      <li class="app-row" class:hidden-app={gifBlockEnabled}>
        <div class="app-icon-placeholder">G</div>
        <span class="app-name">Block distracting sites</span>
        <span
          class="badge"
          class:badge-visible={!gifBlockEnabled}
          class:badge-hidden={gifBlockEnabled}
        >
          {gifBlockEnabled ? "Filter On" : "Filter Off"}
        </span>
        {#if gifBlockEnabled}
          <button
            class="btn-show"
            disabled={gifActing}
            on:click={toggleGifBlock}
          >
            {gifActing ? "…" : "Allow"}
          </button>
        {:else}
          <button
            class="btn-hide"
            disabled={gifActing}
            on:click={toggleGifBlock}
          >
            {gifActing ? "…" : "Turn On"}
          </button>
        {/if}
      </li>
    </ul>

    {#if privateDnsBypassing}
      <p class="filter-warning">
        <strong>This phone's Private DNS is set to a provider.</strong> Every
        address lookup goes to it inside an encrypted connection, so the filter
        cannot see any of them and nothing is being blocked — even while it
        shows as on. This phone runs Android 9, where Nepsis is not allowed to
        change the setting. On the phone, open Settings → Network &amp; internet
        → Private DNS and choose <strong>Automatic</strong>.
      </p>
    {/if}

    <form class="domain-form" on:submit|preventDefault={addDomain}>
      <input
        class="domain-input"
        type="text"
        placeholder="Block a site — e.g. reddit.com"
        bind:value={domainInput}
        disabled={addingDomain}
      />
      <button
        class="btn-hide"
        type="submit"
        disabled={addingDomain || domainInput.trim() === ""}
      >
        {addingDomain ? "…" : "Add"}
      </button>
    </form>
    {#if domainError}
      <p class="domain-error">{domainError}</p>
    {/if}
    {#if !gifBlockEnabled && (blockedDomains.length > 0 || builtinDomains.length > 0)}
      <p class="section-note">
        These take effect once the filter is turned on.
      </p>
    {/if}

    <ul class="app-list">
      {#each blockedDomains as domain (domain)}
        <li class="app-row" class:hidden-app={gifBlockEnabled}>
          <div class="app-icon-placeholder">
            {domain.charAt(0).toUpperCase()}
          </div>
          <span class="app-name">{domain}</span>
          <button
            class="btn-show"
            disabled={removingDomain === domain}
            on:click={() => removeDomain(domain)}
          >
            {removingDomain === domain ? "…" : "Unblock"}
          </button>
        </li>
      {/each}
      {#each builtinDomains as domain (domain)}
        <li class="app-row" class:hidden-app={gifBlockEnabled}>
          <div class="app-icon-placeholder">
            {domain.charAt(0).toUpperCase()}
          </div>
          <span class="app-name">{domain}</span>
          <span class="badge badge-hidden">Always</span>
        </li>
      {/each}
    </ul>

    <!-- Scoped to the app list on purpose: the search box filters apps, and must
         not take the Distraction Filter above it off screen with them. -->
    {#if totalFiltered === 0}
      <p class="hint">No apps match "{search}"</p>
    {:else if visibleFilteredRegularApps.length > 0}
      <div class="section-header">Apps</div>
      <ul class="app-list">
        {#each visibleFilteredRegularApps as app (app.package)}
          <li class="app-row" class:hidden-app={app.hidden}>
            <div class="app-icon-placeholder">
              {app.label.charAt(0).toUpperCase()}
            </div>
            <span class="app-name">{app.label}</span>
            <span
              class="badge"
              class:badge-visible={!app.hidden}
              class:badge-hidden={app.hidden}
            >
              {app.hidden ? "Hidden" : "Visible"}
            </span>
            {#if app.hidden}
              <button
                class="btn-show"
                disabled={acting.has(app.package)}
                on:click={() => show(app)}
              >
                {acting.has(app.package) ? "…" : "Show"}
              </button>
            {:else}
              <button
                class="btn-hide"
                disabled={acting.has(app.package)}
                on:click={() => hide(app)}
              >
                {acting.has(app.package) ? "…" : "Hide"}
              </button>
            {/if}
            <button
              class="btn-delete"
              disabled={acting.has(app.package)}
              on:click={() => (confirmDelete = app)}
            >
              Delete
            </button>
          </li>
        {/each}
      </ul>
    {/if}
  {/if}
</div>

{#if confirmDelete}
  <div
    class="modal-overlay"
    on:click|self={() => {
      if (!deleting) confirmDelete = null;
    }}
  >
    <div class="modal-dialog">
      <p class="modal-title">
        Are you sure you want to delete {confirmDelete.label}?
      </p>
      <p class="modal-body">
        This will completely uninstall the app from the device.<br />
        It cannot be restored without reinstalling.
      </p>
      <div class="modal-actions">
        <button
          class="modal-cancel"
          disabled={deleting}
          on:click={() => (confirmDelete = null)}
        >
          Cancel
        </button>
        <button class="modal-delete" disabled={deleting} on:click={doDelete}>
          {deleting ? "Deleting…" : "Delete"}
        </button>
      </div>
    </div>
  </div>
{/if}

<style>
  .apps-tab {
    max-width: 700px;
  }

  .tab-hero {
    background: linear-gradient(
      135deg,
      var(--bg-hero-start),
      var(--bg-hero-end)
    );
    padding: 16px 18px 14px;
    border-bottom: 1px solid var(--border-hero);
    flex-shrink: 0;
  }
  .hero-title {
    font-size: 15px;
    font-weight: 800;
    letter-spacing: -0.3px;
    color: var(--text-primary);
    margin-bottom: 10px;
  }
  .hero-controls {
    display: flex;
    align-items: center;
    gap: 8px;
  }
  .search-wrap {
    flex: 1;
    display: flex;
    align-items: center;
    gap: 6px;
    background: rgba(255, 255, 255, 0.6);
    border: 1px solid var(--border-hero);
    border-radius: 7px;
    height: 28px;
    padding: 0 10px;
    color: var(--text-muted);
  }
  :global([data-theme="dark"]) .search-wrap {
    background: rgba(255, 255, 255, 0.05);
  }
  .search-icon {
    flex-shrink: 0;
  }
  .search-input {
    border: none;
    background: transparent;
    font-size: 12px;
    color: var(--text-primary);
    outline: none;
    width: 100%;
  }
  .search-input::placeholder {
    color: var(--text-muted);
  }
  .filter-pill {
    height: 28px;
    padding: 0 12px;
    border: 1px solid var(--border-hero);
    border-radius: 14px;
    background: var(--accent-bg);
    color: var(--accent);
    font-size: 11px;
    font-weight: 600;
    cursor: pointer;
    white-space: nowrap;
  }
  .refresh-btn {
    height: 28px;
    padding: 0 12px;
    background: var(--bg-btn-secondary);
    border: 1px solid var(--border-btn-secondary);
    border-radius: 6px;
    color: var(--text-btn-secondary);
    cursor: pointer;
    font-size: 12px;
    white-space: nowrap;
    transition: opacity 0.15s;
  }
  .refresh-btn:hover:not(:disabled) {
    opacity: 0.8;
  }
  .refresh-btn:disabled {
    opacity: 0.5;
    cursor: default;
  }

  .error-banner {
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 12px 16px;
    background: var(--color-error-bg);
    border: 1px solid var(--color-error-border);
    border-radius: 6px;
    color: var(--color-error-text);
    font-size: 13px;
    margin-bottom: 16px;
  }
  .error-banner button {
    padding: 4px 10px;
    background: transparent;
    border: 1px solid var(--color-error-border);
    border-radius: 4px;
    color: var(--color-error-text);
    cursor: pointer;
    font-size: 12px;
  }
  .error-banner button:hover {
    opacity: 0.8;
  }

  .hint {
    color: var(--text-muted);
    font-size: 14px;
    margin-top: 8px;
  }

  .section-header {
    font-size: 11px;
    text-transform: uppercase;
    letter-spacing: 0.08em;
    color: var(--text-muted);
    margin: 16px 0 6px;
  }

  .section-note {
    color: var(--text-muted);
    font-size: 12px;
    line-height: 1.4;
    margin: 0 0 10px;
  }

  .domain-form {
    display: flex;
    align-items: center;
    gap: 8px;
    margin: 0 0 10px;
  }
  .domain-input {
    flex: 1;
    background: rgba(255, 255, 255, 0.6);
    border: 1px solid var(--border-hero);
    border-radius: 7px;
    height: 28px;
    padding: 0 10px;
    font-size: 12px;
    color: var(--text-primary);
    outline: none;
  }
  /* outline is suppressed above, so give focus its own visible cue — without this
     there is no indication at all of where keyboard input is going. */
  .domain-input:focus {
    border-color: var(--accent);
    box-shadow: 0 0 0 2px var(--accent-bg);
  }
  :global([data-theme="dark"]) .domain-input {
    background: rgba(255, 255, 255, 0.05);
  }
  .domain-input::placeholder {
    color: var(--text-muted);
  }
  .domain-input:disabled {
    opacity: 0.6;
  }
  .domain-error {
    color: var(--color-error-text);
    font-size: 12px;
    line-height: 1.4;
    margin: -4px 0 10px;
  }

  /* The filter reports itself as on in this state, so the warning has to carry more
     weight than .section-note — it is contradicting the badge right above it. */
  .filter-warning {
    background: var(--color-warning-bg);
    border: 1px solid var(--color-warning-border);
    color: var(--color-warning-text);
    border-radius: 7px;
    padding: 8px 10px;
    font-size: 12px;
    line-height: 1.5;
    margin: 0 0 10px;
  }

  .app-list {
    list-style: none;
    padding: 0;
    margin: 0;
  }
  .app-row {
    display: flex;
    align-items: center;
    gap: 10px;
    height: 36px;
    padding: 0 14px;
    border-bottom: 1px solid var(--border);
    transition: opacity 0.12s;
  }
  .app-row.hidden-app {
    opacity: 0.55;
  }
  .app-icon-placeholder {
    width: 20px;
    height: 20px;
    border-radius: 5px;
    background: var(--accent-bg);
    color: var(--accent);
    font-size: 10px;
    font-weight: 700;
    display: flex;
    align-items: center;
    justify-content: center;
    flex-shrink: 0;
  }
  .app-name {
    flex: 1;
    font-size: 12px;
    color: var(--text-primary);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .badge {
    font-size: 10px;
    font-weight: 600;
    padding: 2px 7px;
    border-radius: 10px;
    flex-shrink: 0;
  }
  .badge-visible {
    background: #f0fdf4;
    color: #166534;
    border: 1px solid #bbf7d0;
  }
  .badge-hidden {
    background: #fef3c7;
    color: #92400e;
    border: 1px solid #fde68a;
  }
  :global([data-theme="dark"]) .badge-visible {
    background: #052e16;
    color: #4ade80;
    border-color: #166534;
  }
  :global([data-theme="dark"]) .badge-hidden {
    background: #451a03;
    color: #fbbf24;
    border-color: #78350f;
  }

  .store-tag {
    font-size: 10px;
    background: var(--accent-bg);
    color: var(--accent);
    border: 1px solid var(--border-hero);
    border-radius: 4px;
    padding: 2px 6px;
    flex-shrink: 0;
  }

  .btn-hide,
  .btn-show,
  .btn-delete {
    padding: 5px 12px;
    border-radius: 5px;
    font-size: 13px;
    cursor: pointer;
    flex-shrink: 0;
    transition: background 0.12s;
  }
  .btn-hide:disabled,
  .btn-show:disabled,
  .btn-delete:disabled {
    opacity: 0.5;
    cursor: default;
  }

  .btn-hide {
    background: var(--bg-btn-action);
    border: 1px solid var(--border-btn-action);
    color: var(--text-btn-action);
  }
  .btn-hide:hover:not(:disabled) {
    opacity: 0.8;
  }

  .btn-show {
    background: var(--color-success-bg);
    border: 1px solid var(--color-success-border);
    color: var(--color-success-text);
  }
  .btn-show:hover:not(:disabled) {
    opacity: 0.8;
  }

  .btn-delete {
    background: var(--bg-btn-danger);
    border: 1px solid var(--border-btn-danger);
    color: var(--text-btn-danger);
  }
  .btn-delete:hover:not(:disabled) {
    opacity: 0.8;
  }

  /* Modal */
  .modal-overlay {
    position: fixed;
    inset: 0;
    background: rgba(0, 0, 0, 0.7);
    display: flex;
    align-items: center;
    justify-content: center;
    z-index: 100;
  }
  .modal-dialog {
    background: var(--bg-sidebar);
    border: 1px solid var(--border);
    border-radius: 10px;
    padding: 28px 28px 24px;
    max-width: 380px;
    width: 90%;
  }
  .modal-title {
    font-size: 15px;
    font-weight: 600;
    color: var(--text-primary);
    margin-bottom: 12px;
  }
  .modal-body {
    font-size: 13px;
    color: var(--text-muted);
    line-height: 1.6;
    margin-bottom: 24px;
  }
  .modal-actions {
    display: flex;
    justify-content: flex-end;
    gap: 10px;
  }
  .modal-cancel {
    padding: 8px 18px;
    background: var(--bg-btn-secondary);
    border: 1px solid var(--border-btn-secondary);
    border-radius: 6px;
    color: var(--text-btn-secondary);
    font-size: 14px;
    cursor: pointer;
    transition: opacity 0.12s;
  }
  .modal-cancel:hover:not(:disabled) {
    opacity: 0.8;
  }
  .modal-cancel:disabled {
    opacity: 0.5;
    cursor: default;
  }

  .modal-delete {
    padding: 8px 18px;
    background: var(--color-error-border);
    border: none;
    border-radius: 6px;
    color: white;
    font-size: 14px;
    cursor: pointer;
    transition: opacity 0.12s;
  }
  .modal-delete:hover:not(:disabled) {
    opacity: 0.85;
  }
  .modal-delete:disabled {
    opacity: 0.5;
    cursor: default;
  }
</style>
