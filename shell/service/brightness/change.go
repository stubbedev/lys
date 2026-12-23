package brightness

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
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

func stepBy(percent float64) (Change, error) {
	if math.IsNaN(percent) || math.IsInf(percent, 0) {
		return Change{}, fmt.Errorf("%v is not a step in percent", percent)
	}
	return Change{relative: true, percent: percent}, nil
}

var errChangeSyntax = errors.New("expected N to set, +N to raise or -N to lower, with N a whole percent")

// ParseChange reads "N", "+N" or "-N" with N in ASCII digits.
func ParseChange(raw string) (Change, error) {
	digits := raw
	if raw != "" && (raw[0] == '+' || raw[0] == '-') {
		digits = raw[1:]
	}
	if digits == "" || strings.TrimLeft(digits, "0123456789") != "" {
		return Change{}, errChangeSyntax
	}
	percent, err := strconv.ParseInt(raw, 10, 32)
	if err != nil {
		return Change{}, fmt.Errorf("%s is too large", digits)
	}
	if len(digits) < len(raw) {
		return Relative(int32(percent)), nil
	}
	return Absolute(float64(percent))
}

// Target is the percentage d moves to: the level, or the step from d's
// rounded level, held between floor and 100. A positive floor never
// rounds to a dark panel: it is at least one raw step of d.
func (c Change) Target(d Device, floor float64) float64 {
	target := c.percent
	if c.relative {
		target += math.Round(d.Percentage())
	}
	return min(max(target, deviceFloor(d, floor)), 100)
}

func deviceFloor(d Device, floor float64) float64 {
	if floor <= 0 || d.Max == 0 {
		return max(floor, 0)
	}
	return max(floor, 100/float64(d.Max))
}
