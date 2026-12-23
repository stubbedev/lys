package brightness

import (
	"context"
	"errors"
	"math"
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/service/backlight"
	"github.com/stubbedev/lys/desktop/service/backlight/backlighttest"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/dbusx/dbusxtest"
	"github.com/stubbedev/lys/lib/shellbus/shellbustest"
	"github.com/stubbedev/lys/lib/waittest"
)

func serveOutputs(t *testing.T, outputs *Outputs) *Client {
	t.Helper()
	bus := dbustest.Start(t)
	shellbustest.Serve(t, bus.Conn(t), newDaemon(outputs, 0).Export)
	return NewClient(bus.Conn(t))
}

// mute is a source that never says it changed.
type mute struct{ *backlighttest.Source }

func (mute) Subscribe(ctx context.Context) (<-chan struct{}, func(), error) {
	return backlight.NewBroadcast().Subscribe(ctx)
}

func TestTheClientSetsAnOutputAndReadsItsNewLevel(t *testing.T) {
	client := serveOutputs(t, laptop(mute{backlighttest.NewSource(panel, monitor)}))
	for _, step := range []struct {
		output string
		change Change
		level  float64
		levels []Level
	}{
		{"", Relative(10), 60, []Level{{"DP-2", 40}, {"eDP-1", 60}}},
		{"DP-2", mustAbsolute(t, 0), testFloor, []Level{{"DP-2", testFloor}, {"eDP-1", 60}}},
		{"eDP-1", Relative(250), 100, []Level{{"DP-2", testFloor}, {"eDP-1", 100}}},
	} {
		level, err := client.Set(t.Context(), step.output, step.change)
		if err != nil || level != step.level {
			t.Errorf("%+v on %q = %v, %v; want %v", step.change, step.output, level, err, step.level)
		}
		if levels, err := client.Levels(t.Context()); err != nil || !slices.Equal(levels, step.levels) {
			t.Errorf("once %+v on %q was answered the levels are %v, %v; want %v", step.change, step.output, levels, err, step.levels)
		}
	}
}

func TestTheDaemonRefusesUnderTheSharedNames(t *testing.T) {
	src := backlighttest.NewSource(panel, monitor)
	client := serveOutputs(t, laptop(src))
	for _, c := range []struct {
		method, output string
		percent        float64
		name           string
	}{
		{"Set", "eDP-1", math.NaN(), dbusx.NameInvalidArgs},
		{"Set", "eDP-1", math.Inf(1), dbusx.NameInvalidArgs},
		{"Set", "eDP-1", 100.5, dbusx.NameInvalidArgs},
		{"Set", "eDP-1", -1, dbusx.NameInvalidArgs},
		{"Adjust", "eDP-1", math.NaN(), dbusx.NameInvalidArgs},
		{"Adjust", "eDP-1", math.Inf(-1), dbusx.NameInvalidArgs},
		{"Set", "DP-9", 50, dbusx.NameNotFound},
		{"Adjust", "HDMI-A-1", 5, dbusx.NameUnavailable},
	} {
		if err := client.remote.Call(t.Context(), c.method, nil, c.output, c.percent); dbusxtest.ErrorName(err) != c.name {
			t.Errorf("%s(%q, %v) = %v, want %s", c.method, c.output, c.percent, err, c.name)
		}
	}
	if n := len(src.Writes()); n != 0 {
		t.Errorf("refused calls wrote %d levels", n)
	}
	if _, err := client.Set(t.Context(), "", Relative(5)); err != nil {
		t.Errorf("after them: %v", err)
	}
}

func TestTheLevelsFollowEveryHandAndPlug(t *testing.T) {
	src := backlighttest.NewSource(panel, monitor)
	outputs := laptop(src)
	levels := dbusxtest.Following(t, serveOutputs(t, outputs).Follow)
	requireNext := func(after string, want ...Level) {
		t.Helper()
		if got := waittest.For(t, levels, "the levels after "+after); !slices.Equal(got, want) {
			t.Fatalf("after %s the levels are %v, want %v", after, got, want)
		}
	}
	requireNext("following", Level{"DP-2", 40}, Level{"eDP-1", 50})
	if err := src.Set(t.Context(), panel.Name, 50); err != nil {
		t.Fatal(err)
	}
	if err := src.Set(t.Context(), panel.Name, 70); err != nil {
		t.Fatal(err)
	}
	requireNext("a brightness key", Level{"DP-2", 40}, Level{"eDP-1", 70})
	outputs.SetConnected([]string{"eDP-1"})
	requireNext("the monitor's unplugging", Level{"eDP-1", 70})
	src.Replug(panel)
	requireNext("the panel's reset", Level{"eDP-1", 50})
	outputs.SetConnected([]string{"DP-2", "eDP-1"})
	src.Replug(panel, monitor)
	requireNext("the monitor's return", Level{"DP-2", 40}, Level{"eDP-1", 50})
}

func TestTheClientSaysWhenTheShellIsNotThere(t *testing.T) {
	client := NewClient(dbustest.Start(t).Conn(t))
	if _, err := client.Levels(t.Context()); !errors.Is(err, dbusx.ErrNotRunning) {
		t.Errorf("reading: %v, want ErrNotRunning", err)
	}
	if _, err := client.Set(t.Context(), "", Relative(5)); !errors.Is(err, dbusx.ErrNotRunning) {
		t.Errorf("setting: %v, want ErrNotRunning", err)
	}
}
