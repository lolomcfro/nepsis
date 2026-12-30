package com.sober.admin

import android.content.Context
import android.content.SharedPreferences
import android.provider.Settings

/**
 * Remembers the Private DNS provider the user had configured before the Distraction Filter
 * cleared it, so disabling the filter can put it back.
 *
 * Enabling the filter has to take Private DNS off any pinned host — resolution would otherwise
 * happen inside an encrypted session the sinkhole never sees, and every blocked domain would
 * quietly resolve (see PolicyManager.clearPrivateDns). That is load-bearing, but it silently
 * discards a setting the user may have chosen deliberately. This holds the old value across
 * the filter being on.
 *
 * **Only a pinned hostname is restorable.** The Device Owner API offers
 * setGlobalPrivateDnsModeOpportunistic and setGlobalPrivateDnsModeSpecifiedHost and nothing
 * else — there is no setter for "off". A phone that had Private DNS switched off therefore
 * comes back as Automatic, which is Android's own default. Nothing is stored in that case, so
 * the absence of a saved host means "leave it alone" rather than "restore off".
 */
class PrivateDnsStore(private val context: Context) {
    companion object {
        private const val PREFS_NAME = "sober_private_dns"
        const val KEY_HOST = "previous_host"

        // Settings.Global.PRIVATE_DNS_MODE / PRIVATE_DNS_SPECIFIER are @hide, so the keys are
        // spelled out. Reading them needs no permission, and PolicyManager.isPrivateDnsBypassing
        // already relies on that on Android 9.
        const val SETTING_MODE = "private_dns_mode"
        const val SETTING_SPECIFIER = "private_dns_specifier"

        // The mode string Android stores when a provider hostname is pinned.
        const val MODE_HOSTNAME = "hostname"
    }

    private val prefs: SharedPreferences =
        context.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)

    /**
     * Record the currently pinned provider, if there is one. Called immediately before the
     * filter clears Private DNS.
     *
     * A pinned provider always replaces an older entry. The filter itself only ever sets
     * Automatic, so a hostname here is the user's own latest choice. Any other mode leaves the
     * entry alone: enabling the filter twice without disabling it in between finds the Automatic
     * the filter put there, which must not cost the user their real choice.
     */
    fun rememberCurrent() {
        val mode = readSetting(SETTING_MODE)
        if (mode != MODE_HOSTNAME) return
        val host = readSetting(SETTING_SPECIFIER)?.trim()
        if (host.isNullOrEmpty()) return
        prefs.edit().putString(KEY_HOST, host).commit()
    }

    /** The remembered provider, or null when there was nothing worth restoring. */
    fun previousHost(): String? = prefs.getString(KEY_HOST, null)?.ifEmpty { null }

    /** Drop the remembered provider, once it has been restored or is no longer wanted. */
    fun clear() {
        prefs.edit().remove(KEY_HOST).commit()
    }

    private fun readSetting(key: String): String? =
        try {
            Settings.Global.getString(context.contentResolver, key)
        } catch (e: Exception) {
            null
        }
}
