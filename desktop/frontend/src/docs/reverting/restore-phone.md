# Restoring the Phone to Normal

Everything Nepsis does is reversible **from the app** — you do not need to factory-reset the phone to undo it.

## Steps

1. Connect the phone and open Nepsis (USB debugging on, tap **Allow** on the phone — same as setup).
2. Go to the **Setup** tab and click **Remove Accountability Mode**.
3. Type `RESET` to confirm, then click **Reset Everything**.

The reset works through four things, in this order:

- **Un-hides every app** that was hidden
- **Removes the app-install block**, including the block on installing from outside an app store
- **Turns the Distraction Filter off**, if it was on
- **Removes SoberAdmin as Device Owner**

The order matters, and it is why the reset can stop partway with an error rather than carrying on. Everything above the last step can only be undone while SoberAdmin is still Device Owner, so if one of them fails, Nepsis stops instead of removing the one thing that could still fix it.

If you backed up contacts during setup, Nepsis offers to restore them once the reset finishes — you do not need to do it beforehand.

## Finishing up on the phone

After the reset, SoberAdmin is still installed as an ordinary app. Because it's no longer Device Owner, you can now uninstall it the normal way:

**Settings → Apps → SoberAdmin → Uninstall**

Then sign back into your Google account(s) under **Settings → Accounts**.

## Private DNS

If you used the Distraction Filter, it set **Private DNS** to _Automatic_. The reset turns the filter off but does not put this setting back — Android does not report what it was before.

Once SoberAdmin is uninstalled the setting is yours to change again, under **Settings → Network & internet → Private DNS**. If you never chose a provider yourself, _Automatic_ is the stock default and there is nothing to undo.

## A note on "exactly how it was"

If the phone needed a **factory reset** to install SoberAdmin in the first place, the reset above cannot bring back data that the factory reset erased. Contacts backed up by Nepsis are restored in step 2; photos, messages, and app data from before the reset are only recoverable from your own separate backup.
