# Google Accounts

SoberAdmin must be installed as device owner. Android requires no Google accounts on the device before this is possible.

## Removing accounts

The Setup wizard opens the Android Accounts settings page automatically. Remove all Google accounts listed there before continuing.

Any account blocks setup, not only Google ones. If setup still refuses after the Google accounts are gone, check the same screen for other accounts and remove those too. A phone without Google services — GrapheneOS, for example — usually has no accounts at all, and the wizard skips this step on its own.

## Why this is required

Android's device owner policy does not allow installation when accounts are present. This is an Android system restriction, not a Nepsis limitation.

## If installation still fails

On a phone that has already been set up and used, Android often refuses device owner installation even after accounts are removed. In that case the phone usually needs a **factory reset** first, and SoberAdmin must be installed before any Google account is added back.

A factory reset erases everything on the phone. Nepsis does not back anything up for you — make sure your contacts, photos, and anything else you care about are synced to a cloud account before you reset. Contacts stored in a Google account come back on their own once you sign in again.
