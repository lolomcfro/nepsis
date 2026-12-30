package main

import (
	"archive/zip"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/sober/desktop/adb"
	"github.com/sober/desktop/config"
	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// App holds all Wails-bound methods. One instance per application lifetime.
type App struct {
	ctx        context.Context
	runner     *adb.Runner
	commands   *adb.Commands  // setup/teardown operations only
	appManager adb.AppManager // hide/show/list/uninstall (mode-agnostic)
	poller     *adb.Poller

	connected bool
	serial    string

	// adbMu guards the adb health fields, written from the startup goroutine and the
	// poller and read by the bound getter on the Wails call thread.
	adbMu sync.Mutex
	// Whether adb itself is usable, as opposed to whether a phone is plugged into it.
	// Both look like "not connected" to the user, so they are tracked apart.
	adbReady bool
	adbError string

	// installMu serialises the lift/restore window around installs — see
	// withInstallsAllowed. It also guards installBlockOwed, which two bound methods on
	// separate goroutines would otherwise read and write concurrently.
	installMu sync.Mutex
	// Set when an install lifted DISALLOW_INSTALL_APPS and could not put it back, so the
	// next install restores it before doing anything else. In memory only, and cleared
	// when the phone changes: a debt belongs to the device that incurred it, and settling
	// it against a different phone would restrict one the user never asked to restrict.
	installBlockOwed bool
}

// NewApp creates a new App instance.
func NewApp() *App {
	return &App{}
}

// startup is called when the Wails app starts.
func (a *App) startup(ctx context.Context) {
	a.ctx = ctx

	// Inject the platform-appropriate ADB binary
	switch runtime.GOOS {
	case "linux":
		adb.SetBinary(adbLinux)
	case "darwin":
		adb.SetBinary(adbDarwin)
	case "windows":
		adb.SetBinary(adbWindows)
		adb.SetCompanions(map[string][]byte{
			"AdbWinApi.dll":    adbWinAPI,
			"AdbWinUsbApi.dll": adbWinUsbAPI,
		})
	default:
		a.setAdbStatus(false, fmt.Sprintf("Nepsis does not bundle adb for %s.", runtime.GOOS))
		return
	}

	runner, err := adb.NewAutoRunner()
	if err != nil {
		a.setAdbStatus(false, fmt.Sprintf("Could not find or unpack adb: %v", err))
		return
	}
	a.runner = runner
	a.commands = adb.NewCommands(runner)
	a.appManager = a.commands

	a.poller = adb.NewPoller(runner, 2*time.Second, a.onConnectionChange)
	a.poller.OnHealth = func(ok bool, err error) {
		if ok {
			a.setAdbStatus(true, "")
			return
		}
		// Do not overwrite a message that is already up. The bring-up failure names the
		// real cause ("address in use") and says the obvious remedy was already tried;
		// this one can only report that a poll failed. Since the first poll after a failed
		// bring-up almost always fails too, overwriting would replace the diagnostic with
		// a generic restatement about two seconds later, every time.
		a.adbMu.Lock()
		wasReady, existing := a.adbReady, a.adbError
		a.adbMu.Unlock()
		if !wasReady && existing != "" {
			return
		}
		a.setAdbStatus(false, fmt.Sprintf("Lost contact with adb: %v", err))
	}

	// Bring the server up off the main thread. OnStartup runs before the window is shown,
	// and a wedged adb takes the full serverStartTimeout to fail — blocking here would
	// hold the whole UI hostage to it.
	go func() {
		if err := a.runner.EnsureServer(); err != nil {
			a.setAdbStatus(false, fmt.Sprintf("Could not start the adb server: %v", err))
		} else {
			a.setAdbStatus(true, "")
		}
		// Poll either way. The server can still come up later — the user frees port 5037,
		// or any adb command forks a fresh daemon — and polling is how we would find out.
		a.poller.Start()
	}()
}

func (a *App) onConnectionChange(connected bool, serial string) {
	a.connected = connected
	a.serial = serial
	a.forgetInstallBlockDebt()
	wailsruntime.EventsEmit(a.ctx, "connection:change", map[string]interface{}{
		"connected": connected,
		"serial":    serial,
	})
	if connected {
		go a.maybeUpdateAdmin()
	}
}

// forgetInstallBlockDebt drops any owed re-block, because it belonged to the phone that
// just went away. Carrying it over would apply DISALLOW_INSTALL_APPS to whatever is
// plugged in next, which may never have been restricted at all.
//
// Separate from onConnectionChange only so it can be tested — that emits Wails events and
// needs a live context.
func (a *App) forgetInstallBlockDebt() {
	a.installMu.Lock()
	defer a.installMu.Unlock()
	a.installBlockOwed = false
}

// setAdbStatus records whether adb itself is usable and pushes the change to the
// frontend. Nothing is emitted when the state has not actually changed, so the poller can
// call it on every tick.
//
// The event alone is not enough: startup finishes before the window has mounted its
// listeners, so an early failure would be emitted into the void. GetAdbStatus is the
// matching pull, which the frontend reads on mount.
func (a *App) setAdbStatus(ready bool, message string) {
	a.adbMu.Lock()
	changed := a.adbReady != ready || a.adbError != message
	a.adbReady = ready
	a.adbError = message
	a.adbMu.Unlock()

	if !changed || a.ctx == nil {
		return
	}
	wailsruntime.EventsEmit(a.ctx, "adb:status", map[string]interface{}{
		"ready": ready,
		"error": message,
	})
}

// GetAdbStatus reports whether adb itself started. ready=false means no phone can be
// detected at all — a different problem from a phone simply not being plugged in, and the
// one the status bar cannot express on its own.
func (a *App) GetAdbStatus() map[string]interface{} {
	a.adbMu.Lock()
	defer a.adbMu.Unlock()
	return map[string]interface{}{
		"ready": a.adbReady,
		"error": a.adbError,
	}
}

// RetryAdbServer re-runs the bring-up so the user can recover in place — free port 5037,
// plug the cable in — without restarting Nepsis.
func (a *App) RetryAdbServer() error {
	if a.runner == nil {
		return fmt.Errorf("adb is not available on this system")
	}
	if err := a.runner.EnsureServer(); err != nil {
		a.setAdbStatus(false, fmt.Sprintf("Could not start the adb server: %v", err))
		return fmt.Errorf("could not start the adb server: %w", err)
	}
	a.setAdbStatus(true, "")
	return nil
}

func (a *App) maybeUpdateAdmin() {
	installed, err := a.commands.GetInstalledAdminVersionCode()
	if err != nil || installed == 0 || installed >= BundledAdminVersion {
		return // error, not installed, or up to date
	}
	wailsruntime.EventsEmit(a.ctx, "admin:version-mismatch", map[string]interface{}{
		"installedVersion": installed,
		"bundledVersion":   BundledAdminVersion,
	})
}

// withInstallsAllowed runs an install, lifting DISALLOW_INSTALL_APPS around it when the
// phone has that restriction set, and putting it back afterwards.
//
// Setup applies the restriction to every phone, and it refuses `adb install` as well as
// Play Store installs — "SecurityException: User restriction prevents installing".
// Without this, every install path fails on every phone Nepsis has configured, including
// the admin update, which is the only channel a user has for receiving a fix.
//
// Serialised: Wails runs each bound method on its own goroutine, so a sideload and an
// admin update can otherwise interleave — one call's restore would re-apply the
// restriction while the other's install is still in flight, failing it with the very
// error this exists to prevent.
//
// Named return so the deferred restore can report its own failure: leaving a phone able to
// install apps is worse than a failed install, and it must not pass silently.
func (a *App) withInstallsAllowed(install func() error) (err error) {
	a.installMu.Lock()
	defer a.installMu.Unlock()

	// A previous attempt may have lifted the block and failed to put it back. Settle that
	// first, or this attempt would find the phone unblocked, install cleanly, report
	// success, and leave the restriction off for good with nothing left to signal it.
	if a.installBlockOwed {
		if rerr := a.restoreInstallBlock(); rerr != nil {
			return rerr
		}
	}

	// If the restriction cannot be read, just try the install and let it report whatever
	// the phone says. Guessing at the state is what this whole area keeps getting wrong.
	blocked, readErr := a.commands.GetInstallsBlocked()
	if readErr != nil || !blocked {
		return install()
	}

	if aerr := a.commands.AllowInstalls(); aerr != nil {
		return fmt.Errorf("the install block could not be lifted: %w", aerr)
	}
	a.installBlockOwed = true
	defer func() {
		if rerr := a.restoreInstallBlock(); rerr != nil {
			if err != nil {
				err = fmt.Errorf("%w (and afterwards: %v)", err, rerr)
			} else {
				err = rerr
			}
		}
	}()
	return install()
}

// restoreInstallBlock re-applies DISALLOW_INSTALL_APPS and confirms it actually took.
//
// The confirmation is the point: `am broadcast` prints result=0 whatever the receiver did,
// so BlockInstalls returning nil only means adb ran, not that the phone re-blocked. If
// PolicyManager.blockInstalls() throws — Device Owner cleared, or the receiver killed by the
// `install -r` replace — the transport still looks like success. GET_INSTALLS_BLOCKED reads
// the restriction back through ordered-broadcast result data, so it reports the real state.
//
// installBlockOwed stays set unless the phone confirms it is blocked, including when the
// read itself fails. Assuming the safe answer is what produced this bug in the first place.
func (a *App) restoreInstallBlock() error {
	if err := a.commands.BlockInstalls(); err != nil {
		return fmt.Errorf("installs could not be re-blocked on the phone — apps can be installed "+
			"until this is fixed: %w", err)
	}
	blocked, err := a.commands.GetInstallsBlocked()
	if err != nil {
		return fmt.Errorf("installs were re-blocked but the phone would not confirm it — check the "+
			"Apps tab and re-block if needed: %w", err)
	}
	if !blocked {
		return fmt.Errorf("the phone did not re-apply the install block — apps can be installed until " +
			"this is fixed from the Apps tab")
	}
	a.installBlockOwed = false
	return nil
}

// UpdateAdmin installs the bundled SoberAdmin APK onto the connected phone.
func (a *App) UpdateAdmin() error {
	if !a.connected {
		return fmt.Errorf("no phone connected")
	}
	tmp, err := os.CreateTemp("", "sober-admin-*.apk")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(soberAdminAPK); err != nil {
		tmp.Close()
		return err
	}
	tmp.Close()
	return a.withInstallsAllowed(func() error { return a.commands.InstallAPK(tmp.Name()) })
}

// --- Wails-bound methods (called from frontend) ---

// GetConnectionStatus returns the current connection state.
func (a *App) GetConnectionStatus() map[string]interface{} {
	return map[string]interface{}{
		"connected": a.connected,
		"serial":    a.serial,
	}
}

// IsDeviceOwnerInstalled checks whether SoberAdmin is the Device Owner.
func (a *App) IsDeviceOwnerInstalled() bool {
	if !a.connected {
		return false
	}
	return a.commands.IsDeviceOwnerInstalled()
}

// GetApps returns the live app list from the phone.
func (a *App) GetApps() ([]adb.App, error) {
	if !a.connected {
		return nil, fmt.Errorf("no phone connected")
	}
	return a.appManager.ListApps()
}

// HideApp hides the given package.
func (a *App) HideApp(pkg string) error {
	if !a.connected {
		return fmt.Errorf("no phone connected")
	}
	return a.appManager.HideApp(pkg)
}

// ShowApp makes the given package visible.
func (a *App) ShowApp(pkg string) error {
	if !a.connected {
		return fmt.Errorf("no phone connected")
	}
	return a.appManager.ShowApp(pkg)
}

// SuspendApp suspends the given package, blocking its UI while keeping its
// background services (e.g. Play Integrity) alive. Used for app stores instead
// of HideApp, which disables all of the package's components.
func (a *App) SuspendApp(pkg string) error {
	if !a.connected {
		return fmt.Errorf("no phone connected")
	}
	return a.appManager.SuspendApp(pkg)
}

// UnsuspendApp restores a previously suspended package to normal operation.
func (a *App) UnsuspendApp(pkg string) error {
	if !a.connected {
		return fmt.Errorf("no phone connected")
	}
	return a.appManager.UnsuspendApp(pkg)
}

// AllowInstalls lifts the device-wide restriction blocking app installs,
// letting the user install apps again (e.g. via Play Store).
//
// Note: this intentionally does NOT hide/show or suspend the store apps
// themselves. Fully hiding Play Store (setApplicationHidden) disables its
// components, which breaks Play Integrity / Firebase App Check for other
// apps (e.g. MacroFactor) that verify their install via Play Store's backend.
// And Android refuses to suspend Play Store at all (it's the OS package
// verifier — setPackagesSuspended is a no-op on it, confirmed on-device).
// So the only lever that both blocks installs and keeps those apps working
// is the DISALLOW_INSTALL_APPS restriction: Play Store stays visible and
// running but shows its own admin-blocked screen when the user tries to
// install.
func (a *App) AllowInstalls() error {
	if !a.connected {
		return fmt.Errorf("no phone connected")
	}
	return a.commands.AllowInstalls()
}

// BlockInstalls re-applies the device-wide restriction blocking app installs.
// See AllowInstalls for why this only toggles the restriction and does not
// hide or suspend the store apps.
func (a *App) BlockInstalls() error {
	if !a.connected {
		return fmt.Errorf("no phone connected")
	}
	return a.commands.BlockInstalls()
}

// GetInstallsBlocked reports whether the device-wide install restriction is
// currently active.
func (a *App) GetInstallsBlocked() (bool, error) {
	if !a.connected {
		return false, fmt.Errorf("no phone connected")
	}
	return a.commands.GetInstallsBlocked()
}

// UninstallApp uninstalls the given package.
func (a *App) UninstallApp(pkg string) error {
	if !a.connected {
		return fmt.Errorf("no phone connected")
	}
	return a.appManager.UninstallApp(pkg)
}

// AddBlockedDomain adds a site to the phone's block list. The argument is whatever the user
// typed — a bare domain or a pasted URL — and is normalized here, so the error returned on bad
// input is safe to show in the UI.
func (a *App) AddBlockedDomain(input string) (string, error) {
	if !a.connected {
		return "", fmt.Errorf("no phone connected")
	}
	domain, err := adb.NormalizeDomain(input)
	if err != nil {
		return "", err
	}
	if err := a.commands.AddBlockedDomain(domain); err != nil {
		return "", err
	}
	return domain, nil
}

// RemoveBlockedDomain removes a user-added site from the phone's block list.
func (a *App) RemoveBlockedDomain(domain string) error {
	if !a.connected {
		return fmt.Errorf("no phone connected")
	}
	return a.commands.RemoveBlockedDomain(domain)
}

// GetBlockedDomains returns the sites the user has added to the phone's block list. The
// always-on built-ins are reported separately by GetBuiltinBlockedDomains.
func (a *App) GetBlockedDomains() ([]string, error) {
	if !a.connected {
		return nil, fmt.Errorf("no phone connected")
	}
	return a.commands.GetBlockedDomains()
}

// GetBuiltinBlockedDomains returns the GIF-provider hosts the filter always blocks. These are
// compiled into the APK, so this needs no phone connection.
func (a *App) GetBuiltinBlockedDomains() []string {
	return adb.BuiltinBlockedDomains
}

// SetGifBlock enables or disables the on-device DNS-sinkhole VPN filter that blocks
// GIF-provider hosts (giphy/tenor) inside messaging apps.
func (a *App) SetGifBlock(enabled bool) error {
	if !a.connected {
		return fmt.Errorf("no phone connected")
	}
	return a.commands.SetGifBlock(enabled)
}

// GetGifBlockEnabled reports whether the GIF filter is currently active on the phone.
func (a *App) GetGifBlockEnabled() (bool, error) {
	if !a.connected {
		return false, fmt.Errorf("no phone connected")
	}
	return a.commands.GetGifBlockEnabled()
}

// GetPrivateDnsBypassing reports whether a Private DNS provider is defeating the site filter
// because SoberAdmin could not clear it (normally Android 9 only — see the adb method).
func (a *App) GetPrivateDnsBypassing() (bool, error) {
	if !a.connected {
		return false, fmt.Errorf("no phone connected")
	}
	return a.commands.GetPrivateDnsBypassing()
}

// GetDeviceInfo returns the human-readable device model and Android OS version.
func (a *App) GetDeviceInfo() map[string]interface{} {
	model, androidVersion := "", ""
	if a.connected && a.commands != nil {
		model, androidVersion = a.commands.GetDeviceInfo()
	}
	return map[string]interface{}{
		"model":          model,
		"androidVersion": androidVersion,
	}
}

// GetKnownStores returns the list of known app store package names.
func (a *App) GetKnownStores() []string {
	return adb.GetKnownStoreList()
}

// OpenFileDialog opens a native file picker and returns the selected path.
func (a *App) OpenFileDialog() (string, error) {
	return wailsruntime.OpenFileDialog(a.ctx, wailsruntime.OpenDialogOptions{
		Filters: []wailsruntime.FileFilter{
			{DisplayName: "App Packages", Pattern: "*.apk;*.apkm;*.xapk;*.apks"},
		},
	})
}

// extractAPKsFromZip extracts all *.apk entries from a ZIP archive to a temp
// directory. Returns the extracted paths and a cleanup func. Returns an error
// if the archive contains no APK entries.
func extractAPKsFromZip(zipPath string) (paths []string, cleanup func(), err error) {
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return nil, func() {}, fmt.Errorf("open bundle: %w", err)
	}
	defer r.Close()

	dir, err := os.MkdirTemp("", "sober-apkbundle-*")
	if err != nil {
		return nil, func() {}, fmt.Errorf("create temp dir: %w", err)
	}
	cleanup = func() { os.RemoveAll(dir) }

	for _, f := range r.File {
		if !strings.HasSuffix(strings.ToLower(f.Name), ".apk") {
			continue
		}
		dest := filepath.Join(dir, filepath.Base(f.Name))
		rc, err := f.Open()
		if err != nil {
			cleanup()
			return nil, func() {}, fmt.Errorf("open entry %s: %w", f.Name, err)
		}
		out, err := os.Create(dest)
		if err != nil {
			rc.Close()
			cleanup()
			return nil, func() {}, fmt.Errorf("create %s: %w", dest, err)
		}
		_, err = io.Copy(out, rc)
		rc.Close()
		out.Close()
		if err != nil {
			cleanup()
			return nil, func() {}, fmt.Errorf("extract %s: %w", f.Name, err)
		}
		paths = append(paths, dest)
	}

	if len(paths) == 0 {
		cleanup()
		return nil, func() {}, fmt.Errorf("bundle contains no APK files")
	}
	return paths, cleanup, nil
}

// InstallAPK installs an APK or split bundle from the given local path.
//
// Bracketed like the admin update: this tab exists to put an app onto a locked-down phone,
// which is precisely the phone whose DISALLOW_INSTALL_APPS refuses `adb install`.
func (a *App) InstallAPK(path string) error {
	if !a.connected {
		return fmt.Errorf("no phone connected")
	}
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".apkm", ".xapk", ".apks":
		paths, cleanup, err := extractAPKsFromZip(path)
		defer cleanup()
		if err != nil {
			return err
		}
		return a.withInstallsAllowed(func() error { return a.commands.InstallSplitAPKs(paths) })
	default:
		return a.withInstallsAllowed(func() error { return a.commands.InstallAPK(path) })
	}
}

// RunInstall installs SoberAdmin, sets Device Owner, and applies restrictions.
// This is the automated install phase of the setup wizard.
func (a *App) RunInstall() error {
	if !a.connected {
		return fmt.Errorf("no phone connected")
	}
	tmp, err := os.CreateTemp("", "sober-admin-*.apk")
	if err != nil {
		return fmt.Errorf("create temp APK: %w", err)
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(soberAdminAPK); err != nil {
		tmp.Close()
		return fmt.Errorf("write APK: %w", err)
	}
	tmp.Close()
	// Setup is re-runnable, and on a phone that still has restrictions from a previous run
	// this install is refused exactly as the admin update was. Lift the block first — but
	// deliberately not via withInstallsAllowed, because its restore step must not be able
	// to abort setup: failing between here and SetDeviceOwner would leave the phone with
	// the admin installed and no Device Owner, reported as an install failure. Nothing
	// needs restoring anyway, since ApplyRestrictions below re-applies the block.
	//
	// The error is ignored on purpose: on a phone with no admin yet there is no receiver
	// to answer, which is the normal first-run case rather than a problem.
	_ = a.commands.AllowInstalls()
	if err := a.commands.InstallAPK(tmp.Name()); err != nil {
		return fmt.Errorf("install SoberAdmin: %w", err)
	}
	if err := a.commands.SetDeviceOwner(); err != nil {
		return fmt.Errorf("set device owner: %w", err)
	}
	if err := a.commands.ApplyRestrictions(); err != nil {
		return fmt.Errorf("apply restrictions: %w", err)
	}
	cfg, _ := config.Load()
	cfg.SetupMode = "device_owner"
	_ = config.Save(cfg)
	return nil
}

// GetGoogleAccountCount returns how many Google accounts are on the device.
func (a *App) GetGoogleAccountCount() (int, error) {
	if !a.connected {
		return 0, fmt.Errorf("no phone connected")
	}
	return a.commands.CountGoogleAccounts()
}

// OpenAccountSettings opens the Android Accounts settings screen on the phone.
func (a *App) OpenAccountSettings() error {
	if !a.connected {
		return fmt.Errorf("no phone connected")
	}
	return a.commands.OpenAccountSettings()
}

// RunReset shows all hidden apps, lifts the install restriction, turns the site filter off,
// and removes Device Owner — in that order, because every undo except the last one needs
// Device Owner still to be in place.
// Must be called before the phone is disconnected.
func (a *App) RunReset() error {
	if !a.connected {
		return fmt.Errorf("no phone connected")
	}
	// Step 1: Show all hidden apps (must happen before Device Owner is removed)
	wailsruntime.EventsEmit(a.ctx, "reset:step", map[string]interface{}{"step": "unhide", "status": "running"})
	apps, err := a.appManager.ListApps()
	if err != nil {
		return fmt.Errorf("list apps for reset: %w", err)
	}
	for _, app := range apps {
		if app.Hidden {
			// Hidden may mean setApplicationHidden or setPackagesSuspended (store
			// apps use suspend). Call both restores unconditionally — each is a
			// no-op if that particular mechanism was never applied to this app.
			if err := a.appManager.ShowApp(app.Package); err != nil {
				return fmt.Errorf("show %s: %w", app.Package, err)
			}
			if err := a.appManager.UnsuspendApp(app.Package); err != nil {
				return fmt.Errorf("unsuspend %s: %w", app.Package, err)
			}
		}
	}
	// Both restrictions setup applied must be lifted while Device Owner is still active —
	// once it's cleared, the app has no privileged caller left to call clearUserRestriction,
	// and they would be permanently stuck with no supported way to undo them.
	//
	// ClearRestrictions, not AllowInstalls: setup applies DISALLOW_INSTALL_UNKNOWN_SOURCES as
	// well as DISALLOW_INSTALL_APPS, and AllowInstalls only clears the latter, which used to
	// leave sideloading blocked forever on a phone the user believed was restored.
	if err := a.commands.ClearRestrictions(); err != nil {
		return fmt.Errorf("clear restrictions: %w", err)
	}
	wailsruntime.EventsEmit(a.ctx, "reset:step", map[string]interface{}{"step": "unhide", "status": "done"})
	// Step 2: Take down the site filter, for exactly the same reason as the restriction
	// above. Disabling it calls setAlwaysOnVpnPackage, which only a Device Owner may do,
	// so clearing Device Owner first strands the phone with SoberAdmin pinned as an
	// always-on VPN and no privileged caller left to unpin it — leaving the user to
	// uninstall the app on the phone to get their DNS back.
	//
	// Sent without checking first whether the filter is on: clearing an always-on package
	// that was never set is a no-op, so a pre-check would only add a way to fail. The
	// check that matters comes after, on the state the phone actually ends up in.
	wailsruntime.EventsEmit(a.ctx, "reset:step", map[string]interface{}{"step": "filter", "status": "running"})
	if err := a.commands.SetGifBlock(false); err != nil {
		return fmt.Errorf("turn off distraction filter: %w", err)
	}
	// That broadcast cannot report failure on its own: am broadcast always exits 0, and the
	// receiver logs and swallows the UnsupportedOperationException setAlwaysOnVpnPackage
	// throws on OEM builds that refuse it. Read the state back — GET_GIF_BLOCK answers from
	// the device via ordered-broadcast result data — so a filter that would not come down
	// stops the reset here, while Device Owner is still around to undo it, instead of
	// stranding the phone with an always-on VPN nothing can unpin.
	//
	// A read error is deliberately not fatal. The only admin build that fails to answer
	// GET_GIF_BLOCK predates the filter entirely, so it has no VPN pinned to strand, and
	// aborting there would block the reset that is the user's way out.
	stillOn, err := a.commands.GetGifBlockEnabled()
	if err == nil && stillOn {
		wailsruntime.EventsEmit(a.ctx, "reset:step", map[string]interface{}{"step": "filter", "status": "error"})
		return fmt.Errorf("the phone refused to turn the distraction filter off, so the reset was " +
			"stopped. Continuing would leave this phone with a VPN that Nepsis can no longer " +
			"remove — uninstalling SoberAdmin on the phone itself would be the only way out")
	}
	wailsruntime.EventsEmit(a.ctx, "reset:step", map[string]interface{}{"step": "filter", "status": "done"})
	// Step 3: Remove Device Owner
	wailsruntime.EventsEmit(a.ctx, "reset:step", map[string]interface{}{"step": "device-owner", "status": "running"})
	if err := a.commands.ClearDeviceOwner(); err != nil {
		return fmt.Errorf("clear device owner: %w", err)
	}
	wailsruntime.EventsEmit(a.ctx, "reset:step", map[string]interface{}{"step": "device-owner", "status": "done"})
	return nil
}
