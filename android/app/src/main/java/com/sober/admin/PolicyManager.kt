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

    fun suspendApp(packageName: String) {
        dpm.setPackagesSuspended(admin, arrayOf(packageName), true)
    }

    fun unsuspendApp(packageName: String) {
        dpm.setPackagesSuspended(admin, arrayOf(packageName), false)
    }

    fun applyRestrictions() {
        dpm.addUserRestriction(admin, UserManager.DISALLOW_INSTALL_UNKNOWN_SOURCES)
    }
}
