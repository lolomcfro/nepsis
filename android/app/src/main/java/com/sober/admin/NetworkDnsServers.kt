package com.sober.admin

import android.content.Context
import android.net.ConnectivityManager
import android.net.LinkProperties
import android.net.Network
import android.net.NetworkCapabilities
import android.net.NetworkRequest
import android.util.Log
import java.net.InetAddress

/**
 * Tracks the DNS servers handed out by the real network underneath the filter's VPN.
 *
 * ConnectivityManager.activeNetwork is no use here: this app is subject to its own VPN, so it gets
 * the VPN back, whose only DNS server is our fake one. A NetworkRequest matches only networks that
 * are not VPNs unless told otherwise. It also has to ask for INTERNET: without that, local-only
 * Wi-Fi (a camera, say) and carrier MMS networks match too, and could outrank the real one.
 */
class NetworkDnsServers(
    context: Context,
    private val onChange: () -> Unit,
) {
    private class State(
        val servers: List<InetAddress> = emptyList(),
        val rank: Int = 0,
    )

    private val connectivity = context.getSystemService(ConnectivityManager::class.java)
    private val networks = LinkedHashMap<Network, State>()

    @Volatile private var servers: List<InetAddress> = emptyList()

    private val callback =
        object : ConnectivityManager.NetworkCallback() {
            override fun onLinkPropertiesChanged(
                network: Network,
                linkProperties: LinkProperties,
            ) = update { networks[network] = State(linkProperties.dnsServers.toList(), networks[network]?.rank ?: 0) }

            override fun onCapabilitiesChanged(
                network: Network,
                capabilities: NetworkCapabilities,
            ) = update { networks[network] = State(networks[network]?.servers.orEmpty(), rank(capabilities)) }

            override fun onLost(network: Network) = update { networks.remove(network) }
        }

    fun current(): List<InetAddress> = servers

    fun start() {
        try {
            val request =
                NetworkRequest.Builder()
                    .addCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET)
                    .build()
            connectivity.registerNetworkCallback(request, callback)
        } catch (e: Exception) {
            // The filter still works without this; it just has no fallback resolver.
            Log.e(TAG, "cannot watch networks, no fallback DNS: $e")
        }
    }

    fun stop() {
        try {
            connectivity.unregisterNetworkCallback(callback)
        } catch (_: Exception) {
            // Never registered.
        }
    }

    private fun update(change: () -> Unit) {
        val changed =
            synchronized(networks) {
                change()
                val best = networks.values.maxByOrNull { it.rank }?.servers.orEmpty()
                (best != servers).also { servers = best }
            }
        if (changed) onChange()
    }

    // Approximates Android's own choice of default network, which is where a protected socket
    // goes: one with working internet first, and Wi-Fi or Ethernet ahead of mobile data.
    private fun rank(capabilities: NetworkCapabilities): Int {
        var rank = 0
        if (capabilities.hasCapability(NetworkCapabilities.NET_CAPABILITY_VALIDATED)) rank += 2
        if (!capabilities.hasTransport(NetworkCapabilities.TRANSPORT_CELLULAR)) rank += 1
        return rank
    }

    private companion object {
        const val TAG = "GifBlockVpn"
    }
}
