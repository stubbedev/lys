// Package kiosk is lys-wm's config for the greeter, under the display
// manager and under greetd alike: lys-wm hosts the greeter as its one
// program, with no binds and none of its default look.
package kiosk

import (
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shlex"
	"github.com/stubbedev/lys/lib/atomicfile"
	"github.com/stubbedev/lys/lib/uaccess"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/login/internal/accounts"
	"github.com/stubbedev/lys/login/internal/cursorrecord"
	"github.com/stubbedev/lys/login/internal/greeterstate"
	"github.com/stubbedev/lys/login/internal/keyboard"
)

const FileName = "kiosk.yaml"

// look is the part of lys-wm's default look a kiosk turns off: no
// border, gaps, rounding or shadow, so the greeter fills the screen to
// its edges, and no animations, so its first frame on screen is the
// whole greeter, and the hand-over from the splash shows nothing between
// the two, not lys-wm's empty background through a fade.
const look = "borders:\n  width: 0\ngaps:\n  inner: 0\n  outer: 0\ndecoration:\n  rounding: 0\n  shadow:\n    enabled: false\nanimations:\n  enabled: false\n"

type Config struct {
	Greet    []string
	Cursor   cursorrecord.Cursor
	Keyboard xkb.Names
	A11y     greeterstate.Accessibility
}

const lid = "lid_action: logind\n"

// YAML is lys-wm's config for the greeter: no binds, so the greeter's
// keys reach only it, look, the lid left to logind, the system keyboard
// layout, the greeter as the one program, and the cursor in the
// environment, from which lys-wm draws the cursor the greeter asks for
// and which the greeter inherits.
func (c Config) YAML() string {
	quoted := make([]string, len(c.Greet))
	for i, arg := range c.Greet {
		quoted[i] = shlex.MustQuote(arg)
	}
	var b strings.Builder
	b.WriteString("binds: []\n" + look + lid)
	writeKeyboard(&b, c.Keyboard, c.A11y)
	b.WriteString("env:\n  XCURSOR_SIZE: " + yamlString(strconv.FormatUint(uint64(c.Cursor.Size), 10)) + "\n")
	if c.Cursor.Theme != "" {
		b.WriteString("  XCURSOR_THEME: " + yamlString(c.Cursor.Theme) + "\n")
	}
	b.WriteString("autostart:\n  - " + yamlString(strings.Join(quoted, " ")) + "\n")
	return b.String()
}

func writeKeyboard(b *strings.Builder, names xkb.Names, a11y greeterstate.Accessibility) {
	keys := a11y.WMConfig()
	if names == (xkb.Names{}) && keys == "" {
		return
	}
	b.WriteString("input:\n  keyboard:\n" + keys)
	for _, f := range keyboard.Fields(&names) {
		if *f.Value != "" {
			b.WriteString("    " + f.Key + ": " + yamlString(*f.Value) + "\n")
		}
	}
}

func yamlString(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"', '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case '\n':
			b.WriteString(`\n`)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

type Sources struct {
	ConfigPath  string
	RuntimePath string
	StatePath   string
	CursorDir   string
	Keyboard    keyboard.Sources
}

func (s Sources) Settings() config.LoginGreeterConfig {
	cfg, err := config.LoadGreeter(s.ConfigPath, s.RuntimePath, config.StderrDiagnostics)
	if err != nil {
		log.Printf("kiosk: the greeter's config: %v", err)
	}
	return cfg.Login.Greeter
}

func (s Sources) Config(settings config.LoginGreeterConfig, users []accounts.User, greet []string) Config {
	return Config{Greet: greet, Cursor: s.Cursor(settings, users), Keyboard: s.KeyboardNames(), A11y: s.Accessibility()}
}

// Cursor is the cursor the next greeter shows: the greeter's config over
// the record the last session of the remembered user, else of the only
// user, left. It reads no dotfiles: the display manager runs as root, and
// opens nothing a user controls.
func (s Sources) Cursor(settings config.LoginGreeterConfig, users []accounts.User) cursorrecord.Cursor {
	var recorded cursorrecord.Cursor
	if u, ok := accounts.Remembered(users, greeterstate.LoadLast(greeterstate.LastUserPath(s.StatePath))); ok && settings.MatchCursor {
		recorded = cursorrecord.Recorded(s.CursorDir, u.UID)
	}
	return cursorrecord.Resolve(settings, recorded)
}

func (s Sources) KeyboardNames() xkb.Names {
	r, err := s.Keyboard.Read(func(err error) {
		log.Printf("kiosk: %v; the greeter's keyboard layout comes from %s, else %s", err, s.Keyboard.Xorg, s.Keyboard.Vconsole)
	})
	if err != nil {
		log.Printf("kiosk: the greeter types with lys-wm's default keymap: %v", err)
		return xkb.Names{}
	}
	if err := keyboard.Check(r.Names); err != nil {
		log.Printf("kiosk: the greeter types with lys-wm's default keymap: the layout from %s: %v", r.From, err)
		return xkb.Names{}
	}
	return r.Names
}

func (s Sources) Accessibility() greeterstate.Accessibility {
	a, err := greeterstate.LoadAccessibility(s.StatePath)
	if err != nil {
		log.Printf("kiosk: the greeter starts without sticky or slow keys: %v", err)
	}
	return a
}

func Write(dir string, c Config) (string, error) {
	path := filepath.Join(dir, FileName)
	if err := atomicfile.WriteFile(path, []byte(c.YAML()), 0o644); err != nil {
		return "", fmt.Errorf("write the kiosk config %s: %w", path, err)
	}
	return path, nil
}

// grantWait bounds how long logind has to grant the greeter's session
// its seat's devices once greetd opened it.
const grantWait = 10 * time.Second

// AwaitDevices returns once the session env names may open the devices
// of its seat that logind grants the active session. greetd starts its
// greeter once PAM opened the session, which logind marks active before
// udev applied the device ACLs, and a compositor that starts first
// misses a device it opens once, as lavapipe does /dev/udmabuf.
func AwaitDevices(env xdg.Env, roots uaccess.Roots) error {
	seat := env("XDG_SEAT")
	if seat == "" {
		seat = uaccess.DefaultSeat
	}
	nodes, err := roots.Devices(seat)
	if err != nil {
		return fmt.Errorf("find the devices of %s: %w", seat, err)
	}
	if err := uaccess.Await(nodes, grantWait); err != nil {
		return fmt.Errorf("wait for logind to grant the greeter the devices of %s: %w", seat, err)
	}
	return nil
}

var ErrNoRuntimeDir = errors.New("XDG_RUNTIME_DIR names no absolute directory, so there is nowhere to write the kiosk config; run it in a login session, as greetd starts its greeter")

func Exec(env xdg.Env, compositor string, c Config) error {
	runtimeDir, ok := env.RuntimeHome()
	if !ok {
		return ErrNoRuntimeDir
	}
	bin, err := exec.LookPath(compositor)
	if err != nil {
		return fmt.Errorf("find the compositor %q: %w", compositor, err)
	}
	path, err := Write(runtimeDir, c)
	if err != nil {
		return err
	}
	if err := syscall.Exec(bin, []string{bin, "--config", path}, os.Environ()); err != nil { //nolint:gosec // the compositor the greeter's command line names
		return fmt.Errorf("start the compositor %s: %w", bin, err)
	}
	return nil
}
