package wmipc

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// DefaultRefreshMHz is the refresh rate of a mode that names none.
const DefaultRefreshMHz = 60000

// ParseMode reads a mode as the config and lysctl write it: a size in
// pixels and a refresh rate in hertz, as 1920x1080@59.94. Without the
// rate RefreshMHz is 0.
func ParseMode(s string) (Mode, error) {
	size, rate, hasRate := strings.Cut(s, "@")
	w, h, ok := strings.Cut(size, "x")
	width, errW := strconv.Atoi(w)
	height, errH := strconv.Atoi(h)
	if !ok || errW != nil || errH != nil || width <= 0 || height <= 0 {
		return Mode{}, fmt.Errorf("mode %q is not <width>x<height>[@<hz>]", s)
	}
	m := Mode{Width: width, Height: height}
	if !hasRate {
		return m, nil
	}
	hz, err := strconv.ParseFloat(rate, 64)
	if err != nil || !(hz > 0 && hz*1000 <= math.MaxInt32) {
		return Mode{}, fmt.Errorf("mode %q has no refresh rate in hertz above 0 after the @", s)
	}
	m.RefreshMHz = int32(math.Round(hz * 1000))
	return m, nil
}
