package com.sober.admin

import android.app.admin.DevicePolicyManager
import android.content.ComponentName
import android.content.Context
import android.os.UserManager
import org.junit.Test
import org.mockito.kotlin.mock
import org.mockito.kotlin.never
import org.mockito.kotlin.verify

/**
 * applyRestrictions adds two restrictions and only one of them had an undo, which left
 * DISALLOW_INSTALL_UNKNOWN_SOURCES stuck for good once reset cleared Device Owner. These tests
 * pin the pairing: whatever applyRestrictions sets, clearRestrictions has to take back.
 *
 * Plain JUnit with a mocked DevicePolicyManager rather than Robolectric — the property under
 * test is purely which DPM calls are made, and Robolectric 4.11 neither shadows
 * addUserRestriction nor tolerates the framework class being mocked under its classloader.
 */
class PolicyManagerRestrictionsTest {
    private val dpm: DevicePolicyManager = mock()
    private val context: Context = mock()
    private val admin: ComponentName = mock()
    private val policyManager = PolicyManager(context, dpm, admin)

    @Test
    fun `applyRestrictions sets both install restrictions`() {
        policyManager.applyRestrictions()
        verify(dpm).addUserRestriction(admin, UserManager.DISALLOW_INSTALL_UNKNOWN_SOURCES)
        verify(dpm).addUserRestriction(admin, UserManager.DISALLOW_INSTALL_APPS)
    }

    @Test
    fun `clearRestrictions takes back everything applyRestrictions set`() {
        policyManager.clearRestrictions()
        verify(dpm).clearUserRestriction(admin, UserManager.DISALLOW_INSTALL_UNKNOWN_SOURCES)
        verify(dpm).clearUserRestriction(admin, UserManager.DISALLOW_INSTALL_APPS)
    }

    // The regression itself: reset used to call allowInstalls, which never touches the
    // unknown-sources restriction, leaving it with no privileged caller left to clear it.
    @Test
    fun `allowInstalls alone leaves the unknown sources restriction in place`() {
        policyManager.allowInstalls()
        verify(dpm).clearUserRestriction(admin, UserManager.DISALLOW_INSTALL_APPS)
        verify(dpm, never()).clearUserRestriction(admin, UserManager.DISALLOW_INSTALL_UNKNOWN_SOURCES)
    }

    // allowInstalls backs the Apps tab store toggle, so it has to stay narrow: a
    // Block → Allow → Block cycle must never disturb the unknown-sources restriction, which
    // blockInstalls does not re-add.
    @Test
    fun `store toggle cycle does not disturb the unknown sources restriction`() {
        policyManager.blockInstalls()
        policyManager.allowInstalls()
        policyManager.blockInstalls()
        verify(dpm, never()).clearUserRestriction(admin, UserManager.DISALLOW_INSTALL_UNKNOWN_SOURCES)
        verify(dpm, never()).addUserRestriction(admin, UserManager.DISALLOW_INSTALL_UNKNOWN_SOURCES)
    }
}
