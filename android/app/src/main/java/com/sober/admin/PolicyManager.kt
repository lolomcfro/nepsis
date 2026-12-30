package com.sober.admin

import android.app.admin.DevicePolicyManager
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.os.Build
import android.os.UserManager
import android.provider.Settings
import android.util.Log

class PolicyManager(
    private val context: Context,
    private val dpm: DevicePolicyManager,
    private val admin: ComponentName,
    // Injected so tests can exercise the version gates: under plain JUnit the android.jar stub
    // reports SDK_INT as 0, which would skip every gated call.
    private val sdkInt: Int = Build.VERSION.SDK_INT,
) {
    fun hideApp(packageName: String) {
        dpm.setApplicationHidden(admin, packageName, true)
    }

    fun showApp(packageName: String) {
        dpm.setApplicationHidden(admin, packageName, false)
    }

    fun isHidden(packageName: String): Boolean {
        return dpm.isApplicationHidden(admin, packageName)
    }

    fun suspendApp(packageName: String) {
        dpm.setPackagesSuspended(admin, arrayOf(packageName), true)
    }

    fun unsuspendApp(packageName: String) {
        dpm.setPackagesSuspended(admin, arrayOf(packageName), false)
    }

    // PackageManager.isPackageSuspended(String) was added in API 29 — this app's
    // minSdk is 26, so it doesn't exist in the framework on API 26-28 and throws
    // NoSuchMethodError there rather than any checked exception.
    fun isSuspended(packageName: String): Boolean {
        return try {
            context.packageManager.isPackageSuspended(packageName)
        } catch (e: PackageManager.NameNotFoundException) {
            false
        } catch (e: NoSuchMethodError) {
            false
        }
    }

    // Blocks app installation device-wide. This is the mechanism that actually
    // works for blocking Play Store use: Android refuses to suspend Play Store
    // itself (it's the OS's package verifier), but Play Store shows its own
    // admin-blocked screen when this restriction is active. Its background
    // services (Play Integrity) stay accessible either way.
    fun blockInstalls() {
        dpm.addUserRestriction(admin, UserManager.DISALLOW_INSTALL_APPS)
    }

    fun allowInstalls() {
        dpm.clearUserRestriction(admin, UserManager.DISALLOW_INSTALL_APPS)
    }

    fun isInstallsBlocked(): Boolean {
        return dpm.getUserRestrictions(admin).getBoolean(UserManager.DISALLOW_INSTALL_APPS, false)
    }

    fun applyRestrictions() {
        dpm.addUserRestriction(admin, UserManager.DISALLOW_INSTALL_UNKNOWN_SOURCES)
        blockInstalls()
        // Remove first, lock second. If setup runs while a guest is in the foreground, setting
        // DISALLOW_USER_SWITCH first would pin the phone inside that unrestricted guest before
        // we try to get rid of it.
        removeSecondaryUsers()
        applyUserLockdown()
    }

    /**
     * Close every route to a second Android user, where none of this app's restrictions apply.
     *
     * User restrictions, hidden apps and suspended apps all belong to the user they were set on.
     * A guest or secondary user starts from a clean, unrestricted phone, so being able to add or
     * switch to one undoes the whole lockdown. Some ROMs (BlueFox, for one) put "Add guest" right
     * in quick settings.
     *
     * - DISALLOW_ADD_USER: Android's createUser path refuses guests under this too, not just full
     *   users.
     * - DISALLOW_USER_SWITCH: covers any user that already exists, including from the lock screen.
     * - no_add_clone_profile / no_add_private_profile: Android 14's app clones and Android 15's
     *   Private Space are profiles rather than users, but each holds apps outside our
     *   restrictions all the same. Both keys are spelled out: the clone constant is hidden in the
     *   API 34 SDK this builds against, and the private-profile one is API 35.
     *
     * Each one is gated on the API level that introduced it; setting a key the platform doesn't
     * know is a silent no-op today, but nothing promises that.
     *
     * Also run on MY_PACKAGE_REPLACED, so phones set up before this existed get it the moment the
     * desktop updates the admin, without re-running setup. Safe to repeat.
     */
    fun applyUserLockdown() {
        userLockdownRestrictions().forEach { key ->
            eachIndependently("add", key) { dpm.addUserRestriction(admin, key) }
        }
    }

    private fun clearUserLockdown() {
        userLockdownRestrictions().forEach { key ->
            eachIndependently("clear", key) { dpm.clearUserRestriction(admin, key) }
        }
    }

    // A platform that refuses one key (an OEM build, or a hidden key a given release won't let a
    // Device Owner set) must not cost us the rest — least of all DISALLOW_ADD_USER.
    private inline fun eachIndependently(
        verb: String,
        key: String,
        block: () -> Unit,
    ) {
        try {
            block()
        } catch (e: Exception) {
            Log.e("SoberPolicy", "$verb user restriction $key failed: $e")
        }
    }

    private fun userLockdownRestrictions(): List<String> {
        val keys = mutableListOf(UserManager.DISALLOW_ADD_USER)
        if (sdkInt >= Build.VERSION_CODES.P) keys += UserManager.DISALLOW_USER_SWITCH
        if (sdkInt >= Build.VERSION_CODES.UPSIDE_DOWN_CAKE) keys += DISALLOW_ADD_CLONE_PROFILE
        if (sdkInt >= API_VANILLA_ICE_CREAM) keys += DISALLOW_ADD_PRIVATE_PROFILE
        return keys
    }

    /**
     * Delete any guest or secondary user that already exists, and app-clone and Private Space
     * profiles with them: getSecondaryUsers excludes only the system user and managed profiles.
     * That is intended, since every one of them is a copy of the phone outside our restrictions,
     * and profiles are not covered by DISALLOW_USER_SWITCH at all. It does wipe their data, which
     * the docs warn about.
     *
     * Only part of setup, never of the automatic MY_PACKAGE_REPLACED path: deleting a user wipes
     * its data, and that should only follow from someone deliberately running setup.
     *
     * getSecondaryUsers is API 28. Below that, DISALLOW_ADD_USER still stops new ones.
     */
    private fun removeSecondaryUsers() {
        if (sdkInt < Build.VERSION_CODES.P) return
        val users =
            try {
                dpm.getSecondaryUsers(admin)
            } catch (e: Exception) {
                Log.e("SoberPolicy", "getSecondaryUsers failed: $e")
                return
            }
        users.forEach { user ->
            try {
                if (!dpm.removeUser(admin, user)) Log.e("SoberPolicy", "removeUser($user) returned false")
            } catch (e: Exception) {
                Log.e("SoberPolicy", "removeUser($user) failed: $e")
            }
        }
    }

    /**
     * Undo applyRestrictions in full. Kept as its own method rather than folding the
     * DISALLOW_INSTALL_UNKNOWN_SOURCES clear into allowInstalls(), because allowInstalls is also
     * the Apps tab's store toggle: clearing both there would mean a Block → Allow → Block cycle
     * silently dropped the unknown-sources restriction, since blockInstalls does not re-add it.
     *
     * Only a Device Owner may clear a user restriction, so the reset has to call this before it
     * clears Device Owner — otherwise DISALLOW_INSTALL_UNKNOWN_SOURCES is stuck for good and
     * sideloading stays blocked on a phone the user believes is restored.
     */
    fun clearRestrictions() {
        dpm.clearUserRestriction(admin, UserManager.DISALLOW_INSTALL_UNKNOWN_SOURCES)
        allowInstalls()
        clearUserLockdown()
    }

    /**
     * Pin SoberAdmin itself as the always-on VPN so its DNS-sinkhole filter can't be disabled by
     * the user, then start the tun. lockdown is false on purpose: the filter routes only DNS into
     * the tun and lets all other traffic use the real network, so lockdown=true would black-hole
     * everything non-DNS. As a Device Owner, setting always-on also exempts us from the VPN consent
     * dialog, which is what makes this enable-able headlessly over ADB.
     */
    fun enableGifBlock() {
        clearPrivateDns()
        try {
            // lockdownEnabled = false (see method doc — DNS-only tun must not black-hole other traffic).
            dpm.setAlwaysOnVpnPackage(admin, context.packageName, false)
        } catch (e: Exception) {
            // NameNotFoundException / UnsupportedOperationException on odd OEM builds.
            Log.e("SoberPolicy", "setAlwaysOnVpnPackage(enable) failed: $e")
        }
        lockPrivateDns()
        context.startService(
            Intent(context, GifBlockVpnService::class.java).setAction(GifBlockVpnService.ACTION_START),
        )
    }

    /** Clear the always-on pin, tear down the tun, and give the user their Private DNS back. */
    fun disableGifBlock() {
        try {
            dpm.setAlwaysOnVpnPackage(admin, null, false)
        } catch (e: Exception) {
            Log.e("SoberPolicy", "setAlwaysOnVpnPackage(disable) failed: $e")
        }
        // The phone refused, so the filter is still on. Stop here: unlocking or restoring a
        // provider now would route lookups around a filter that still reports itself as on.
        if (isGifBlockEnabled()) {
            Log.e("SoberPolicy", "always-on VPN is still pinned; leaving the filter and Private DNS as they are")
            return
        }
        // Before anything below that could throw: a lock left behind with the filter off would
        // keep the user out of their own setting for no reason.
        unlockPrivateDns()
        context.startService(
            Intent(context, GifBlockVpnService::class.java).setAction(GifBlockVpnService.ACTION_STOP),
        )
        // After the tun is told to stop, not before. Applying the saved host makes Android
        // validate it — a real lookup and a TLS connect to port 853 — and doing that while
        // the sinkhole is still up, moments after its always-on pin was revoked, means the
        // probe depends on the filter's own upstream forwarding at the least reliable moment
        // in its lifetime. A failed probe returns HOST_NOT_SERVING and the restore is skipped.
        restorePrivateDns()
    }

    /**
     * Take Private DNS off any user-chosen DoH/DoT host so the sinkhole can actually see lookups.
     *
     * If the user (or an OEM default) points Private DNS at, say, dns.google, resolution happens
     * inside an encrypted session to that host and never reaches our fake resolver — every blocked
     * domain would silently resolve fine. Opportunistic mode is the closest thing to "off" the
     * Device Owner API offers, and it is what we want: it unpins the specified host, and since our
     * tun's resolver doesn't advertise DoT it falls back to plaintext DNS through the sinkhole.
     * That only sets the mode, though. lockPrivateDns() is what stops it being changed back.
     *
     * Opportunistic is Android's own default ("Automatic"), so a phone left at the default
     * ends up somewhere indistinguishable from untouched.
     *
     * A phone that had a provider pinned does not, which is why PrivateDnsStore records it
     * first and restorePrivateDns() puts it back when the filter goes off. An earlier version
     * of this comment claimed no API existed to read the user's old choice; that was wrong,
     * and it is what kept issue #13 open longer than it needed to be.
     *
     * setGlobalPrivateDnsModeOpportunistic is API 29, so this is a no-op below Android 10.
     * Private DNS itself shipped earlier, in Android 9 (API 28), and minSdk here is 26 — see
     * isPrivateDnsBypassing() for the one version that leaves unhandled.
     */
    private fun clearPrivateDns() {
        if (sdkInt < Build.VERSION_CODES.Q) return
        // Lift our own lock first, so re-enabling never depends on whether a given build lets a
        // Device Owner write a setting it has itself restricted.
        unlockPrivateDns()
        // Save the user's provider before overwriting it, so disableGifBlock can put it back.
        PrivateDnsStore(context).rememberCurrent()
        try {
            // Reports failure by return code as well as by throwing.
            val result = dpm.setGlobalPrivateDnsModeOpportunistic(admin)
            if (result != DevicePolicyManager.PRIVATE_DNS_SET_NO_ERROR) {
                Log.e("SoberPolicy", "setGlobalPrivateDnsModeOpportunistic returned $result")
            }
        } catch (e: Exception) {
            // UnsupportedOperationException on OEM builds that lock this down.
            Log.e("SoberPolicy", "setGlobalPrivateDnsModeOpportunistic failed: $e")
        }
    }

    /**
     * Grey out Private DNS in the phone's Settings while the filter is on. Without this the user
     * can pick a provider again straight after clearPrivateDns(), and every lookup then skips the
     * sinkhole inside an encrypted session.
     *
     * Skipped in two cases, because locking would do harm rather than good:
     * - The always-on pin did not take. The desktop then reads the filter as off and offers no
     *   way to turn it off, so nothing would ever lift the lock.
     * - A provider is still pinned because the phone refused to clear it. The user changing it by
     *   hand is then the only fix, and isPrivateDnsBypassing() makes the desktop ask them to.
     *
     * Safe to repeat. Also run whenever the desktop asks about the bypass, so that once the user
     * has fixed the second case by hand, the lock that was skipped gets applied.
     */
    fun lockPrivateDns() {
        if (sdkInt < Build.VERSION_CODES.Q) return
        if (!isGifBlockEnabled() || isPrivateDnsProviderPinned()) return
        eachIndependently("add", UserManager.DISALLOW_CONFIG_PRIVATE_DNS) {
            dpm.addUserRestriction(admin, UserManager.DISALLOW_CONFIG_PRIVATE_DNS)
        }
    }

    private fun unlockPrivateDns() {
        if (sdkInt < Build.VERSION_CODES.Q) return
        eachIndependently("clear", UserManager.DISALLOW_CONFIG_PRIVATE_DNS) {
            dpm.clearUserRestriction(admin, UserManager.DISALLOW_CONFIG_PRIVATE_DNS)
        }
    }

    /**
     * Clear and lock Private DNS on a phone whose filter was already on before the lock existed.
     * Run on MY_PACKAGE_REPLACED, since nobody turns the filter off and on after an update.
     */
    fun reassertPrivateDnsLock() {
        if (!isGifBlockEnabled()) return
        clearPrivateDns()
        lockPrivateDns()
    }

    /**
     * Put back the Private DNS provider the filter cleared, if there was one.
     *
     * Only a pinned hostname can be restored — the Device Owner API has no setter for "off" —
     * so a phone that had Private DNS switched off stays on Automatic, Android's own default.
     * PrivateDnsStore stores nothing in that case, so "no saved host" means "leave it alone".
     *
     * The saved host is cleared only after the call succeeds. If it throws, the value survives
     * for the next attempt rather than being silently dropped.
     */
    private fun restorePrivateDns() {
        if (sdkInt < Build.VERSION_CODES.Q) return
        val store = PrivateDnsStore(context)
        val host = store.previousHost() ?: return
        // Already on a provider, which only the user can have chosen. Theirs is the newer choice.
        if (isPrivateDnsProviderPinned()) {
            store.clear()
            return
        }
        try {
            // Reports failure by return code rather than by throwing: a host that no longer
            // serves DoT comes back as PRIVATE_DNS_SET_ERROR_HOST_NOT_SERVING with no
            // exception. Clearing on anything but success would throw away the user's
            // provider while having failed to put it back.
            val result = dpm.setGlobalPrivateDnsModeSpecifiedHost(admin, host)
            if (result == DevicePolicyManager.PRIVATE_DNS_SET_NO_ERROR) {
                store.clear()
            } else {
                Log.e("SoberPolicy", "restoring Private DNS host $host returned $result; keeping it for next time")
            }
        } catch (e: Exception) {
            // UnsupportedOperationException on OEM builds that lock this down. The saved host
            // survives, so a later attempt can still restore it.
            Log.e("SoberPolicy", "restoring Private DNS host $host failed: $e")
        }
    }

    /**
     * True when Private DNS names a provider the filter could not unpin — i.e. the filter is
     * running but cannot see a single lookup.
     *
     * setGlobalPrivateDnsModeOpportunistic arrived in API 29, Private DNS in API 28, and minSdk
     * here is 26. That leaves exactly one version, Android 9, where a user-configured DoT host
     * survives enableGifBlock(): every lookup resolves inside an encrypted session to that host,
     * the sinkhole sees nothing, and the filter reports itself as on while blocking nothing at
     * all. There is no Device Owner API to fix it on that version, so report it instead and let
     * the desktop tell the user what to change.
     *
     * From API 29 up clearPrivateDns() and lockPrivateDns() should make this impossible, but both
     * can be refused by an OEM build, so the real mode is checked there too. Only while the filter
     * is on: with it off, a pinned provider is just the user's own setting.
     *
     * Below API 28 there is no Private DNS to bypass.
     */
    fun isPrivateDnsBypassing(): Boolean {
        if (sdkInt < Build.VERSION_CODES.P) return false
        if (sdkInt >= Build.VERSION_CODES.Q && !isGifBlockEnabled()) return false
        return isPrivateDnsProviderPinned()
    }

    private fun isPrivateDnsProviderPinned(): Boolean {
        return try {
            // Settings.Global.PRIVATE_DNS_MODE is @hide, so the key is spelled out. "hostname" is
            // the mode that pins a provider; "off" and "opportunistic" both stay visible to us.
            Settings.Global.getString(context.contentResolver, "private_dns_mode") == "hostname"
        } catch (e: Exception) {
            Log.e("SoberPolicy", "reading private_dns_mode failed: $e")
            false
        }
    }

    /** True when SoberAdmin is pinned as the always-on VPN, i.e. the GIF filter is active. */
    fun isGifBlockEnabled(): Boolean {
        return try {
            dpm.getAlwaysOnVpnPackage(admin) == context.packageName
        } catch (e: Exception) {
            false
        }
    }

    private companion object {
        const val API_VANILLA_ICE_CREAM = 35

        // UserManager.DISALLOW_ADD_CLONE_PROFILE, @hide in the API 34 SDK.
        const val DISALLOW_ADD_CLONE_PROFILE = "no_add_clone_profile"

        // UserManager.DISALLOW_ADD_PRIVATE_PROFILE, API 35.
        const val DISALLOW_ADD_PRIVATE_PROFILE = "no_add_private_profile"
    }
}
