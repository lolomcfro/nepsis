package com.sober.admin

import android.app.admin.DevicePolicyManager
import android.content.ComponentName
import android.content.Context
import android.content.pm.PackageManager
import android.os.UserManager

class PolicyManager(
    private val context: Context,
    private val dpm: DevicePolicyManager,
    private val admin: ComponentName,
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
    }
}
