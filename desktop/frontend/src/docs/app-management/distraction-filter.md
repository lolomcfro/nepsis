# Distraction Filter

The Distraction Filter blocks websites and in-app GIF pickers on the phone. It runs on the device itself as a local VPN. There is no Nepsis server, no account, and no record of your browsing kept anywhere.

Lookups for blocked sites are refused on the phone and go no further. Every other lookup is forwarded to Cloudflare's public resolver at `1.1.1.1`, which the filter uses in place of whatever resolver the network would normally hand out. If Cloudflare does not answer — some office, school and hotel networks block it — the lookup also goes to the network's own resolver, as it would without the filter. Blocked sites stay blocked either way.

## Turning it on

1. Go to the **Apps** tab
2. Find the **Distraction Filter** section
3. Click **Turn On** next to _Block distracting sites_

The phone shows a VPN key icon in its status bar while the filter is active. That is the filter itself, not a connection to a Nepsis service.

## Blocking a site

Type an address into the box and click **Add**. A full link works — `https://www.reddit.com/r/all` is stored as `reddit.com`.

Blocking a site also covers everything under it, so `reddit.com` blocks `www.reddit.com` and `old.reddit.com` too. Click **Unblock** to remove one.

While the filter is on, changes apply immediately — you do not need to turn it off and on again.

While the filter is off, sites you add are saved but nothing is blocked. They start being blocked when you turn the filter on.

## Always-blocked sites

GIF providers are built in and always blocked: **giphy.com**, **tenor.com**, **tenor.googleapis.com**, and **contentproxy.signal.org**. They are marked _Always_ and cannot be removed.

`contentproxy.signal.org` is how Signal fetches GIFs and link previews. Blocking it stops GIFs in Signal; messages, calls, and attachments are unaffected because they use different servers.

## What it can and cannot stop

The filter works at the DNS level: it intercepts the phone's lookup of a site's address and refuses to answer for blocked names.

This stops ordinary use — apps and browsers that resolve addresses the normal way. It is **not** an unbreakable content block. It can be worked around by:

- installing and enabling a different VPN
- using a browser that performs its own encrypted DNS lookups
- reaching a site by IP address, or through a proxy or mirror

The last of those does not apply to Signal's GIF service. Its addresses are blocked directly as well as by name, so a cached or built-in address does not get through either.

Treat it as removing temptation, not as an enforcement mechanism against someone determined to get past it.

## Private DNS is switched off

Turning the filter on sets the phone's **Private DNS** to _Automatic_.

This is necessary. If Private DNS points at a specific provider, the phone's lookups travel inside an encrypted connection to that provider and never reach the filter — every site you blocked would quietly keep working.

**If you had chosen a provider, Nepsis remembers it and puts it back when you turn the filter off** — including as part of a full reset, which turns the filter off before it hands the phone back.

Two cases it cannot put back:

- If you had Private DNS switched **off** entirely, it comes back as _Automatic_ rather than off. Android only lets an admin app set _Automatic_ or a specific provider, so there is no way to switch it off again from here.
- If the phone has no working internet connection at that moment, or your provider has stopped serving encrypted DNS, Android rejects the setting and it stays on _Automatic_. Nepsis keeps the provider and tries again next time the filter goes off, but a reset removes Nepsis, so there is no next time — check the setting afterwards if it mattered to you.

While the filter is on, Private DNS is locked: the phone's own Settings screen shows it as controlled by the admin app and does not let you change it. To choose a **different** provider, turn the filter off first. Android 9 has no such lock — see below.

On a phone that was left at the default, none of this changes anything.

## Android 9

Android 9 is old enough to have Private DNS but too old for Nepsis to clear it automatically.

If a Private DNS provider is configured on an Android 9 phone, the filter never sees any lookups and blocks nothing at all, even though it shows as on.

Nepsis detects this and shows a warning in the **Apps** tab under the Distraction Filter. If you see it, open Settings → Network & internet → Private DNS on the phone and choose _Automatic_. The filter starts working straight away.

## Removing it

Click **Allow** next to _Block distracting sites_. The VPN is torn down and the phone goes back to resolving addresses normally. Your list of blocked sites is kept, so turning the filter on again restores it.

Private DNS is unlocked, and a provider you had chosen before is put back. If you had not chosen one, it stays on _Automatic_ — see above.
