package brightnessipc

import (
	"math"
	"testing"
)

func TestAChangeIsAPercentageOrAStep(t *testing.T) {
	for _, bad := range []float64{-0.5, 100.5, math.NaN(), math.Inf(1)} {
		if c, err := Absolute(bad); err == nil {
			t.Errorf("Absolute(%v) = %+v", bad, c)
		}
	}
	for _, bad := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
		if c, err := Step(bad); err == nil {
			t.Errorf("Step(%v) = %+v", bad, c)
		}
	}
	if c, err := Step(-500.5); err != nil || c != (Change{relative: true, percent: -500.5}) {
		t.Errorf("a big step: %+v %v", c, err)
	}
}

func TestAChangeEndsBetweenDarkAndFull(t *testing.T) {
	half, err := Absolute(50)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		change     Change
		from, want float64
	}{
		{half, 20, 50}, {Relative(10), 20, 30}, {Relative(-10), 20, 10}, {Relative(-30), 20, 0}, {Relative(250), 20, 100},
	} {
		if got := c.change.From(c.from); got != c.want {
			t.Errorf("%+v from %v = %v, want %v", c.change, c.from, got, c.want)
		}
	}
}
