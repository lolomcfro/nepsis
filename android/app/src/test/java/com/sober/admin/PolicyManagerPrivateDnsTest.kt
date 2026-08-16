package com.sober.admin

import android.app.admin.DevicePolicyManager
import android.content.ComponentName
import android.content.Context
import android.provider.Settings
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.annotation.Config

/**
 * isPrivateDnsBypassing() exists to catch one specific version gap, so the tests are version
 * matrix first: the same pinned-provider setting has to read as a problem on API 28 and as a
 * non-problem on either side of it.
 */
@RunWith(RobolectricTestRunner::class)
class PolicyManagerPrivateDnsTest {
    private fun policyManager(): PolicyManager {
        val context = RuntimeEnvironment.getApplication()
        val dpm = context.getSystemService(Context.DEVICE_POLICY_SERVICE) as DevicePolicyManager
        return PolicyManager(context, dpm, ComponentName(context, AdminReceiver::class.java))
    }

    private fun setPrivateDnsMode(mode: String?) {
        Settings.Global.putString(
            RuntimeEnvironment.getApplication().contentResolver,
            "private_dns_mode",
            mode,
        )
    }

    @Test
    @Config(sdk = [28])
    fun `android 9 with a pinned provider is reported as bypassing`() {
        setPrivateDnsMode("hostname")
        assertTrue(policyManager().isPrivateDnsBypassing())
    }

    @Test
    @Config(sdk = [28])
    fun `android 9 on automatic is not bypassing`() {
        setPrivateDnsMode("opportunistic")
        assertFalse(policyManager().isPrivateDnsBypassing())
    }

    @Test
    @Config(sdk = [28])
    fun `android 9 with private dns off is not bypassing`() {
        setPrivateDnsMode("off")
        assertFalse(policyManager().isPrivateDnsBypassing())
    }

    @Test
    @Config(sdk = [28])
    fun `android 9 with the setting absent is not bypassing`() {
        setPrivateDnsMode(null)
        assertFalse(policyManager().isPrivateDnsBypassing())
    }

    // From API 29 up, enableGifBlock's clearPrivateDns() unpins the provider itself, so
    // reporting a bypass here would produce a warning about a setting already dealt with.
    @Test
    @Config(sdk = [29])
    fun `android 10 with a pinned provider is handled elsewhere and not reported`() {
        setPrivateDnsMode("hostname")
        assertFalse(policyManager().isPrivateDnsBypassing())
    }

    // Below API 28 there is no Private DNS feature at all; a leftover value must not be
    // read as a live bypass.
    @Test
    @Config(sdk = [26])
    fun `android 8 has no private dns and is never bypassing`() {
        setPrivateDnsMode("hostname")
        assertFalse(policyManager().isPrivateDnsBypassing())
    }
}
