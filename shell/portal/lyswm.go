package portal

import (
	"context"
	"errors"

	"github.com/stubbedev/lys/desktop/service/lyswm"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/lib/wmipc/wmclient"
)

// lysWM is what the portal asks the running lys-wm; every question of
// it fails with wmclient.ErrNotRunning on another compositor.
type lysWM struct{ client *wmclient.Client }

func (l lysWM) windows() ([]wmipc.Window, error) { return l.client.Windows(context.Background()) }

// focusedOutput is the output lys-wm says is focused.
func (l lysWM) focusedOutput() (string, error) {
	outs, err := l.client.Outputs(context.Background())
	if err != nil {
		return "", err
	}
	for _, o := range outs {
		if o.Focused {
			return o.Name, nil
		}
	}
	return "", errors.New("lys-wm focuses no output")
}

// windowTitles are the windows' titles by the identifiers a window share
// names them by; none where lys-wm does not run.
func (l lysWM) windowTitles() map[string]string {
	if !l.client.Found() {
		return nil
	}
	windows, err := l.windows()
	if err != nil {
		warnf("screen shares: no window titles: %v", err)
		return nil
	}
	titles := make(map[string]string, len(windows))
	for _, w := range windows {
		titles[w.ID.ToplevelIdentifier()] = w.Title
	}
	return titles
}

// watchOutputs ticks after each change of the outputs, until lys-wm is
// gone.
func (l lysWM) watchOutputs() (<-chan struct{}, func(), error) {
	w, err := lyswm.Watch(context.Background(), l.client, wmipc.EventOutput)
	if err != nil {
		return nil, nil, err
	}
	return w.Ticks(), w.Close, nil
}

func (l lysWM) offersVirtualOutputs() (bool, error) {
	return l.client.OffersVirtualOutputs(context.Background())
}

// createOutput makes a virtual output of the size.
func (l lysWM) createOutput(size virtualSize) (string, error) {
	return l.client.CreateOutput(context.Background(), wmipc.CreateOutputParams{
		Mode:  wmipc.Mode{Width: int(size.width), Height: int(size.height), RefreshMHz: virtualRefreshMHz},
		Scale: virtualScale,
	})
}

func (l lysWM) removeOutput(name string) error {
	return l.client.RemoveOutput(context.Background(), name)
}

func (l lysWM) offersCapture() (bool, error) {
	if !l.client.Found() {
		return false, nil
	}
	return l.client.OffersCapture(context.Background())
}

func (l lysWM) capture() (*wmclient.Capture, error) { return l.client.Capture(context.Background()) }
