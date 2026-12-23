package com.sober.admin

import android.app.admin.DevicePolicyManager
import android.content.ComponentName
import android.content.Context
import android.os.UserHandle
import android.os.UserManager
import android.util.Log
import org.junit.Test
import org.mockito.Mockito.mockStatic
import org.mockito.kotlin.any
import org.mockito.kotlin.inOrder
import org.mockito.kotlin.mock
import org.mockito.kotlin.never
import org.mockito.kotlin.verify
import org.mockito.kotlin.whenever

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

    // --- User lockdown: a guest or secondary user starts with none of our restrictions. ---

    private val userLockdown =
        listOf(
            UserManager.DISALLOW_ADD_USER,
            UserManager.DISALLOW_USER_SWITCH,
            "no_add_clone_profile",
            "no_add_private_profile",
        )

    private fun policyManagerOn(sdk: Int) = PolicyManager(context, dpm, admin, sdk)

    @Test
    fun `applyRestrictions blocks adding and switching to other users`() {
        policyManagerOn(35).applyRestrictions()
        userLockdown.forEach { verify(dpm).addUserRestriction(admin, it) }
    }

    @Test
    fun `clearRestrictions takes back the user lockdown`() {
        policyManagerOn(35).clearRestrictions()
        userLockdown.forEach { verify(dpm).clearUserRestriction(admin, it) }
    }

    @Test
    fun `restrictions newer than the device are not set`() {
        policyManagerOn(28).applyUserLockdown()
        verify(dpm).addUserRestriction(admin, UserManager.DISALLOW_ADD_USER)
        verify(dpm).addUserRestriction(admin, UserManager.DISALLOW_USER_SWITCH)
        verify(dpm, never()).addUserRestriction(admin, "no_add_clone_profile")
        verify(dpm, never()).addUserRestriction(admin, "no_add_private_profile")
    }

    @Test
    fun `api 26 still blocks adding users`() {
        policyManagerOn(26).applyRestrictions()
        verify(dpm).addUserRestriction(admin, UserManager.DISALLOW_ADD_USER)
        verify(dpm, never()).addUserRestriction(admin, UserManager.DISALLOW_USER_SWITCH)
        verify(dpm, never()).getSecondaryUsers(any())
    }

    @Test
    fun `applyRestrictions removes existing guest and secondary users`() {
        val guest: UserHandle = mock()
        val secondary: UserHandle = mock()
        whenever(dpm.getSecondaryUsers(admin)).thenReturn(listOf(guest, secondary))
        whenever(dpm.removeUser(any(), any())).thenReturn(true)

        policyManagerOn(35).applyRestrictions()

        verify(dpm).removeUser(admin, guest)
        verify(dpm).removeUser(admin, secondary)
    }

    @Test
    fun `a refused restriction does not stop the others`() {
        whenever(dpm.addUserRestriction(admin, "no_add_clone_profile")).thenThrow(SecurityException("refused"))
        // The failure path logs, and android.util.Log is a throwing stub under plain JUnit.
        mockStatic(Log::class.java).use { policyManagerOn(35).applyUserLockdown() }
        verify(dpm).addUserRestriction(admin, "no_add_private_profile")
        verify(dpm).addUserRestriction(admin, UserManager.DISALLOW_USER_SWITCH)
    }

    // Locking switching first would strand a foreground guest: it could no longer be switched
    // away from before we tried to remove it.
    @Test
    fun `existing users are removed before switching is locked`() {
        val guest: UserHandle = mock()
        whenever(dpm.getSecondaryUsers(admin)).thenReturn(listOf(guest))
        whenever(dpm.removeUser(any(), any())).thenReturn(true)

        policyManagerOn(35).applyRestrictions()

        inOrder(dpm) {
            verify(dpm).removeUser(admin, guest)
            verify(dpm).addUserRestriction(admin, UserManager.DISALLOW_USER_SWITCH)
        }
    }

    // One user that refuses to go must not stop the rest from being removed.
    @Test
    fun `a failed user removal does not stop the others`() {
        val stuck: UserHandle = mock()
        val other: UserHandle = mock()
        whenever(dpm.getSecondaryUsers(admin)).thenReturn(listOf(stuck, other))
        whenever(dpm.removeUser(admin, stuck)).thenThrow(SecurityException("nope"))
        whenever(dpm.removeUser(admin, other)).thenReturn(true)

        mockStatic(Log::class.java).use { policyManagerOn(35).applyRestrictions() }

        verify(dpm).removeUser(admin, other)
    }

    // The update path re-applies restrictions on phones already in use; it must never delete a
    // user, which would wipe that user's data without anyone having asked for it.
    @Test
    fun `applyUserLockdown never removes users`() {
        policyManagerOn(35).applyUserLockdown()
        verify(dpm, never()).getSecondaryUsers(any())
        verify(dpm, never()).removeUser(any(), any())
    }
}
