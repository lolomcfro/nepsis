# GrapheneOS

Nepsis works on GrapheneOS. It is a version of Android, and everything Nepsis relies on — device owner, app hiding, the Distraction Filter — is standard Android, not a Google feature.

A few things differ from a stock phone. Handle them before starting Setup and the rest is the same.

## Allow the USB connection while locked

GrapheneOS restricts the USB port while the phone is locked. If the screen locks partway through Setup, the phone disappears from Nepsis and the step fails.

Either keep the phone unlocked and awake while you work, or change the USB setting in **Settings → Security** to allow connections while locked. Turn it back afterwards if you want.

## Remove extra user profiles

Android will not allow device owner setup while the phone has more than one user profile. GrapheneOS makes profiles easy to create, so this is worth checking.

Go to **Settings → System → Users** and remove every profile except the owner. Nepsis names the ones in the way if Setup runs into them.

## Accounts

A GrapheneOS phone normally has no accounts, so Setup skips the account step by itself. If you installed sandboxed Google Play and signed in, remove that account first. The Google Accounts article covers how.

## If Setup will not install

On a phone that has already been set up and used, Android often refuses device owner installation even with no accounts and no extra profiles. The phone then needs a factory reset, with SoberAdmin installed before anything is signed back in.

This is easier on GrapheneOS than most phones, since you already have the tools to reflash. Install SoberAdmin first, then restore your apps and accounts.

A factory reset erases everything. Nepsis does not back anything up for you, so make sure your contacts, photos, and anything else you care about are synced to an account you can sign back into first.

## What this does not stop

The person using the phone can flash a new OS and remove Accountability Mode entirely. That is true of any Android phone, but someone running GrapheneOS already knows how.

Treat Nepsis as removing temptation, not as a lock against someone determined to get past it.
