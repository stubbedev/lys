package brightness

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/stubbedev/lys/desktop/feed"
	"github.com/stubbedev/lys/desktop/service/backlight"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/shell/service/brightnessipc"
)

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

// Watch runs changed after every change of a level or of the outputs until
// stop, which returns once it runs no more.
func (o *Outputs) Watch(changed func()) (stop func(), err error) {
	moved, stopMoved, err := o.src.Subscribe(context.Background())
	if err != nil {
		return nil, fmt.Errorf("brightness: follow the devices: %w", err)
	}
	plugged, stopPlugged := o.plugged.Subscribe()
	var following sync.WaitGroup
	for _, changes := range []<-chan struct{}{moved, plugged} {
		following.Go(func() {
			for range changes {
				changed()
			}
		})
	}
	return func() {
		stopPlugged()
		stopMoved()
		following.Wait()
	}, nil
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
func (o *Outputs) Set(ctx context.Context, output string, c brightnessipc.Change) (float64, error) {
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
		target := Target(c, d, floor)
		if err := o.src.Set(ctx, d.Name, target); err != nil {
			return 0, fmt.Errorf("brightness: set %s on %s: %w", d.Name, output, err)
		}
		d.Brightness = backlight.RawLevel(target, d.Max)
		sum += d.Percentage()
	}
	return sum / float64(len(drivers)), nil
}

// Level is output's level; it fails as Set does.
func (o *Outputs) Level(ctx context.Context, output string) (brightnessipc.Level, error) {
	output, err := o.named(output)
	if err != nil {
		return brightnessipc.Level{}, err
	}
	drivers, err := o.drivers(ctx, output)
	if err != nil {
		return brightnessipc.Level{}, err
	}
	percent, _ := AveragePercentage(drivers)
	return brightnessipc.Level{Output: output, Percent: percent}, nil
}

// Levels is the level of each output a device drives, sorted by output.
func (o *Outputs) Levels(ctx context.Context) ([]brightnessipc.Level, error) {
	devices, err := o.devices(ctx)
	if err != nil {
		return nil, err
	}
	connected := *o.connected.Load()
	levels := make([]brightnessipc.Level, 0, len(connected))
	for _, output := range connected {
		if percent, ok := AveragePercentage(driving(devices, output)); ok {
			levels = append(levels, brightnessipc.Level{Output: output, Percent: percent})
		}
	}
	return levels, nil
}

// Target is the percentage d moves to by c, a step counting from d's rounded
// level, held between floor and 100. A positive floor never rounds to a dark
// panel: it is at least one raw step of d.
func Target(c brightnessipc.Change, d Device, floor float64) float64 {
	return min(max(c.From(math.Round(d.Percentage())), deviceFloor(d, floor)), 100)
}

func deviceFloor(d Device, floor float64) float64 {
	if floor <= 0 || d.Max == 0 {
		return max(floor, 0)
	}
	return max(floor, 100/float64(d.Max))
}
