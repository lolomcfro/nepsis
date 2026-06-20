package com.sober.admin

import android.app.admin.DevicePolicyManager
import android.content.ComponentName
import android.content.Context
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

    fun applyRestrictions() {
        dpm.addUserRestriction(admin, UserManager.DISALLOW_INSTALL_UNKNOWN_SOURCES)
        // Prevents the user from installing apps via Play Store while keeping
        // Play Store's background services (Play Integrity) accessible to other apps.
        // setApplicationHidden() on com.android.vending disables its service components,
        // causing Firebase App Check / Play Integrity to return PLAY_STORE_NOT_FOUND.
        dpm.addUserRestriction(admin, UserManager.DISALLOW_INSTALL_APPS)
    }
}
