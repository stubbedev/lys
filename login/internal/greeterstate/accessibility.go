package greeterstate

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// SlowKeysDelay is how long a key is held before it counts with slow keys on.
const SlowKeysDelay = 300 * time.Millisecond

// A11yOption is an accessibility option of the login screen.
type A11yOption uint8

const (
	ScreenReader A11yOption = iota
	LargeText
	HighContrast
	StickyKeys
	SlowKeys
	// A11yOptions counts the options.
	A11yOptions
)

// a11yOption is one option: its name in the state file, and the lys-wm
// keyboard config it adds while on.
type a11yOption struct {
	name     string
	wmConfig func() string
}

var a11yOptions = [A11yOptions]a11yOption{
	ScreenReader: {name: "screen-reader", wmConfig: noConfig},
	LargeText:    {name: "large-text", wmConfig: noConfig},
	HighContrast: {name: "high-contrast", wmConfig: noConfig},
	StickyKeys:   {name: "sticky-keys", wmConfig: func() string { return "    sticky_keys: true\n" }},
	SlowKeys:     {name: "slow-keys", wmConfig: func() string { return fmt.Sprintf("    slow_keys: %d\n", SlowKeysDelay.Milliseconds()) }},
}

func noConfig() string { return "" }

func (o A11yOption) String() string { return a11yOptions[o].name }

// Accessibility is which options are on.
type Accessibility [A11yOptions]bool

// AccessibilityPath is the file of the options beside the state file.
func AccessibilityPath(statePath string) string {
	return filepath.Join(filepath.Dir(statePath), "accessibility")
}

// LoadAccessibility reads the remembered options, none when none were.
func LoadAccessibility(statePath string) (Accessibility, error) {
	path := AccessibilityPath(statePath)
	data, err := os.ReadFile(path) //nolint:gosec // the greeter's own state file
	if errors.Is(err, fs.ErrNotExist) {
		return Accessibility{}, nil
	}
	if err != nil {
		return Accessibility{}, fmt.Errorf("greeter state: read %s: %w", path, err)
	}
	return parseAccessibility(path, string(data))
}

func parseAccessibility(path, data string) (Accessibility, error) {
	var a Accessibility
	for line := range strings.Lines(data) {
		name := strings.TrimSpace(line)
		if name == "" {
			continue
		}
		i := slices.IndexFunc(a11yOptions[:], func(f a11yOption) bool { return f.name == name })
		if i < 0 {
			return Accessibility{}, fmt.Errorf("greeter state: %s names %q, not one of %v", path, name, a11yOptionNames())
		}
		a[i] = true
	}
	return a, nil
}

func a11yOptionNames() []string {
	names := make([]string, 0, A11yOptions)
	for _, f := range a11yOptions {
		names = append(names, f.name)
	}
	return names
}

// String is a as its file holds it.
func (a Accessibility) String() string {
	var b strings.Builder
	for o, on := range a {
		if on {
			b.WriteString(a11yOptions[o].name + "\n")
		}
	}
	return b.String()
}

// WMConfig is what a adds to lys-wm's input.keyboard.
func (a Accessibility) WMConfig() string {
	var b strings.Builder
	for o, on := range a {
		if on {
			b.WriteString(a11yOptions[o].wmConfig())
		}
	}
	return b.String()
}
