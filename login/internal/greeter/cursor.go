package greeter

import (
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/lib/xcursor"
	"github.com/stubbedev/lys/login/cursorrecord"
	"github.com/stubbedev/lys/login/internal/accounts"
	"github.com/stubbedev/lys/ui/gtksettings"
)

// The greeter runs pre-login, so there is no session to ask what
// cursor the user sees (cursor.rs). The record the user's last session
// handed the display manager comes first (cursorrecord); then the
// user's own dotfiles, best effort, as only a home the greeter account
// may enter yields them: the configuration of the compositor matching
// the remembered session (niri's cursor block, sway's seat
// xcursor_theme), the XCURSOR_* variables of the user's
// ~/.config/environment.d, which every systemd user session (Hyprland's
// among them) starts with, the other compositors' configuration, then
// GTK settings.ini and ~/.icons/default/index.theme.
//
// Like GTK 4.22, lys-ui asks the compositor to draw the cursor
// (cursor-shape-v1) when it can; on a host without the protocol
// it draws xcursor themes client-side from XCURSOR_THEME and
// XCURSOR_SIZE, so the resolved cursor is applied by exporting those
// before connecting. The bundled-PNG fallback the Rust greeter works
// around does not exist here.

// DetectCursor is the cursor u's session shows: the record under
// records, then the dotfiles in u's home; session is the remembered
// session id, whose compositor is consulted first. A dotfile the
// greeter can read but not parse is logged and skipped.
func DetectCursor(records string, u accounts.User, session string) cursorrecord.Cursor {
	home := u.Home
	read := func(rel string) string {
		data, err := os.ReadFile(filepath.Join(home, rel)) //nolint:gosec // best-effort dotfile read
		if err != nil && !outOfReach(err) {
			log.Printf("greeter: read the cursor: %v", err)
		}
		return string(data)
	}
	found := cursorrecord.Recorded(records, u.UID)
	if found.Complete() {
		return found
	}
	niri := func() cursorrecord.Cursor { return parseNiri(read(".config/niri/config.kdl")) }
	sway := func() cursorrecord.Cursor { return parseSway(read(".config/sway/config")) }
	environment := func() cursorrecord.Cursor {
		c, err := environmentDCursor(filepath.Join(home, environmentDDir))
		if err != nil {
			log.Printf("greeter: %v", err)
		}
		return c
	}
	sources := []func() cursorrecord.Cursor{environment, niri, sway}
	switch session = strings.ToLower(session); {
	case strings.Contains(session, "niri"):
		sources = []func() cursorrecord.Cursor{niri, environment, sway}
	case strings.Contains(session, "sway"):
		sources = []func() cursorrecord.Cursor{sway, environment, niri}
	}
	sources = append(sources,
		func() cursorrecord.Cursor { return parseGTKSettings(read(".config/gtk-4.0/settings.ini")) },
		func() cursorrecord.Cursor { return parseGTKSettings(read(".config/gtk-3.0/settings.ini")) },
		func() cursorrecord.Cursor { return parseIndexTheme(read(".icons/default/index.theme")) },
	)
	for _, source := range sources {
		if found.Complete() {
			break
		}
		found = found.Or(source())
	}
	return found
}

// detectLastCursor is the cursor the remembered user's last session showed,
// none without such a user or with match-cursor off.
func detectLastCursor(init Init) cursorrecord.Cursor {
	u, ok := accounts.Remembered(init.Users, init.LastUser)
	if !ok || !init.Config.Login.Greeter.MatchCursor {
		return cursorrecord.Cursor{}
	}
	return DetectCursor(cursorrecord.Dir, u, init.LastSession)
}

// ApplyCursor exports the resolved cursor for lys-ui's theme loader. A theme
// no environment variable can hold leaves the size applied.
func ApplyCursor(c cursorrecord.Cursor) error {
	var themed error
	if c.Theme != "" {
		if err := os.Setenv(xcursor.ThemeEnv, c.Theme); err != nil {
			themed = fmt.Errorf("apply the cursor theme %q: %w", c.Theme, err)
		}
	}
	if err := os.Setenv(xcursor.SizeEnv, strconv.FormatUint(uint64(c.Size), 10)); err != nil {
		return errors.Join(themed, fmt.Errorf("apply the cursor size %d: %w", c.Size, err))
	}
	return themed
}

// outOfReach is a dotfile the user has none of, or keeps from the greeter's
// account.
func outOfReach(err error) bool {
	return errors.Is(err, fs.ErrNotExist) || errors.Is(err, fs.ErrPermission)
}

const environmentDDir = ".config/environment.d"

func environmentDCursor(dir string) (cursorrecord.Cursor, error) {
	entries, err := os.ReadDir(dir)
	if outOfReach(err) {
		return cursorrecord.Cursor{}, nil
	}
	if err != nil {
		return cursorrecord.Cursor{}, fmt.Errorf("read the cursor from %s: %w", dir, err)
	}
	var c cursorrecord.Cursor
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".conf") {
			continue
		}
		path := filepath.Join(dir, e.Name())
		data, err := os.ReadFile(path) //nolint:gosec // best-effort dotfile read
		if err != nil {
			return cursorrecord.Cursor{}, fmt.Errorf("read the cursor from %s: %w", path, err)
		}
		file, err := parseEnvironmentD(string(data))
		if err != nil {
			return cursorrecord.Cursor{}, fmt.Errorf("read the cursor from %s: %w", path, err)
		}
		c = file.Or(c)
	}
	return c, nil
}

func parseEnvironmentD(text string) (cursorrecord.Cursor, error) {
	var c cursorrecord.Cursor
	for i, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		key = strings.TrimSpace(key)
		if !ok || key == "" || strings.ContainsAny(key, " \t") {
			return cursorrecord.Cursor{}, fmt.Errorf("line %d: %q is no KEY=VALUE assignment", i+1, line)
		}
		if key != xcursor.ThemeEnv && key != xcursor.SizeEnv {
			continue
		}
		value = unquote(strings.TrimSpace(value))
		if strings.Contains(value, "$") {
			return cursorrecord.Cursor{}, fmt.Errorf("line %d: %s=%s references a variable", i+1, key, value)
		}
		if key == xcursor.ThemeEnv {
			c.Theme = value
			continue
		}
		size, err := strconv.ParseUint(value, 10, 32)
		if err != nil || size == 0 {
			return cursorrecord.Cursor{}, fmt.Errorf("line %d: XCURSOR_SIZE=%s is no positive size", i+1, value)
		}
		c.Size = uint32(size)
	}
	return c, nil
}

func unquote(s string) string {
	if len(s) >= 2 && (s[0] == '"' || s[0] == '\'') && s[len(s)-1] == s[0] {
		return s[1 : len(s)-1]
	}
	return s
}

// parseNiri scans niri's KDL for xcursor-theme and xcursor-size.
func parseNiri(text string) cursorrecord.Cursor {
	var c cursorrecord.Cursor
	for line := range strings.SplitSeq(text, "\n") {
		line, _, _ = strings.Cut(line, "//")
		line = strings.TrimSpace(line)
		if rest, ok := strings.CutPrefix(line, "xcursor-theme"); ok {
			if v := strings.Trim(strings.TrimSpace(rest), `"`); c.Theme == "" && v != "" {
				c.Theme = v
			}
		} else if rest, ok := strings.CutPrefix(line, "xcursor-size"); ok && c.Size == 0 {
			c.Size = cursorrecord.ParseSize(rest)
		}
	}
	return c
}

// parseSway reads `seat <name> xcursor_theme <theme> [size]`.
func parseSway(text string) cursorrecord.Cursor {
	var c cursorrecord.Cursor
	for line := range strings.SplitSeq(text, "\n") {
		line, _, _ = strings.Cut(line, "#")
		tok := strings.Fields(line)
		if len(tok) < 4 || tok[0] != "seat" || tok[2] != "xcursor_theme" {
			continue
		}
		if c.Theme == "" {
			c.Theme = strings.Trim(tok[3], `"`)
		}
		if c.Size == 0 && len(tok) > 4 {
			c.Size = cursorrecord.ParseSize(tok[4])
		}
	}
	return c
}

// parseGTKSettings reads gtk-cursor-theme-name/-size.
func parseGTKSettings(text string) cursorrecord.Cursor {
	s := gtksettings.Parse(text)
	return cursorrecord.Cursor{Theme: s.CursorThemeName, Size: s.CursorThemeSize}
}

// parseIndexTheme reads the Inherits= of ~/.icons/default/index.theme
// (theme only).
func parseIndexTheme(text string) cursorrecord.Cursor {
	for line := range strings.SplitSeq(text, "\n") {
		key, value, ok := strings.Cut(line, "=")
		if !ok || strings.TrimSpace(key) != "Inherits" {
			continue
		}
		first, _, _ := strings.Cut(value, ",")
		return cursorrecord.Cursor{Theme: strings.TrimSpace(first)}
	}
	return cursorrecord.Cursor{}
}
