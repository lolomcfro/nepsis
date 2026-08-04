# Feasibility: Blocking GIF pickers on apps you don't have source for

> Status: feasibility assessment approved; implementation started 2026-08-03. Drafted 2026-07-11.

## Context

Nepsis reduces distraction by neutering GIF pickers in messaging apps. For Signal this was done by
rebuilding from source and breaking the Giphy API key. We want the same effect on closed-source
apps (e.g. the default texting app, WhatsApp, etc.) where source-patching isn't an option. The
question: would DNS-blocking the GIF host work?

Scope decided: system-wide blocking is acceptable. Preferred mechanism: a **local, on-device VPN
filter** (no third-party resolver, no cloud) — which aligns with Nepsis's "no network, no cloud,
no accounts" design.

## Short answer

- **Per-app blocking without root: not possible** via hosts files — Android gives no per-app DNS
  control without root. Not needed here: system-wide is fine.
- **System-wide blocking without root: yes** — because SoberAdmin is already a **Device Owner**,
  which unlocks `DevicePolicyManager.setAlwaysOnVpnPackage(admin, vpnPkg, lockdown=true)`. This
  pins an always-on local `VpnService` that the user cannot disable, with lockdown so nothing
  leaks when the VPN is down. The VPN app itself runs entirely on-device and drops GIF traffic.
- **Pure DNS blocking works for the common case but is bypassable.** Giphy/Tenor SDKs resolve
  normal hostnames via system DNS, so a DNS block kills them. But an app doing its own
  DNS-over-HTTPS, or using Encrypted Client Hello, slips past DNS-layer filtering. A local
  `VpnService` is stronger because it can *also* filter on the TLS **SNI** (the hostname in the
  ClientHello), catching the connection regardless of how DNS was resolved.

## What actually needs blocking

- **Giphy** (Signal historically, some others): `api.giphy.com`, `*.giphy.com`
  (`media0`–`media4.giphy.com`). This is the same surface the API-key patch defeated.
- **Tenor** (Gboard, Google Messages, WhatsApp, many more — Google-owned): `tenor.com`,
  `api.tenor.com`, `media.tenor.com`, `tenor.googleapis.com`.
- **Block by hostname / SNI, never by IP.** Tenor rides shared Google infrastructure; blocking its
  IPs would break unrelated Google services, while blocking the *hostname* `tenor.googleapis.com`
  is surgical. Same logic for any CDN-hosted GIF media.

## Caveats (state these honestly before committing)

- **DoH bypass:** apps resolving via their own DNS-over-HTTPS ignore a DNS block. Mitigation: SNI
  filtering in the VpnService.
- **Encrypted Client Hello (ECH):** hides the SNI; would defeat SNI filtering too. Not yet
  widespread for Giphy/Tenor, but a future risk. See the dedicated section below — there *is* a
  no-root mitigation (starve its config), and root offers a durable answer if that fails.
- **Hardcoded IPs:** rare for these providers (they use hostnames); low risk.
- **UX when blocked:** the GIF tab typically shows a spinner or "couldn't load" rather than
  vanishing. Acceptable — no GIFs load — and cleaner than a crash.

## The ECH problem in depth (and why it isn't a dead end)

### Why on-path host blocking works today

When an app opens HTTPS to `media.tenor.com`, its first handshake packet — the **ClientHello** —
carries the hostname in *cleartext* in the **SNI** (Server Name Indication) field, even though the
rest of TLS is encrypted. SNI exists so a server hosting many sites on one IP knows which cert to
present. That cleartext hostname is what makes host blocking robust: the VpnService reads the SNI
and resets the connection — and this works **even if the app dodged the DNS block via DoH**,
because it doesn't matter how the app found the IP; the real hostname is right there in the
handshake. SNI filtering is the backstop the whole no-root plan leans on.

### What ECH breaks

Encrypted Client Hello encrypts the part of the ClientHello containing the real SNI:

1. The client fetches the server's ECH public key from a DNS `HTTPS`/`SVCB` record (an `ech=` field).
2. It sends an *outer* ClientHello with a **decoy** public name in cleartext (a provider front like
   `*-ech.cloudflare.com`).
3. The *real* SNI (`media.tenor.com`) is encrypted inside, decryptable only by the server.

The VpnService now sees only the decoy — every ECH-fronted site behind that provider looks
identical on the wire. Blocking GIFs would mean blocking the whole front domain (huge collateral
for a Cloudflare/Google front). The only signals ECH leaves — IP and decoy name — don't isolate
GIFs.

### Why it isn't imminent (the runway)

- ECH needs **both** the app's TLS stack *and* the CDN to support and enable it; third-party app
  SDKs like Giphy/Tenor lag browsers by years.
- ECH effectively **requires DoH** to deliver its config, so it only bites where the app already
  does encrypted DNS.
- Rollout has been rocky (Cloudflare enabled → disabled → re-enabled). Not an overnight switch.

### No-root mitigation: starve ECH of its config

ECH degrades gracefully — if a client can't get the ECH config from DNS, most implementations
**fall back to plaintext SNI**, which the filter then catches again. Since the Device Owner
controls DNS, deny the `HTTPS` (type 65) records carrying `ech=` and block known DoH resolvers,
pushing clients back to cleartext SNI. No root required (a determined app with a hardcoded ECH
config could still resist).

### What root actually buys you

Root does **not** let you read encrypted SNI off the wire — a root on-path filter is just as blind
to ECH. What root gives you is the ability to stop fighting on the wire and act where the hostname
is still cleartext — inside the app or OS:

1. **Hook the app directly (the real winner, ECH-immune).** With root + **LSPosed/Xposed**, hook
   the method that builds the Giphy/Tenor request and no-op it. This is the exact
   "break the Giphy API key" trick used on Signal, applied to a binary you *can't* recompile.
   Because it acts before any TLS, ECH is irrelevant. The durable answer.
2. **System-store MITM.** Root installs a CA in the *system* trust store; a local proxy terminates
   TLS and blocks by real hostname/path. Defeats ECH (you're the TLS endpoint). **Caveat:
   certificate pinning defeats this** — Signal pins, so MITM fails there; Giphy/Tenor SDKs in
   third-party apps often don't pin, so it frequently works.
3. **Per-app root firewall + writable `/etc/hosts`.** Simpler, but a hosts file is still bypassed
   by app-level DoH, and on-path filtering stays ECH-blind. Useful, not a silver bullet.

Ranking: **starve the ECH config (no root)** → if an app resists, **hook the SDK with LSPosed
(root)** is the source-patch-equivalent ECH cannot touch.

### Tradeoff worth naming

Root is a double-edged sword against Nepsis's own model. Device Owner exists so the *person using
the phone* can't undo restrictions; root is a master key that can also *remove* the blocks. Fine
for locking down your own phone; on someone else's phone it arguably *weakens* the lockdown. Keep
the two use cases separate.

## Recommended feasibility spike (no code, ~15 min)

Prove the premise before building anything, using the Device Owner already in place:

1. `adb install` an existing open-source local-VPN host filter — **RethinkDNS** or **NetGuard**
   (both are `VpnService`-based, no root, on-device). Pull the APK straight from the project's
   GitHub releases rather than installing F-Droid first; one `adb install <apk>` is scriptable,
   the F-Droid GUI flow is not.
2. Add `giphy.com`, `tenor.com`, `tenor.googleapis.com` (and wildcards) to its blocklist.
3. Open the GIF picker in each target texting app and confirm it fails to load.

If the pickers break → the approach is proven and the only remaining work is *productizing* it
into Nepsis. If some app still loads GIFs → note whether it's DoH/ECH (needs SNI filtering) and
which hostnames it actually hit (inspect via the filter app's logs).

## Build design (in progress — 2026-08-03)

### Key refinement: no second APK — SoberAdmin *is* the VPN filter

The original sketch bundled a separate VPN-filter APK. Better: **put the `VpnService` inside
SoberAdmin itself.** SoberAdmin is already the Device Owner, so it can pin *itself* as the always-on
VPN — `dpm.setAlwaysOnVpnPackage(admin, "com.sober.admin", …)`. This reuses everything already in
place: the single `go:embed` slot (`desktop/assets/sober-admin.apk`), the one `BundledAdminVersion`
const (`desktop/embed.go`), the connect-time auto-update path, and the broadcast-command pattern.
No second APK to embed, version, or install.

### Filtering scope: DNS sinkhole first, SNI filtering later

- **Phase 1 (building now): DNS-sinkhole `VpnService`.** The tun routes *only* a private DNS-server
  IP; the service reads each DNS query, answers `NXDOMAIN` for blocked hosts (giphy/tenor), and
  forwards everything else to a real upstream over a `protect()`ed socket. This needs **no
  userspace TCP relay** — non-DNS traffic never enters the tun, it rides the real network normally.
  Minimal, correct, and it kills the common case (Giphy/Tenor SDKs resolve via system DNS).
- **Phase 2 (deferred): SNI filtering.** Catching apps that do their own DoH requires full-packet
  capture (`0.0.0.0/0` routed into the tun) plus a userspace TCP relay to read the ClientHello SNI.
  That's a large addition; defer until Phase 1 is proven insufficient for a specific app. (ECH would
  eventually blunt this anyway — see the ECH section.)

### Lockdown flag: **off** for a DNS-only VPN

`setAlwaysOnVpnPackage`'s lockdown flag drops all traffic that doesn't traverse the VPN. Since the
Phase-1 tun deliberately carries *only* DNS and lets other traffic use the real network, lockdown
must be **`false`** — `true` would black-hole all non-DNS traffic and brick connectivity. (A future
full-capture Phase 2 that routes `0.0.0.0/0` could turn lockdown back on.) Always-on is still
enforced, so the user cannot disable the filter; only the leak-when-down behavior differs.

### Autonomy unlock: Device Owner skips the VPN consent dialog

A normal app calling `VpnService` triggers a system "Connection request" consent dialog that can't
be reliably auto-dismissed over ADB without root. A **Device Owner setting always-on VPN is exempt**
from that dialog — the OS pins the VPN with no user tap. That exemption is precisely what lets Nepsis
enable the filter headlessly from the desktop, and what makes the whole flow ADB-scriptable.

### Wiring (following the existing pattern)

- New intent action `com.sober.SET_GIF_BLOCK` (bool extra `enabled`) in `CommandReceiver.kt`'s
  `when` block and the `AndroidManifest.xml` intent-filter.
- `GifBlockVpnService` declared in the manifest with `android:permission="android.permission.BIND_VPN_SERVICE"`.
- New `PolicyManager` methods: on enable, `setAlwaysOnVpnPackage(admin, packageName, /*lockdown=*/false)`
  + start the service; on disable, `setAlwaysOnVpnPackage(admin, null, false)` + stop it.
- New `adb.Commands.SetGifBlock(enabled bool)` in `desktop/adb/commands.go` sending
  `am broadcast -a com.sober.SET_GIF_BLOCK --ez enabled <bool> -n com.sober.admin/.CommandReceiver`,
  mirroring `ApplyRestrictions()`.
- A toggle in the Svelte UI next to the existing store/restriction controls.

Note: the app is stateless with no boot re-application, but `setAlwaysOnVpnPackage` is an OS-level
Device Owner policy that **persists across reboot** on its own — consistent with how
`DISALLOW_INSTALL_UNKNOWN_SOURCES` already persists today. Android also auto-restarts an always-on
`VpnService`, so the tun re-establishes after reboot without SoberAdmin re-triggering it.

## Verification

For the spike: visually confirm each target app's GIF picker fails to load with the off-the-shelf
filter active. For the build: re-embed the APK, toggle the policy, and confirm the VPN is pinned with
precise queries rather than a blanket `dumpsys` (which dumps every service and may miss it):

- `adb shell settings get global always_on_vpn_app` → should print `com.sober.admin`.
- `adb shell dumpsys device_policy | grep -i vpn` → shows the Device Owner always-on VPN state.

Then re-check each GIF picker, and confirm normal browsing / other apps still work (no IP-level
collateral, no lockdown black-holing).
