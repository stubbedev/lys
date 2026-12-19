package style

import (
	"math"
	"strconv"
)

// maxFloat32 is the largest finite single-precision value; a length that
// overflows computes to it, as Values 4 §10.9 allows implementations to clamp
// to their largest representable value.
const maxFloat32 = math.MaxFloat32

// fmtNum serializes a <number> as CSSOM "serialize a CSS component value"
// does: the shortest decimal that round-trips at six fractional digits,
// without an exponent. Negative zero prints as 0.
func fmtNum(v float64) string {
	switch {
	case math.IsNaN(v):
		return "NaN"
	case math.IsInf(v, 1):
		return "infinity"
	case math.IsInf(v, -1):
		return "-infinity"
	}
	if v == math.Trunc(v) && math.Abs(v) < 1e15 {
		return strconv.FormatInt(int64(v), 10)
	}
	if math.Abs(v) >= 1e15 {
		return strconv.FormatFloat(v, 'g', 6, 64)
	}
	r := math.Round(v*1e6) / 1e6
	if r == 0 {
		return "0"
	}
	return strconv.FormatFloat(r, 'f', -1, 64)
}
