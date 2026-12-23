package brightness

import (
	"errors"
	"maps"
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/service/backlight/backlighttest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/shell/service/brightnessipc"
)

const testFloor = 5

var (
	panel   = Device{Name: "intel_backlight", Type: TypeRaw, Brightness: 500, Max: 1000, Connector: "eDP-1"}
	monitor = Device{Name: "ddci2c-6", Type: TypeDDC, Brightness: 40, Max: 100, Connector: "DP-2"}
)

// laptop is a laptop with panel in focus, monitor, and HDMI-A-1, which
// nothing dims.
func laptop(src Source) *Outputs {
	o := NewOutputs(src, func() (string, bool) { return "eDP-1", true }, func() float64 { return testFloor })
	o.SetConnected([]string{"eDP-1", "HDMI-A-1", "DP-2"})
	return o
}

func mustAbsolute(t *testing.T, percent float64) brightnessipc.Change {
	t.Helper()
	c, err := brightnessipc.Absolute(percent)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestSetMovesOnlyTheNamedOrFocusedOutput(t *testing.T) {
	src := backlighttest.NewSource(panel, monitor)
	o := laptop(src)
	for _, step := range []struct {
		output string
		change brightnessipc.Change
		level  float64
		raw    map[string]uint32
	}{
		{"DP-2", brightnessipc.Relative(15), 55, map[string]uint32{panel.Name: 500, monitor.Name: 55}},
		{"", mustAbsolute(t, 62.5), 62.5, map[string]uint32{panel.Name: 625, monitor.Name: 55}},
		{"eDP-1", brightnessipc.Relative(-100), testFloor, map[string]uint32{panel.Name: 50, monitor.Name: 55}},
	} {
		level, err := o.Set(t.Context(), step.output, step.change)
		if err != nil || level != step.level || !maps.Equal(src.Raw(), step.raw) {
			t.Errorf("%+v on %q = %v, %v and leaves %v; want %v and %v", step.change, step.output, level, err, src.Raw(), step.level, step.raw)
		}
	}
}

func TestSetAnswersTheLevelTheDeviceTook(t *testing.T) {
	coarse := Device{Name: "acpi_video0", Type: TypeFirmware, Max: 8, Connector: "eDP-1"}
	o := laptop(backlighttest.NewSource(coarse))
	level, err := o.Set(t.Context(), "eDP-1", mustAbsolute(t, 60))
	if err != nil || level != 62.5 {
		t.Errorf("60%% on a panel of 8 steps = %v, %v; want the 62.5%% of its fifth", level, err)
	}
	if now, err := o.Level(t.Context(), "eDP-1"); err != nil || now != (brightnessipc.Level{Output: "eDP-1", Percent: level}) {
		t.Errorf("then it reads %+v, %v", now, err)
	}
}

func TestLevelsAreSortedAndLeaveOutWhatNothingDims(t *testing.T) {
	unwired := panel
	unwired.Connector = ""
	src := backlighttest.NewSource(unwired, monitor)
	o := laptop(src)
	got, err := o.Levels(t.Context())
	if want := []brightnessipc.Level{{Output: "DP-2", Percent: 40}, {Output: "eDP-1", Percent: 50}}; err != nil || !slices.Equal(got, want) {
		t.Errorf("levels %v, %v; want %v", got, err, want)
	}
	o.SetConnected(nil)
	if got, err := o.Levels(t.Context()); err != nil || got == nil || len(got) != 0 {
		t.Errorf("without an output %#v, %v; want an empty list", got, err)
	}
}

func TestSetAndLevelRefuseWhatTheyCannotReach(t *testing.T) {
	src := backlighttest.NewSource(panel, monitor)
	unfocused := NewOutputs(src, func() (string, bool) { return "", false }, func() float64 { return testFloor })
	for _, c := range []struct {
		outputs *Outputs
		output  string
		is      error
		says    string
	}{
		{unfocused, "", dbusx.ErrNotFound, "the compositor reports no focused output; name one"},
		{laptop(src), "DP-9", dbusx.ErrNotFound, "no output DP-9 (outputs: DP-2, HDMI-A-1, eDP-1)"},
		{laptop(src), "HDMI-A-1", dbusx.ErrUnavailable, "no backlight or DDC/CI monitor drives output HDMI-A-1 (outputs with one: DP-2, eDP-1)"},
	} {
		if _, err := c.outputs.Set(t.Context(), c.output, brightnessipc.Relative(10)); !errors.Is(err, c.is) || err.Error() != c.says {
			t.Errorf("setting %q: %v, want %q as %v", c.output, err, c.says, c.is)
		}
		if _, err := c.outputs.Level(t.Context(), c.output); !errors.Is(err, c.is) || err.Error() != c.says {
			t.Errorf("reading %q: %v, want %q as %v", c.output, err, c.says, c.is)
		}
	}
	src.Refuse(errors.New("logind: access denied"))
	if _, err := laptop(src).Set(t.Context(), "eDP-1", brightnessipc.Relative(10)); err == nil || err.Error() != "brightness: set intel_backlight on eDP-1: logind: access denied" {
		t.Errorf("a failed write: %v", err)
	}
	if n := len(src.Writes()); n != 0 {
		t.Errorf("%d levels written", n)
	}
}
