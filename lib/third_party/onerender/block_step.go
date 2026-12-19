package onerender

import "math"

// BlockStep holds the block-step properties of a box (CSS Rhythmic Sizing 1
// section 3): block-step-size, block-step-insert, block-step-align and
// block-step-round.
type BlockStep struct {
	// Size is block-step-size in CSS px; zero is none.
	Size float64
	// Insert is where the extra space goes: BlockStepMargin (the initial
	// value), BlockStepPadding or BlockStepContent.
	Insert uint8
	// Align places the box within the stepped space: BlockStepAuto (start),
	// BlockStepCenter, BlockStepStart or BlockStepEnd.
	Align uint8
	// Round is BlockStepUp (initial), BlockStepDown or BlockStepNearest.
	Round uint8
}

// The values of block-step-insert, block-step-align and block-step-round.
const (
	BlockStepMargin uint8 = iota
	BlockStepPadding
	BlockStepContent
)

// The values of block-step-align.
const (
	BlockStepAuto uint8 = iota
	BlockStepCenter
	BlockStepStart
	BlockStepEnd
)

// The values of block-step-round.
const (
	BlockStepUp uint8 = iota
	BlockStepDown
	BlockStepNearest
)

// parseBlockStep reads the four longhands. Invalid values give the initial
// value, as the cascade has already dropped declarations that do not parse.
func parseBlockStep(st *Style, get func(string) string) {
	var bs BlockStep
	if v := trimSpace(get("block-step-size")); v != "" {
		if l, ok := ParseLength(v); ok && l.Kind == LengthPx && l.Px > 0 {
			bs.Size = l.Px
		}
	}
	if bs.Size > 0 {
		switch asciiLower(trimSpace(get("block-step-insert"))) {
		case "padding-box":
			bs.Insert = BlockStepPadding
		case "content-box":
			bs.Insert = BlockStepContent
		}
		switch asciiLower(trimSpace(get("block-step-align"))) {
		case "center":
			bs.Align = BlockStepCenter
		case "start":
			bs.Align = BlockStepStart
		case "end":
			bs.Align = BlockStepEnd
		}
		switch asciiLower(trimSpace(get("block-step-round"))) {
		case "down":
			bs.Round = BlockStepDown
		case "nearest":
			bs.Round = BlockStepNearest
		}
	}
	st.BlockStep = bs
}

// stepped reports whether block-step-size applies to the box: it needs a
// block-level box in normal flow (CSS Rhythmic Sizing 1 section 3.1).
func (b *Box) stepped() bool {
	if b.Style.BlockStep.Size <= 0 || b.OutOfFlow || b.Atomic && b.Kind != BoxReplaced {
		return false
	}
	switch b.Style.Display {
	case DisplayBlock, DisplayListItem, DisplayFlowRoot:
		return true
	}
	return false
}

// roundStep rounds an outer block size to a multiple of the step. A box with
// no size at all takes one step when rounding up, so it stays visible in the
// rhythm (CSS Rhythmic Sizing 1 section 3.2).
func roundStep(outer float64, bs BlockStep) float64 {
	n := outer / bs.Size
	// A tiny error from fractional sizes must not add a whole step.
	const eps = 1e-6
	switch bs.Round {
	case BlockStepDown:
		n = math.Floor(n + eps)
	case BlockStepNearest:
		n = math.Floor(n + 0.5 + eps)
	default:
		n = math.Ceil(n - eps)
		if n < 1 {
			n = 1
		}
	}
	return float64(n * bs.Size)
}

// applyBlockStep makes a stepped block span a whole number of steps. The
// margin-box insert adds the space to the end margin; the padding-box and
// content-box inserts grow the box itself. Aligning at the end or centre
// places the space at the end as well. The result is the same when applied
// to a block taken from the layout cache, because a rounded size is already
// a multiple of the step.
func (c *layoutCtx) applyBlockStep(b *Box, in flowIn, out blockOut) blockOut {
	if out.frag == nil || out.through {
		return out
	}
	bs := b.Style.BlockStep
	e := resolveEdges(b.Style, in.pctE())
	h := out.frag.H
	switch bs.Insert {
	case BlockStepPadding:
		h -= e.bt + e.bb
	case BlockStepContent:
		h -= e.bt + e.bb + e.pt + e.pb
	default:
		h += e.mt + e.mb
	}
	extra := roundStep(h, bs) - h
	if bs.Insert == BlockStepMargin {
		// Rounding down takes space away with a negative margin.
		if extra > 1e-9 || extra < -1e-9 {
			out.endStrut = marginStrut{}.add(e.mb + extra)
		}
		return out
	}
	if extra <= 1e-9 {
		return out
	}
	out.frag.H += extra
	out.frag.contH += extra
	out.botY = out.topY + out.frag.H
	return out
}
