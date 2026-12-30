package com.sober.admin

import android.app.admin.DevicePolicyManager
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.content.SharedPreferences
import android.os.UserManager
import android.provider.Settings
import android.util.Log
import org.junit.After
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test
import org.mockito.MockedConstruction
import org.mockito.MockedStatic
import org.mockito.Mockito.mockConstruction
import org.mockito.Mockito.mockStatic
import org.mockito.kotlin.any
import org.mockito.kotlin.anyOrNull
import org.mockito.kotlin.doAnswer
import org.mockito.kotlin.doThrow
import org.mockito.kotlin.eq
import org.mockito.kotlin.inOrder
import org.mockito.kotlin.mock
import org.mockito.kotlin.never
import org.mockito.kotlin.verify
import org.mockito.kotlin.whenever

/**
 * Setting Private DNS to Automatic does not stop the user setting it back, which would route
 * every lookup around the filter. These tests pin the lock to the filter: on together, off
 * together, and never left behind where nothing could lift it.
 *
 * Plain JUnit with a mocked DPM, for the reasons in PolicyManagerRestrictionsTest.
 */
class PolicyManagerPrivateDnsLockTest {
    private val pkg = "com.sober.admin"
    private val lock = UserManager.DISALLOW_CONFIG_PRIVATE_DNS

    private val dpm: DevicePolicyManager = mock()
    private val admin: ComponentName = mock()
    private var pinned = true
    private val prefs: SharedPreferences = mock()
    private val context: Context = mock()

    private lateinit var log: MockedStatic<Log>
    private lateinit var settings: MockedStatic<Settings.Global>
    private lateinit var intents: MockedConstruction<Intent>

    @Before
    fun setUp() {
        log = mockStatic(Log::class.java)
        settings = mockStatic(Settings.Global::class.java)
        intents =
            mockConstruction(Intent::class.java) { intent, _ ->
                whenever(intent.setAction(any())).thenReturn(intent)
            }
        val editor: SharedPreferences.Editor = mock()
        whenever(editor.putString(any(), any())).thenReturn(editor)
        whenever(editor.remove(any())).thenReturn(editor)
        whenever(prefs.edit()).thenReturn(editor)
        whenever(context.packageName).thenReturn(pkg)
        whenever(context.getSharedPreferences(any(), any())).thenReturn(prefs)
        whenever(dpm.getAlwaysOnVpnPackage(admin)).thenAnswer { if (pinned) pkg else null }
        doAnswer { pinned = false }.whenever(dpm).setAlwaysOnVpnPackage(admin, null, false)
        privateDnsMode("opportunistic")
    }

    @After
    fun tearDown() {
        intents.close()
        settings.close()
        log.close()
    }

    private fun privateDnsMode(mode: String) {
        settings.`when`<String> { Settings.Global.getString(anyOrNull(), eq("private_dns_mode")) }.thenReturn(mode)
    }

    private fun policyManager(sdk: Int = 34) = PolicyManager(context, dpm, admin, sdk)

    @Test
    fun `enabling the filter sets automatic and then locks it`() {
        policyManager().enableGifBlock()
        inOrder(dpm) {
            verify(dpm).setGlobalPrivateDnsModeOpportunistic(admin)
            verify(dpm).addUserRestriction(admin, lock)
        }
    }

    // The lock has to go first, so putting the provider back cannot be refused because of it.
    @Test
    fun `disabling the filter unlocks before restoring the provider`() {
        whenever(prefs.getString(any(), anyOrNull())).thenReturn("dns.example")
        policyManager().disableGifBlock()
        inOrder(dpm) {
            verify(dpm).clearUserRestriction(admin, lock)
            verify(dpm).setGlobalPrivateDnsModeSpecifiedHost(admin, "dns.example")
        }
    }

    // Otherwise lookups would go around a filter that still says it is on.
    @Test
    fun `a refused disable leaves the lock and the provider alone`() {
        doThrow(UnsupportedOperationException()).whenever(dpm).setAlwaysOnVpnPackage(admin, null, false)
        whenever(prefs.getString(any(), anyOrNull())).thenReturn("dns.example")
        policyManager().disableGifBlock()
        verify(dpm, never()).clearUserRestriction(admin, lock)
        verify(dpm, never()).setGlobalPrivateDnsModeSpecifiedHost(any(), any())
    }

    @Test
    fun `disabling does not replace a provider the user has since pinned`() {
        privateDnsMode("hostname")
        whenever(prefs.getString(any(), anyOrNull())).thenReturn("dns.example")
        policyManager().disableGifBlock()
        verify(dpm, never()).setGlobalPrivateDnsModeSpecifiedHost(any(), any())
    }

    @Test
    fun `the lock is applied once the user clears the provider by hand`() {
        privateDnsMode("hostname")
        policyManager().enableGifBlock()
        verify(dpm, never()).addUserRestriction(admin, lock)
        privateDnsMode("opportunistic")
        policyManager().lockPrivateDns()
        verify(dpm).addUserRestriction(admin, lock)
    }

    @Test
    fun `a failure stopping the service still unlocks`() {
        whenever(context.startService(any())).thenThrow(IllegalStateException("background"))
        runCatching { policyManager().disableGifBlock() }
        verify(dpm).clearUserRestriction(admin, lock)
    }

    // The desktop would read the filter as off and never offer the command that lifts the lock.
    @Test
    fun `no lock when the always-on pin did not take`() {
        pinned = false
        policyManager().enableGifBlock()
        verify(dpm, never()).addUserRestriction(admin, lock)
    }

    // Changing it by hand is the user's only fix here, so they must not be locked out.
    @Test
    fun `no lock while a provider is still pinned`() {
        privateDnsMode("hostname")
        policyManager().enableGifBlock()
        verify(dpm, never()).addUserRestriction(admin, lock)
    }

    @Test
    fun `android 9 is left alone`() {
        policyManager(28).enableGifBlock()
        verify(dpm, never()).addUserRestriction(admin, lock)
        verify(dpm, never()).clearUserRestriction(admin, lock)
    }

    @Test
    fun `an update locks a phone whose filter is already on`() {
        policyManager().reassertPrivateDnsLock()
        verify(dpm).setGlobalPrivateDnsModeOpportunistic(admin)
        verify(dpm).addUserRestriction(admin, lock)
    }

    @Test
    fun `an update leaves private dns alone when the filter is off`() {
        pinned = false
        policyManager().reassertPrivateDnsLock()
        verify(dpm, never()).setGlobalPrivateDnsModeOpportunistic(any())
        verify(dpm, never()).addUserRestriction(any(), any())
    }

    @Test
    fun `a provider pinned while the filter is on is reported on android 10 and up`() {
        privateDnsMode("hostname")
        assertTrue(policyManager().isPrivateDnsBypassing())
        pinned = false
        assertFalse(policyManager().isPrivateDnsBypassing())
    }
}
