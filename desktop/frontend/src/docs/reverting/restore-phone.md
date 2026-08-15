# Restoring the Phone to Normal

Everything Nepsis does is reversible **from the app** — you do not need to factory-reset the phone to undo it.

## Before you reset

If the **Distraction Filter** is on, turn it off first: **Apps** tab → **Allow** next to _Block distracting sites_.

Do this while Nepsis still controls the phone. The reset removes SoberAdmin's Device Owner status, and after that Nepsis can no longer switch the filter off — you would have to uninstall SoberAdmin on the phone to clear it.

## Steps

1. Connect the phone and open Nepsis (USB debugging on, tap **Allow** on the phone — same as setup).
2. Go to the **Setup** tab and click **Remove Accountability Mode**.
3. Type `RESET` to confirm, then click **Reset Everything**.

The reset does three things:

- **Un-hides every app** that was hidden
- **Removes the app-install block**
- **Removes SoberAdmin as Device Owner**

If you backed up contacts during setup, Nepsis offers to restore them once the reset finishes — you do not need to do it beforehand.

## Finishing up on the phone

After the reset, SoberAdmin is still installed as an ordinary app. Because it's no longer Device Owner, you can now uninstall it the normal way:

**Settings → Apps → SoberAdmin → Uninstall**

Then sign back into your Google account(s) under **Settings → Accounts**.

## Private DNS

If you used the Distraction Filter, it set **Private DNS** to _Automatic_ and the reset does not put it back — Android does not report what the setting was before.

Once SoberAdmin is uninstalled the setting is yours to change again, under **Settings → Network & internet → Private DNS**. If you never chose a provider yourself, _Automatic_ is the stock default and there is nothing to undo.

## A note on "exactly how it was"

If the phone needed a **factory reset** to install SoberAdmin in the first place, the reset above cannot bring back data that the factory reset erased. Contacts backed up by Nepsis are restored in step 2; photos, messages, and app data from before the reset are only recoverable from your own separate backup.
