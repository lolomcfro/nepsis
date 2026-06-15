package com.sober.browser

import android.net.Uri

object UrlClassifier {
    fun isHttpOrHttps(uri: Uri?): Boolean {
        val scheme = uri?.scheme?.lowercase() ?: return false
        return scheme == "http" || scheme == "https"
    }

    fun isInternalNoop(uri: Uri?): Boolean {
        val scheme = uri?.scheme?.lowercase() ?: return false
        return scheme == "about" || scheme == "javascript" || scheme == "data"
    }
}
