package brightness

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/shellbus"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// Interface is the brightness interface, which `lys-shell brightness`
// drives.
const Interface = "dev.stubbe.lys.Brightness1"

// Address is where the shell serves Interface.
var Address = dbusx.Address{Name: shellbus.Name, Path: shellbus.BrightnessPath, Interface: Interface}

const daemonTimeout = 5 * time.Second

// heldChange is a change and the floor it holds every device at.
type heldChange struct {
	change Change
	floor  float64
}

// setOutput moves every device driving output by c and returns their
// mean new level.
func setOutput(ctx context.Context, src Source, output string, c heldChange) (float64, error) {
	devices, err := src.Devices(ctx)
	if err != nil {
		return 0, fmt.Errorf("brightness: read devices: %w", err)
	}
	targets, err := ForOutput(devices, output)
	if err != nil {
		return 0, err
	}
	var sum float64
	for _, d := range targets {
		level := c.change.Target(d, c.floor)
		if err := src.Set(ctx, d.Name, level); err != nil {
			return 0, fmt.Errorf("brightness: set %s on %s: %w", d.Name, output, err)
		}
		sum += level
	}
	return sum / float64(len(targets)), nil
}

// Daemon is the dev.stubbe.lys.Brightness1 object: it changes the
// shell's own source, so the bar and the OSD follow every change.
type Daemon struct {
	src     Source
	focused func() (string, bool)
	floor   func() float64
	mu      sync.Mutex
}

// NewDaemon serves src; focused names the focused output and floor is
// the lowest level a change may leave.
func NewDaemon(src Source, focused func() (string, bool), floor func() float64) *Daemon {
	return &Daemon{src: src, focused: focused, floor: floor}
}

// ErrNoFocusedOutput is a change for the focused output while the
// compositor reports none.
var ErrNoFocusedOutput = errors.New("the compositor reports no focused output; name one with --output")

// target is output, or the focused output when it is empty.
func (d *Daemon) target(output string) (string, error) {
	if output != "" {
		return output, nil
	}
	name, ok := d.focused()
	if !ok {
		return "", ErrNoFocusedOutput
	}
	return name, nil
}

// Set changes output, or the focused output when it is empty, by c and
// returns the output and its new level. An output no device drives is
// ErrNoDevice.
func (d *Daemon) Set(ctx context.Context, output string, c Change) (string, float64, error) {
	output, err := d.target(output)
	if err != nil {
		return "", 0, err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	level, err := setOutput(ctx, d.src, output, heldChange{c, d.floor()})
	if err != nil {
		return "", 0, err
	}
	return output, level, nil
}

// Level is output's level, or the focused output's when it is empty,
// with the output's name. An output no device drives is ErrNoDevice.
func (d *Daemon) Level(ctx context.Context, output string) (string, float64, error) {
	output, err := d.target(output)
	if err != nil {
		return "", 0, err
	}
	devices, err := d.src.Devices(ctx)
	if err != nil {
		return "", 0, fmt.Errorf("brightness: read devices: %w", err)
	}
	driving, err := ForOutput(devices, output)
	if err != nil {
		return "", 0, err
	}
	level, _ := AveragePercentage(driving)
	return output, level, nil
}

// Apply changes output, or the focused output when it is empty, and
// returns the output and its new level.
func (d *Daemon) Apply(output string, relative bool, percent int32) (string, float64, *dbus.Error) {
	change, err := NewChange(relative, percent)
	if err != nil {
		return "", 0, dbusx.InvalidArgs(err.Error())
	}
	ctx, cancel := context.WithTimeout(context.Background(), daemonTimeout)
	defer cancel()
	name, level, err := d.Set(ctx, output, change)
	if err != nil {
		return "", 0, dbusx.Failed(err.Error())
	}
	return name, level, nil
}

// Levels is the mean level of the devices driving each of outputs that
// has one; an output no device drives is left out.
func (d *Daemon) Levels(outputs []string) (map[string]float64, *dbus.Error) {
	ctx, cancel := context.WithTimeout(context.Background(), daemonTimeout)
	defer cancel()
	devices, err := d.src.Devices(ctx)
	if err != nil {
		return nil, dbusx.Failed(fmt.Sprintf("brightness: read devices: %v", err))
	}
	return outputLevels(devices, outputs), nil
}

// outputLevels is the mean level of the devices driving each of outputs
// that devices drive.
func outputLevels(devices []Device, outputs []string) map[string]float64 {
	out := make(map[string]float64, len(outputs))
	for _, output := range outputs {
		driving, err := ForOutput(devices, output)
		if err != nil {
			continue
		}
		if level, ok := AveragePercentage(driving); ok {
			out[output] = level
		}
	}
	return out
}

// Export serves the daemon on conn until the returned func runs.
func (d *Daemon) Export(conn *dbus.Conn) (func(), error) {
	return dbusx.Export(conn, Address.Path, dbusx.Interface{Name: Address.Interface, Methods: d})
}
