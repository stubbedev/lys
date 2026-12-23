// Package wmstate asks the running lys-wm what it knows about the hardware
// and its windows, so that the pages show what a display or a device can
// do rather than guess.
package wmstate

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/lib/wmipc/wmclient"
)

// LysWM answers what the pages ask of the running lys-wm: a
// *wmclient.Client, or a fake.
type LysWM interface {
	Outputs(ctx context.Context) ([]wmipc.Output, error)
	Workspaces(ctx context.Context) ([]wmipc.Workspace, error)
	Windows(ctx context.Context) ([]wmipc.Window, error)
	Devices(ctx context.Context) ([]wmipc.Device, error)
	PickWindow(ctx context.Context) (wmipc.WindowID, error)
}

// ErrNoWindow is a pick that ended on no window.
var ErrNoWindow = errors.New("wmstate: the click was on no window")

// ErrWindowGone is a picked window that closed before it could be read.
var ErrWindowGone = errors.New("wmstate: the picked window closed before it could be read")

// ErrOutdated is a running lys-wm older than this lys-settings, which does
// not answer what was asked.
var ErrOutdated = errors.New("wmstate: the running lys-wm predates what lys-settings asks of it")

func ask[T any](request func(context.Context) (T, error)) (T, error) {
	v, err := request(context.Background())
	if other, ok := errors.AsType[*wmclient.VersionError](err); ok && other.Server < wmipc.Version {
		return v, fmt.Errorf("%w: %w", ErrOutdated, err)
	}
	return v, err
}

// Capabilities is what each output lys-wm shows can do, by connector name.
// An output that is off is not among them: lys-wm reads what an output can
// do only while it shows it.
func Capabilities(wm LysWM) (map[string]wmipc.OutputCapabilities, error) {
	outputs, err := ask(wm.Outputs)
	if err != nil {
		return nil, err
	}
	out := make(map[string]wmipc.OutputCapabilities, len(outputs))
	for _, o := range outputs {
		out[o.Name] = o.Capabilities
	}
	return out, nil
}

// Devices are the connected input devices, in the order lys-wm lists
// them, each with the input section that configures it.
func Devices(wm LysWM) ([]wmipc.Device, error) { return ask(wm.Devices) }

// Pointers are the connected devices one of lys-wm's input sections
// configures, in the order lys-wm lists them.
func Pointers(wm LysWM) ([]wmipc.Device, error) {
	devices, err := Devices(wm)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(devices, func(d wmipc.Device) bool { return d.Class == wmipc.ClassNone }), nil
}

// PickWindow waits for the next click in the session and answers the
// window under it; Escape cancels it with lys-wm's error.
func PickWindow(wm LysWM) (wmipc.Window, error) {
	id, err := ask(wm.PickWindow)
	if errors.Is(err, wmipc.ErrNotFound) {
		return wmipc.Window{}, ErrNoWindow
	}
	if err != nil {
		return wmipc.Window{}, err
	}
	windows, err := ask(wm.Windows)
	if err != nil {
		return wmipc.Window{}, err
	}
	i := slices.IndexFunc(windows, func(w wmipc.Window) bool { return w.ID == id })
	if i < 0 {
		return wmipc.Window{}, fmt.Errorf("%w: window %d", ErrWindowGone, id)
	}
	return windows[i], nil
}

// RunningApps are the app IDs of the windows lys-wm shows, each once, in
// order.
func RunningApps(wm LysWM) ([]string, error) {
	windows, err := ask(wm.Windows)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(windows))
	for _, w := range windows {
		if w.AppID != "" {
			ids = append(ids, w.AppID)
		}
	}
	slices.Sort(ids)
	return slices.Compact(ids), nil
}

// Workspaces are the IDs of the workspaces lys-wm keeps, each once, in
// order.
func Workspaces(wm LysWM) ([]int, error) {
	workspaces, err := ask(wm.Workspaces)
	if err != nil {
		return nil, err
	}
	ids := make([]int, len(workspaces))
	for i, w := range workspaces {
		ids[i] = w.ID
	}
	slices.Sort(ids)
	return slices.Compact(ids), nil
}
