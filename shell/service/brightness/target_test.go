package brightness

import (
	"testing"

	"github.com/stubbedev/lys/desktop/service/backlight"
	"github.com/stubbedev/lys/shell/service/brightnessipc"
)

func TestTargetStepsFromTheRoundedLevel(t *testing.T) {
	d := Device{Brightness: 498, Max: 1000}
	if got := Target(brightnessipc.Relative(10), d, 0); got != 60 {
		t.Errorf("+10 from 49.8%% = %v, want 60", got)
	}
	if got := Target(brightnessipc.Relative(-10), d, 0); got != 40 {
		t.Errorf("-10 from 49.8%% = %v, want 40", got)
	}
	level, _ := brightnessipc.Absolute(30)
	if got := Target(level, d, 0); got != 30 {
		t.Errorf("30 = %v", got)
	}
	if got := Target(brightnessipc.Relative(80), d, 0); got != 100 {
		t.Errorf("a step past full = %v, want 100", got)
	}
}

func TestTargetHoldsTheFloor(t *testing.T) {
	d := Device{Brightness: 10, Max: 100}
	if got := Target(brightnessipc.Relative(-50), d, 5); got != 5 {
		t.Errorf("a step below the floor = %v, want 5", got)
	}
	zero, _ := brightnessipc.Absolute(0)
	if got := Target(zero, d, 5); got != 5 {
		t.Errorf("0 with a 5%% floor = %v, want 5", got)
	}
	if got := Target(zero, d, 0); got != 0 {
		t.Errorf("0 with no floor = %v, want 0", got)
	}
	if got := Target(brightnessipc.Relative(5), d, 5); got != 15 {
		t.Errorf("a step above the floor = %v, want 15", got)
	}
}

func TestTargetFloorIsAtLeastOneRawStep(t *testing.T) {
	coarse := Device{Brightness: 3, Max: 7}
	got := Target(brightnessipc.Relative(-100), coarse, 5)
	if raw := backlight.RawLevel(got, coarse.Max); raw != 1 {
		t.Errorf("floor on a 7-step panel = %v%% (raw %d), want one raw step", got, raw)
	}
	if got := Target(brightnessipc.Relative(-100), coarse, 0); backlight.RawLevel(got, coarse.Max) != 0 {
		t.Errorf("no floor still lit the panel at %v%%", got)
	}
}
