package com.sober.admin

import android.content.Intent
import android.content.SharedPreferences
import android.net.VpnService
import android.os.Build
import android.os.ParcelFileDescriptor
import android.util.Log
import java.io.FileInputStream
import java.io.FileOutputStream
import java.net.DatagramPacket
import java.net.DatagramSocket
import java.net.InetAddress
import java.net.InetSocketAddress

/**
 * A minimal on-device DNS-sinkhole VpnService that drops GIF-provider hostnames plus any
 * domains the user has added from the desktop UI (see [BlocklistStore]).
 *
 * Design (see docs/2026-07-11-gif-blocking-feasibility.md, "Build design"):
 * - The tun routes ONLY a private DNS-server address ([DNS_ADDRESS]). All other traffic
 *   (HTTPS, etc.) rides the real network untouched, so there is no userspace TCP relay to
 *   maintain — this is the whole reason a DNS-only filter can stay small.
 * - DNS queries for a blocked suffix are answered locally with NXDOMAIN; every other query
 *   is forwarded to a real upstream resolver over a protect()ed socket and reflected back.
 * - Because only DNS is routed into the tun, the always-on lockdown flag MUST be false
 *   (true would black-hole all non-DNS traffic). See PolicyManager.enableGifBlock().
 *
 * Phase 1 covers apps that resolve via system DNS (Giphy/Tenor SDKs do). Apps doing their own
 * DoH need SNI filtering, which requires full-packet capture and is deliberately deferred.
 */
class GifBlockVpnService : VpnService() {
    companion object {
        const val ACTION_START = "com.sober.vpn.START"
        const val ACTION_STOP = "com.sober.vpn.STOP"

        // Virtual addresses that exist only inside the tun.
        private const val TUN_ADDRESS = "10.111.222.1"
        private const val DNS_ADDRESS = "10.111.222.2" // fake resolver the OS sends queries to
        private const val UPSTREAM_DNS = "1.1.1.1" // real resolver for allowed queries

        // Always blocked, on top of whatever the user adds via BlocklistStore. These are the
        // GIF-provider hosts the filter was built for; keeping them in code means the feature
        // still works out of the box and the user can't lose them by clearing their own list.
        // Suffix-matched so subdomains (media0.giphy.com, g.tenor.com, ...) are covered.
        private val BUILTIN_SUFFIXES =
            listOf(
                "giphy.com",
                "tenor.com",
                "tenor.googleapis.com",
                // Signal proxies GIF search (and link previews) through its own content proxy so
                // Giphy never sees the user's IP, so a giphy.com block misses it. This host carries
                // ONLY proxied content — Signal messaging/calls/attachments use other *.signal.org
                // hosts (chat, cdsi, cdn, storage), so blocking it is surgical.
                "contentproxy.signal.org",
            )

        // IP-level sinkhole for hosts that skip DNS by connecting to a cached/hardcoded IP.
        // Signal's GIF/link-preview content proxy (contentproxy.signal.org) does exactly this:
        // it's on dedicated Google Cloud infra, separate from Signal messaging (AWS/CloudFront/
        // Azure), so dropping these IPs kills GIFs without touching chat/calls/attachments.
        // These are routed INTO the tun and dropped; if Google rotates them, refresh here.
        private val BLOCKED_IPV4 =
            listOf(
                // contentproxy.signal.org (107.178.250.75)
                byteArrayOf(107.toByte(), 178.toByte(), 250.toByte(), 75.toByte()),
            )

        // contentproxy.signal.org AAAA is 2600:1901:0:cc18:: — route its /64 into the tun.
        private const val BLOCKED_IPV6_PREFIX = "2600:1901:0:cc18::"
        private const val BLOCKED_IPV6_PREFIXLEN = 64
        private const val TUN_ADDRESS6 = "fd00:6f62:6c6b::1"

        private const val TAG = "GifBlockVpn"
        private const val UDP_PROTOCOL = 17
        private const val DNS_PORT = 53
    }

    @Volatile private var running = false
    private var tun: ParcelFileDescriptor? = null
    private var worker: Thread? = null

    // Writes to the tun happen from multiple forwarding threads; serialize them.
    private val writeLock = Any()

    private lateinit var blocklistStore: BlocklistStore

    // Snapshot of the user's blocked domains. handlePacket() runs on the tun read loop, so it
    // must never touch SharedPreferences directly — this is refreshed only when the list changes.
    @Volatile private var userSuffixes: Set<String> = emptySet()

    // Held as a field on purpose: SharedPreferences keeps only a weak reference to listeners,
    // so a local would be garbage-collected and the list would silently stop updating.
    private val blocklistListener =
        SharedPreferences.OnSharedPreferenceChangeListener { _, _ ->
            userSuffixes = blocklistStore.getDomains()
        }

    override fun onCreate() {
        super.onCreate()
        blocklistStore = BlocklistStore(this)
        userSuffixes = blocklistStore.getDomains()
        blocklistStore.registerListener(blocklistListener)
    }

    override fun onStartCommand(
        intent: Intent?,
        flags: Int,
        startId: Int,
    ): Int {
        if (intent?.action == ACTION_STOP) {
            stopVpn()
            return START_NOT_STICKY
        }
        startVpn()
        // STICKY so the OS restarts us if the process is reclaimed; always-on will also re-pin us.
        return START_STICKY
    }

    private fun startVpn() {
        if (running) return
        val pfd =
            Builder()
                .setSession("Nepsis GIF filter")
                .addAddress(TUN_ADDRESS, 32)
                .addAddress(TUN_ADDRESS6, 128)
                .addDnsServer(DNS_ADDRESS)
                // Route the fake DNS server (for the sinkhole) plus the cached-IP hosts we want to
                // drop (Signal content proxy, v4 + v6). Everything else stays on the real network.
                .addRoute(DNS_ADDRESS, 32)
                .apply {
                    for (ip in BLOCKED_IPV4) addRoute(InetAddress.getByAddress(ip), 32)
                    addRoute(InetAddress.getByName(BLOCKED_IPV6_PREFIX), BLOCKED_IPV6_PREFIXLEN)
                    // Apps targeting API 29+ get a VPN that is metered by default, whatever it runs
                    // over. That makes Wi-Fi look like mobile data to every app, so anything waiting
                    // for unmetered (Google Photos backup, for one) never runs. false means inherit
                    // from the underlying network: Wi-Fi is unmetered, mobile data still metered.
                    if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) setMetered(false)
                }
                .setBlocking(true)
                .establish()
        if (pfd == null) {
            Log.e(TAG, "establish() returned null; VPN not started")
            return
        }
        tun = pfd
        running = true
        worker = Thread { runLoop(pfd) }.also { it.start() }
    }

    private fun stopVpn() {
        running = false
        worker?.interrupt()
        worker = null
        try {
            tun?.close()
        } catch (_: Exception) {
        }
        tun = null
        stopSelf()
    }

    override fun onRevoke() {
        // Fired if the VPN is torn down out from under us (e.g. replaced). Clean up.
        stopVpn()
        super.onRevoke()
    }

    override fun onDestroy() {
        blocklistStore.unregisterListener(blocklistListener)
        stopVpn()
        super.onDestroy()
    }

    private fun runLoop(pfd: ParcelFileDescriptor) {
        val input = FileInputStream(pfd.fileDescriptor)
        val output = FileOutputStream(pfd.fileDescriptor)
        val buffer = ByteArray(32767)
        while (running) {
            val length =
                try {
                    input.read(buffer)
                } catch (e: Exception) {
                    if (running) Log.w(TAG, "tun read failed: $e")
                    break
                }
            if (length <= 0) continue
            try {
                handlePacket(buffer, length, output)
            } catch (e: Exception) {
                Log.w(TAG, "packet handling failed: $e")
            }
        }
    }

    /** Parse one IPv4/UDP/DNS packet off the tun and either sinkhole or forward it. */
    private fun handlePacket(
        packet: ByteArray,
        length: Int,
        output: FileOutputStream,
    ) {
        if (length < 1) return
        val version = (packet[0].toInt() ushr 4) and 0x0F
        if (version == 6) {
            // Only the blocked IPv6 prefix is routed into the tun, so any v6 packet here is
            // destined for a sinkholed host (Signal content proxy). Drop it.
            if (BuildConfig.LOG_DNS_QUERIES) Log.i(TAG, "BLOCK ip6 (contentproxy)")
            return
        }
        if (version != 4) return
        if (length < 28) return // 20 (IPv4) + 8 (UDP) minimum
        val dstIp4 = packet.copyOfRange(16, 20)
        if (isBlockedIpv4(dstIp4)) {
            // Cached-IP host that skipped DNS (e.g. Signal content proxy). Drop, don't forward.
            if (BuildConfig.LOG_DNS_QUERIES) Log.i(TAG, "BLOCK ip ${ipv4Str(dstIp4)} (contentproxy)")
            return
        }
        val ihl = (packet[0].toInt() and 0x0F) * 4
        if (packet[9].toInt() and 0xFF != UDP_PROTOCOL) return
        val udpStart = ihl
        val dstPort = readUShort(packet, udpStart + 2)
        if (dstPort != DNS_PORT) return

        val srcIp = packet.copyOfRange(12, 16)
        val dstIp = packet.copyOfRange(16, 20)
        val srcPort = readUShort(packet, udpStart)
        val dnsStart = udpStart + 8
        val dnsPayload = packet.copyOfRange(dnsStart, length)
        if (dnsPayload.size < 12) return

        val qname = parseQName(dnsPayload)
        val blocked = qname != null && isBlocked(qname)
        // Debug builds log EVERY lookup with its decision, which makes
        // `adb logcat -s GifBlockVpn` a discovery tool: open an app's GIF picker and watch
        // which hosts it resolves, then add any GIF-related base domain from the desktop UI.
        // (Suffix matching means you only need the base domain, not each subdomain.)
        //
        // Release builds must not do this. Logging every resolved hostname is a running
        // record of browsing activity, and the release build is debuggable, so anyone with
        // USB access could read it back. An accountability tool that quietly keeps a
        // browsing log is the exact thing we are trying not to be — and the Device Owner
        // description in strings.xml now promises we do not.
        if (BuildConfig.LOG_DNS_QUERIES && qname != null) Log.i(TAG, (if (blocked) "BLOCK " else "allow ") + qname)
        if (blocked) {
            val response = buildNxDomain(dnsPayload)
            // Reflect: response comes FROM the resolver we queried TO the client.
            writePacket(output, dstIp, srcIp, DNS_PORT, srcPort, response)
        } else {
            // Allowed: forward upstream on a background thread so a slow resolver
            // doesn't stall the read loop.
            Thread { forwardUpstream(dnsPayload, srcIp, dstIp, srcPort, output) }.start()
        }
    }

    private fun forwardUpstream(
        query: ByteArray,
        clientIp: ByteArray,
        resolverIp: ByteArray,
        clientPort: Int,
        output: FileOutputStream,
    ) {
        var socket: DatagramSocket? = null
        try {
            socket = DatagramSocket()
            // protect() keeps this socket off the tun, avoiding an infinite loop.
            if (!protect(socket)) {
                Log.w(TAG, "protect() failed; dropping forwarded query")
                return
            }
            socket.soTimeout = 5000
            val upstream = InetSocketAddress(InetAddress.getByName(UPSTREAM_DNS), DNS_PORT)
            socket.send(DatagramPacket(query, query.size, upstream))
            val buf = ByteArray(4096)
            val reply = DatagramPacket(buf, buf.size)
            socket.receive(reply)
            val response = buf.copyOfRange(0, reply.length)
            writePacket(output, resolverIp, clientIp, DNS_PORT, clientPort, response)
        } catch (e: Exception) {
            Log.w(TAG, "upstream forward failed: $e")
        } finally {
            socket?.close()
        }
    }

    private fun isBlocked(qname: String): Boolean {
        val host = qname.lowercase().trimEnd('.')
        return matchesAny(host, BUILTIN_SUFFIXES) || matchesAny(host, userSuffixes)
    }

    private fun matchesAny(
        host: String,
        suffixes: Collection<String>,
    ): Boolean = suffixes.any { host == it || host.endsWith(".$it") }

    /** Read the first question's QNAME as a dotted string. Returns null on malformed input. */
    private fun parseQName(dns: ByteArray): String? {
        var pos = 12 // skip the 12-byte DNS header
        val sb = StringBuilder()
        while (pos < dns.size) {
            val len = dns[pos].toInt() and 0xFF
            if (len == 0) return if (sb.isEmpty()) null else sb.toString()
            if (len and 0xC0 != 0) return null // compression pointer: not valid in a question
            pos++
            if (pos + len > dns.size) return null
            if (sb.isNotEmpty()) sb.append('.')
            for (i in 0 until len) sb.append((dns[pos + i].toInt() and 0xFF).toChar())
            pos += len
        }
        return null
    }

    /** Turn a query into an NXDOMAIN response by echoing the question with no answers. */
    private fun buildNxDomain(query: ByteArray): ByteArray {
        val r = query.copyOf()
        // Flags byte 2: QR=1, opcode preserved, AA=0, TC=0, RD preserved from client.
        r[2] = ((query[2].toInt() and 0x01) or 0x80).toByte()
        // Flags byte 3: RA=1 (0x80) | RCODE=3 NXDOMAIN (0x03).
        r[3] = 0x83.toByte()
        // Zero answer/authority/additional counts (bytes 6..11); question count (4..5) stays.
        for (i in 6..11) r[i] = 0
        return r
    }

    /** Build an IPv4/UDP packet (UDP checksum 0, valid for IPv4) and write it to the tun. */
    private fun writePacket(
        output: FileOutputStream,
        srcIp: ByteArray,
        dstIp: ByteArray,
        srcPort: Int,
        dstPort: Int,
        payload: ByteArray,
    ) {
        val udpLen = 8 + payload.size
        val totalLen = 20 + udpLen
        val p = ByteArray(totalLen)
        // --- IPv4 header ---
        p[0] = 0x45 // version 4, IHL 5
        p[1] = 0
        writeUShort(p, 2, totalLen)
        writeUShort(p, 4, 0) // identification
        writeUShort(p, 6, 0x4000) // don't fragment
        p[8] = 64 // TTL
        p[9] = UDP_PROTOCOL.toByte()
        writeUShort(p, 10, 0) // checksum placeholder
        System.arraycopy(srcIp, 0, p, 12, 4)
        System.arraycopy(dstIp, 0, p, 16, 4)
        writeUShort(p, 10, checksum(p, 0, 20))
        // --- UDP header ---
        writeUShort(p, 20, srcPort)
        writeUShort(p, 22, dstPort)
        writeUShort(p, 24, udpLen)
        writeUShort(p, 26, 0) // checksum optional in IPv4
        System.arraycopy(payload, 0, p, 28, payload.size)
        synchronized(writeLock) {
            output.write(p, 0, totalLen)
            output.flush()
        }
    }

    private fun checksum(
        data: ByteArray,
        offset: Int,
        len: Int,
    ): Int {
        var sum = 0L
        var i = offset
        val end = offset + len
        while (i + 1 < end) {
            sum += ((data[i].toInt() and 0xFF) shl 8) or (data[i + 1].toInt() and 0xFF)
            i += 2
        }
        if (i < end) sum += (data[i].toInt() and 0xFF) shl 8
        while (sum shr 16 != 0L) sum = (sum and 0xFFFF) + (sum shr 16)
        return (sum.inv() and 0xFFFF).toInt()
    }

    private fun isBlockedIpv4(ip: ByteArray): Boolean = BLOCKED_IPV4.any { it.contentEquals(ip) }

    private fun ipv4Str(ip: ByteArray): String =
        "${ip[0].toInt() and 0xFF}.${ip[1].toInt() and 0xFF}.${ip[2].toInt() and 0xFF}.${ip[3].toInt() and 0xFF}"

    private fun readUShort(
        data: ByteArray,
        offset: Int,
    ): Int = ((data[offset].toInt() and 0xFF) shl 8) or (data[offset + 1].toInt() and 0xFF)

    private fun writeUShort(
        data: ByteArray,
        offset: Int,
        value: Int,
    ) {
        data[offset] = ((value ushr 8) and 0xFF).toByte()
        data[offset + 1] = (value and 0xFF).toByte()
    }
}
