package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/stubbedev/lys/desktop/configfile"
	"github.com/stubbedev/lys/desktop/identity"
)

// LoginConfig is the login screen: one screen, run as the greeter before
// login and as the lock screen in the session, so both look and behave
// alike. The keys here apply to both, except the failed-attempt keys
// only the lock screen counts; `greeter` and `lock` hold what
// only one of them has.
//
// Login screen: the greeter and the lock screen, one screen in two modes.
//
// The greeter reads the system config (`/etc/lys-shell/config.yaml`), the
// lock screen the user's: copy or symlink your user config if you want the
// greeter to follow it.
type LoginConfig struct {
	// Background is background-mode, background-image, and
	// background-color.
	Background Background `cfg:",inline"`
	// Gaussian blur radius applied to image/wallpaper backgrounds (0 = none).
	Blur LockBlur `cfg:"blur"`
	// Show a clock above the credential prompt.
	ShowClock bool `cfg:"show-clock"`
	// `strftime` format for the time.
	ClockFormat StrftimeFormat `cfg:"clock-format"`
	// `strftime` format for the date.
	DateFormat StrftimeFormat `cfg:"date-format"`
	// Lock screen only. Maximum failed password attempts before further
	// input is blocked
	// (`0` = unlimited). A locked session stays locked regardless.
	MaxAttempts uint32 `cfg:"max-attempts"`
	// Lock screen only. Show the failed-attempt count.
	ShowFailedAttempts bool `cfg:"show-failed-attempts"`
	// The lock screen's own settings.
	Lock LoginLockConfig `cfg:"lock"`
	// The greeter's own settings.
	Greeter LoginGreeterConfig `cfg:"greeter"`
}

// LoginLockConfig is login.lock.
//
// Lock mode: the login screen locking the session via `ext-session-lock-v1`.
//
// When `enabled`, the session locks in response to the logind `Lock` signal
// (`loginctl lock-session`), `lysctl session lock`, or the `Lock` method
// of `dev.stubbe.lys.Shell1`. The lock surface grabs all input and survives
// client crashes (the compositor shows a solid color), unlike a layer-shell overlay.
type LoginLockConfig struct {
	// Let lys-shell handle session locking. When off, an external locker
	// (e.g. hyprlock) is responsible: `lysctl session lock` is refused, and logind's
	// `Lock` signal and `lock-on-start` start no lock screen.
	Enabled bool `cfg:"enabled"`
	// With `enabled` off: the external locker sets logind's `LockedHint` once
	// it has locked. `idle.lock-before-sleep` then holds a sleep until it has,
	// five seconds at most. With a locker that does not set the hint, leave
	// this off, or every sleep waits those five seconds.
	ExternalConfirms bool `cfg:"external-confirms"`
	// Lock the session as soon as the shell starts. For autologin setups
	// (e.g. greetd with no password at boot) where the lock screen is the
	// access gate: the session comes up locked and requires the password
	// before use. Off by default — a normal login has already authenticated.
	LockOnStart bool `cfg:"lock-on-start"`
	// Grace window after locking during which the screen unlocks without a
	// password (milliseconds, `0` = always require the password).
	GracePeriodMS uint32 `cfg:"grace-period-ms"`
	// Black out the lock screen after this idle time (milliseconds, `0` =
	// never). This is a visual blank that hides the clock/prompt and dismisses
	// on any key; true display power-off (DPMS) is left to your idle daemon.
	BlankTimeoutMS uint32 `cfg:"blank-timeout-ms"`
	// PAM service name used to authenticate the unlock. The default,
	// `lys-shell`, is the service lys-login's packages install and its NixOS
	// module declares; name another `/etc/pam.d` entry to use that instead.
	PamService string `cfg:"pam-service,type=PamService"`
	// Show the track a media player is playing, with play/pause and next,
	// under the clock. Only a player's local cover art is shown.
	ShowMedia bool `cfg:"show-media"`
	// Show the battery's charge in the top right corner. Absent on a
	// machine without a battery.
	ShowBattery bool `cfg:"show-battery"`
	// Accept an enrolled fingerprint (fprintd) alongside the password:
	// whichever succeeds first unlocks, and a fingerprint that does not
	// match counts as a failed attempt. Nothing changes without fprintd or
	// an enrolled finger.
	Fingerprint bool `cfg:"fingerprint"`
	// Offer "Switch user" under the password when the machine has more than
	// one account to log in to: lys-login's display manager starts a greeter
	// on a free VT and keeps this session running, locked.
	ShowSwitchUser bool `cfg:"show-switch-user"`
	// What the lock screen says of the next event of your calendars, under the
	// clock on the day it is on. Whoever passes your screen reads it, so it is
	// off. A private event never has its title shown.
	NextEvent LockEvent `cfg:"next-event"`
}

// LockEvent is what the lock screen says of the next event.
//
// What the lock screen says of the next event.
type LockEvent string

// The values of LockEvent.
const (
	// No event.
	LockEventNothing LockEvent = "nothing"
	// When it starts, and no more.
	LockEventTime LockEvent = "time"
	// When it starts and its title.
	LockEventTitle LockEvent = "time-and-title"
)

func (LockEvent) variants() []string {
	return names(LockEventNothing, LockEventTime, LockEventTitle)
}

// LoginGreeterConfig is login.greeter.
//
// Greeter mode: the login screen before login, as the display manager.
type LoginGreeterConfig struct {
	// Show clickable avatars for the machine's login users.
	ShowUserList bool `cfg:"show-user-list"`
	// Show the shutdown/reboot buttons at the bottom of the screen.
	ShowPowerButtons bool `cfg:"show-power-buttons"`
	// Show the cursor of the last user's session: the one it recorded
	// with `lys-login record-cursor`, else the one its dotfiles name.
	// cursor-theme and cursor-size then apply only where neither says.
	MatchCursor bool `cfg:"match-cursor"`
	// Xcursor theme used on the login screen (empty = system default).
	CursorTheme string `cfg:"cursor-theme,type=CursorTheme"`
	// Logical cursor size on the login screen. Scaled automatically per
	// display, so HiDPI outputs get a matching high-resolution cursor.
	CursorSize uint32 `cfg:"cursor-size"`
	// Screen reader the accessibility menu and Super+Alt+S start: a
	// program on the PATH or an absolute path. Its row is hidden when it
	// is not installed.
	ScreenReader string `cfg:"screen-reader,type=Program"`
	// Accept an enrolled fingerprint (fprintd) alongside the password:
	// whichever comes first logs in. Turn it off to log in with the
	// password alone, which also opens the login keyring. Nothing changes
	// without fprintd or an enrolled finger.
	Fingerprint bool `cfg:"fingerprint"`
}

// DefaultsLogin returns the schema defaults.
func DefaultsLogin() LoginConfig {
	return LoginConfig{
		Background:         defaultBackground(),
		ShowClock:          true,
		ClockFormat:        mustStrftime("%H:%M"),
		DateFormat:         mustStrftime("%A, %B %-d"),
		ShowFailedAttempts: true,
		Lock:               LoginLockConfig{Enabled: true, PamService: identity.Name, ShowMedia: true, ShowBattery: true, Fingerprint: true, ShowSwitchUser: true, NextEvent: LockEventNothing},
		Greeter:            LoginGreeterConfig{ShowUserList: true, ShowPowerButtons: true, MatchCursor: true, CursorSize: 24, ScreenReader: "orca", Fingerprint: true},
	}
}

// GreeterConfigPath is the system config the greeter reads when no
// --config is given: pre-login there is no $HOME to discover from.
const GreeterConfigPath = "/etc/lys-shell/config.yaml"

// GreeterRuntimePath is the greeter's runtime overrides when no
// --runtime is given: the login screen changes lys-settings and
// `lys-login apply-config` make, state lys-login keeps apart from the
// system config, with the background image a change names beside it.
const GreeterRuntimePath = "/var/lib/lys-login/greeter/runtime.yaml"

// RuntimeOverlayPath is the runtime.yaml beside a config file: where
// `config set` and the settings GUI write overrides so they never
// clobber a hand-written config.yaml.
func RuntimeOverlayPath(configPath string) string {
	return filepath.Join(filepath.Dir(configPath), configfile.Runtime)
}

// LoadGreeter is the greeter's config load: the file at configPath with
// its imports on the config layer, the file at runtimePath on the
// runtime layer. Both are system files the greeter only reads: a
// missing one is its layer left out, never created. A file that fails
// to load leaves its layer out too (the errors come back joined beside
// a usable config), so the greeter always renders. Overrides still
// beside the config, where lys-login wrote them before, are reported:
// lys-login moves them to runtimePath, and until it has they apply to
// nothing.
func LoadGreeter(configPath, runtimePath string, sink DiagnosticSink) (*Config, error) {
	var errs []error
	configTree, err := readExistingTree(configPath)
	if err != nil {
		errs = append(errs, err)
		configTree = nil
	}
	if err := unmovedGreeterRuntime(configPath, runtimePath); err != nil {
		errs = append(errs, err)
	}
	overrides, err := readRuntime(runtimePath)
	if err != nil {
		errs = append(errs, err)
	}
	configTree, runtimeTree := migrate(configTree), migrate(overrides.tree)
	return build(configTree, runtimeTree, nil, sink).cfg, errors.Join(errs...)
}

func unmovedGreeterRuntime(configPath, runtimePath string) error {
	former := RuntimeOverlayPath(configPath)
	if former == runtimePath {
		return nil
	}
	switch _, err := os.Lstat(former); {
	case err == nil:
		return &LoadError{msg: fmt.Sprintf("%s is no longer read: lys-login moves it to %s as its display manager starts, or as root runs lys-login apply-config", former, runtimePath)}
	case !errors.Is(err, fs.ErrNotExist):
		return &LoadError{msg: fmt.Sprintf("%s: %v", former, err), err: err}
	}
	return legacyTOMLError(filepath.Join(filepath.Dir(configPath), "runtime.toml"), runtimePath)
}

// GreeterApplyKeys are the login keys, relative to login, that
// lys-settings pushes to the system login screen and lys-login
// apply-config accepts, in the settings app's order: the shared look
// and the greeter's own keys, never those only the lock screen reads.
// The greeter counts no failed attempts: PAM decides a login, and
// pam_faillock locks an account per user and across restarts, which a
// counter in the greeter could not.
var GreeterApplyKeys = []string{
	"background-mode", "background-image", "background-color", "blur",
	"show-clock", "clock-format", "date-format",
	"greeter.show-user-list", "greeter.show-power-buttons",
	"greeter.match-cursor", "greeter.cursor-theme", "greeter.cursor-size", "greeter.fingerprint",
}

// Background is the background keys the lock screen and the greeter
// share, with the same descriptions in both schemas.
type Background struct {
	// How the background is drawn: solid color, an image, or the wallpaper.
	Mode LockBackground `cfg:"background-mode"`
	// Background image path (used when `background-mode: image`).
	Image string `cfg:"background-image"`
	// Background fill color (used when `background-mode: color`).
	Color HexColor `cfg:"background-color"`
}

// defaultBackground is the shared schema default: a black fill.
func defaultBackground() Background {
	return Background{Mode: BackgroundColor, Color: mustHex("#000000")}
}

// ImagePath resolves the file the background shows: the configured
// image for image mode, the wallpaper for wallpaper mode, and "" for
// color mode (or an unset path, which draws the color).
func (b Background) ImagePath(wallpaper string) string {
	switch b.Mode {
	case BackgroundImage:
		return b.Image
	case BackgroundWallpaper:
		return wallpaper
	}
	return ""
}

// LockBackground is how the lock screen and the greeter draw their
// background.
//
// How the lock screen background is rendered.
type LockBackground string

// Background modes.
const (
	// Solid color fill (`background-color`).
	BackgroundColor LockBackground = "color"
	// A specific image file (`background-image`).
	BackgroundImage LockBackground = "image"
	// Reuse the current desktop wallpaper.
	BackgroundWallpaper LockBackground = "wallpaper"
)

func (LockBackground) variants() []string {
	return names(BackgroundColor, BackgroundImage, BackgroundWallpaper)
}
