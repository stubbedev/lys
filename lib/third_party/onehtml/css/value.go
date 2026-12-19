package css

import (
	icss "github.com/stubbedev/lys/lib/third_party/onehtml/internal/css"
	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/style"
)

// maxValueBytes bounds the text any function of this package reads, before
// any work is done on it.
const maxValueBytes = icss.DefaultMaxInput

// checkSize refuses text above the size limit.
func checkSize(text string) error {
	if len(text) > maxValueBytes {
		return &LimitError{Limit: LimitInputSize, Max: maxValueBytes}
	}
	return nil
}

// LengthContext supplies what relative lengths measure when a quantity is
// resolved. The library never measures fonts or windows: the caller says. A
// zero field takes its default: a 16px font and root font, an em of 0.5 for
// ex and ch, 0.7 for cap, a 1280 x 720 viewport; the large, small and
// dynamic viewports follow the viewport and the container follows the small
// viewport. A zero line height leaves lh and rlh unresolved.
type LengthContext struct {
	FontSize, RootFontSize          float64
	LineHeight, RootLineHeight      float64
	ExRatio, CapRatio               float64
	RootExRatio, RootCapRatio       float64
	ViewportWidth, ViewportHeight   float64
	LargeWidth, LargeHeight         float64
	SmallWidth, SmallHeight         float64
	DynamicWidth, DynamicHeight     float64
	ContainerWidth, ContainerHeight float64
	// VerticalWritingMode swaps the inline and block axes of vi, vb and the
	// container-relative units.
	VerticalWritingMode bool
}

// Accept is a set of the kinds of quantity a property takes. Combine them
// with |; for example a property taking a length or a percentage accepts
// [AcceptLength] | [AcceptPercentage], also written [AcceptLengthPercentage].
type Accept uint16

// The kinds a quantity may be, and two refinements.
const (
	AcceptNumber Accept = 1 << iota
	// AcceptInteger accepts a number that has no fractional part and
	// refuses the others; without [AcceptNumber] it is the only number form.
	AcceptInteger
	AcceptLength
	AcceptPercentage
	AcceptAngle
	AcceptTime
	AcceptFrequency
	AcceptResolution
	AcceptFlex
	// AcceptNonNegative refuses values below zero.
	AcceptNonNegative
	// AcceptUnitlessZero reads a bare 0 as a length.
	AcceptUnitlessZero

	// AcceptLengthPercentage is a length or a percentage.
	AcceptLengthPercentage = AcceptLength | AcceptPercentage
)

// accept names the set the way the internal value layer spells it.
func (a Accept) names() []string {
	var out []string
	for _, k := range []struct {
		f Accept
		n string
	}{{AcceptNumber, "number"}, {AcceptInteger, "integer"}, {AcceptLength, "length"},
		{AcceptPercentage, "percentage"}, {AcceptAngle, "angle"}, {AcceptTime, "time"},
		{AcceptFrequency, "frequency"}, {AcceptResolution, "resolution"}, {AcceptFlex, "flex"},
		{AcceptNonNegative, "non-negative"}, {AcceptUnitlessZero, "unitless-zero-length"}} {
		if a&k.f != 0 {
			out = append(out, k.n)
		}
	}
	return out
}

// Dimension is what a quantity measures.
type Dimension uint8

// The dimensions a quantity can have. The zero value is not a dimension.
const (
	DimNumber Dimension = iota + 1
	DimPercent
	DimLength
	DimAngle
	DimTime
	DimFrequency
	DimResolution
	DimFlex
)

var dimNames = [...]string{"", "number", "percent", "length", "angle", "time", "frequency", "resolution", "flex"}

// String returns the dimension's name: "number", "percent", "length",
// "angle", "time", "frequency", "resolution" or "flex"; "" for the zero value.
func (d Dimension) String() string {
	if int(d) < len(dimNames) {
		return dimNames[d]
	}
	return ""
}

func dimensionOf(name string) Dimension {
	for i, n := range dimNames {
		if i > 0 && n == name {
			return Dimension(i)
		}
	}
	return 0
}

// Quantity is a number, percentage or dimension as CSS Values 4 defines it,
// or the folded result of a math function such as calc().
type Quantity struct {
	// CSS is the serialization: a number or dimension with its unit in the
	// case CSSOM writes it, a math function as calc(...).
	CSS string
	// Dimension is what the value measures.
	Dimension Dimension
	// Value is the value in the dimension's canonical unit (px, deg, s, Hz,
	// dppx, fr). Percentages are resolved against the base given by
	// [WithPercentBase]; HasValue is false, and Value zero, when there is a
	// percentage and no base.
	Value    float64
	HasValue bool
	// HasPercentage reports a percentage anywhere in the value.
	HasPercentage bool
}

// QuantityOption configures [ParseQuantity].
type QuantityOption func(*quantityConfig)

type quantityConfig struct {
	ctx  LengthContext
	base *float64
}

// WithLengthContext sets what em, rem, vw and the other relative units
// measure. The default is the zero [LengthContext].
func WithLengthContext(c LengthContext) QuantityOption {
	return func(q *quantityConfig) { q.ctx = c }
}

// WithPercentBase resolves percentages, in a plain value and inside math
// functions, as a share of base (in the canonical unit of the quantity).
func WithPercentBase(base float64) QuantityOption {
	return func(q *quantityConfig) { q.base = &base }
}

// ParseQuantity parses text as one number, percentage, dimension or math
// function (calc, min, max, clamp, round, mod, rem, the trigonometric,
// exponential and sign functions) and checks it against what accept allows,
// by the rules of CSS Values and Units 4: units match ASCII
// case-insensitively, a calculation is type-checked and folded, and a
// percentage in a calculation is refused where accept has no percentage.
// Surrounding white space is ignored.
//
// It returns [ErrInvalid] for text that is no such value or is not
// allowed, and an error matching [ErrLimit] for text over 16 MiB.
func ParseQuantity(text string, accept Accept, opts ...QuantityOption) (Quantity, error) {
	if err := checkSize(text); err != nil {
		return Quantity{}, err
	}
	var cfg quantityConfig
	for _, o := range opts {
		if o != nil {
			o(&cfg)
		}
	}
	q := style.ParseQuantity(text, style.QuantityOptions{Allow: accept.names(), PercentBase: cfg.base,
		Context: style.LengthContext(cfg.ctx)})
	if !q.Valid {
		return Quantity{}, ErrInvalid
	}
	return Quantity{CSS: q.CSS, Dimension: dimensionOf(q.Dimension), Value: q.Resolved,
		HasValue: q.HasResolved, HasPercentage: q.ContainsPercentage}, nil
}
