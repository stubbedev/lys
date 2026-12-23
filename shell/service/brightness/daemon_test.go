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
	"github.com/stubbedev/lys/shell/service/brightnessipc"
)

func serveOutputs(t *testing.T, bus *dbustest.Bus, outputs *Outputs) *brightnessipc.Client {
	t.Helper()
	shellbustest.Serve(t, bus.Conn(t), brightnessipc.NewDaemon(outputs).Export)
	return brightnessipc.NewClient(bus.Conn(t))
}

// mute is a source that never says it changed.
type mute struct{ *backlighttest.Source }

func (mute) Subscribe(ctx context.Context) (<-chan struct{}, func(), error) {
	return backlight.NewBroadcast().Subscribe(ctx)
}

func TestTheClientSetsAnOutputAndReadsItsNewLevel(t *testing.T) {
	client := serveOutputs(t, dbustest.Start(t), laptop(mute{backlighttest.NewSource(panel, monitor)}))
	for _, step := range []struct {
		output string
		change brightnessipc.Change
		level  float64
		levels []brightnessipc.Level
	}{
		{"", brightnessipc.Relative(10), 60, []brightnessipc.Level{{Output: "DP-2", Percent: 40}, {Output: "eDP-1", Percent: 60}}},
		{"DP-2", mustAbsolute(t, 0), testFloor, []brightnessipc.Level{{Output: "DP-2", Percent: testFloor}, {Output: "eDP-1", Percent: 60}}},
		{"eDP-1", brightnessipc.Relative(250), 100, []brightnessipc.Level{{Output: "DP-2", Percent: testFloor}, {Output: "eDP-1", Percent: 100}}},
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
	bus := dbustest.Start(t)
	client := serveOutputs(t, bus, laptop(src))
	remote := bus.Conn(t).Object(brightnessipc.Address.Name, brightnessipc.Address.Path)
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
		if err := remote.CallWithContext(t.Context(), brightnessipc.Interface+"."+c.method, 0, c.output, c.percent).Err; dbusxtest.ErrorName(err) != c.name {
			t.Errorf("%s(%q, %v) = %v, want %s", c.method, c.output, c.percent, err, c.name)
		}
	}
	if n := len(src.Writes()); n != 0 {
		t.Errorf("refused calls wrote %d levels", n)
	}
	if _, err := client.Set(t.Context(), "", brightnessipc.Relative(5)); err != nil {
		t.Errorf("after them: %v", err)
	}
}

func TestTheLevelsFollowEveryHandAndPlug(t *testing.T) {
	src := backlighttest.NewSource(panel, monitor)
	outputs := laptop(src)
	levels := dbusxtest.Following(t, serveOutputs(t, dbustest.Start(t), outputs).Follow)
	requireNext := func(after string, want ...brightnessipc.Level) {
		t.Helper()
		if got := waittest.For(t, levels, "the levels after "+after); !slices.Equal(got, want) {
			t.Fatalf("after %s the levels are %v, want %v", after, got, want)
		}
	}
	requireNext("following", brightnessipc.Level{Output: "DP-2", Percent: 40}, brightnessipc.Level{Output: "eDP-1", Percent: 50})
	if err := src.Set(t.Context(), panel.Name, 50); err != nil {
		t.Fatal(err)
	}
	if err := src.Set(t.Context(), panel.Name, 70); err != nil {
		t.Fatal(err)
	}
	requireNext("a brightness key", brightnessipc.Level{Output: "DP-2", Percent: 40}, brightnessipc.Level{Output: "eDP-1", Percent: 70})
	outputs.SetConnected([]string{"eDP-1"})
	requireNext("the monitor's unplugging", brightnessipc.Level{Output: "eDP-1", Percent: 70})
	src.Replug(panel)
	requireNext("the panel's reset", brightnessipc.Level{Output: "eDP-1", Percent: 50})
	outputs.SetConnected([]string{"DP-2", "eDP-1"})
	src.Replug(panel, monitor)
	requireNext("the monitor's return", brightnessipc.Level{Output: "DP-2", Percent: 40}, brightnessipc.Level{Output: "eDP-1", Percent: 50})
}

func TestTheClientSaysWhenTheShellIsNotThere(t *testing.T) {
	client := brightnessipc.NewClient(dbustest.Start(t).Conn(t))
	if _, err := client.Levels(t.Context()); !errors.Is(err, dbusx.ErrNotRunning) {
		t.Errorf("reading: %v, want ErrNotRunning", err)
	}
	if _, err := client.Set(t.Context(), "", brightnessipc.Relative(5)); !errors.Is(err, dbusx.ErrNotRunning) {
		t.Errorf("setting: %v, want ErrNotRunning", err)
	}
}
