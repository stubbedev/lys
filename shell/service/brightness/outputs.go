package brightness

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/stubbedev/lys/desktop/feed"
	"github.com/stubbedev/lys/desktop/service/backlight"
	"github.com/stubbedev/lys/lib/dbusx"
)

// Level is how bright an output is, in percent.
type Level struct {
	Output  string
	Percent float64
}

// Outputs is the brightness of each of the session's outputs, read from
// and set on the shell's own source, so the bar and the OSD follow every
// change. An output "" is the focused one.
type Outputs struct {
	src     Source
	focused func() (string, bool)
	floor   func() float64
	// connected are the session's outputs, sorted, and plugged ticks when
	// they change.
	connected atomic.Pointer[[]string]
	plugged   *feed.Tick
	// setting keeps two steps from starting at the same level.
	setting sync.Mutex
}

// NewOutputs is the outputs src drives; focused names the focused output
// and floor is the lowest level a change may leave. There is none until
// SetConnected names them.
func NewOutputs(src Source, focused func() (string, bool), floor func() float64) *Outputs {
	o := &Outputs{src: src, focused: focused, floor: floor, plugged: feed.NewTick()}
	o.connected.Store(&[]string{})
	return o
}

// SetConnected names the session's outputs, in any order.
func (o *Outputs) SetConnected(names []string) {
	sorted := slices.Sorted(slices.Values(names))
	if !slices.Equal(*o.connected.Swap(&sorted), sorted) {
		feed.Notify(o.plugged)
	}
}

var errNoFocusedOutput = dbusx.ErrNotFound.Errorf("the compositor reports no focused output; name one")

func (o *Outputs) named(output string) (string, error) {
	if output == "" {
		name, ok := o.focused()
		if !ok {
			return "", errNoFocusedOutput
		}
		return name, nil
	}
	connected := *o.connected.Load()
	if _, ok := slices.BinarySearch(connected, output); !ok {
		return "", dbusx.ErrNotFound.Errorf("no output %s (outputs: %s)", output, strings.Join(connected, ", "))
	}
	return output, nil
}

func (o *Outputs) devices(ctx context.Context) ([]Device, error) {
	devices, err := o.src.Devices(ctx)
	if err != nil {
		return nil, fmt.Errorf("brightness: read devices: %w", err)
	}
	return devices, nil
}

func (o *Outputs) drivers(ctx context.Context, output string) ([]Device, error) {
	devices, err := o.devices(ctx)
	if err != nil {
		return nil, err
	}
	return forOutput(devices, output)
}

// Set changes output by c and returns its new level. An output the
// session does not have, or none in focus, is ErrNotFound, and one no
// device drives ErrUnavailable.
func (o *Outputs) Set(ctx context.Context, output string, c Change) (float64, error) {
	output, err := o.named(output)
	if err != nil {
		return 0, err
	}
	o.setting.Lock()
	defer o.setting.Unlock()
	drivers, err := o.drivers(ctx, output)
	if err != nil {
		return 0, err
	}
	floor := o.floor()
	var sum float64
	for _, d := range drivers {
		target := c.Target(d, floor)
		if err := o.src.Set(ctx, d.Name, target); err != nil {
			return 0, fmt.Errorf("brightness: set %s on %s: %w", d.Name, output, err)
		}
		d.Brightness = backlight.RawLevel(target, d.Max)
		sum += d.Percentage()
	}
	return sum / float64(len(drivers)), nil
}

// Level is output's level; it fails as Set does.
func (o *Outputs) Level(ctx context.Context, output string) (Level, error) {
	output, err := o.named(output)
	if err != nil {
		return Level{}, err
	}
	drivers, err := o.drivers(ctx, output)
	if err != nil {
		return Level{}, err
	}
	percent, _ := AveragePercentage(drivers)
	return Level{Output: output, Percent: percent}, nil
}

// Levels is the level of each output a device drives, sorted by output.
func (o *Outputs) Levels(ctx context.Context) ([]Level, error) {
	devices, err := o.devices(ctx)
	if err != nil {
		return nil, err
	}
	connected := *o.connected.Load()
	levels := make([]Level, 0, len(connected))
	for _, output := range connected {
		if percent, ok := AveragePercentage(driving(devices, output)); ok {
			levels = append(levels, Level{Output: output, Percent: percent})
		}
	}
	return levels, nil
}
