package com.sober.admin

import android.Manifest
import android.app.admin.DevicePolicyManager
import android.content.ComponentName
import android.content.Context
import android.content.pm.PackageManager
import android.os.Bundle
import android.os.UserManager
import org.junit.Before
import org.junit.Test
import org.junit.runner.RunWith
import org.mockito.Mock
import org.mockito.Mockito.never
import org.mockito.Mockito.verify
import org.mockito.junit.MockitoJUnitRunner
import org.mockito.kotlin.eq
import org.mockito.kotlin.mock
import org.mockito.kotlin.whenever

@RunWith(MockitoJUnitRunner::class)
class PolicyManagerTest {
    @Mock
    private lateinit var context: Context

    @Mock
    private lateinit var dpm: DevicePolicyManager

    @Mock
    private lateinit var admin: ComponentName

    @Mock
    private lateinit var packageManager: PackageManager

    private lateinit var policyManager: PolicyManager

    @Before
    fun setUp() {
        whenever(context.packageManager).thenReturn(packageManager)
        policyManager = PolicyManager(context, dpm, admin)
    }

    @Test
    fun `hideApp calls setApplicationHidden with true`() {
        policyManager.hideApp("com.reddit.frontpage")
        verify(dpm).setApplicationHidden(eq(admin), eq("com.reddit.frontpage"), eq(true))
    }

    @Test
    fun `showApp calls setApplicationHidden with false`() {
        policyManager.showApp("com.reddit.frontpage")
        verify(dpm).setApplicationHidden(eq(admin), eq("com.reddit.frontpage"), eq(false))
    }

    @Test
    fun `applyRestrictions calls addUserRestriction with DISALLOW_INSTALL_UNKNOWN_SOURCES`() {
        policyManager.applyRestrictions()
        verify(dpm).addUserRestriction(
            eq(admin),
            eq(UserManager.DISALLOW_INSTALL_UNKNOWN_SOURCES),
        )
    }

    @Test
    fun `applyRestrictions calls addUserRestriction with DISALLOW_INSTALL_APPS`() {
        policyManager.applyRestrictions()
        verify(dpm).addUserRestriction(
            eq(admin),
            eq(UserManager.DISALLOW_INSTALL_APPS),
        )
    }

    @Test
    fun `isSuspended returns true when packageManager reports the package suspended`() {
        whenever(packageManager.isPackageSuspended("com.android.vending")).thenReturn(true)
        assert(policyManager.isSuspended("com.android.vending"))
    }

    @Test
    fun `isSuspended returns false when packageManager reports the package not suspended`() {
        whenever(packageManager.isPackageSuspended("com.android.vending")).thenReturn(false)
        assert(!policyManager.isSuspended("com.android.vending"))
    }

    @Test
    fun `isSuspended returns false when package is not found`() {
        whenever(packageManager.isPackageSuspended("com.unknown.pkg"))
            .thenThrow(PackageManager.NameNotFoundException())
        assert(!policyManager.isSuspended("com.unknown.pkg"))
    }

    @Test
    fun `blockInstalls calls addUserRestriction with DISALLOW_INSTALL_APPS`() {
        policyManager.blockInstalls()
        verify(dpm).addUserRestriction(eq(admin), eq(UserManager.DISALLOW_INSTALL_APPS))
    }

    @Test
    fun `allowInstalls calls clearUserRestriction with DISALLOW_INSTALL_APPS`() {
        policyManager.allowInstalls()
        verify(dpm).clearUserRestriction(eq(admin), eq(UserManager.DISALLOW_INSTALL_APPS))
    }

    @Test
    fun `isInstallsBlocked reflects the DISALLOW_INSTALL_APPS restriction`() {
        val restrictions: Bundle = mock()
        whenever(restrictions.getBoolean(UserManager.DISALLOW_INSTALL_APPS, false)).thenReturn(true)
        whenever(dpm.getUserRestrictions(admin)).thenReturn(restrictions)
        assert(policyManager.isInstallsBlocked())
    }

    @Test
    fun `isInstallsBlocked is false when the restriction is not set`() {
        val restrictions: Bundle = mock()
        whenever(restrictions.getBoolean(UserManager.DISALLOW_INSTALL_APPS, false)).thenReturn(false)
        whenever(dpm.getUserRestrictions(admin)).thenReturn(restrictions)
        assert(!policyManager.isInstallsBlocked())
    }

    // Blocking only DISALLOW_ADD_USER would leave work profiles as an open route around
    // every other control, so both restrictions have to go on together.
    @Test
    fun `blockUserCreation blocks both secondary users and work profiles`() {
        policyManager.blockUserCreation()
        verify(dpm).addUserRestriction(eq(admin), eq(UserManager.DISALLOW_ADD_USER))
        verify(dpm).addUserRestriction(eq(admin), eq(UserManager.DISALLOW_ADD_MANAGED_PROFILE))
    }

    @Test
    fun `allowUserCreation clears both restrictions`() {
        policyManager.allowUserCreation()
        verify(dpm).clearUserRestriction(eq(admin), eq(UserManager.DISALLOW_ADD_USER))
        verify(dpm).clearUserRestriction(eq(admin), eq(UserManager.DISALLOW_ADD_MANAGED_PROFILE))
    }

    @Test
    fun `isUserCreationBlocked reflects the DISALLOW_ADD_USER restriction`() {
        val restrictions: Bundle = mock()
        whenever(restrictions.getBoolean(UserManager.DISALLOW_ADD_USER, false)).thenReturn(true)
        whenever(dpm.getUserRestrictions(admin)).thenReturn(restrictions)
        assert(policyManager.isUserCreationBlocked())
    }

    // applyRestrictions must not start blocking profiles — it is opt-in, and setup calls
    // applyRestrictions on every install.
    @Test
    fun `applyRestrictions does not block user creation`() {
        policyManager.applyRestrictions()
        verify(dpm, never()).addUserRestriction(eq(admin), eq(UserManager.DISALLOW_ADD_USER))
    }

    @Test
    fun `ensureContactsPermissions grants both contacts permissions to itself`() {
        whenever(context.packageName).thenReturn("com.sober.admin")
        policyManager.ensureContactsPermissions()
        for (permission in listOf(Manifest.permission.READ_CONTACTS, Manifest.permission.WRITE_CONTACTS)) {
            verify(dpm).setPermissionGrantState(
                eq(admin),
                eq("com.sober.admin"),
                eq(permission),
                eq(DevicePolicyManager.PERMISSION_GRANT_STATE_GRANTED),
            )
        }
    }
}
