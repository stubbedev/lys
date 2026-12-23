package brightnessipc

import (
	"fmt"
	"math"
)

// Change is a validated brightness request in percent: a level in
// 0..=100 or a signed step from the current level.
type Change struct {
	relative bool
	percent  float64
}

// Relative is a step of delta percent from the current level.
func Relative(delta int32) Change { return Change{relative: true, percent: float64(delta)} }

// Absolute is a level of percent, which must be in 0..=100.
func Absolute(percent float64) (Change, error) {
	if !(percent >= 0 && percent <= 100) {
		return Change{}, fmt.Errorf("%v is not in 0..=100", percent)
	}
	return Change{percent: percent}, nil
}

// Step is a step of percent from the current level, fractions included.
func Step(percent float64) (Change, error) {
	if math.IsNaN(percent) || math.IsInf(percent, 0) {
		return Change{}, fmt.Errorf("%v is not a step in percent", percent)
	}
	return Change{relative: true, percent: percent}, nil
}

// From is the percentage an output at percent moves to, held between 0 and
// 100.
func (c Change) From(percent float64) float64 {
	target := c.percent
	if c.relative {
		target += percent
	}
	return min(max(target, 0), 100)
}
