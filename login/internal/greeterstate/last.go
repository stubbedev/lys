// Package greeterstate is what the greeter remembers between its runs, in
// files beside its state file: the last user and the accessibility options.
package greeterstate

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/stubbedev/lys/lib/atomicfile"
)

// LastUserPath is the last-user file beside the session state file.
func LastUserPath(statePath string) string {
	return filepath.Join(filepath.Dir(statePath), "last-user")
}

// LoadLast reads a remembered value; "" when unset or unreadable.
func LoadLast(path string) string {
	data, err := os.ReadFile(path) //nolint:gosec // the greeter's own state file
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

// SaveLast persists a remembered value, creating its directory and replacing the
// file whole, so a crash leaves the old value or the new one.
func SaveLast(path, value string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil { //nolint:gosec // the greeter's state dir is not secret
		return fmt.Errorf("greeter state: create the directory of %s: %w", path, err)
	}
	if err := atomicfile.WriteFile(path, []byte(value), 0o644); err != nil {
		return fmt.Errorf("greeter state: write %s: %w", path, err)
	}
	return nil
}
