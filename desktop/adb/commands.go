package adb

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// knownStores lists package names of known app stores.
var knownStores = []string{
	"com.android.vending",             // Google Play Store
	"com.sec.android.app.samsungapps", // Galaxy Store
	"com.amazon.venezia",              // Amazon Appstore
	"com.huawei.appmarket",            // Huawei AppGallery
	"com.xiaomi.market",               // Mi GetApps
	"com.oppo.market",                 // OPPO App Market
}

// GetKnownStoreList returns the list of known app store package names.
func GetKnownStoreList() []string {
	return knownStores
}

// Executor runs ADB commands. Implemented by *Runner and fake runners in tests.
type Executor interface {
	Run(args ...string) (string, error)
}

// App represents an installed app returned by LIST_APPS.
type App struct {
	Package string `json:"package"`
	Label   string `json:"label"`
	Icon    string `json:"icon"` // base64-encoded PNG
	Hidden  bool   `json:"hidden"`
}

// Commands sends ADB broadcast commands to the SoberAdmin APK.
type Commands struct {
	runner Executor
}

// NewCommands creates a Commands using the given Executor.
func NewCommands(r Executor) *Commands {
	return &Commands{runner: r}
}

// HideApp hides the given package via the SoberAdmin APK.
func (c *Commands) HideApp(pkg string) error {
	_, err := c.runner.Run(
		"shell", "am", "broadcast",
		"-a", "com.sober.HIDE_APP",
		"-n", "com.sober.admin/.CommandReceiver",
		"--es", "package", pkg,
	)
	return err
}

// ShowApp makes the given package visible again.
func (c *Commands) ShowApp(pkg string) error {
	_, err := c.runner.Run(
		"shell", "am", "broadcast",
		"-a", "com.sober.SHOW_APP",
		"-n", "com.sober.admin/.CommandReceiver",
		"--es", "package", pkg,
	)
	return err
}

// SuspendApp suspends the given package. The app shows a "suspended" dialog
// when tapped but its background services (including Play Integrity) remain accessible.
func (c *Commands) SuspendApp(pkg string) error {
	_, err := c.runner.Run(
		"shell", "am", "broadcast",
		"-a", "com.sober.SUSPEND_APP",
		"-n", "com.sober.admin/.CommandReceiver",
		"--es", "package", pkg,
	)
	return err
}

// UnsuspendApp restores a previously suspended package to normal operation.
func (c *Commands) UnsuspendApp(pkg string) error {
	_, err := c.runner.Run(
		"shell", "am", "broadcast",
		"-a", "com.sober.UNSUSPEND_APP",
		"-n", "com.sober.admin/.CommandReceiver",
		"--es", "package", pkg,
	)
	return err
}

// UninstallApp uninstalls the given package.
func (c *Commands) UninstallApp(pkg string) error {
	_, err := c.runner.Run(
		"shell", "pm", "uninstall",
		"--user", "0",
		pkg,
	)
	if err != nil {
		return fmt.Errorf("uninstall %s: %w", pkg, err)
	}
	return nil
}

// AllowInstalls broadcasts ALLOW_INSTALLS to lift the device-wide DISALLOW_INSTALL_APPS
// restriction, letting the user install apps again (e.g. via a re-enabled Play Store).
func (c *Commands) AllowInstalls() error {
	_, err := c.runner.Run(
		"shell", "am", "broadcast",
		"-a", "com.sober.ALLOW_INSTALLS",
		"-n", "com.sober.admin/.CommandReceiver",
	)
	return err
}

// BlockInstalls broadcasts BLOCK_INSTALLS to re-apply the device-wide
// DISALLOW_INSTALL_APPS restriction.
func (c *Commands) BlockInstalls() error {
	_, err := c.runner.Run(
		"shell", "am", "broadcast",
		"-a", "com.sober.BLOCK_INSTALLS",
		"-n", "com.sober.admin/.CommandReceiver",
	)
	return err
}

// installsBlockedResultRe extracts the "data" field am broadcast prints for an
// ordered broadcast's final result, e.g. `Broadcast completed: result=0, data="true"`.
var installsBlockedResultRe = regexp.MustCompile(`data="(true|false)"`)

// GetInstallsBlocked broadcasts GET_INSTALLS_BLOCKED and reads the receiver's
// answer back from the ordered broadcast's result data.
func (c *Commands) GetInstallsBlocked() (bool, error) {
	out, err := c.runner.Run(
		"shell", "am", "broadcast",
		"-a", "com.sober.GET_INSTALLS_BLOCKED",
		"-n", "com.sober.admin/.CommandReceiver",
	)
	if err != nil {
		return false, err
	}
	m := installsBlockedResultRe.FindStringSubmatch(out)
	if m == nil {
		return false, fmt.Errorf("GET_INSTALLS_BLOCKED: no result data in broadcast output: %s", out)
	}
	return m[1] == "true", nil
}

// ApplyRestrictions broadcasts APPLY_RESTRICTIONS to enforce DISALLOW_INSTALL_UNKNOWN_SOURCES and DISALLOW_INSTALL_APPS.
func (c *Commands) ApplyRestrictions() error {
	_, err := c.runner.Run(
		"shell", "am", "broadcast",
		"-a", "com.sober.APPLY_RESTRICTIONS",
		"-n", "com.sober.admin/.CommandReceiver",
	)
	return err
}

// ClearRestrictions broadcasts CLEAR_RESTRICTIONS to lift both restrictions ApplyRestrictions
// puts on. AllowInstalls clears only DISALLOW_INSTALL_APPS — it backs the Apps tab's store
// toggle, where dropping DISALLOW_INSTALL_UNKNOWN_SOURCES too would be wrong — so the reset
// needs this fuller undo instead, and needs it while Device Owner is still in place.
func (c *Commands) ClearRestrictions() error {
	_, err := c.runner.Run(
		"shell", "am", "broadcast",
		"-a", "com.sober.CLEAR_RESTRICTIONS",
		"-n", "com.sober.admin/.CommandReceiver",
	)
	return err
}

// SetGifBlock toggles the on-device DNS-sinkhole VPN filter that blocks GIF-provider
// hosts (giphy/tenor). When enabled, SoberAdmin pins itself as an always-on VPN; when
// disabled, the pin is cleared and the tun torn down. See SET_GIF_BLOCK in CommandReceiver.
func (c *Commands) SetGifBlock(enabled bool) error {
	_, err := c.runner.Run(
		"shell", "am", "broadcast",
		"-a", "com.sober.SET_GIF_BLOCK",
		"--ez", "enabled", strconv.FormatBool(enabled),
		"-n", "com.sober.admin/.CommandReceiver",
	)
	return err
}

// GetGifBlockEnabled reports whether the GIF filter (always-on VPN) is currently active,
// read back from the ordered broadcast's result data (same pattern as GetInstallsBlocked).
func (c *Commands) GetGifBlockEnabled() (bool, error) {
	out, err := c.runner.Run(
		"shell", "am", "broadcast",
		"-a", "com.sober.GET_GIF_BLOCK",
		"-n", "com.sober.admin/.CommandReceiver",
	)
	if err != nil {
		return false, err
	}
	m := installsBlockedResultRe.FindStringSubmatch(out)
	if m == nil {
		return false, fmt.Errorf("GET_GIF_BLOCK: no result data in broadcast output: %s", out)
	}
	return m[1] == "true", nil
}

// GetPrivateDnsBypassing reports whether the phone has a Private DNS provider configured that
// SoberAdmin cannot clear, which defeats the site filter completely and silently.
//
// Enabling the filter normally forces Private DNS to Automatic, but the Device Owner API for
// that is Android 10+. Private DNS itself exists from Android 9, and the APK's minSdk is
// Android 8, so an Android 9 phone can sit with a provider pinned while the filter believes it
// is running: every lookup travels inside an encrypted session to that provider and never
// reaches the sinkhole. Nothing on the phone can correct it, so the desktop asks and warns.
//
// False on every other version — below Android 9 there is no Private DNS, and from Android 10
// enabling the filter has already cleared it.
func (c *Commands) GetPrivateDnsBypassing() (bool, error) {
	out, err := c.runner.Run(
		"shell", "am", "broadcast",
		"-a", "com.sober.GET_PRIVATE_DNS_BYPASS",
		"-n", "com.sober.admin/.CommandReceiver",
	)
	if err != nil {
		return false, err
	}
	m := installsBlockedResultRe.FindStringSubmatch(out)
	if m == nil {
		return false, fmt.Errorf("GET_PRIVATE_DNS_BYPASS: no result data in broadcast output: %s", out)
	}
	return m[1] == "true", nil
}

// SetProfileBlock toggles the restrictions that stop new user profiles being created on the
// phone. A second profile is a way around every other control here — hidden apps, blocked
// installs, and the DNS filter are all per-user — so this closes that route. Off by default:
// it also blocks guest users, work profiles, and Private Space, which is the user's call.
func (c *Commands) SetProfileBlock(enabled bool) error {
	_, err := c.runner.Run(
		"shell", "am", "broadcast",
		"-a", "com.sober.SET_PROFILE_BLOCK",
		"--ez", "enabled", strconv.FormatBool(enabled),
		"-n", "com.sober.admin/.CommandReceiver",
	)
	if err != nil {
		return err
	}
	// am broadcast always prints result=0, and the receiver has no way to hand a
	// SecurityException back through it, so a refused addUserRestriction looks exactly like
	// success — and the UI would then show a safeguard that is not actually on. Unlike the
	// other toggles this state is cheap to read back, so confirm it instead of trusting the
	// broadcast. This also catches an admin too old to know the command at all.
	actual, err := c.GetProfileBlockEnabled()
	if err != nil {
		return fmt.Errorf("could not confirm the change took effect on the phone: %w", err)
	}
	if actual != enabled {
		return fmt.Errorf("the phone did not apply the change — is Accountability Mode still set up?")
	}
	return nil
}

// GetProfileBlockEnabled reports whether new user profiles are currently blocked, read back
// from the ordered broadcast's result data (same pattern as GetInstallsBlocked).
func (c *Commands) GetProfileBlockEnabled() (bool, error) {
	out, err := c.runner.Run(
		"shell", "am", "broadcast",
		"-a", "com.sober.GET_PROFILE_BLOCK",
		"-n", "com.sober.admin/.CommandReceiver",
	)
	if err != nil {
		return false, err
	}
	m := installsBlockedResultRe.FindStringSubmatch(out)
	if m == nil {
		return false, fmt.Errorf("GET_PROFILE_BLOCK: no result data in broadcast output: %s", out)
	}
	return m[1] == "true", nil
}

// NormalizeDomain reduces whatever the user typed into the bare host the on-device filter
// matches on. People paste links, not domains, so a full URL, a "www." prefix, stray
// whitespace, or mixed case all have to survive; anything that would over-block or that
// isn't a domain at all is rejected with an explanatory error.
//
// The filter suffix-matches, so the returned host also covers its subdomains: "reddit.com"
// blocks "www.reddit.com" and "old.reddit.com" too.
func NormalizeDomain(input string) (string, error) {
	s := strings.TrimSpace(input)
	if s == "" {
		return "", fmt.Errorf("enter a website address")
	}
	// Drop the scheme, then anything from the first /, ?, or # onward.
	if i := strings.Index(s, "://"); i >= 0 {
		s = s[i+3:]
	}
	if i := strings.IndexAny(s, "/?#"); i >= 0 {
		s = s[:i]
	}
	// Strip userinfo and any :port.
	if i := strings.LastIndex(s, "@"); i >= 0 {
		s = s[i+1:]
	}
	if i := strings.Index(s, ":"); i >= 0 {
		s = s[:i]
	}
	s = strings.ToLower(strings.Trim(strings.TrimSpace(s), "."))

	// "www." is redundant under suffix matching, and keeping it would leave the apex
	// domain (reddit.com) unblocked — almost never what the user means.
	s = strings.TrimPrefix(s, "www.")

	if s == "" {
		return "", fmt.Errorf("that doesn't look like a website address")
	}
	if !domainRe.MatchString(s) {
		return "", fmt.Errorf("%q doesn't look like a website address", input)
	}
	if strings.Count(s, ".") < 1 {
		return "", fmt.Errorf("%q is missing a domain ending like .com", s)
	}
	// A bare IP would be accepted and then never match anything: connecting straight to an
	// address produces no DNS query for the sinkhole to see. Say so instead of failing quietly.
	labels := strings.Split(s, ".")
	if isAllDigits(labels[len(labels)-1]) {
		return "", fmt.Errorf("%q is an IP address — this filter blocks website names, not addresses", s)
	}
	return s, nil
}

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	return strings.IndexFunc(s, func(r rune) bool { return r < '0' || r > '9' }) < 0
}

// domainRe accepts dot-separated labels of letters, digits, and inner hyphens.
var domainRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+$`)

// AddBlockedDomain adds a domain to the user's on-phone block list. The domain must already be
// normalized by NormalizeDomain. The running VPN picks it up without a restart.
func (c *Commands) AddBlockedDomain(domain string) error {
	_, err := c.runner.Run(
		"shell", "am", "broadcast",
		"-a", "com.sober.ADD_BLOCKED_DOMAIN",
		"--es", "domain", domain,
		"-n", "com.sober.admin/.CommandReceiver",
	)
	return err
}

// RemoveBlockedDomain removes a domain from the user's on-phone block list. The built-in
// GIF-provider hosts are compiled into the APK and cannot be removed this way.
func (c *Commands) RemoveBlockedDomain(domain string) error {
	_, err := c.runner.Run(
		"shell", "am", "broadcast",
		"-a", "com.sober.REMOVE_BLOCKED_DOMAIN",
		"--es", "domain", domain,
		"-n", "com.sober.admin/.CommandReceiver",
	)
	return err
}

// GetBlockedDomains reads the user's block list back off the phone. Like ListApps this goes
// through a file rather than the broadcast result, because am broadcast always prints
// "result=0" and resultData only carries scalars.
func (c *Commands) GetBlockedDomains() ([]string, error) {
	if !c.IsDeviceOwnerInstalled() {
		return nil, fmt.Errorf("SoberAdmin is not the Device Owner — run Setup first")
	}

	_, _ = c.runner.Run("shell", "run-as", "com.sober.admin", "rm", "-f", "cache/sober_blocked_domains.json")

	_, err := c.runner.Run(
		"shell", "am", "broadcast",
		"-a", "com.sober.GET_BLOCKED_DOMAINS",
		"-n", "com.sober.admin/.CommandReceiver",
	)
	if err != nil {
		return nil, fmt.Errorf("GET_BLOCKED_DOMAINS broadcast: %w", err)
	}

	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		out, err := c.runner.Run("shell", "run-as", "com.sober.admin", "cat", "cache/sober_blocked_domains.json")
		if err != nil {
			time.Sleep(250 * time.Millisecond)
			continue
		}
		out = strings.TrimSpace(out)
		if strings.HasPrefix(out, `{"error"`) {
			return nil, fmt.Errorf("GET_BLOCKED_DOMAINS failed on device: %s", out)
		}
		if strings.HasPrefix(out, "[") {
			_, _ = c.runner.Run("shell", "run-as", "com.sober.admin", "rm", "-f", "cache/sober_blocked_domains.json")
			var domains []string
			if err := json.Unmarshal([]byte(out), &domains); err != nil {
				return nil, fmt.Errorf("GET_BLOCKED_DOMAINS: parsing %q: %w", out, err)
			}
			return domains, nil
		}
		time.Sleep(250 * time.Millisecond)
	}
	return nil, fmt.Errorf("GET_BLOCKED_DOMAINS timed out — receiver did not write output within 10 seconds")
}

// BuiltinBlockedDomains lists the GIF-provider hosts compiled into SoberAdmin's filter. They are
// always blocked when the filter is on and are not user-removable; the UI shows them so it is
// clear what the filter already covers. Keep in sync with BUILTIN_SUFFIXES in
// android/app/src/main/java/com/sober/admin/GifBlockVpnService.kt.
var BuiltinBlockedDomains = []string{
	"giphy.com",
	"tenor.com",
	"tenor.googleapis.com",
	"contentproxy.signal.org",
}

// ListApps fetches the current app list from the phone via LIST_APPS.
// Polls for the output file with a 5-second timeout.
func (c *Commands) ListApps() ([]App, error) {
	// Pre-check: give a clear error immediately if Device Owner is not set.
	if !c.IsDeviceOwnerInstalled() {
		return nil, fmt.Errorf("SoberAdmin is not the Device Owner — run Setup first")
	}

	// Delete any stale output file before broadcasting.
	_, _ = c.runner.Run("shell", "run-as", "com.sober.admin", "rm", "-f", "cache/sober_apps.json")

	_, err := c.runner.Run(
		"shell", "am", "broadcast",
		"-a", "com.sober.LIST_APPS",
		"-n", "com.sober.admin/.CommandReceiver",
	)
	if err != nil {
		return nil, fmt.Errorf("LIST_APPS broadcast: %w", err)
	}
	// Note: am broadcast always outputs "result=0" regardless of whether the
	// receiver ran. We detect success/failure by polling for the output file.

	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		out, err := c.runner.Run("shell", "run-as", "com.sober.admin", "cat", "cache/sober_apps.json")
		if err != nil {
			time.Sleep(250 * time.Millisecond)
			continue
		}
		out = strings.TrimSpace(out)
		// Receiver wrote an error JSON: {"error":"..."}
		if strings.HasPrefix(out, `{"error"`) {
			return nil, fmt.Errorf("LIST_APPS failed on device: %s", out)
		}
		if strings.HasPrefix(out, "[") {
			_, _ = c.runner.Run("shell", "run-as", "com.sober.admin", "rm", "-f", "cache/sober_apps.json")
			return ParseAppList(out)
		}
		time.Sleep(250 * time.Millisecond)
	}
	return nil, fmt.Errorf("LIST_APPS timed out — receiver did not write output within 15 seconds")
}

// InstallAPK installs an APK file onto the connected phone.
func (c *Commands) InstallAPK(path string) error {
	out, err := c.runner.Run("install", "-r", path)
	if err != nil {
		return err
	}
	if !strings.Contains(out, "Success") {
		return fmt.Errorf("install failed: %s", out)
	}
	return nil
}

// InstallSplitAPKs installs a set of APK splits using an adb install-multiple session.
func (c *Commands) InstallSplitAPKs(paths []string) error {
	args := append([]string{"install-multiple", "-r"}, paths...)
	out, err := c.runner.Run(args...)
	if err != nil {
		return err
	}
	if !strings.Contains(out, "Success") {
		return fmt.Errorf("install failed: %s", out)
	}
	return nil
}

// CheckAccounts returns an error if user accounts are present on the device,
// which would prevent set-device-owner from succeeding.
// Fails open (returns nil) if the check itself cannot run.
func (c *Commands) CheckAccounts() error {
	out, err := c.runner.Run("shell", "dumpsys", "account")
	if err != nil {
		return nil // can't check, proceed; SetDeviceOwner will catch it
	}
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, "Account {") && strings.Contains(line, "type=com.google") {
			return fmt.Errorf("Google accounts are still on this device — " +
				"go to Settings › Accounts and remove them all, then try again")
		}
	}
	return nil
}

// checkExistingDeviceOwner returns a user-friendly error if any device owner is
// already set, nil otherwise. Fails open on runner error.
func (c *Commands) checkExistingDeviceOwner() error {
	out, err := c.runner.Run("shell", "dpm", "list-owners")
	if err != nil {
		return nil // can't check; the actual set-device-owner call will fail if needed
	}
	out = strings.TrimSpace(out)
	if strings.Contains(out, "com.sober.admin") {
		return fmt.Errorf("Accountability Mode is already active on this phone")
	}
	// Only report "another app" if output contains "/" (Android component name format).
	// This avoids false positives from unexpected empty-owner output formats.
	if strings.Contains(out, "/") {
		return fmt.Errorf("Another app is controlling this phone. It must be removed before Sober can be set up")
	}
	return nil
}

// Wording Android's DevicePolicyManagerService uses when it refuses set-device-owner.
// Matched against the error text because Runner.Run folds the command's combined output
// into the error it returns.
const (
	accountsRefusal = "there are already some accounts on the device"
	usersRefusal    = "several users on the device"
)

// userInfoRe matches the UserInfo{<id>:<name>:<flags>} lines `pm list users` prints.
var userInfoRe = regexp.MustCompile(`UserInfo\{(\d+):([^:]*):`)

// secondaryUserNames returns the names of every user profile other than the primary owner
// (id 0). Returns nil when the list cannot be read or holds only the owner.
func (c *Commands) secondaryUserNames() []string {
	out, err := c.runner.Run("shell", "pm", "list", "users")
	if err != nil {
		return nil
	}
	var names []string
	for _, m := range userInfoRe.FindAllStringSubmatch(out, -1) {
		if m[1] == "0" {
			continue
		}
		name := strings.TrimSpace(m[2])
		if name == "" {
			name = "User " + m[1]
		}
		names = append(names, name)
	}
	return names
}

// describeUserProfileBlock turns the framework's "several users" refusal into a message
// naming the profiles that have to go. Android refuses to set a device owner while any
// secondary user exists, and the raw refusal does not say which ones or where to find
// them. Returns the original error untouched when the profiles cannot be listed, so the
// caller is never left with less information than before.
func (c *Commands) describeUserProfileBlock(orig error) error {
	names := c.secondaryUserNames()
	if len(names) == 0 {
		return orig
	}
	return fmt.Errorf("this phone has other user profiles (%s) — Android will not allow "+
		"setup while they exist. Remove them in Settings › System › Users, then try again",
		strings.Join(names, ", "))
}

// describeAccountBlock picks the wording for the framework's "some accounts" refusal.
// Any account type blocks set-device-owner, not just Google, so naming Google is only
// right when there is actually a Google account to remove — otherwise a phone without
// Google services is told to remove accounts it does not have.
func (c *Commands) describeAccountBlock() error {
	if n, _ := c.CountGoogleAccounts(); n > 0 {
		return fmt.Errorf("Google accounts are still on this device — " +
			"go to Settings › Accounts and remove them all, then try again")
	}
	return fmt.Errorf("an account on this phone is blocking setup — " +
		"go to Settings › Accounts and remove every account listed, then try again")
}

// SetDeviceOwner grants Device Owner to SoberAdmin.
func (c *Commands) SetDeviceOwner() error {
	if err := c.checkExistingDeviceOwner(); err != nil {
		return err
	}

	const maxRetries = 5
	var out string
	var err error
	for attempt := 0; attempt < maxRetries; attempt++ {
		out, err = c.runner.Run(
			"shell", "dpm", "set-device-owner",
			"com.sober.admin/.AdminReceiver",
		)
		if err == nil {
			break
		}
		if strings.Contains(err.Error(), accountsRefusal) {
			if attempt < maxRetries-1 {
				time.Sleep(1 * time.Second)
				continue
			}
			return c.describeAccountBlock()
		}
		if strings.Contains(err.Error(), usersRefusal) {
			return c.describeUserProfileBlock(err)
		}
		return err
	}
	if strings.Contains(strings.ToLower(out), "error") {
		return fmt.Errorf("set-device-owner failed: %s", out)
	}
	return nil
}

// IsDeviceOwnerInstalled checks whether SoberAdmin is currently the Device Owner.
func (c *Commands) IsDeviceOwnerInstalled() bool {
	out, err := c.runner.Run("shell", "dpm", "list-owners")
	if err != nil {
		return false
	}
	return strings.Contains(out, "com.sober.admin")
}

// GetInstalledAdminVersionCode returns the versionCode of the installed
// com.sober.admin package, or 0 if it is not installed.
func (c *Commands) GetInstalledAdminVersionCode() (int, error) {
	out, err := c.runner.Run("shell", "dumpsys", "package", "com.sober.admin")
	if err != nil {
		return 0, fmt.Errorf("dumpsys package: %w", err)
	}
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "versionCode=") {
			continue
		}
		// format: "versionCode=7 targetSdk=33"
		parts := strings.SplitN(strings.Fields(line)[0], "=", 2)
		v, err := strconv.Atoi(parts[1])
		if err != nil {
			return 0, fmt.Errorf("parse versionCode: %w", err)
		}
		return v, nil
	}
	return 0, nil // not installed
}

// CountGoogleAccounts returns the number of Google accounts on the device.
// Returns 0 on runner error (fail open — SetDeviceOwner will catch any remaining accounts).
func (c *Commands) CountGoogleAccounts() (int, error) {
	out, err := c.runner.Run("shell", "dumpsys", "account")
	if err != nil {
		return 0, nil
	}
	count := 0
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, "Account {") && strings.Contains(line, "type=com.google") {
			count++
		}
	}
	return count, nil
}

// OpenAccountSettings opens the Android Accounts settings screen on the phone.
func (c *Commands) OpenAccountSettings() error {
	_, err := c.runner.Run("shell", "am", "start", "-a", "android.settings.SYNC_SETTINGS")
	return err
}

// ExportContacts exports all contacts from the phone as a VCF string.
// Returns an empty string (no error) if the device has no contacts.
func (c *Commands) ExportContacts() (string, error) {
	_, _ = c.runner.Run("shell", "run-as", "com.sober.admin", "rm", "-f", "cache/sober_contacts.vcf")

	_, err := c.runner.Run(
		"shell", "am", "broadcast",
		"-a", "com.sober.EXPORT_CONTACTS",
		"-n", "com.sober.admin/.CommandReceiver",
	)
	if err != nil {
		return "", fmt.Errorf("EXPORT_CONTACTS broadcast: %w", err)
	}

	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		out, err := c.runner.Run("shell", "run-as", "com.sober.admin", "cat", "cache/sober_contacts.vcf")
		if err != nil {
			time.Sleep(250 * time.Millisecond)
			continue
		}
		out = strings.TrimSpace(out)
		if strings.HasPrefix(out, `{"error"`) {
			return "", fmt.Errorf("EXPORT_CONTACTS failed on device: %s", out)
		}
		// File exists (either empty = no contacts, or VCF content)
		_, _ = c.runner.Run("shell", "run-as", "com.sober.admin", "rm", "-f", "cache/sober_contacts.vcf")
		return out, nil
	}
	return "", fmt.Errorf("EXPORT_CONTACTS timed out — device did not respond within 15 seconds")
}

// ImportContacts pushes a VCF file to the phone and imports it via SoberAdmin.
// The file is pushed to the app's external files directory (no storage permission required).
func (c *Commands) ImportContacts(vcfPath string) error {
	const destPath = "/sdcard/Android/data/com.sober.admin/files/sober_contacts_restore.vcf"
	_, err := c.runner.Run("push", vcfPath, destPath)
	if err != nil {
		return fmt.Errorf("push contacts: %w", err)
	}

	_, _ = c.runner.Run("shell", "run-as", "com.sober.admin", "rm", "-f", "cache/sober_import_result.json")

	_, err = c.runner.Run(
		"shell", "am", "broadcast",
		"-a", "com.sober.IMPORT_CONTACTS",
		"-n", "com.sober.admin/.CommandReceiver",
	)
	if err != nil {
		return fmt.Errorf("IMPORT_CONTACTS broadcast: %w", err)
	}

	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		out, err := c.runner.Run("shell", "run-as", "com.sober.admin", "cat", "cache/sober_import_result.json")
		if err != nil {
			time.Sleep(250 * time.Millisecond)
			continue
		}
		out = strings.TrimSpace(out)
		if strings.HasPrefix(out, `{"success"`) {
			_, _ = c.runner.Run("shell", "run-as", "com.sober.admin", "rm", "-f", "cache/sober_import_result.json")
			return nil
		}
		if strings.HasPrefix(out, `{"error"`) {
			return fmt.Errorf("IMPORT_CONTACTS failed on device: %s", out)
		}
		time.Sleep(250 * time.Millisecond)
	}
	return fmt.Errorf("IMPORT_CONTACTS timed out — device did not respond within 15 seconds")
}

// ClearDeviceOwner removes SoberAdmin as Device Owner.
// Polls until the removal is confirmed or times out.
func (c *Commands) ClearDeviceOwner() error {
	_, err := c.runner.Run(
		"shell", "am", "broadcast",
		"-a", "com.sober.CLEAR_DEVICE_OWNER",
		"-n", "com.sober.admin/.CommandReceiver",
	)
	if err != nil {
		return fmt.Errorf("CLEAR_DEVICE_OWNER broadcast: %w", err)
	}

	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if !c.IsDeviceOwnerInstalled() {
			return nil
		}
		time.Sleep(250 * time.Millisecond)
	}
	return fmt.Errorf("device owner not removed within 10 seconds")
}

// GetDeviceInfo returns the human-readable device model name and Android OS
// version by reading standard system properties. Returns empty strings on error.
func (c *Commands) GetDeviceInfo() (model string, androidVersion string) {
	if out, err := c.runner.Run("shell", "getprop", "ro.product.model"); err == nil {
		model = strings.TrimSpace(out)
	}
	if out, err := c.runner.Run("shell", "getprop", "ro.build.version.release"); err == nil {
		androidVersion = strings.TrimSpace(out)
	}
	return
}

// ParseAppList parses the JSON app list written by LIST_APPS.
func ParseAppList(jsonStr string) ([]App, error) {
	var apps []App
	if err := json.Unmarshal([]byte(jsonStr), &apps); err != nil {
		return nil, fmt.Errorf("parse app list: %w", err)
	}
	return apps, nil
}
