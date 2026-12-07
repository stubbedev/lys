package render

import "fmt"

// StrokeWeight is how heavy a symbolic icon's strokes are drawn: each
// stroke source width is scaled by it before it snaps to whole device
// pixels, so every weight stays crisp at every scale.
type StrokeWeight uint8

// Stroke weights: regular keeps the source's width, bold is one whole
// pixel step heavier.
const (
	StrokeRegular StrokeWeight = iota
	StrokeBold
)

var strokeWeightNames = [...]string{StrokeRegular: "regular", StrokeBold: "bold"}

func (w StrokeWeight) String() string {
	if int(w) >= len(strokeWeightNames) {
		return fmt.Sprintf("StrokeWeight(%d)", uint8(w))
	}
	return strokeWeightNames[w]
}

// ParseStrokeWeight is the weight String names, false for any other
// text.
func ParseStrokeWeight(name string) (StrokeWeight, bool) {
	for w, n := range strokeWeightNames {
		if n == name {
			return StrokeWeight(w), true
		}
	}
	return StrokeRegular, false
}

// StrokeWeights are every weight, lightest first.
func StrokeWeights() []StrokeWeight {
	out := make([]StrokeWeight, len(strokeWeightNames))
	for w := range strokeWeightNames {
		out[w] = StrokeWeight(w)
	}
	return out
}

// Scale is the factor a weight puts on a stroke's source width: bold
// draws a 1.33px Lucide stroke at 2px on a 16px icon at 1x, 3px at 1.5x
// and 4px at 2x, one whole step heavier at each.
func (w StrokeWeight) Scale() float64 {
	switch w {
	case StrokeRegular:
		return 1
	case StrokeBold:
		return 1.5
	}
	panic(fmt.Sprintf("render: no stroke weight %d", uint8(w)))
}
