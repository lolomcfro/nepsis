package com.sober.browser

import android.app.Activity
import android.content.Intent
import android.graphics.Color
import android.os.Bundle
import android.view.View
import android.view.ViewGroup
import android.view.WindowManager
import android.webkit.CookieManager
import android.webkit.WebResourceRequest
import android.webkit.WebSettings
import android.webkit.WebView
import android.webkit.WebViewClient

class AuthActivity : Activity() {
    private lateinit var webView: WebView

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)

        window.setFlags(
            WindowManager.LayoutParams.FLAG_SECURE,
            WindowManager.LayoutParams.FLAG_SECURE,
        )
        window.decorView.setBackgroundColor(Color.WHITE)

        webView =
            WebView(this).apply {
                layoutParams =
                    ViewGroup.LayoutParams(
                        ViewGroup.LayoutParams.MATCH_PARENT,
                        ViewGroup.LayoutParams.MATCH_PARENT,
                    )
                isLongClickable = false
                setOnLongClickListener { true }
                importantForAutofill = View.IMPORTANT_FOR_AUTOFILL_NO_EXCLUDE_DESCENDANTS
            }
        setContentView(webView)

        CookieManager.getInstance().setAcceptCookie(true)
        CookieManager.getInstance().setAcceptThirdPartyCookies(webView, true)

        webView.settings.apply {
            javaScriptEnabled = true
            domStorageEnabled = true
            databaseEnabled = true
            cacheMode = WebSettings.LOAD_DEFAULT
            mixedContentMode = WebSettings.MIXED_CONTENT_COMPATIBILITY_MODE
            allowFileAccess = false
            allowContentAccess = false
            saveFormData = false
            @Suppress("DEPRECATION")
            savePassword = false
            userAgentString = CHROME_UA
        }

        webView.webViewClient =
            object : WebViewClient() {
                override fun shouldOverrideUrlLoading(
                    view: WebView,
                    request: WebResourceRequest,
                ): Boolean {
                    val uri = request.url
                    if (UrlClassifier.isHttpOrHttps(uri)) return false
                    if (UrlClassifier.isInternalNoop(uri)) return true

                    return try {
                        val out =
                            Intent(Intent.ACTION_VIEW, uri).apply {
                                addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
                            }
                        CookieManager.getInstance().flush()
                        startActivity(out)
                        finishAndRemoveTask()
                        true
                    } catch (e: Exception) {
                        finishAndRemoveTask()
                        true
                    }
                }
            }

        loadFromIntent(intent)
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        loadFromIntent(intent)
    }

    private fun loadFromIntent(incoming: Intent?) {
        val uri = incoming?.data
        if (uri != null && UrlClassifier.isHttpOrHttps(uri)) {
            webView.loadUrl(uri.toString())
        } else {
            finishAndRemoveTask()
        }
    }

    override fun onPause() {
        super.onPause()
        CookieManager.getInstance().flush()
    }

    override fun onDestroy() {
        webView.stopLoading()
        webView.destroy()
        super.onDestroy()
    }

    @Deprecated("onBackPressed is deprecated in API 33 but retained here for API 26 compatibility.")
    override fun onBackPressed() {
        finishAndRemoveTask()
    }

    companion object {
        // Keep this string up to date with current stable Chrome on Android.
        // UA spoof prevents Google's "DisallowedUserAgent" check from blocking sign-in.
        private const val CHROME_UA =
            "Mozilla/5.0 (Linux; Android 14; Pixel 8) " +
                "AppleWebKit/537.36 (KHTML, like Gecko) " +
                "Chrome/126.0.6478.71 Mobile Safari/537.36"
    }
}
