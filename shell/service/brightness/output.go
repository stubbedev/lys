package brightness

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/desktop/drmconn"
	"github.com/stubbedev/lys/lib/dbusx"
)

func (hw hardware) i2cConnector(bus uint32) (string, error) {
	adapter, err := filepath.EvalSymlinks(filepath.Join(hw.i2cAdapterDir, i2cNodePrefix+strconv.FormatUint(uint64(bus), 10)))
	if err != nil {
		return "", fmt.Errorf("brightness: resolve i2c adapter %d: %w", bus, err)
	}
	if name := drmconn.Ancestor(adapter); name != "" {
		return name, nil
	}
	entries, err := os.ReadDir(hw.drmDir)
	if err != nil {
		return "", fmt.Errorf("brightness: list DRM connectors: %w", err)
	}
	for _, entry := range entries {
		name, ok := drmconn.Name(entry.Name())
		if !ok {
			continue
		}
		if ddc, err := filepath.EvalSymlinks(filepath.Join(hw.drmDir, entry.Name(), "ddc")); err == nil && ddc == adapter {
			return name, nil
		}
	}
	return "", nil
}

func internalPanel(output string) bool {
	for _, prefix := range []string{"eDP-", "LVDS-", "DSI-"} {
		if strings.HasPrefix(output, prefix) {
			return true
		}
	}
	return false
}

func typeRank(t Type) int {
	switch t {
	case TypeFirmware:
		return 0
	case TypePlatform:
		return 1
	}
	return 2
}

// driving picks the devices that drive output: the backlights and
// DDC/CI monitors wired to its connector, else, for an internal panel,
// the backlights wired to no connector. Of several backlights only the
// best kind is kept (firmware, then platform, then raw), as the kernel's
// backlight ABI advises.
func driving(devices []Device, output string) []Device {
	picked := slices.DeleteFunc(slices.Clone(devices), func(d Device) bool { return d.Connector != output })
	if len(picked) == 0 && internalPanel(output) {
		picked = slices.DeleteFunc(slices.Clone(devices), func(d Device) bool { return d.Connector != "" || d.Type == TypeDDC })
	}
	best := -1
	for _, d := range picked {
		if d.Type != TypeDDC && (best < 0 || typeRank(d.Type) < best) {
			best = typeRank(d.Type)
		}
	}
	return slices.DeleteFunc(picked, func(d Device) bool {
		return d.Type != TypeDDC && typeRank(d.Type) != best
	})
}

// forOutput is the devices that drive output, or ErrUnavailable naming
// the outputs that have one.
func forOutput(devices []Device, output string) ([]Device, error) {
	picked := driving(devices, output)
	if len(picked) == 0 {
		return nil, undriven(devices, output)
	}
	return picked, nil
}

func undriven(devices []Device, output string) error {
	var wired []string
	for _, d := range devices {
		if d.Connector != "" && !slices.Contains(wired, d.Connector) {
			wired = append(wired, d.Connector)
		}
	}
	if len(wired) == 0 {
		return dbusx.ErrUnavailable.Errorf("no backlight or DDC/CI monitor drives output %s", output)
	}
	slices.Sort(wired)
	return dbusx.ErrUnavailable.Errorf("no backlight or DDC/CI monitor drives output %s (outputs with one: %s)", output, strings.Join(wired, ", "))
}
