package widgetipc

import (
	"errors"
	"math"
	"reflect"
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/shellbus/shellbustest"
)

var saved = Preset{ID: "saved", Label: "Saved", Icon: symbolic.Check}

// recordedDesktop has the widget gpu and no preset but saved.
type recordedDesktop struct {
	toasts  dbustest.Var[[]Toast]
	updates dbustest.Var[[]string]
}

func (d *recordedDesktop) ShowToast(toast Toast) error {
	if toast.Preset != "" && toast.Preset != saved.ID {
		return dbusx.ErrNotFound.Errorf("no toast preset is called %q", toast.Preset)
	}
	d.toasts.Update(func(toasts []Toast) []Toast { return append(toasts, toast) })
	return nil
}

func (d *recordedDesktop) Update(id, output string) error {
	if id != "gpu" {
		return dbusx.ErrNotFound.Errorf("no custom widget is called %q", id)
	}
	d.updates.Update(func(updates []string) []string { return append(updates, output) })
	return nil
}

func serve(t *testing.T) (*recordedDesktop, *Daemon, *Client) {
	t.Helper()
	bus := dbustest.Start(t)
	desktop := &recordedDesktop{}
	daemon := NewDaemon(desktop, Configured{Widgets: []string{"gpu"}, Presets: []Preset{saved}})
	shellbustest.Serve(t, bus.Conn(t), daemon.Export)
	return desktop, daemon, NewClient(bus.Conn(t))
}

func TestAToastArrivesAsItWasSent(t *testing.T) {
	desktop, _, client := serve(t)
	toasts := []Toast{
		{Label: "Saved"},
		{Preset: "saved", Percentage: new(0.0)},
		{Label: "Loud", Percentage: new(140.0)},
		{Label: "x", Icon: symbolic.Check, Class: "warning", DurationMS: 900},
	}
	for _, toast := range toasts {
		if err := client.ShowToast(t.Context(), toast); err != nil {
			t.Errorf("%+v: %v", toast, err)
		}
	}
	if got := desktop.toasts.Load(); !reflect.DeepEqual(got, toasts) {
		t.Errorf("shown %+v, want %+v", got, toasts)
	}
	if err := client.ShowToast(t.Context(), Toast{Preset: "nope"}); !errors.Is(err, dbusx.ErrNotFound) {
		t.Errorf("an unknown preset: %v, want %v", err, dbusx.ErrNotFound)
	}
	for _, percentage := range []float64{-2, -0.5, math.NaN()} {
		if err := client.ShowToast(t.Context(), Toast{Label: "x", Percentage: &percentage}); !errors.Is(err, dbusx.ErrInvalidArgs) {
			t.Errorf("a bar of %v%%: %v, want %v", percentage, err, dbusx.ErrInvalidArgs)
		}
	}
	if got := len(desktop.toasts.Load()); got != len(toasts) {
		t.Errorf("%d toasts were shown, want %d", got, len(toasts))
	}
}

func TestAnUpdateReachesOnlyAKnownWidget(t *testing.T) {
	desktop, _, client := serve(t)
	if err := client.Update(t.Context(), "gpu", "72"); err != nil {
		t.Error(err)
	}
	if err := client.Update(t.Context(), "cpu", "1"); !errors.Is(err, dbusx.ErrNotFound) {
		t.Errorf("an unknown widget: %v, want %v", err, dbusx.ErrNotFound)
	}
	if got := desktop.updates.Load(); !slices.Equal(got, []string{"72"}) {
		t.Errorf("the updates are %q", got)
	}
}

func TestWhatIsConfiguredIsReadAsItIsNow(t *testing.T) {
	_, daemon, client := serve(t)
	for _, next := range []Configured{{Widgets: []string{"gpu"}, Presets: []Preset{saved}}, {Widgets: []string{"cpu", "gpu"}, Presets: []Preset{{ID: "bare"}, saved}}, {}} {
		daemon.SetConfigured(next)
		if got, err := client.Widgets(t.Context()); err != nil || !slices.Equal(got, next.Widgets) {
			t.Errorf("the widgets are %q, %v, want %q", got, err, next.Widgets)
		}
		if got, err := client.Presets(t.Context()); err != nil || !slices.Equal(got, next.Presets) {
			t.Errorf("the presets are %+v, %v, want %+v", got, err, next.Presets)
		}
	}
}

func TestWithoutAShellNothingIsShown(t *testing.T) {
	client := NewClient(dbustest.Start(t).Conn(t))
	_, err := client.Widgets(t.Context())
	_, presetsErr := client.Presets(t.Context())
	for what, err := range map[string]error{
		"toast": client.ShowToast(t.Context(), Toast{Label: "x"}), "update": client.Update(t.Context(), "gpu", "1"), "widgets": err,
		"presets": presetsErr,
	} {
		if !errors.Is(err, dbusx.ErrNotRunning) {
			t.Errorf("%s: %v, want %v", what, err, dbusx.ErrNotRunning)
		}
	}
}
