package com.sober.admin

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Test
import org.w3c.dom.Element
import java.io.File
import javax.xml.parsers.DocumentBuilderFactory

/**
 * CommandReceiver runs as the Device Owner, so whoever can reach it can clear every restriction
 * and Device Owner itself. Exported with no permission, that was any app on the phone. These
 * tests pin the manifest so the guard cannot be dropped by accident.
 *
 * Reads the source manifest rather than the merged one: Gradle runs unit tests from the module
 * directory, and the source is where someone would delete the attribute.
 */
class CommandReceiverPermissionTest {
    private val androidNs = "http://schemas.android.com/apk/res/android"

    private fun commandReceiver(): Element {
        val factory = DocumentBuilderFactory.newInstance().apply { isNamespaceAware = true }
        val doc = factory.newDocumentBuilder().parse(File("src/main/AndroidManifest.xml"))
        val receivers = doc.getElementsByTagName("receiver")
        for (i in 0 until receivers.length) {
            val el = receivers.item(i) as Element
            if (el.getAttributeNS(androidNs, "name") == ".CommandReceiver") return el
        }
        throw AssertionError("CommandReceiver not found in AndroidManifest.xml")
    }

    @Test
    fun `command receiver accepts only senders holding INSTALL_PACKAGES`() {
        val receiver = commandReceiver()
        assertNotNull(receiver)
        assertEquals(
            "CommandReceiver must require INSTALL_PACKAGES: adb holds it, and unlike DUMP it cannot be pm-granted to an app",
            "android.permission.INSTALL_PACKAGES",
            receiver.getAttributeNS(androidNs, "permission"),
        )
    }
}
