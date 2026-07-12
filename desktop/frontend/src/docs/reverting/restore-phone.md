# Restoring the Phone to Normal

Everything Nepsis does is reversible **from the app** — you do not need to factory-reset the phone to undo it.

## Steps

1. Connect the phone and open Nepsis (USB debugging on, tap **Allow** on the phone — same as setup).
2. If you backed up contacts during setup, restore them from the **Setup** tab first.
3. In the **Setup** tab, click **Reset** and confirm.

The reset does three things:

- **Un-hides every app** that was hidden
- **Removes the app-install block**
- **Removes SoberAdmin as Device Owner**

## Finishing up on the phone

After the reset, SoberAdmin is still installed as an ordinary app. Because it's no longer Device Owner, you can now uninstall it the normal way:

**Settings → Apps → SoberAdmin → Uninstall**

Then sign back into your Google account(s) under **Settings → Accounts**.

## A note on "exactly how it was"

If the phone needed a **factory reset** to install SoberAdmin in the first place, the reset above cannot bring back data that the factory reset erased. Contacts backed up by Nepsis are restored in step 2; photos, messages, and app data from before the reset are only recoverable from your own separate backup.
