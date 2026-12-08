package main

import "embed"

//go:embed all:frontend/dist
var assets embed.FS

//go:embed assets/adb/linux/adb
var adbLinux []byte

//go:embed assets/adb/darwin/adb
var adbDarwin []byte

//go:embed assets/adb/windows/adb.exe
var adbWindows []byte

// adb.exe will not start without these next to it; they ship together in the
// same platform-tools release and must be updated with it.
//
//go:embed assets/adb/windows/AdbWinApi.dll
var adbWinAPI []byte

//go:embed assets/adb/windows/AdbWinUsbApi.dll
var adbWinUsbAPI []byte

//go:embed assets/sober-admin.apk
var soberAdminAPK []byte

// BundledAdminVersion is the versionCode of the embedded sober-admin.apk.
// Bump this whenever assets/sober-admin.apk is replaced.
const BundledAdminVersion = 13
