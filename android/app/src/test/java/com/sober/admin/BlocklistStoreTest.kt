package com.sober.admin

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment

@RunWith(RobolectricTestRunner::class)
class BlocklistStoreTest {
    private fun newStore() = BlocklistStore(RuntimeEnvironment.getApplication())

    @Test
    fun `starts empty`() {
        assertTrue(newStore().getDomains().isEmpty())
    }

    @Test
    fun `add then read back`() {
        val store = newStore()
        store.add("reddit.com")
        assertEquals(setOf("reddit.com"), store.getDomains())
    }

    @Test
    fun `adding the same domain twice keeps one entry`() {
        val store = newStore()
        store.add("reddit.com")
        store.add("reddit.com")
        assertEquals(1, store.getDomains().size)
    }

    @Test
    fun `remove deletes the domain`() {
        val store = newStore()
        store.add("reddit.com")
        store.add("youtube.com")
        store.remove("reddit.com")
        assertEquals(setOf("youtube.com"), store.getDomains())
    }

    @Test
    fun `removing an absent domain is a no-op`() {
        val store = newStore()
        store.add("reddit.com")
        store.remove("example.com")
        assertEquals(setOf("reddit.com"), store.getDomains())
    }

    @Test
    fun `blank input is ignored`() {
        val store = newStore()
        store.add("   ")
        assertTrue(store.getDomains().isEmpty())
    }

    @Test
    fun `entries are tidied so they match how the service compares`() {
        val store = newStore()
        store.add("  Reddit.COM.  ")
        assertEquals(setOf("reddit.com"), store.getDomains())
    }

    @Test
    fun `writes are visible to a separate store instance`() {
        // The VpnService constructs its own BlocklistStore, so a write from the
        // CommandReceiver's instance has to be readable from another.
        newStore().add("reddit.com")
        assertTrue(newStore().getDomains().contains("reddit.com"))
    }

    @Test
    fun `getDomains returns a copy that cannot corrupt stored state`() {
        val store = newStore()
        store.add("reddit.com")
        val domains = store.getDomains().toMutableSet()
        domains.add("youtube.com")
        assertFalse(store.getDomains().contains("youtube.com"))
    }
}
