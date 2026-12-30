package com.sober.admin

import java.io.IOException
import java.net.DatagramPacket
import java.net.DatagramSocket
import java.net.InetAddress
import java.net.InetSocketAddress
import java.net.SocketTimeoutException

/**
 * Forwards one DNS query to a real resolver and returns the raw reply.
 *
 * [primary] is asked first. Some networks (offices, schools, hotels) drop port 53 to anything but
 * their own resolver, and relying on [primary] alone there means nothing on the phone resolves and
 * every app believes it is offline. So if [primary] stays silent for [hedgeDelayMs], the servers
 * the current network handed out are asked as well, and the first usable answer wins. [primary] is
 * still listened to until the deadline, so a merely slow connection loses nothing.
 *
 * Free of Android types beyond the injected lambdas, so it can be tested against local sockets.
 */
class UpstreamResolver(
    private val primary: InetAddress,
    private val networkServers: () -> List<InetAddress>,
    // Must keep the socket off the tun, or forwarded queries would loop back into the filter.
    private val protect: (DatagramSocket) -> Boolean,
    private val port: Int = 53,
    private val hedgeDelayMs: Long = 1_000,
    private val deadlineMs: Long = 5_000,
    private val skipHedgeMs: Long = 60_000,
) {
    // Once the network's servers have had to cover for the primary, ask both at once for a while
    // rather than making every lookup sit out the delay. Expires so the primary gets retried.
    @Volatile private var hedgeImmediatelyUntil = 0L

    /** Forget what was learned about the primary. Call when the network changes. */
    fun reset() {
        hedgeImmediatelyUntil = 0L
    }

    /** The reply to [query], or null if nobody answered in time. */
    fun resolve(query: ByteArray): ByteArray? {
        if (query.size < DNS_HEADER_SIZE) return null
        DatagramSocket().use { socket ->
            if (!protect(socket)) throw IOException("protect() failed; not forwarding")

            val start = now()
            val asked = mutableSetOf<InetAddress>()
            val hedgeAt = if (start < hedgeImmediatelyUntil) start else start + hedgeDelayMs
            var hedged = false
            var refusal: ByteArray? = null
            var refusals = 0

            // A send that fails outright (no route, say) has nothing to wait for.
            var primaryFailed = !send(socket, query, primary, asked)

            val buf = ByteArray(MAX_REPLY_SIZE)
            while (true) {
                if (!hedged && (primaryFailed || now() >= hedgeAt)) {
                    hedged = true
                    networkServers().filter { it != primary }.take(MAX_NETWORK_SERVERS)
                        .forEach { send(socket, query, it, asked) }
                }
                if (hedged && refusals >= asked.size) return refusal

                val waitUntil = if (hedged) start + deadlineMs else hedgeAt
                val remaining = waitUntil - now()
                if (remaining <= 0) {
                    if (hedged) return refusal
                    continue
                }
                socket.soTimeout = remaining.toInt()
                val packet = DatagramPacket(buf, buf.size)
                try {
                    socket.receive(packet)
                } catch (_: SocketTimeoutException) {
                    continue
                }
                if (packet.port != port || packet.address !in asked) continue
                val reply = buf.copyOfRange(0, packet.length)
                if (!answers(reply, query)) continue

                val fromPrimary = packet.address == primary
                if (rcode(reply) == RCODE_REFUSED) {
                    // The server will not serve us; another one might. Kept in case none does.
                    refusals++
                    refusal = refusal ?: reply
                    if (fromPrimary) primaryFailed = true
                    continue
                }
                // Only when the primary had its head start and wasted it. In a race the nearby
                // server nearly always wins, which says nothing about the primary.
                if (!fromPrimary && start >= hedgeImmediatelyUntil) hedgeImmediatelyUntil = now() + skipHedgeMs
                return reply
            }
        }
    }

    private fun send(
        socket: DatagramSocket,
        query: ByteArray,
        server: InetAddress,
        asked: MutableSet<InetAddress>,
    ): Boolean =
        try {
            socket.send(DatagramPacket(query, query.size, InetSocketAddress(server, port)))
            asked.add(server)
            true
        } catch (_: IOException) {
            false
        }

    /** A response (QR bit set) carrying our transaction ID, not some stray datagram. */
    private fun answers(
        reply: ByteArray,
        query: ByteArray,
    ): Boolean =
        reply.size >= DNS_HEADER_SIZE &&
            reply[0] == query[0] &&
            reply[1] == query[1] &&
            (reply[2].toInt() and 0x80) != 0

    private fun rcode(reply: ByteArray): Int = reply[3].toInt() and 0x0F

    // Monotonic, unlike the wall clock.
    private fun now(): Long = System.nanoTime() / 1_000_000

    private companion object {
        const val DNS_HEADER_SIZE = 12
        const val MAX_REPLY_SIZE = 4096
        const val MAX_NETWORK_SERVERS = 3
        const val RCODE_REFUSED = 5
    }
}
