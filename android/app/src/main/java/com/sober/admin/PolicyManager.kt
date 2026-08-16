package com.sober.admin

import android.Manifest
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
) {
    private companion object {
        // UserManager.DISALLOW_ADD_PRIVATE_PROFILE, inlined because it is API 35 and this
        // app compiles against 34.
        const val DISALLOW_ADD_PRIVATE_PROFILE = "no_add_private_profile"
        const val ANDROID_15 = 35
    }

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
    }

    /**
     * Stop new user profiles being created on the phone.
     *
     * A second profile walks around everything else here. Hidden apps, blocked installs, and
     * the DNS filter are all per-user, so anything shut off in the owner profile is simply
     * available again in a fresh one, and creating one takes a few taps.
     *
     * "Another profile" has three shapes, and blocking only the first would leave the promise
     * unmet: a secondary or guest user, a work profile, and — from Android 15 — a Private
     * Space, which any user can create from Settings without a management app involved.
     *
     * Deliberately not part of applyRestrictions: it also blocks legitimate uses, so it is
     * offered as a toggle and left off by default rather than imposed with the rest of setup.
     */
    fun blockUserCreation() {
        dpm.addUserRestriction(admin, UserManager.DISALLOW_ADD_USER)
        dpm.addUserRestriction(admin, UserManager.DISALLOW_ADD_MANAGED_PROFILE)
        setPrivateProfileRestriction(blocked = true)
    }

    fun allowUserCreation() {
        dpm.clearUserRestriction(admin, UserManager.DISALLOW_ADD_USER)
        dpm.clearUserRestriction(admin, UserManager.DISALLOW_ADD_MANAGED_PROFILE)
        setPrivateProfileRestriction(blocked = false)
    }

    /**
     * Apply or lift the Private Space restriction, which only exists from Android 15.
     *
     * The key is a string literal because UserManager.DISALLOW_ADD_PRIVATE_PROFILE lands in
     * API 35 and this app compiles against 34. Guarded by version and wrapped, so a build that
     * does not recognise the key cannot take the other two restrictions down with it.
     */
    private fun setPrivateProfileRestriction(blocked: Boolean) {
        if (Build.VERSION.SDK_INT < ANDROID_15) return
        try {
            if (blocked) {
                dpm.addUserRestriction(admin, DISALLOW_ADD_PRIVATE_PROFILE)
            } else {
                dpm.clearUserRestriction(admin, DISALLOW_ADD_PRIVATE_PROFILE)
            }
        } catch (e: Exception) {
            Log.e("SoberPolicy", "private profile restriction (blocked=$blocked) failed: $e")
        }
    }

    /**
     * Whether profile creation is blocked. Reads DISALLOW_ADD_USER, which blockUserCreation
     * always sets, so it stands for the whole group rather than being checked three times.
     */
    fun isUserCreationBlocked(): Boolean {
        return dpm.getUserRestrictions(admin).getBoolean(UserManager.DISALLOW_ADD_USER, false)
    }

    /**
     * Grant SoberAdmin the contacts permissions its backup and restore need.
     *
     * READ_CONTACTS and WRITE_CONTACTS are runtime permissions, and this app has no way to
     * prompt for them — it ships with no launcher activity at all. Declaring them in the
     * manifest is not enough on API 23+, so whether the contacts backup works at all depends
     * on something granting them out of band.
     *
     * A Device Owner can grant itself a permission it has declared, so do that rather than
     * depend on Android's provisioning-time default grants, which vary by build and which
     * GrapheneOS's Contact Scopes sits on top of. Idempotent, so calling it before every
     * contacts operation also repairs phones provisioned by an older build of this app.
     */
    fun ensureContactsPermissions() {
        val permissions = arrayOf(Manifest.permission.READ_CONTACTS, Manifest.permission.WRITE_CONTACTS)
        for (permission in permissions) {
            try {
                dpm.setPermissionGrantState(
                    admin,
                    context.packageName,
                    permission,
                    DevicePolicyManager.PERMISSION_GRANT_STATE_GRANTED,
                )
            } catch (e: Exception) {
                // SecurityException if we are not actually Device Owner. Nothing useful to do
                // here — let the contacts operation fail with its own, clearer message.
                Log.e("SoberPolicy", "granting $permission failed: $e")
            }
        }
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
        context.startService(
            Intent(context, GifBlockVpnService::class.java).setAction(GifBlockVpnService.ACTION_START),
        )
    }

    /** Clear the always-on pin and tear down the tun. */
    fun disableGifBlock() {
        try {
            dpm.setAlwaysOnVpnPackage(admin, null, false)
        } catch (e: Exception) {
            Log.e("SoberPolicy", "setAlwaysOnVpnPackage(disable) failed: $e")
        }
        context.startService(
            Intent(context, GifBlockVpnService::class.java).setAction(GifBlockVpnService.ACTION_STOP),
        )
    }

    /**
     * Take Private DNS off any user-chosen DoH/DoT host so the sinkhole can actually see lookups.
     *
     * If the user (or an OEM default) points Private DNS at, say, dns.google, resolution happens
     * inside an encrypted session to that host and never reaches our fake resolver — every blocked
     * domain would silently resolve fine. Opportunistic mode is the closest thing to "off" the
     * Device Owner API offers, and it is what we want: it unpins the specified host, and since our
     * tun's resolver doesn't advertise DoT it falls back to plaintext DNS through the sinkhole.
     * Setting it as Device Owner also stops the user changing it back.
     *
     * Opportunistic is Android's own default ("Automatic"), so disableGifBlock deliberately does
     * not try to restore a previous value — there is no API to read the user's old choice, and
     * leaving it here matches stock behaviour.
     *
     * setGlobalPrivateDnsModeOpportunistic is API 29, so this is a no-op below Android 10.
     * Private DNS itself shipped earlier, in Android 9 (API 28), and minSdk here is 26 — see
     * isPrivateDnsBypassing() for the one version that leaves unhandled.
     */
    private fun clearPrivateDns() {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.Q) return
        try {
            dpm.setGlobalPrivateDnsModeOpportunistic(admin)
        } catch (e: Exception) {
            // UnsupportedOperationException on OEM builds that lock this down.
            Log.e("SoberPolicy", "setGlobalPrivateDnsModeOpportunistic failed: $e")
        }
    }

    /**
     * True when Private DNS names a provider on a device too old for clearPrivateDns() to unpin
     * it — i.e. the filter is running but cannot see a single lookup.
     *
     * setGlobalPrivateDnsModeOpportunistic arrived in API 29, Private DNS in API 28, and minSdk
     * here is 26. That leaves exactly one version, Android 9, where a user-configured DoT host
     * survives enableGifBlock(): every lookup resolves inside an encrypted session to that host,
     * the sinkhole sees nothing, and the filter reports itself as on while blocking nothing at
     * all. There is no Device Owner API to fix it on that version, so report it instead and let
     * the desktop tell the user what to change.
     *
     * Below API 28 there is no Private DNS to bypass, and from API 29 up clearPrivateDns() has
     * already dealt with it — both are false.
     */
    fun isPrivateDnsBypassing(): Boolean {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.P) return false
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) return false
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
}
