# GrapheneOS validation checklist

Nepsis's GrapheneOS support was written without access to a GrapheneOS phone. Everything it relies on is stock AOSP, so it is expected to work, but three claims are unverified and one of them is load-bearing.

This is a script for someone with a GrapheneOS device to run. It needs a phone that can be wiped. Run the steps in order and record the actual output — including "it just worked" — against each **Expected** line.

Commands are run from a computer with the phone plugged in. `adb` here is any recent ADB; Nepsis bundles its own but the checks below do not need it.

## Before starting

On the phone: **Settings → About phone**, tap **Build number** seven times, then enable **USB debugging** under **Settings → System → Developer options**. Accept the trust prompt when the cable goes in.

Record: GrapheneOS release, phone model, Android version (`adb shell getprop ro.build.version.release`).

---

## 1. Does the USB port cut out when the phone locks?

The claim: GrapheneOS restricts USB while locked, so the phone disappears from Nepsis when the screen turns off.

```bash
adb devices                 # phone unlocked
# lock the phone, wait ~10 seconds
adb devices                 # phone locked
```

**Expected:** first call lists the device as `device`; second lists nothing, or the device as `offline`/`unauthorized`.

Then find the setting that controls it and **write down its exact menu path and the exact wording of the options** — the in-app docs currently say "Settings → Security", which is a guess. Confirm whether changing it restores ADB while locked.

**This is the single most useful thing to report back**, because it is the difference between a confusing failure and a documented one.

## 2. Preflight state

```bash
adb shell pm list users
adb shell dumpsys account | grep -c "Account {"
```

**Expected:** exactly one user, `UserInfo{0:Owner:...}`. Account count `0` on a phone without sandboxed Google Play.

If there is more than one user, that is a good thing for step 4 — leave them in place for now.

## 3. Does device owner provisioning actually work?

This is the load-bearing claim. Everything else is irrelevant if this fails.

Install SoberAdmin (from a Nepsis build, or the APK directly), then:

```bash
adb shell dpm set-device-owner com.sober.admin/.AdminReceiver
```

**Expected:** `Success: Device owner set to package com.sober.admin`.

**If it fails**, record the complete error text verbatim. The two known refusals are "there are already some accounts on the device" and "there are already several users on the device"; anything else is new information. A phone that has completed setup often refuses regardless of OS and needs a factory reset first — if so, note whether it succeeded after a wipe.

Confirm afterwards:

```bash
adb shell dpm list-owners
```

## 4. The new error messages

Only meaningful if step 3 refused, or if you can reproduce a refusal deliberately. To trigger the profile case on a clean phone: remove device owner, add a second user under **Settings → System → Users**, and re-run step 3 through Nepsis's Setup tab.

**Expected:** Nepsis shows "this phone has other user profiles (<name>) — Android will not allow setup while they exist", naming the profile, rather than a raw Java exception.

## 5. Distraction Filter

Turn the filter on in Nepsis's Apps tab, then on the phone:

```bash
adb shell ping -c 1 giphy.com          # built-in blocked host
adb shell ping -c 1 example.com        # should still resolve
```

**Expected:** `giphy.com` fails to resolve; `example.com` resolves normally. A VPN key icon appears in the status bar.

Then the part that is genuinely uncertain — **Vanadium**, GrapheneOS's browser:

1. Open Vanadium and visit a site you blocked in Nepsis.
2. **Expected:** it fails to load.
3. If it loads anyway, check Vanadium's **Settings → Privacy and security → Use secure DNS**. Report what it is set to. Chromium can upgrade to its own encrypted DNS and bypass the filter entirely, and whether it does so here is unknown.

Also worth trying: revoke SoberAdmin's **Network** permission in its app info and confirm the phone loses name resolution generally, rather than the filter silently failing open.

## 6. Contacts backup

Independent of GrapheneOS, but unverified and on the same code path GrapheneOS's Contact Scopes touches. With a few contacts saved on the phone and SoberAdmin set as device owner:

```bash
adb shell dumpsys package com.sober.admin | grep -A5 "runtime permissions"
```

**Expected (open question):** whether `android.permission.READ_CONTACTS` shows `granted=true`. Nothing in Nepsis grants it explicitly, so if it is granted, Android granted it automatically when the app became device owner.

Then run the contacts backup from Nepsis's Setup tab.

**Expected:** a `.vcf` file is written on the computer with the contacts in it. If instead Nepsis reports "EXPORT_CONTACTS failed on device", copy the full message — a `SecurityException` there confirms the permission is not granted.

## Reporting back

For each step: what happened, and the exact text of anything that failed. The three answers that change the code or docs are:

1. The real menu path and wording for the USB-C port setting (step 1).
2. Whether `set-device-owner` succeeds, and after what (step 3).
3. Whether Vanadium honours the filter (step 5), and whether contacts export works (step 6).
