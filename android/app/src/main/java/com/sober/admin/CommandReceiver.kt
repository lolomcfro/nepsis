package com.sober.admin

import android.app.admin.DevicePolicyManager
import android.content.BroadcastReceiver
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import java.io.File

class CommandReceiver : BroadcastReceiver() {
    private fun escapeJson(s: String): String = "\"" + s.replace("\\", "\\\\").replace("\"", "\\\"") + "\""

    /**
     * Where this app and the desktop hand files to each other.
     *
     * `am broadcast` always prints `result=0` and resultData only carries scalars, so every
     * command that returns a collection writes it to a file the desktop reads back over ADB.
     * That file has to live somewhere `adb shell` can reach without `run-as` — `run-as` only
     * works on a debuggable build, and shipping a debuggable release meant anything this app
     * wrote was readable by anyone with USB access.
     *
     * The app's external files directory is reachable by the shell user on every supported API
     * level and needs no storage permission. Callers delete their file once read.
     *
     * The cacheDir fallback is for the case where external storage is unavailable, which does
     * not happen on a device with emulated storage. It keeps the failure a readable timeout on
     * the desktop rather than an exception that skips goAsync().finish().
     */
    private fun exchangeFile(
        context: Context,
        name: String,
    ): File = File(context.getExternalFilesDir(null) ?: context.cacheDir, name)

    override fun onReceive(
        context: Context,
        intent: Intent,
    ) {
        val dpm = context.getSystemService(Context.DEVICE_POLICY_SERVICE) as DevicePolicyManager
        val admin = ComponentName(context, AdminReceiver::class.java)
        val policyManager = PolicyManager(context, dpm, admin)

        when (intent.action) {
            "com.sober.HIDE_APP" -> {
                val pkg = intent.getStringExtra("package") ?: return
                policyManager.hideApp(pkg)
            }
            "com.sober.SHOW_APP" -> {
                val pkg = intent.getStringExtra("package") ?: return
                policyManager.showApp(pkg)
            }
            "com.sober.SUSPEND_APP" -> {
                val pkg = intent.getStringExtra("package") ?: return
                policyManager.suspendApp(pkg)
            }
            "com.sober.UNSUSPEND_APP" -> {
                val pkg = intent.getStringExtra("package") ?: return
                policyManager.unsuspendApp(pkg)
            }
            "com.sober.ALLOW_INSTALLS" -> {
                policyManager.allowInstalls()
            }
            "com.sober.BLOCK_INSTALLS" -> {
                policyManager.blockInstalls()
            }
            "com.sober.GET_INSTALLS_BLOCKED" -> {
                resultData = policyManager.isInstallsBlocked().toString()
            }
            "com.sober.APPLY_RESTRICTIONS" -> {
                policyManager.applyRestrictions()
            }
            "com.sober.CLEAR_RESTRICTIONS" -> {
                policyManager.clearRestrictions()
            }
            "com.sober.SET_GIF_BLOCK" -> {
                // goAsync because disabling restores the user's Private DNS provider, and
                // applying a host makes Android validate it — a lookup plus a TLS connect to
                // port 853. On a phone with no route that blocks for the probe's timeout,
                // which on the main thread is an ANR and a desktop call that appears to hang.
                // goAsync still keeps the ordered broadcast open until finish(), so `am
                // broadcast` waits and the desktop's read-back afterwards stays correct.
                val enabled = intent.getBooleanExtra("enabled", false)
                val result = goAsync()
                Thread {
                    try {
                        if (enabled) {
                            policyManager.enableGifBlock()
                        } else {
                            policyManager.disableGifBlock()
                        }
                    } finally {
                        result.finish()
                    }
                }.start()
            }
            "com.sober.GET_GIF_BLOCK" -> {
                resultData = policyManager.isGifBlockEnabled().toString()
            }
            "com.sober.GET_PRIVATE_DNS_BYPASS" -> {
                // Catches up on a lock that was skipped while a provider was still pinned.
                policyManager.lockPrivateDns()
                resultData = policyManager.isPrivateDnsBypassing().toString()
            }
            "com.sober.ADD_BLOCKED_DOMAIN" -> {
                val domain = intent.getStringExtra("domain") ?: return
                BlocklistStore(context).add(domain)
            }
            "com.sober.REMOVE_BLOCKED_DOMAIN" -> {
                val domain = intent.getStringExtra("domain") ?: return
                BlocklistStore(context).remove(domain)
            }
            "com.sober.GET_BLOCKED_DOMAINS" -> {
                // A collection, not a scalar, so it goes back via a file like LIST_APPS rather
                // than resultData.
                val result = goAsync()
                Thread {
                    val outFile = exchangeFile(context, "sober_blocked_domains.json")
                    try {
                        val json =
                            BlocklistStore(context).getDomains().sorted()
                                .joinToString(",", "[", "]") { escapeJson(it) }
                        outFile.writeText(json)
                    } catch (e: Exception) {
                        outFile.writeText("""{"error":${escapeJson(e.toString())}}""")
                    } finally {
                        result.finish()
                    }
                }.start()
            }
            "com.sober.CLEAR_DEVICE_OWNER" -> {
                // goAsync() is required — without it the process is eligible for reclamation
                // before clearDeviceOwnerApp() executes on Android 8+ (API 26, this app's minSdk).
                // No result file is written: the desktop confirms success by polling
                // `dpm list-owners` until com.sober.admin no longer appears (10s deadline).
                val result = goAsync()
                Thread {
                    try {
                        dpm.clearDeviceOwnerApp(context.packageName)
                    } finally {
                        result.finish()
                    }
                }.start()
            }
            "com.sober.LIST_APPS" -> {
                val result = goAsync()
                Thread {
                    val outFile = exchangeFile(context, "sober_apps.json")
                    try {
                        val lister = AppLister(context)
                        val json =
                            lister.listAppsAsJson { pkg ->
                                policyManager.isHidden(pkg) || policyManager.isSuspended(pkg)
                            }
                        outFile.writeText(json)
                    } catch (e: Exception) {
                        outFile.writeText("""{"error":${escapeJson(e.toString())}}""")
                    } finally {
                        result.finish()
                    }
                }.start()
            }
            Intent.ACTION_MY_PACKAGE_REPLACED -> {
                // The desktop updates this app with `adb install -r`, which is the only moment an
                // already-configured phone runs new code without re-running setup. Re-assert the
                // user lockdown here so a restriction added in a later version actually reaches
                // those phones. Restrictions only — never anything destructive.
                //
                // Guarded because after a reset the app may still be installed without Device
                // Owner, and addUserRestriction would throw SecurityException.
                if (dpm.isDeviceOwnerApp(context.packageName)) {
                    try {
                        policyManager.applyUserLockdown()
                    } catch (e: Exception) {
                        android.util.Log.e("SoberPolicy", "applyUserLockdown after update failed: $e")
                    }
                    try {
                        policyManager.reassertPrivateDnsLock()
                    } catch (e: Exception) {
                        android.util.Log.e("SoberPolicy", "reassertPrivateDnsLock after update failed: $e")
                    }
                }
            }
            "android.intent.action.PACKAGE_REPLACED" -> {
                // No-op: stateless design means we cannot know which apps should be hidden.
                // If a background update resets a hidden app's visibility, the user
                // will see it reappear and can re-hide it from the Sober desktop app.
            }
        }
    }
}
