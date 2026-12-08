# Productizing Nepsis: getting off ADB (or not)

Research date: 2026-08-09

> **Status note, 2026-08-16.** Kept as a point-in-time record, so the analysis below is not
> rewritten as things change. One change since publication invalidates several passages:
> **the contacts export/import feature has been removed.** Nepsis no longer requests
> `READ_CONTACTS`/`WRITE_CONTACTS` or handles contacts at all — users are told to sync to a
> cloud account before setup instead. Read the passages calling contacts backup "the single
> highest-value UX asset in the repo", the recommendation to bundle contacts restore into a
> one-button setup flow, and the stalkerware analysis naming `READ_CONTACTS` with that in
> mind. The stalkerware conclusion still stands, but the permission set it was based on is
> now smaller: `RECEIVE_BOOT_COMPLETED`, `QUERY_ALL_PACKAGES`, `INTERNET`.

> **Status note, 2026-09-04.** Two further corrections, detailed in
> [`2026-09-04-adb-decoupling.md`](2026-09-04-adb-decoupling.md). **Wall 3 is narrower than
> described below:** developer verification Phase 1 (30 Sep 2026) covers only seven designated
> app stores in the four named countries — direct APK sideloading is untouched until the 2027
> global phase, and apps installed by an enterprise DPC are exempt indefinitely. **Path B's
> prerequisite has landed:** the manifest now has a real label and icon, and `READ_CONTACTS` is
> gone, so the Play Protect appeal is unblocked. That follow-on also costs a fifth option this
> document does not consider — keeping ADB for provisioning while replacing it as the command
> transport.

## TL;DR

The assumption in the premise — "real IT products can't be using ADB, so there must be a
clean path" — is half right. There *is* a clean path (QR-code provisioning), and real MDM
vendors do use it. But between 2025 and 2027 Google has closed that path to everyone except
approved commercial EMMs, and the sanctioned replacement (Android Management API) is
explicitly restricted to enterprise vendors with direct customer agreements.

The irony: **ADB is currently the only Device Owner path that requires nobody's permission,
and it is the one Google is explicitly preserving.** Android's incoming sideloading
restrictions carve out ADB installs by name.

So the real decision is not "how do I stop using ADB." It is "which business am I in?" —
and that answer determines the provisioning mechanism, not the other way around.

---

## Part 1: What actually changed in the industry

### Every Device Owner path requires a phone with no accounts on it

This is true of ADB, QR, NFC, zero-touch, and Knox alike. Device Owner can only be set
before an account is added to the device. No product can escape this — Bark, Gabb, Pinwheel
and Techless all dodge it by shipping the phone pre-provisioned.

**This is not the same as requiring a factory reset**, and an earlier draft of this document
conflated the two. A reset is one way to reach the zero-accounts state; removing the accounts
directly is another, and on a phone already in use it is usually enough. Confirmed on Logan's
own device, which was set up by removing its signed-in accounts and nothing else. `dpm
set-device-owner` is the only provisioning call Nepsis makes — see `SetDeviceOwner` in
`desktop/adb/commands.go`, which never wipes and whose only recognised failure is *"there are
already some accounts on the device"*.

The reset is a **fallback**, for phones where Android refuses even after the accounts are gone.
That is device-dependent — the `hasUserSetupCompleted` check varies by Android version and OEM —
so it cannot be predicted up front, only hit and recovered from. The in-app docs already frame
it this way (`setup-guide/accounts.md`, `troubleshooting/common-errors.md`).

The marketing consequence is the reason this distinction is worth the paragraphs. "Remove your
Google accounts" and "wipe your phone" are not the same promise, and leading with the second
when the first is the common case costs conversions for no reason. Lead with the accounts
requirement; disclose the reset as the fallback it is, in the same breath as the contacts
backup that answers it.

Either way it validates the contacts export/import feature, which remains the single
highest-value UX asset in the repo — it is what makes the fallback survivable when it hits.

### The five provisioning methods

| Method | Android | Custom DPC? | Gate |
|---|---|---|---|
| ADB (`dpm set-device-owner`) | all | yes | user enables developer mode |
| QR code (6 taps on welcome screen) | 7.0+ | yes, *in theory* | **Play Protect DPC allowlist** |
| NFC tag | 6.0+ | yes | niche; tag programming |
| DPC identifier (`afw#`) | 6.0+ | yes | disables system apps unpredictably |
| Zero-touch | 9.0+ | yes | must buy devices from an authorized reseller |
| Knox Mobile Enrollment | Samsung | yes | Samsung-approved reseller + Knox account |

Note the pattern: every non-ADB method routes through a gatekeeper — Google, a reseller, or
Samsung. ADB is the only one where the device owner (the human) is the sole authority.

### Wall 1 — the Play Protect DPC allowlist (live since 2025)

Google now maintains an allowlist of approved DPCs. A DPC not on it is blocked *during
provisioning* with a "Harmful app blocked" dialog. This rolled out with no announcement;
developers found out when enrollments started failing. Reports of QR provisioning breaking
on Android 14+ and 15+ are widespread.

`com.sober.admin` is a custom DPC and is not on this list. **Building QR provisioning today
would ship a feature that fails on any modern phone.**

Getting allowlisted requires compliance with Mobile Unwanted Software / Potentially Harmful
Applications guidance, minimized sensitive permissions, and an appeal through an opaque
human-review process.

> ⚠️ **The current manifest would fail this review.** `android:icon="@null"` and
> `android:label="@null"` produce an app with no name and no icon that holds
> `READ_CONTACTS`, `QUERY_ALL_PACKAGES`, and a `VpnService`. That is a textbook stalkerware
> signature. Regardless of intent, no reviewer allowlists that. Fixing this is a
> prerequisite for *any* path off ADB — and arguably worth doing anyway.

### Wall 2 — Android Management API is closed to consumer products

AMAPI is Google's answer to custom DPCs: a hosted API, a Google-maintained on-device agent
(Android Device Policy), 80+ policy settings, no APK of your own to sign or provision.
Google has stopped accepting new custom-DPC registrations and directs all new solutions here.

But the permissible usage policy restricts it to "commercial Enterprise Mobility Management
(EMM) developers, Device Trust solution providers, and Original Equipment Manufacturers,"
who "must have direct agreements with end customers." It explicitly excludes solutions
"developed exclusively for the purpose of device or user monitoring... independent of
enterprise management."

A consumer buying a download to lock their own phone does not fit that description. Selling
to a treatment center that manages residents' phones does.

Initial quota is 500 devices with a written business justification; more requires an
application. No published per-device fee.

### Wall 3 — developer verification for sideloaded apps

Verification opened March 2026. Enforcement begins **September 2026** in Brazil, Indonesia,
Singapore and Thailand, going global through 2027. Apps must come from a verified developer
to install on certified devices.

The carve-out matters enormously here: **unverified apps can still be installed via ADB**,
or via an "advanced flow" with a mandatory 24-hour delay. A 24-hour wait is fatal to a
QR/download install flow. ADB is unaffected.

This is the single strongest argument for *not* abandoning the current architecture in a hurry.

---

## Part 2: The competitive landscape

Two distinct markets, and Nepsis is currently priced/positioned in neither.

### Accountability software (subscription, surveillance-based)

| Product | Price | Model |
|---|---|---|
| Covenant Eyes | ~$18/mo | screenshots + accountability partner reports |
| Canopy | $10/mo solo, $12/mo duo | on-device AI filtering |
| Truple | ~$13/mo | screenshot accountability |
| Accountable2You, Ever Accountable | similar | activity reports |

All of these are **watchers**. They report on you. They run as ordinary apps, are removable
with effort, and require a cloud backend and a subscription to justify it.

### Locked-down phones (hardware, one-time + carrier margin)

| Product | Hardware | Service |
|---|---|---|
| Techless Wisephone II | $399 | $14.99/mo WiseOS |
| Gabb Phone | $149.99 | $24.99/mo |
| Pinwheel | $99–$599 | $14.99/mo |
| Bark Phone | bundled | Samsung + Knox enforcement |

These are **jailers**. They ship pre-provisioned hardware, which is how they avoid the
zero-accounts problem and the provisioning problem simultaneously. Bark leans on Samsung Knox
so hard that reflashing the firmware causes Knox to reinstall the monitoring stack on next
network connect.

### Where Nepsis actually sits

Nepsis is a jailer with no hardware and no cloud. That is genuinely differentiated:

- **It does not watch you.** No screenshots, no reports, no server, no account. For a
  recovery-oriented user this is a real selling point, not a missing feature — the
  competition's entire model is surveillance, and surveillance is itself a relapse trigger
  for a lot of people.
- **It works on the phone you already own.** $0 hardware vs $149–$399.
- **It is not removable.** Device Owner beats every app-level competitor on enforcement.

The weakness is the flip side: no cloud means no recurring revenue hook, and no hardware
means the setup burden lands on the user.

---

## Part 3: Four paths, honestly assessed

### Path A — Polish the ADB flow and sell it now

Keep the architecture. Invest entirely in making the ADB/developer-mode dance invisible:
per-OEM guided screenshots (Samsung/Pixel/Xiaomi/Motorola differ), automatic driver handling
on Windows, a single progress bar that covers reset → install → provision → restore contacts.

- **Time to revenue:** weeks
- **Cost:** code signing (~$220–500/yr Windows OV/EV, $99/yr Apple), a website, payments
- **Risk:** developer mode remains a scary step for non-technical buyers; support burden is
  the real cost centre
- **Durability:** good — ADB is explicitly exempted from the sideloading crackdown

### Path B — Get allowlisted, ship QR provisioning

The genuine "no ADB, no developer mode" answer. Host the signed APK at a stable HTTPS URL
with its SHA-256, generate the provisioning QR, and the phone downloads and provisions itself
from the setup wizard. The desktop app shrinks to a QR generator plus the contacts tool.

Prerequisites: real app name and icon, an on-device consent screen, minimized permissions,
a privacy policy, then the Play Protect appeal.

- **Time:** 3–6 months, most of it waiting on review
- **Risk:** approval is discretionary and undocumented; "individual locks own phone" may not
  read as "enterprise purpose" to a reviewer
- **Payoff:** removes the single biggest objection to the product

Worth attempting in parallel with A, because failure costs only the manifest cleanup — which
is worth doing regardless.

### Path C — Become a real EMM on AMAPI and sell B2B

Target treatment centers, sober living homes, recovery programs, schools. These are
enterprises with direct customer agreements, which is exactly what AMAPI's policy requires.
Adjacent B2B software already exists here (Behave Health, Sobriety Hub, Sober Living App) —
none of it does device lockdown, so there is an integration/partnership story.

Gains zero-touch, QR, all OEMs, and a Google-maintained agent. Costs the local-only,
no-cloud architecture — you become a cloud service with a Go/Postgres control plane, an
enterprise per-seat price ($5–15/device/month is the market), and SOC2 questions eventually.

The DNS sinkhole survives: AMAPI supports `alwaysOnVpnPackage`, so the VPN app can ship as a
managed app alongside Android Device Policy.

- **Time:** 6–12 months
- **Payoff:** the only path with a real recurring-revenue business at the end of it

### Path D — Sell the phone

The Bark/Gabb model. Buy Samsung hardware, register it in Knox Mobile Enrollment, ship it
provisioned. Best possible UX — literally "pay me and get your phone up and running."

Requires inventory capital, a reseller relationship, Samsung Knox approval, RMA logistics,
and turns a software project into a hardware company.

- **Realistic only after A or C is generating revenue.**

---

## Recommendation

**Ship Path A. Attempt Path B in parallel. Decide between C and D once something is selling.**

Concretely, in order:

1. **Fix the manifest.** Real `android:label`, real `android:icon`, an on-device consent
   screen naming what is being restricted and by whom. This is a prerequisite for B, useful
   legal cover, and removes the stalkerware signature. Cheap.
2. **Collapse setup to one button.** `RunReset` → `RunInstall` → `ImportContactsFromBackup`
   already exist in `app.go`; the missing piece is a single guided flow with per-OEM
   developer-mode instructions and error recovery.
3. **Stand up the website.** Value prop: *"Lock down the phone you already own. No
   subscription. No monitoring. Nothing to uninstall."* Price one-time $59–99. Use Paddle or
   Lemon Squeezy over raw Stripe — merchant-of-record handles global VAT/sales tax, which is
   a genuine burden for a solo seller.
4. **Sign the binaries.** Unsigned installers destroy conversion. Note code-signing
   certificate lifetimes drop to ~15 months from March 2026 and 1 year from Feb 2026 — this
   is a recurring cost, and Windows OV certs now require a hardware token.
5. **File the Play Protect appeal** for allowlisting. Free to try once (1) is done.
6. **Talk to five sober-living operators** before committing to Path C. The B2B pivot is a
   different company; validate demand before rewriting the architecture.

## Legal note

Locking your own device is unambiguously fine. Locking someone else's is where stalkerware
law, wiretap statutes, and Google's MUwS policy all converge. The consent screen in step (1)
is not optional if the product ever ships to a third party, and ToS should require that the
purchaser is the device's owner or its legal guardian.

---

## Sources

- [Android Enterprise provisioning methods — Jason Bayton](https://bayton.org/android/android-enterprise-provisioning-methods/)
- [Google Play Protect is now the custom DPC gatekeeper — Jason Bayton](https://bayton.org/blog/2025/12/the-dpc-allowlist/)
- [Approved Android Enterprise device policy controllers allowlist — Google](https://support.google.com/work/android/answer/16694822)
- [Android Management API — Permissible Usage](https://developers.google.com/android/management/permissible-usage)
- [Android Management API overview](https://developers.google.com/android/management)
- [The Shift to AMAPI: end of custom DPCs — Nomid MDM](https://www.nomidmdm.com/en/blog/the-shift-to-amapi-navigating-the-end-of-custom-dpcs-in-android-enterprise)
- [Android developer verification rollout — Android Developers Blog](https://android-developers.googleblog.com/2026/03/android-developer-verification.html)
- [Android sideloading changes timeline — Android Authority](https://www.androidauthority.com/android-sideloading-changes-timeline-3679204/)
- [Understanding Google Play's VpnService policy](https://support.google.com/googleplay/android-developer/answer/12564964)
- [Zero-touch enrollment for IT admins — Google](https://support.google.com/work/android/answer/7514005)
- [Get started with Knox Mobile Enrollment — Samsung](https://docs.samsungknox.com/admin/knox-mobile-enrollment/get-started/get-started-with-knox-mobile-enrollment/)
- [Covenant Eyes vs alternatives, June 2026 — Barchart](https://www.barchart.com/story/news/2235198/covenant-eyes-vs-alternatives-june-2026-how-the-screen-accountability-pioneer-compares-to-canopy-accountable2you-and-ever-accountable)
- [Troomi vs Pinwheel vs Gabb vs Bark 2026 comparison](https://familytechzone.com/troomi-vs-pinwheel-vs-gabb-which-cell-phone-for-kids-should-you-buy/)
- [Code signing certificate cost 2026](https://codesigncert.com/blog/code-signing-certificate-cost)
