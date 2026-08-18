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

Nepsis does not store a copy of anything from your phone, so there is nothing for it to put back. Contacts and other data synced to a cloud account return when you sign back in.

## Finishing up on the phone

After the reset, SoberAdmin is still installed as an ordinary app. Because it's no longer Device Owner, you can now uninstall it the normal way:

**Settings → Apps → Nepsis → Uninstall**

Then sign back into your Google account(s) under **Settings → Accounts**.

## Private DNS

If you used the Distraction Filter, it set **Private DNS** to _Automatic_. The reset turns the filter off, and that puts back the provider you had configured before — one of the reasons the reset takes the filter down before removing SoberAdmin.

Two things it cannot put back. A phone that had Private DNS switched **off** entirely comes back as _Automatic_, because Android only lets an admin app choose _Automatic_ or a specific provider. And if the phone has no working internet connection during the reset — easy to miss when it is sitting on a USB cable — Android rejects the provider and leaves _Automatic_ in place.

So **check Private DNS afterwards** if you had it set deliberately. Once SoberAdmin is uninstalled the setting is yours again under **Settings → Network & internet → Private DNS**. If you never chose anything yourself, _Automatic_ is the stock default and there is nothing to undo.

## A note on "exactly how it was"

If the phone needed a **factory reset** to install SoberAdmin in the first place, the reset above cannot bring back data that the factory reset erased. Anything synced to a cloud account returns when you sign in again; photos, messages, and app data that were only ever on the phone are recoverable only from your own backup.
