package brightness

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/desktop/drmconn"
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

// ForOutput picks the devices that drive output: the backlights and
// DDC/CI monitors wired to its connector, else, for an internal panel,
// the backlights wired to no connector. Of several backlights only the
// best kind is kept (firmware, then platform, then raw), as the kernel's
// backlight ABI advises.
func ForOutput(devices []Device, output string) ([]Device, error) {
	picked := slices.DeleteFunc(slices.Clone(devices), func(d Device) bool { return d.Connector != output })
	if len(picked) == 0 && internalPanel(output) {
		picked = slices.DeleteFunc(slices.Clone(devices), func(d Device) bool { return d.Connector != "" || d.Type == TypeDDC })
	}
	if len(picked) == 0 {
		return nil, noDeviceError(devices, output)
	}
	best := -1
	for _, d := range picked {
		if d.Type != TypeDDC && (best < 0 || typeRank(d.Type) < best) {
			best = typeRank(d.Type)
		}
	}
	return slices.DeleteFunc(picked, func(d Device) bool {
		return d.Type != TypeDDC && typeRank(d.Type) != best
	}), nil
}

// ErrNoDevice is an output no backlight or DDC/CI monitor drives.
var ErrNoDevice = errors.New("no backlight or DDC/CI monitor drives the output")

// noDeviceErr is ErrNoDevice for one output, naming those that have one.
type noDeviceErr struct{ message string }

func (e noDeviceErr) Error() string { return e.message }

func (noDeviceErr) Is(target error) bool { return target == ErrNoDevice }

func noDeviceError(devices []Device, output string) error {
	var wired []string
	for _, d := range devices {
		if d.Connector != "" && !slices.Contains(wired, d.Connector) {
			wired = append(wired, d.Connector)
		}
	}
	if len(wired) == 0 {
		return noDeviceErr{"no backlight or DDC/CI monitor drives output " + output}
	}
	slices.Sort(wired)
	return noDeviceErr{fmt.Sprintf("no backlight or DDC/CI monitor drives output %s (outputs with one: %s)", output, strings.Join(wired, ", "))}
}
