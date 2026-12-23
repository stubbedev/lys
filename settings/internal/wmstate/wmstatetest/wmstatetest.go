// Package wmstatetest answers for lys-wm in the tests of what asks it
// through wmstate.
package wmstatetest

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/lib/wmipc/wmclient"
)

// Results are the results lys-wm answers each request with, as its JSON;
// the zero Results are no lys-wm running.
type Results map[wmipc.Kind]string

func result[T any](r Results, kind wmipc.Kind) (T, error) {
	var v T
	if len(r) == 0 {
		return v, fmt.Errorf("lys-wm: %s: %w", kind, wmclient.ErrNotRunning)
	}
	line, ok := r[kind]
	if !ok {
		return v, fmt.Errorf("lys-wm: %s: %w", kind, wmipc.ErrNotFound)
	}
	if err := json.Unmarshal([]byte(line), &v); err != nil {
		return v, fmt.Errorf("lys-wm: %s: %w", kind, err)
	}
	return v, nil
}

// Outputs implements wmstate.LysWM.
func (r Results) Outputs(context.Context) ([]wmipc.Output, error) {
	return result[[]wmipc.Output](r, wmipc.KindOutputs)
}

// Workspaces implements wmstate.LysWM.
func (r Results) Workspaces(context.Context) ([]wmipc.Workspace, error) {
	return result[[]wmipc.Workspace](r, wmipc.KindWorkspaces)
}

// Windows implements wmstate.LysWM.
func (r Results) Windows(context.Context) ([]wmipc.Window, error) {
	return result[[]wmipc.Window](r, wmipc.KindWindows)
}

// Devices implements wmstate.LysWM.
func (r Results) Devices(context.Context) ([]wmipc.Device, error) {
	return result[[]wmipc.Device](r, wmipc.KindDevices)
}

// PickWindow implements wmstate.LysWM: without a result, a click on no
// window.
func (r Results) PickWindow(context.Context) (wmipc.WindowID, error) {
	return result[wmipc.WindowID](r, wmipc.KindPickWindow)
}

// Failing is a lys-wm whose every answer is Err.
type Failing struct{ Err error }

// Outputs implements wmstate.LysWM.
func (f Failing) Outputs(context.Context) ([]wmipc.Output, error) { return nil, f.Err }

// Workspaces implements wmstate.LysWM.
func (f Failing) Workspaces(context.Context) ([]wmipc.Workspace, error) { return nil, f.Err }

// Windows implements wmstate.LysWM.
func (f Failing) Windows(context.Context) ([]wmipc.Window, error) { return nil, f.Err }

// Devices implements wmstate.LysWM.
func (f Failing) Devices(context.Context) ([]wmipc.Device, error) { return nil, f.Err }

// PickWindow implements wmstate.LysWM.
func (f Failing) PickWindow(context.Context) (wmipc.WindowID, error) { return 0, f.Err }
