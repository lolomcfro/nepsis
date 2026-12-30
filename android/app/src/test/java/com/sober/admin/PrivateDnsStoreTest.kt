package com.sober.admin

import android.provider.Settings
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment

/**
 * The decision of what to save and what to hand back is all here, so it is all testable
 * without a device: Robolectric provides both real SharedPreferences and a writable
 * Settings.Global. What is left on the device is the single DPM call that applies the host.
 */
@RunWith(RobolectricTestRunner::class)
class PrivateDnsStoreTest {
    private fun store() = PrivateDnsStore(RuntimeEnvironment.getApplication())

    private fun setPrivateDns(
        mode: String?,
        specifier: String?,
    ) {
        val resolver = RuntimeEnvironment.getApplication().contentResolver
        Settings.Global.putString(resolver, PrivateDnsStore.SETTING_MODE, mode)
        Settings.Global.putString(resolver, PrivateDnsStore.SETTING_SPECIFIER, specifier)
    }

    @Test
    fun `remembers a pinned provider`() {
        setPrivateDns("hostname", "dns.example.net")
        val s = store()
        s.rememberCurrent()
        assertEquals("dns.example.net", s.previousHost())
    }

    // Automatic is Android's own default, so there is nothing the user chose to put back.
    @Test
    fun `stores nothing when the mode is opportunistic`() {
        setPrivateDns("opportunistic", null)
        val s = store()
        s.rememberCurrent()
        assertNull(s.previousHost())
    }

    // "off" is a real user choice but the Device Owner API has no setter for it, so recording
    // it would promise a restore that cannot happen.
    @Test
    fun `stores nothing when private dns is off`() {
        setPrivateDns("off", null)
        val s = store()
        s.rememberCurrent()
        assertNull(s.previousHost())
    }

    @Test
    fun `stores nothing when the mode is hostname but no host is set`() {
        setPrivateDns("hostname", "   ")
        val s = store()
        s.rememberCurrent()
        assertNull(s.previousHost())
    }

    // Enabling the filter twice without disabling in between must not overwrite the user's
    // real choice with the Automatic the filter itself applied.
    @Test
    fun `a second remember does not clobber the first`() {
        setPrivateDns("hostname", "dns.example.net")
        val s = store()
        s.rememberCurrent()

        setPrivateDns("opportunistic", null) // what enabling the filter leaves behind
        s.rememberCurrent()

        assertEquals("dns.example.net", s.previousHost())
    }

    // The filter never pins a provider, so a different one can only be the user's newer choice.
    @Test
    fun `a newer provider replaces the saved one`() {
        val s = store()
        setPrivateDns("hostname", "first.example.net")
        s.rememberCurrent()
        setPrivateDns("hostname", "second.example.net")
        s.rememberCurrent()
        assertEquals("second.example.net", s.previousHost())
    }

    @Test
    fun `clear forgets the saved provider`() {
        setPrivateDns("hostname", "dns.example.net")
        val s = store()
        s.rememberCurrent()
        s.clear()
        assertNull(s.previousHost())
    }

    // After a restore has happened and the entry is cleared, the store is ready to record the
    // next cycle rather than being permanently stuck on the first value.
    @Test
    fun `remembers again after being cleared`() {
        setPrivateDns("hostname", "first.example.net")
        val s = store()
        s.rememberCurrent()
        s.clear()

        setPrivateDns("hostname", "second.example.net")
        s.rememberCurrent()
        assertEquals("second.example.net", s.previousHost())
    }

    @Test
    fun `survives the settings being unreadable`() {
        setPrivateDns(null, null)
        val s = store()
        s.rememberCurrent()
        assertNull(s.previousHost())
    }
}
