# A Blocked Site Still Loads

The Distraction Filter blocks a site's address lookup. If a blocked site still opens, work through these in order.

## The phone remembered the address

This is the usual cause, and it is not a fault.

Android caches address lookups for a while, so a site you visited just before blocking it can keep loading from that cached answer. It stops on its own once the cache expires.

To confirm the block is working without waiting, open a page on the site you have never visited before — a different section or subpage. If that fails to load, the filter is working and only the cached address is left over. Restarting the phone clears the cache immediately.

## The filter is off

Check the **Apps** tab. The _Block distracting sites_ row should read **Filter On**, and the phone should show a VPN key icon in its status bar.

## The site is not what you blocked

The filter matches a domain and everything under it. Blocking `reddit.com` covers `www.reddit.com`, but it does **not** cover a different domain the app might use, such as `redd.it`.

If an app still loads content, it may be fetching it from another domain entirely. Block that one too.

## Private DNS is set to a provider (mostly Android 9)

If Private DNS points at a specific provider, the phone's lookups travel inside an encrypted connection to that provider, bypass the filter completely, and _nothing_ is blocked.

On Android 10 and above this is handled for you: turning the filter on sets Private DNS to _Automatic_ and locks it there. If a phone refuses that, the **Apps** tab shows the same warning described below.

On **Android 9**, Nepsis cannot change this setting for you. It does detect it: the **Apps** tab shows a warning under the Distraction Filter when this is happening. Open Settings → Network & internet → Private DNS on the phone and set it to _Automatic_.

The giveaway is that no blocked site is blocked, rather than one specific site slipping through.

## Another VPN is running

Android allows one VPN at a time. If a different VPN app is connected, the Distraction Filter is not running, even if Nepsis shows it as on.

## The browser is doing its own lookups

Some browsers can perform their own encrypted address lookups, which skip the filter. Look for a "Secure DNS" or "Encrypted DNS" option in the browser's privacy settings and turn it off.

This is a real limit of the filter rather than a fault — see **Distraction Filter** for what it can and cannot stop.
