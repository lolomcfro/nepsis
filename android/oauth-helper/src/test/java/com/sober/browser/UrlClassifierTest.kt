package com.sober.browser

import android.net.Uri
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner

@RunWith(RobolectricTestRunner::class)
class UrlClassifierTest {
    @Test
    fun httpsIsHttpOrHttps() {
        assertTrue(UrlClassifier.isHttpOrHttps(Uri.parse("https://accounts.google.com/o/oauth2/auth?x=1")))
    }

    @Test
    fun httpIsHttpOrHttps() {
        assertTrue(UrlClassifier.isHttpOrHttps(Uri.parse("http://example.com")))
    }

    @Test
    fun mixedCaseSchemeStillHttp() {
        assertTrue(UrlClassifier.isHttpOrHttps(Uri.parse("HTTPS://example.com")))
    }

    @Test
    fun customSchemeIsNotHttp() {
        assertFalse(UrlClassifier.isHttpOrHttps(Uri.parse("com.macrofactor://oauth-callback?code=abc")))
    }

    @Test
    fun intentSchemeIsNotHttp() {
        assertFalse(UrlClassifier.isHttpOrHttps(Uri.parse("intent://scan/#Intent;scheme=zxing;end")))
    }

    @Test
    fun javascriptSchemeIsNotHttp() {
        assertFalse(UrlClassifier.isHttpOrHttps(Uri.parse("javascript:void(0)")))
    }

    @Test
    fun aboutBlankIsNotHttp() {
        assertFalse(UrlClassifier.isHttpOrHttps(Uri.parse("about:blank")))
    }

    @Test
    fun nullUriIsNotHttp() {
        assertFalse(UrlClassifier.isHttpOrHttps(null))
    }

    @Test
    fun aboutBlankIsInternalNoop() {
        assertTrue(UrlClassifier.isInternalNoop(Uri.parse("about:blank")))
    }

    @Test
    fun javascriptIsInternalNoop() {
        assertTrue(UrlClassifier.isInternalNoop(Uri.parse("javascript:alert(1)")))
    }

    @Test
    fun dataIsInternalNoop() {
        assertTrue(UrlClassifier.isInternalNoop(Uri.parse("data:text/plain;base64,SGk=")))
    }

    @Test
    fun customSchemeIsNotInternalNoop() {
        assertFalse(UrlClassifier.isInternalNoop(Uri.parse("com.macrofactor://callback")))
    }

    @Test
    fun httpsIsNotInternalNoop() {
        assertFalse(UrlClassifier.isInternalNoop(Uri.parse("https://accounts.google.com/")))
    }
}
