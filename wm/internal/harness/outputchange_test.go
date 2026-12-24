package harness

import (
	"errors"
	"image"
	"reflect"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/lib/wmipc/wmclient"
	"github.com/stubbedev/lys/wm/internal/backend"
	"github.com/stubbedev/lys/wm/internal/backend/headless"
	"github.com/stubbedev/lys/wm/internal/compositor"
	"github.com/stubbedev/lys/wm/internal/wm"
)

func startWithMonitor(t *testing.T, configure func(*compositor.Config)) *Harness {
	t.Helper()
	h := StartWith(t, configure, small)
	h.Do(func(b *headless.Backend, _ *compositor.Compositor) error {
		_, err := b.AddOutput(
			backend.Mode{Size: image.Pt(200, 100), RefreshMHz: 60000, Preferred: true},
			backend.Mode{Size: image.Pt(120, 80), RefreshMHz: 60000},
			backend.Mode{Size: image.Pt(120, 80), RefreshMHz: 143912},
		)
		return err
	})
	return h
}

func change(h *Harness, p wmipc.SetOutputParams) error {
	p.Name = "HEADLESS-2"
	return h.lysWM().SetOutput(h.t.Context(), p)
}

func TestAnOutputChangesUntilTheNextReload(t *testing.T) {
	t.Parallel()
	var cfg compositor.Config
	h := startWithMonitor(t, func(c *compositor.Config) { cfg = *c })
	monitor := func() wmipc.Output { return outputNamed(t, query(h, (*wmclient.Client).Outputs), "HEADLESS-2") }
	before := monitor()
	for name, tc := range map[string]struct {
		change wmipc.SetOutputParams
		want   func(*wmipc.Output)
	}{
		"the fastest of a size": {wmipc.SetOutputParams{Mode: &wmipc.Mode{Width: 120, Height: 80}}, func(o *wmipc.Output) {
			o.Mode, o.Rect.Width, o.Rect.Height = wmipc.Mode{Width: 120, Height: 80, RefreshMHz: 143912}, 120, 80
		}},
		"a rate that is near": {wmipc.SetOutputParams{Mode: &wmipc.Mode{Width: 120, Height: 80, RefreshMHz: 59940}}, func(o *wmipc.Output) {
			o.Mode, o.Rect.Width, o.Rect.Height = wmipc.Mode{Width: 120, Height: 80, RefreshMHz: 60000}, 120, 80
		}},
		"a scale":    {wmipc.SetOutputParams{Scale: 2}, func(o *wmipc.Output) { o.Scale, o.Rect.Width, o.Rect.Height = 2, 100, 50 }},
		"a rotation": {wmipc.SetOutputParams{Transform: wmipc.Transform90}, func(o *wmipc.Output) { o.Transform, o.Rect.Width, o.Rect.Height = wmipc.Transform90, 100, 200 }},
	} {
		if err := change(h, tc.change); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		want := before
		tc.want(&want)
		if got := monitor(); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: the output is %+v, want %+v", name, got, want)
		}
		h.Do(func(_ *headless.Backend, c *compositor.Compositor) error { return c.Reconfigure(cfg) })
		if got := monitor(); !reflect.DeepEqual(got, before) {
			t.Fatalf("%s: after a reload the output is %+v, want %+v", name, got, before)
		}
	}
}

func TestAnOutputGoesAndComesBackWithWhatItWasGiven(t *testing.T) {
	t.Parallel()
	h := startWithMonitor(t, func(*compositor.Config) {})
	if err := change(h, wmipc.SetOutputParams{Enabled: new(false)}); err != nil {
		t.Fatal(err)
	}
	if outputs := query(h, (*wmclient.Client).Outputs); len(outputs) != 1 {
		t.Fatalf("outputs %+v, want HEADLESS-2 gone", outputs)
	}
	size := wmipc.Mode{Width: 120, Height: 80, RefreshMHz: 60000}
	modes := query(h, (*wmclient.Client).OutputModes)
	want := []wmipc.OfferedMode{
		{Width: 200, Height: 100, RefreshMHz: 60000, Preferred: true}, {Mode: size}, {Width: 120, Height: 80, RefreshMHz: 143912},
	}
	if len(modes) != 2 || !modes[0].Enabled || !modes[0].Modes[0].Current || modes[1].Output != "HEADLESS-2" || modes[1].Enabled || !reflect.DeepEqual(modes[1].Modes, want) {
		t.Fatalf("modes %+v, want those of both and only HEADLESS-1 on", modes)
	}
	if err := change(h, wmipc.SetOutputParams{Mode: &size, Scale: 2}); err != nil {
		t.Fatal(err)
	}
	if outputs := query(h, (*wmclient.Client).Outputs); len(outputs) != 1 {
		t.Fatalf("a mode turned the output on: %+v", outputs)
	}
	if err := change(h, wmipc.SetOutputParams{Enabled: new(true)}); err != nil {
		t.Fatal(err)
	}
	if got := outputNamed(t, query(h, (*wmclient.Client).Outputs), "HEADLESS-2"); got.Mode != size || got.Scale != 2 {
		t.Errorf("the output came back as %+v, want the mode and the scale it was given", got)
	}
	if modes := query(h, (*wmclient.Client).OutputModes); !modes[1].Enabled || !modes[1].Modes[1].Current {
		t.Errorf("modes %+v, want the second of HEADLESS-2 shown", modes[1])
	}
}

func TestAChangeAnOutputCannotTakeIsRefused(t *testing.T) {
	t.Parallel()
	h := startWithMonitor(t, func(c *compositor.Config) {
		c.Outputs.Named = []compositor.OutputRule{{Match: wm.OutputMatch{Name: "HEADLESS-1"}, Disabled: true}}
	})
	before := query(h, (*wmclient.Client).Outputs)
	for name, tc := range map[string]struct {
		change wmipc.SetOutputParams
		want   string
	}{
		"a size it has not": {wmipc.SetOutputParams{Mode: &wmipc.Mode{Width: 121, Height: 80}}, "no mode 121x80"},
		"a rate it has not": {wmipc.SetOutputParams{Mode: &wmipc.Mode{Width: 120, Height: 80, RefreshMHz: 75000}}, "no mode 120x80"},
		"a scale too large": {wmipc.SetOutputParams{Scale: 40}, "scale 40 is outside"},
		"the only one off":  {wmipc.SetOutputParams{Enabled: new(false)}, wmipc.ErrNoOutputLit.Message},
	} {
		if err := change(h, tc.change); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v, want an error naming %q", name, err, tc.want)
		}
	}
	if err := h.lysWM().SetOutput(t.Context(), wmipc.SetOutputParams{Name: "DP-9", Scale: 2}); !errors.Is(err, wmipc.ErrNotFound) {
		t.Errorf("an output there is not: %v", err)
	}
	if after := query(h, (*wmclient.Client).Outputs); !reflect.DeepEqual(before, after) {
		t.Errorf("refused changes made %+v of %+v", after, before)
	}
}
