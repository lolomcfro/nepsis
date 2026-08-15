package com.sober.admin

import android.app.admin.DevicePolicyManager
import android.content.ComponentName
import android.content.Context
import org.junit.Test
import org.junit.runner.RunWith
import org.mockito.kotlin.any
import org.mockito.kotlin.eq
import org.mockito.kotlin.mock
import org.mockito.kotlin.whenever
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

/**
 * Robolectric rather than plain Mockito, because the refused-grant path logs through
 * android.util.Log, which throws "not mocked" under a bare JVM unit test.
 */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [28])
class PolicyManagerPermissionTest {
    // A phone that refuses the grant must still reach the contacts operation, which fails with
    // its own clearer message, rather than the exception escaping the broadcast receiver.
    @Test
    fun `ensureContactsPermissions survives the grant being refused`() {
        val context: Context = mock()
        val dpm: DevicePolicyManager = mock()
        val admin: ComponentName = mock()
        whenever(context.packageName).thenReturn("com.sober.admin")
        whenever(dpm.setPermissionGrantState(eq(admin), eq("com.sober.admin"), any(), any()))
            .thenThrow(SecurityException("not device owner"))

        PolicyManager(context, dpm, admin).ensureContactsPermissions()
    }
}
