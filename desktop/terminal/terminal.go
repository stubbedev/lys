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

// Fallbacks are the terminals looked for on $PATH, in order, when
// neither the setting nor $TERMINAL names one.
var Fallbacks = []string{
	"foot", "kitty", "alacritty", "wezterm", "ghostty", "gnome-terminal", "konsole", "xterm",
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
// $PATH; a *NotFoundError when there is none.
func Detect(configured string) (string, error) {
	if t := strings.TrimSpace(configured); t != "" {
		return t, nil
	}
	if t := strings.TrimSpace(os.Getenv("TERMINAL")); t != "" {
		return t, nil
	}
	for _, candidate := range Fallbacks {
		if onPath(candidate) {
			return candidate, nil
		}
	}
	return "", &NotFoundError{Candidates: Fallbacks}
}

// onPath reports whether program is a regular file in some $PATH
// directory.
func onPath(program string) bool {
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		if st, err := os.Stat(filepath.Join(dir, program)); err == nil && st.Mode().IsRegular() { //nolint:gosec // a PATH lookup
			return true
		}
	}
	return false
}
