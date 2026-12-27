// Package terminal finds the terminal emulator a command or a
// Terminal=true app runs in, as every lys component finds it: the
// launcher's terminal setting, then $TERMINAL, then the first known
// terminal on $PATH.
package terminal

import (
	"os"
	"path/filepath"
	"strings"
)

// Default is the terminal that lys installs and starts when nothing else is
// set up.
const Default = "ghostty"

// Fallbacks are the terminals looked for on $PATH, in order, when
// neither the setting nor $TERMINAL names one.
var Fallbacks = []string{
	Default, "foot", "kitty", "alacritty", "wezterm", "gnome-terminal", "konsole", "xterm",
}

// NotFoundError is no terminal emulator to run a command in: the
// launcher's terminal setting names none, $TERMINAL is unset, and none of
// Candidates is on $PATH.
type NotFoundError struct {
	Candidates []string
}

func (e *NotFoundError) Error() string {
	return "no terminal emulator: launcher.terminal names none, $TERMINAL is unset, and none of " +
		strings.Join(e.Candidates, ", ") + " is on $PATH"
}

// Detect is the terminal emulator to run in: configured, the launcher's
// terminal setting, then $TERMINAL, then the first of Fallbacks on
// $PATH, both read through getenv; a *NotFoundError when there is none.
func Detect(configured string, getenv func(string) string) (string, error) {
	if t := strings.TrimSpace(configured); t != "" {
		return t, nil
	}
	if t := strings.TrimSpace(getenv("TERMINAL")); t != "" {
		return t, nil
	}
	path := getenv("PATH")
	for _, candidate := range Fallbacks {
		if onPath(path, candidate) {
			return candidate, nil
		}
	}
	return "", &NotFoundError{Candidates: Fallbacks}
}

// onPath reports whether program is a regular file in some directory of
// the search path path.
func onPath(path, program string) bool {
	for _, dir := range filepath.SplitList(path) {
		if st, err := os.Stat(filepath.Join(dir, program)); err == nil && st.Mode().IsRegular() {
			return true
		}
	}
	return false
}
