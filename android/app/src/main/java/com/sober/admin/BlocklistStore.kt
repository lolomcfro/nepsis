package com.sober.admin

import android.content.Context
import android.content.SharedPreferences

/**
 * The user's own list of blocked domains, persisted on the phone.
 *
 * GifBlockVpnService ships a built-in list of GIF-provider hosts it always blocks; this store
 * holds the domains the user adds from the Nepsis desktop UI, which are blocked on top of the
 * built-ins. The phone is the source of truth (there is no desktop-side database), so the list
 * survives a desktop reinstall or a move to a different computer.
 *
 * Entries are bare hosts ("reddit.com"), not URLs — the desktop normalizes user input before
 * sending it (see NormalizeDomain in desktop/adb/commands.go). They are suffix-matched by the
 * service, so "reddit.com" also covers "www.reddit.com".
 *
 * The VpnService and CommandReceiver run in the same process, so a change made here is visible
 * to the running tun through [registerListener] without restarting the VPN.
 */
class BlocklistStore(context: Context) {
    companion object {
        private const val PREFS_NAME = "sober_blocklist"
        const val KEY_DOMAINS = "domains"
    }

    private val prefs: SharedPreferences =
        context.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)

    /**
     * The stored domains. SharedPreferences hands back an instance that must not be mutated
     * (and that may be reused), so this always returns a defensive copy.
     */
    fun getDomains(): Set<String> = prefs.getStringSet(KEY_DOMAINS, null)?.toSet() ?: emptySet()

    /** Add a domain. No-op for blank input or a domain already present. */
    fun add(domain: String) {
        val d = normalize(domain) ?: return
        val current = getDomains()
        if (d in current) return
        write(current + d)
    }

    /** Remove a domain. No-op if it isn't in the list. */
    fun remove(domain: String) {
        val d = normalize(domain) ?: return
        val current = getDomains()
        if (d !in current) return
        write(current - d)
    }

    fun registerListener(listener: SharedPreferences.OnSharedPreferenceChangeListener) {
        prefs.registerOnSharedPreferenceChangeListener(listener)
    }

    fun unregisterListener(listener: SharedPreferences.OnSharedPreferenceChangeListener) {
        prefs.unregisterOnSharedPreferenceChangeListener(listener)
    }

    /**
     * Defensive tidy-up only — real validation (stripping scheme/path/"www.", rejecting bare
     * TLDs) happens desktop-side where it is unit-testable. This just guarantees what we store
     * matches how the service compares: lowercase, no surrounding space, no trailing dot.
     */
    private fun normalize(domain: String): String? = domain.trim().lowercase().trimEnd('.').ifEmpty { null }

    private fun write(domains: Set<String>) {
        // commit(), not apply(): the desktop reads the list back immediately over ADB, so the
        // write must be on disk before this broadcast finishes.
        prefs.edit().putStringSet(KEY_DOMAINS, domains).commit()
    }
}
