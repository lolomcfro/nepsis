package com.sober.admin

import org.junit.After
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.net.DatagramPacket
import java.net.DatagramSocket
import java.net.InetAddress
import java.util.concurrent.atomic.AtomicInteger
import kotlin.concurrent.thread

/** Runs against real UDP sockets on loopback: 127.0.0.1 as the primary, 127.0.0.2 as the network's. */
class UpstreamResolverTest {
    private val primaryAddress = InetAddress.getByName("127.0.0.1")
    private val networkAddress = InetAddress.getByName("127.0.0.2")
    private val servers = mutableListOf<FakeServer>()

    private inner class FakeServer(
        address: InetAddress,
        port: Int,
        private val respond: (ByteArray) -> List<ByteArray>,
    ) {
        val socket = DatagramSocket(port, address)
        val queries = AtomicInteger()

        init {
            servers += this
            thread(isDaemon = true) {
                val buf = ByteArray(512)
                while (true) {
                    val packet = DatagramPacket(buf, buf.size)
                    try {
                        socket.receive(packet)
                    } catch (_: Exception) {
                        break
                    }
                    queries.incrementAndGet()
                    respond(buf.copyOf(packet.length)).forEach {
                        socket.send(DatagramPacket(it, it.size, packet.socketAddress))
                    }
                }
            }
        }
    }

    @After
    fun tearDown() = servers.forEach { it.socket.close() }

    private val query =
        ByteArray(20).also {
            it[0] = 0x12
            it[1] = 0x34
        }

    /** A reply to [q] with the given rcode; [marker] tells the servers apart. */
    private fun reply(
        q: ByteArray,
        marker: Int,
        rcode: Int = 0,
    ) = q.copyOf().also {
        it[2] = 0x80.toByte()
        it[3] = rcode.toByte()
        it[19] = marker.toByte()
    }

    private fun resolver(
        port: Int,
        hedgeDelayMs: Long = 300,
        network: List<InetAddress> = listOf(networkAddress),
    ) = UpstreamResolver(primaryAddress, { network }, { true }, port, hedgeDelayMs, deadlineMs = 1_000)

    private fun timed(block: () -> Unit): Long {
        val start = System.nanoTime()
        block()
        return (System.nanoTime() - start) / 1_000_000
    }

    @Test
    fun `a working primary is the only server asked`() {
        val primary = FakeServer(primaryAddress, 0) { listOf(reply(it, 1)) }
        val network = FakeServer(networkAddress, primary.socket.localPort) { listOf(reply(it, 2)) }
        assertArrayEquals(reply(query, 1), resolver(primary.socket.localPort).resolve(query))
        assertEquals(0, network.queries.get())
    }

    // The bug: a network that blocks the primary used to leave every lookup unanswered.
    @Test
    fun `a persistently silent primary falls back and stops being waited for`() {
        val primary = FakeServer(primaryAddress, 0) { emptyList() }
        FakeServer(networkAddress, primary.socket.localPort) { listOf(reply(it, 2)) }
        val resolver = resolver(primary.socket.localPort)

        repeat(3) {
            val took = timed { assertArrayEquals(reply(query, 2), resolver.resolve(query)) }
            assertTrue("lookup $it took $took ms", took >= 290)
        }
        val raced = timed { assertArrayEquals(reply(query, 2), resolver.resolve(query)) }
        assertTrue("raced lookup took $raced ms", raced < 200)

        // A new network gets a fresh start.
        resolver.reset()
        val afterReset = timed { resolver.resolve(query) }
        assertTrue("lookup after reset took $afterReset ms", afterReset >= 290)
    }

    @Test
    fun `scattered misses do not take lookups away from a working primary`() {
        val seen = AtomicInteger()
        // Drops every other query, so it never misses twice in a row.
        val primary =
            FakeServer(primaryAddress, 0) { if (seen.incrementAndGet() % 2 == 1) emptyList() else listOf(reply(it, 1)) }
        val network = FakeServer(networkAddress, primary.socket.localPort) { listOf(reply(it, 2)) }
        val resolver = resolver(primary.socket.localPort, hedgeDelayMs = 100)
        repeat(8) { resolver.resolve(query) }
        assertEquals(4, network.queries.get())
    }

    @Test
    fun `an error from the network does not beat a good answer from the primary`() {
        val primary =
            FakeServer(primaryAddress, 0) {
                Thread.sleep(400)
                listOf(reply(it, 1))
            }
        FakeServer(networkAddress, primary.socket.localPort) { listOf(reply(it, 2, rcode = 2)) }
        assertArrayEquals(reply(query, 1), resolver(primary.socket.localPort).resolve(query))
    }

    @Test
    fun `a server failure from the primary is retried on the network`() {
        val primary = FakeServer(primaryAddress, 0) { listOf(reply(it, 1, rcode = 2)) }
        FakeServer(networkAddress, primary.socket.localPort) { listOf(reply(it, 2)) }
        assertArrayEquals(reply(query, 2), resolver(primary.socket.localPort).resolve(query))
    }

    @Test
    fun `a nonexistent name is an answer`() {
        val primary = FakeServer(primaryAddress, 0) { listOf(reply(it, 1, rcode = 3)) }
        val network = FakeServer(networkAddress, primary.socket.localPort) { listOf(reply(it, 2)) }
        assertArrayEquals(reply(query, 1, rcode = 3), resolver(primary.socket.localPort).resolve(query))
        assertEquals(0, network.queries.get())
    }

    @Test
    fun `a refusal is not held until the deadline for a silent server`() {
        val primary = FakeServer(primaryAddress, 0) { listOf(reply(it, 1, rcode = 5)) }
        FakeServer(networkAddress, primary.socket.localPort) { emptyList() }
        val resolver = resolver(primary.socket.localPort)
        val took = timed { assertArrayEquals(reply(query, 1, rcode = 5), resolver.resolve(query)) }
        assertTrue("took $took ms", took < 700)
    }

    @Test
    fun `a slow primary is still accepted after the fallback was asked`() {
        val primary =
            FakeServer(primaryAddress, 0) {
                Thread.sleep(500)
                listOf(reply(it, 1))
            }
        FakeServer(networkAddress, primary.socket.localPort) { emptyList() }
        assertArrayEquals(reply(query, 1), resolver(primary.socket.localPort).resolve(query))
    }

    @Test
    fun `a refusal moves on without waiting`() {
        val primary = FakeServer(primaryAddress, 0) { listOf(reply(it, 1, rcode = 5)) }
        FakeServer(networkAddress, primary.socket.localPort) { listOf(reply(it, 2)) }
        val took = timed { assertArrayEquals(reply(query, 2), resolver(primary.socket.localPort, 900).resolve(query)) }
        assertTrue("took $took ms", took < 700)
    }

    @Test
    fun `a refusal is passed on when nobody does better`() {
        val primary = FakeServer(primaryAddress, 0) { listOf(reply(it, 1, rcode = 5)) }
        val resolver = resolver(primary.socket.localPort, network = emptyList())
        assertArrayEquals(reply(query, 1, rcode = 5), resolver.resolve(query))
    }

    @Test
    fun `replies with the wrong id are ignored`() {
        val primary =
            FakeServer(primaryAddress, 0) { q ->
                listOf(reply(q, 9).also { it[0] = 0x55 }, reply(q, 1))
            }
        assertArrayEquals(reply(query, 1), resolver(primary.socket.localPort).resolve(query))
    }

    @Test
    fun `gives up when nobody answers`() {
        val primary = FakeServer(primaryAddress, 0) { emptyList() }
        assertNull(resolver(primary.socket.localPort, network = emptyList()).resolve(query))
    }
}
