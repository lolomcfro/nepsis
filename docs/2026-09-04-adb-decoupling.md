# Dropping ADB: provisioning and transport are separate decisions

Research date: 2026-09-04

Follow-on to [`2026-08-09-productization-strategy.md`](2026-08-09-productization-strategy.md).
That document assessed four business paths. This one revisits a single technical assumption
inside Path B, corrects one of its findings against current Google documentation, and costs a
fifth option the original did not consider.

---

## TL;DR

The August analysis treats "get off ADB" as one decision. It is two.

**Provisioning** — how SoberAdmin becomes Device Owner — cannot leave ADB without Google's
approval. The Play Protect DPC allowlist is real, live, and blocks unapproved DPCs mid-provision.
Nothing in the codebase changes that.

**Transport** — how the desktop sends commands after provisioning — has no gatekeeper at all.
Replacing it needs nobody's permission, costs weeks rather than months, and converts developer
mode from a permanent device state into a setup step the customer reverts.

Path B assumes that dropping ADB means "the desktop app shrinks to a QR generator plus the
contacts tool." That conflates the two. Decoupling transport alone delivers most of Path B's
customer-facing benefit with none of its dependency, and it is on the way to Path B rather than
a detour — the same transport work is required either way.

**Recommendation: build the transport decoupling now. Keep the allowlist appeal running in
parallel, exactly as the August doc recommends. Nothing here changes that recommendation.**

---

## Correction to Part 1

**Wall 3 is narrower than recorded.** The August doc states that developer verification
enforcement "begins September 2026 in Brazil, Indonesia, Singapore and Thailand," and that the
24-hour advanced-flow delay "is fatal to a QR/download install flow."

Re-checked against Google's developer-console documentation on 2026-09-04:

- Phase 1 begins **30 September 2026** and covers only **seven designated app stores** — Google
  Play, Samsung Galaxy Store, OPPO, vivo, Xiaomi, Honor and Transsion — in those four countries.
- **Direct APK sideloading is not in scope in Phase 1.** The hosted-APK download that QR
  provisioning depends on is untouched until the global phase in 2027.
- ADB remains exempt by name.
- **Apps installed through an enterprise DPC are exempt indefinitely.**

Two consequences. First, Path B has roughly a year more runway than the August draft implies;
the urgency argument for staying on ADB rests on Wall 1, not Wall 3. Second, the DPC exemption
covers the auto-update mechanism described below — a Device Owner committing its own
`PackageInstaller` session is the exempt case, so that path inherits no verification risk.

Wall 1 re-verified and unchanged, if anything harder than recorded: live since 2025 with no
announcement, approval bar is Android Enterprise permissible-usage plus minimized sensitive
permissions, and vendors report appeals failing repeatedly across months even for legitimate
fully-managed Knox deployments.

One angle for the appeal worth noting: the published exclusions name "surveillance-first
builds." Nepsis is the inverse — no cloud, no accounts, no monitoring, nothing leaving the
cable. That is a real differentiator from Bark and Gabb and should lead the submission.

**Already resolved since August.** Path B's stated prerequisite has landed. The manifest now
carries a real `android:label` and `android:icon`, and `READ_CONTACTS` is gone with the contacts
backup. The appeal is unblocked and free to file.

---

## The reset question

These are two different gates and they are routinely conflated.

| Path | What blocks it | Does signing out clear it? |
| --- | --- | --- |
| ADB | Accounts present on the device. `SetDeviceOwner` runs `dpm set-device-owner`, never wipes. | **Yes.** Confirmed on a real device, August 2026. |
| QR | Not accounts — reachable only from the setup wizard welcome screen. | **No.** Sign-out does not return you to setup wizard. |

The factory reset is a cost QR *introduces*, not one already being paid. One nuance in QR's
favour: the ADB path is only *usually* reset-free, because Android's `hasUserSetupCompleted`
check varies by version and OEM — which is why `setup-guide/accounts.md:15` already carries a
reset fallback. QR is always-reset but deterministic, and "one known step every time" has real
support value over "usually nothing, sometimes a wipe, depends on the phone."

---

## Two axes

|                       | Transport: ADB                    | Transport: local (LAN / tether / AOA)      |
| --------------------- | --------------------------------- | ------------------------------------------ |
| **Provision via ADB** | Today (Path A)                    | **Path A+ — recommended**                  |
| **Provision via QR**  | Incoherent                        | Path B                                     |

- **Path A (today).** Developer mode on permanently. No reset. Ships now, no gatekeeper.
  Support cost lives in ADB plumbing.
- **Path A+.** Provision once over ADB, then turn developer mode back off — Device Owner
  persists. No reset, no allowlist, no hosting, no APK download. Weeks of work.
- **QR + ADB transport.** Avoids developer mode at setup, then demands it forever after.
  Strictly worse than either neighbour.
- **Path B.** No developer mode ever. Gated on the allowlist appeal, requires factory reset and
  a hosted APK.

Path A+ is the cell the August doc did not cost. It captures the bulk of Path B's customer-facing
benefit — no permanently debuggable phone, no scary state left switched on — while remaining
entirely under our control.

---

## Feature audit: nothing is lost by replacing the transport

Current surface is 36 `shell` calls, 2 installs, 2 uninstalls, 1 `devices`. Every
`DevicePolicyManager` call is untouched — Device Owner is Device Owner regardless of how
commands arrive, so the private DNS control, always-on VPN pinning, app hiding, suspension and
user restrictions all behave identically.

| Today | Replacement | Net |
| --- | --- | --- |
| 17 × `am broadcast` | Endpoints on an authenticated local transport | Gains real return values |
| Exchange-file return channel | Response body | **Deleted entirely** |
| `dumpsys account` ×2 | Not needed on the ADB path; structurally moot on QR | Simplifies |
| `dpm list-owners` ×2 | `dpm.isDeviceOwnerApp()`, self-reported | Even |
| `dumpsys package` (versionCode) | `BuildConfig.VERSION_CODE`, self-reported | Stops parsing OEM-variable text |
| `getprop` model / release | `Build.MODEL` / `Build.VERSION.RELEASE` | Even |
| `install -r` (auto-update) | Desktop streams APK; admin commits a `PackageInstaller` session | Even; DO installs silently |
| `pm uninstall --user 0` | `PackageInstaller.uninstall()`; `setApplicationHidden` for system apps | Same outcome, different mechanism |

Three things actively improve: the `result=0` blindness ends, the `dumpsys` parsing dies, and
the `run-as` hazard that `TestReturnChannelNeverUsesRunAs` exists to guard becomes unreachable.

`embed.go` keeps the APK for the self-update path and sheds the three per-platform ADB binaries.
The Wails app and the entire Svelte frontend are untouched.

### Transport options

Signed command envelopes make all three equivalent on security, so the choice is about
reliability:

- **LAN with mDNS discovery.** Most reliable across all three desktop platforms, no drivers.
  Pushes hardest on the "no network" principle, though a pairing-secret-authenticated LAN socket
  involves no cloud, no accounts and no server we operate.
- **USB tethering.** Closest to the current mental model. RNDIS is unreliable on macOS.
- **USB accessory mode (AOA).** Purest fit — a real USB pipe, no IP socket for an on-phone app
  to reach, and the phone auto-launches SoberAdmin on cable insert. Owns a Windows driver story.

---

## Open items

1. **Close the `CLEAR_DEVICE_OWNER` hole. Ship this regardless of any decision here.**
   `CommandReceiver` is exported with no `android:permission` and no sender check
   (`AndroidManifest.xml:43`, `CommandReceiver.kt:34`), and `com.sober.CLEAR_DEVICE_OWNER` sits
   in that intent filter at line 60. Any app on the device can strip Device Owner with an
   explicit intent — the `<data android:scheme="package"/>` element does not prevent this, since
   an explicit intent naming the component skips filter matching on an exported receiver, and
   Android 11+ package visibility is cleared with a `<queries>` entry needing no permission.
   `BroadcastReceiver.onReceive` cannot authenticate its caller at all, so the fix inside today's
   architecture is a shared secret extra on every command, established at setup and stored in
   desktop `config/` and the admin's private storage. A `signature`-level permission will not
   work, because ADB shell cannot hold one.

2. **Rotate off the debug keystore before any QR ships.** Today the signing key only governs
   update compatibility. Under QR its certificate hash is baked into every printed code and
   becomes the sole defence against a substituted APK. APK Signature Scheme v3 rotation with a
   proof-of-rotation lineage (`apksigner --lineage`) moves us to a real release key without
   stranding phones on Android 9+. Use `SIGNATURE_CHECKSUM` rather than `PACKAGE_CHECKSUM` in
   the payload — Google's sample does, and a certificate hash survives APK rebuilds where a file
   hash does not.

3. **Pick the transport**, weighing the platform edges above.

4. **File the Play Protect appeal.** Free, prerequisite already met, costs only the waiting.
   Nothing above depends on the outcome.

---

## Sources

- [Understanding Android developer verification — Google](https://support.google.com/android-developer-console/answer/16561738)
- [Google Play Protect is now the custom DPC gatekeeper — Jason Bayton](https://bayton.org/blog/2025/12/the-dpc-allowlist/)
- [Provision devices — Android Enterprise EMM API](https://developers.google.com/android/work/play/emm-api/prov-devices)
- [Android sideloading changes timeline — Android Authority](https://www.androidauthority.com/android-sideloading-changes-timeline-3679204/)
