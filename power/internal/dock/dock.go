// Package dock tells whether the laptop sits at a desk: an external
// display is connected. It reads the DRM connectors in sysfs, and
// recognizes the kernel uevents that announce a connector change.
package dock

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/stubbedev/lys/lib/kernfs"
	"github.com/stubbedev/lys/power/charge"
	"github.com/stubbedev/lys/power/internal/sysfs"
)

var connectorName = regexp.MustCompile(`^card[0-9]+-(.+)$`)

var notExternal = []string{"eDP-", "LVDS-", "DSI-", "Writeback-", "Virtual-"}

// Read is the dock state the connectors under sysDir/class/drm show:
// docked while an external connector is connected, unknown without any
// connector to tell by.
func Read(sysDir string) (charge.Dock, error) {
	dir := filepath.Join(sysDir, kernfs.ClassDir, kernfs.DRM)
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return charge.DockUnknown, nil
	}
	if err != nil {
		return 0, fmt.Errorf("reading the display connectors in %s: %w", dir, err)
	}
	connectors := 0
	for _, entry := range entries {
		match := connectorName.FindStringSubmatch(entry.Name())
		if match == nil {
			continue
		}
		connectors++
		if !external(match[1]) {
			continue
		}
		status, err := sysfs.ReadTrim(filepath.Join(dir, entry.Name(), "status"))
		if err != nil {
			return 0, err
		}
		if status == "connected" {
			return charge.DockDocked, nil
		}
	}
	if connectors == 0 {
		return charge.DockUnknown, nil
	}
	return charge.DockUndocked, nil
}

func external(connector string) bool {
	for _, prefix := range notExternal {
		if strings.HasPrefix(connector, prefix) {
			return false
		}
	}
	return true
}
