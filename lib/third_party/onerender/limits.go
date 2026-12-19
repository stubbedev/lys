package onerender

import (
	"fmt"
	"math"
)

// Limits bound the work a page does on hostile input. Every field is a
// ceiling: a zero or negative field takes its default, and a field above its
// ceiling is lowered to it. Nothing a limit cuts off is an error for the page
// as a whole. The page keeps what fits, notes the cut with a
// [DiagLimitExceeded] diagnostic (see [Page.DiagnosticReport]) and carries on.
//
// The limits of the display list ([ListMaxItems], [ListMaxScopeDepth] and the others),
// of font loading ([FontLimits]) and of the font catalog ([MaxFontFaces]) are
// fixed constants documented where they are declared. Operations that can run
// long take a [context.Context]; see [Page.LayoutContext],
// [Page.PaintContext] and [Page.PaginateContext].
type Limits struct {
	// MaxBoxDepth is the deepest nesting of boxes that is laid out;
	// elements below it are laid out as empty. Default 512.
	MaxBoxDepth int
	// MaxBoxes is the most boxes one container's rebuild generates; the rest
	// of its children are dropped. Default 2,000,000.
	MaxBoxes int
	// MaxLines is the most lines one block container lays out; the rest of
	// its text is dropped. Default 100,000.
	MaxLines int
	// MaxTextBytes is the most text one inline formatting context lays out.
	// Default 8 MiB.
	MaxTextBytes int
	// MaxFloats is the most floats that avoid each other in one formatting
	// context. Default 4096.
	MaxFloats int
	// MaxTreeNodes is the most live nodes the styled tree holds, counting
	// every element and text node made with [Tree.NewElement] and
	// [Tree.NewText] that is not freed. A node made past it is refused: the
	// constructor returns [NoNode]. Default and ceiling 2,000,000.
	MaxTreeNodes int
	// MaxTreeDepth is the deepest nesting of the styled tree. A child that
	// would sit deeper is left detached by [Tree.AppendChild] and
	// [Tree.InsertBefore]. Default and ceiling 1,048,576.
	MaxTreeDepth int
	// MaxTreeText is the most text, in bytes, the tree's text nodes hold in
	// all. A text node that would take the total past it is refused.
	// Default and ceiling 33,554,432.
	MaxTreeText int
	// MaxLayoutWork is the most box layouts and intrinsic measurements one
	// layout pass does. A pass that reaches it lays out what remains empty
	// and notes a [DiagLimitExceeded] diagnostic; Layout still completes and
	// the page stays usable. Default and ceiling 100,000,000.
	MaxLayoutWork int
	// Fonts bound what loading a web font or a font file reads; see
	// [FontLimits]. Zero fields take their defaults.
	Fonts FontLimits
}

// DefaultLimits returns the limits a page uses where [Options].Limits leaves
// a field zero, every field filled in. They are also the ceilings of the
// fields that have one: MaxTreeNodes, MaxTreeDepth, MaxTreeText and
// MaxLayoutWork never exceed these values.
func DefaultLimits() Limits {
	var l Limits
	l.fill()
	return l
}

func (l *Limits) fill() {
	if l.MaxBoxDepth <= 0 {
		l.MaxBoxDepth = 512
	}
	if l.MaxBoxes <= 0 {
		l.MaxBoxes = 2_000_000
	}
	if l.MaxLines <= 0 {
		l.MaxLines = 100_000
	}
	if l.MaxTextBytes <= 0 {
		l.MaxTextBytes = 8 << 20
	}
	if l.MaxFloats <= 0 {
		l.MaxFloats = 4096
	}
	l.MaxTreeNodes = capLimit(l.MaxTreeNodes, 2_000_000)
	l.MaxTreeDepth = capLimit(l.MaxTreeDepth, 1<<20)
	l.MaxTreeText = capLimit(l.MaxTreeText, 32<<20)
	l.MaxLayoutWork = capLimit(l.MaxLayoutWork, 100_000_000)
	l.Fonts = l.Fonts.filled()
}

// capLimit returns v, or def when v is not positive or above def.
func capLimit(v, def int) int {
	if v <= 0 || v > def {
		return def
	}
	return v
}

// The documented range of the viewport and the device pixel ratio.
const (
	// MaxViewport is the largest viewport side in CSS px.
	MaxViewport = 1e9
	// MinDevicePixelRatio and MaxDevicePixelRatio bound the device pixel
	// ratio.
	MinDevicePixelRatio = 0.01
	MaxDevicePixelRatio = 64
)

// CheckViewport reports whether a viewport size and device pixel ratio are in
// the documented range: both sides finite, above 0 and at most [MaxViewport],
// the ratio finite between [MinDevicePixelRatio] and [MaxDevicePixelRatio].
// A violation is an error matching [ErrInvalidArgument]. [NewPage] and
// [Page.Resize] never fail: they replace a value that is not in range by the
// nearest one that is (a missing value by its default).
func CheckViewport(w, h, dpr float64) error {
	if math.IsNaN(w) || w <= 0 || w > MaxViewport || math.IsNaN(h) || h <= 0 || h > MaxViewport {
		return fmt.Errorf("%w: viewport %v by %v is outside 0 to %g", ErrInvalidArgument, w, h, MaxViewport)
	}
	if math.IsNaN(dpr) || dpr < MinDevicePixelRatio || dpr > MaxDevicePixelRatio {
		return fmt.Errorf("%w: device pixel ratio %v is outside %g to %g", ErrInvalidArgument, dpr, MinDevicePixelRatio, float64(MaxDevicePixelRatio))
	}
	return nil
}

// clampViewport returns the nearest values in range; a NaN or non-positive
// size takes def.
func clampViewport(v, def float64) float64 {
	switch {
	case math.IsNaN(v) || v <= 0:
		return def
	case v > MaxViewport:
		return MaxViewport
	}
	return v
}

func clampDPR(v float64) float64 {
	switch {
	case math.IsNaN(v) || v <= 0:
		return 1
	case v < MinDevicePixelRatio:
		return MinDevicePixelRatio
	case v > MaxDevicePixelRatio:
		return MaxDevicePixelRatio
	}
	return v
}
