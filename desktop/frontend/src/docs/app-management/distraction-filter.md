# Distraction Filter

The Distraction Filter blocks websites and in-app GIF pickers on the phone. It runs entirely on the device as a local VPN — no traffic leaves the phone, and nothing is sent to a server.

## Turning it on

1. Go to the **Apps** tab
2. Find the **Distraction Filter** section
3. Click **Turn On** next to _Block distracting sites_

The phone shows a VPN key icon in its status bar while the filter is active. That is the filter itself, not a connection to anywhere.

## Blocking a site

Type an address into the box and click **Add**. A full link works — `https://www.reddit.com/r/all` is stored as `reddit.com`.

Blocking a site also covers everything under it, so `reddit.com` blocks `www.reddit.com` and `old.reddit.com` too. Click **Unblock** to remove one.

Changes apply immediately. You do not need to turn the filter off and on again.

## Always-blocked sites

GIF providers are built in and always blocked: **giphy.com**, **tenor.com**, **tenor.googleapis.com**, and **contentproxy.signal.org**. They are marked _Always_ and cannot be removed.

`contentproxy.signal.org` is how Signal fetches GIFs and link previews. Blocking it stops GIFs in Signal; messages, calls, and attachments are unaffected because they use different servers.

## What it can and cannot stop

The filter works at the DNS level: it intercepts the phone's lookup of a site's address and refuses to answer for blocked names.

This stops ordinary use — apps and browsers that resolve addresses the normal way. It is **not** an unbreakable content block. It can be worked around by:

- installing and enabling a different VPN
- using a browser that performs its own encrypted DNS lookups
- reaching a site by IP address, or through a proxy or mirror

Treat it as removing temptation, not as an enforcement mechanism against someone determined to get past it.

## Private DNS is switched off

Turning the filter on sets the phone's **Private DNS** to _Automatic_.

This is necessary. If Private DNS points at a specific provider, the phone's lookups travel inside an encrypted connection to that provider and never reach the filter — every site you blocked would quietly keep working.

Two things to know:

- If you had deliberately chosen a Private DNS provider, that choice is cleared.
- Turning the filter back off does **not** restore it. Android does not report what the previous setting was, so it cannot be put back automatically. Set it again yourself in the phone's Settings → Network & internet → Private DNS.

On a phone that was left at the default, this changes nothing.

## Removing it

Click **Turn Off**. The VPN is torn down and the phone returns to normal DNS immediately. Your list of blocked sites is kept, so turning the filter on again restores it.
