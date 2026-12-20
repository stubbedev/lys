package onerender

import (
	"math"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/stubbedev/lys/lib/third_party/onehtml/css"
)

// Paint-related computed values. They live in [Style.Paint] and are parsed
// once per element from onehtml's computed style; a Go-built tree may fill
// them directly.

// StopSpec is one colour stop of a gradient as written: a colour, an optional
// position, or a transition hint (a position with no colour).
type StopSpec struct {
	Color  Color
	Pos    Length
	HasPos bool
	Hint   bool
}

// GradientSpec is a parsed linear, radial or conic gradient (CSS Images 3 and
// 4). Angles are radians; positions and radii stay lengths until the gradient
// box is known.
type GradientSpec struct {
	Kind      PaintKind
	Repeating bool
	// Linear: Angle is clockwise from up; when ToSet the direction is the
	// side or corner keyword (ToX and ToY are -1, 0 or 1 for left/top,
	// none, right/bottom).
	Angle    float64
	ToSet    bool
	ToX, ToY int8
	// Radial: Circle or ellipse; SizeKw is [ExtentExplicit] for explicit RX
	// and RY, else the extent keyword.
	Circle     bool
	SizeKw     RadialExtent
	RX, RY     Length
	PosX, PosY Length // radial and conic centre
	From       float64
	Stops      []StopSpec
	// Interp is the space after "in" and Hue the hue method ("shorter",
	// "longer", "increasing" or "decreasing"); both are empty when the
	// gradient interpolates in sRGB.
	Interp, Hue string
}

// BgImage is the image of one layer: none, a url or a gradient.
type BgImage struct {
	URL      string
	Gradient *GradientSpec
	// Density is the image pixels per CSS px an image-set() chose for the
	// url; 0 means 1.
	Density float64
	// Fade is the list of images a cross-fade() mixes; the image has no URL
	// or gradient of its own then.
	Fade *CrossFade
}

// CrossFade is the image of a cross-fade() function (CSS Images 4 section
// 2.6): its images with the shares they contribute, which add up to at most
// one.
type CrossFade struct {
	Images  []BgImage
	Weights []float64
}

// IsNone reports whether the layer has no image.
func (b BgImage) IsNone() bool { return b.URL == "" && b.Gradient == nil && b.Fade == nil }

// BgPos is one axis of a background position: avail*Pct/100 + Px, where
// avail is the positioning area minus the image size.
type BgPos struct{ Pct, Px float64 }

// Repeat is how a background or mask image repeats along one axis
// (CSS Backgrounds 3 section 3.4). The zero value is repeat.
type Repeat uint8

// The repeat styles of one axis.
const (
	RepeatRepeat Repeat = iota
	RepeatSpace
	RepeatRound
	RepeatNone
)

// Area is a reference box: the area background-clip, background-origin,
// transform-box, overflow-clip-margin and clip-path refer to. The zero value
// is the border box.
type Area uint8

// The reference boxes.
const (
	AreaBorder Area = iota
	AreaPadding
	AreaContent
	// AreaText is background-clip: text, the glyph shapes.
	AreaText
	// AreaMargin is the margin box, which only clip-path names.
	AreaMargin
	// AreaBorderArea is background-clip: border-area, the stroke of the
	// border (CSS Backgrounds 4 section 3.7); AreaBorderAreaText adds the
	// glyph shapes to it.
	AreaBorderArea
	AreaBorderAreaText

	// areaUnset marks a clip-path with no reference box written.
	areaUnset Area = 255
)

// SizeKeyword is the keyword form of background-size and mask-size. The zero
// value is explicit: the size comes from the width and height fields.
type SizeKeyword uint8

// The size keywords.
const (
	SizeExplicit SizeKeyword = iota
	SizeCover
	SizeContain
)

// RadialExtent is the size keyword of a radial gradient's ending shape (CSS
// Images 3 section 3.2) or of a clip-path circle or ellipse radius. The zero
// value means the radii are explicit.
type RadialExtent uint8

// The radial extents.
const (
	ExtentExplicit RadialExtent = iota
	ExtentClosestSide
	ExtentFarthestSide
	ExtentClosestCorner
	ExtentFarthestCorner
)

// BorderImageRepeat is how border-image-repeat treats an axis (CSS Backgrounds
// 3 section 6.5). The zero value is stretch.
type BorderImageRepeat uint8

// The border-image repeat modes.
const (
	BorderImageRepeatStretch BorderImageRepeat = iota
	BorderImageRepeatRepeat
	BorderImageRepeatRound
	BorderImageRepeatSpace
)

// ClipShapeKind says which clip-path form a [ClipShape] is. The zero value is
// no shape.
type ClipShapeKind uint8

// The clip-path forms.
const (
	ClipShapeNone ClipShapeKind = iota
	ClipShapeInset
	ClipShapeCircle
	ClipShapeEllipse
	ClipShapePolygon
	ClipShapePath
	// ClipShapeBox is a reference box alone, as in clip-path: padding-box.
	ClipShapeBox
	// ClipShapeURL references a clipPath element by id.
	ClipShapeURL
	// ClipShapeShape is a shape() function (CSS Shapes 2 section 3.4); its
	// commands are kept as written in PathData.
	ClipShapeShape
)

// maxPolygonPoints bounds the points of a polygon() shape.
const maxPolygonPoints = 16384

// BgLayer is one background layer.
type BgLayer struct {
	Image        BgImage
	SizeW, SizeH Length // auto, px or percent
	SizeKw       SizeKeyword
	PosX, PosY   BgPos
	RepeatX      Repeat
	RepeatY      Repeat
	Clip, Origin Area
	// NoClip lets a mask layer paint outside every box (mask-clip: no-clip).
	NoClip      bool
	AttachFixed bool
	AttachLocal bool
	Blend       BlendMode
}

// ShadowSpec is one box-shadow or text-shadow.
type ShadowSpec struct {
	Color  Color
	X, Y   float64
	Blur   float64
	Spread float64
	Inset  bool
}

// OutlineSpec is the computed outline.
type OutlineSpec struct {
	Style  BorderStyle
	Width  float64
	Color  Color
	Offset float64
	// Auto is outline-style: auto, a focus ring one px outside the border edge.
	Auto bool
}

// Text decoration lines.
const (
	DecoUnderline uint8 = 1 << iota
	DecoOverline
	DecoLineThrough
)

// DecorationSpec is the computed text decoration of an element.
type DecorationSpec struct {
	Lines     uint8
	Style     BorderStyle // solid, double, dotted or dashed
	Wavy      bool
	Color     Color
	Thickness float64 // px; 0 for auto
	// FromFont says text-decoration-thickness is from-font: the thickness the
	// font file recommends, scaled with the size-adjust of the font.
	FromFont bool
	Offset   float64 // text-underline-offset in px, NaN for auto
	Under    bool    // text-underline-position: under
	// UnderSide is the side of vertical text the underline is set on by
	// text-underline-position: 0 for auto, 1 for left, 2 for right.
	UnderSide int8
	// SkipInk is text-decoration-skip-ink; the zero value, auto, leaves gaps
	// where glyph ink crosses an underline or overline.
	SkipInk SkipInk
	// InsetStart and InsetEnd are text-decoration-inset (CSS Text Decoration
	// 4 section 2.9.1) in px: how far the line's start and end move inward;
	// negative values extend it. InsetStartPct and InsetEndPct are the
	// percentage parts, of the decorating box's inline size. InsetAuto is the
	// keyword auto, which trims a little at each end so that neighbouring
	// decorated boxes do not join.
	InsetStart, InsetEnd       float64
	InsetStartPct, InsetEndPct float64
	InsetAuto                  bool
}

// SkipInk is the computed text-decoration-skip-ink (CSS Text Decoration 4
// section 3.4). The zero value is auto.
type SkipInk uint8

// The text-decoration-skip-ink values.
const (
	// SkipInkAuto leaves gaps in underlines and overlines where they cross
	// glyph ink.
	SkipInkAuto SkipInk = iota
	// SkipInkNone draws the line through the ink.
	SkipInkNone
	// SkipInkAll asks for gaps around all glyph ink; this engine draws it
	// as auto.
	SkipInkAll
)

// ClipShape is a parsed clip-path (CSS Masking 1 section 5).
type ClipShape struct {
	Kind ClipShapeKind
	// Ref is the id of the clipPath element of a [ClipShapeURL] reference.
	Ref string
	// Box is the reference box: AreaBorder, AreaPadding, AreaContent or
	// AreaMargin.
	Box Area
	// ViewBox marks the view-box keyword, which names the border box for an
	// element with CSS boxes and the nearest SVG viewport for SVG content.
	ViewBox bool
	Args    [4]Length // inset sides, or rx, ry
	Round   [8]Length // inset corner radii (h, v per corner)
	// RKw and RKwY pick a keyword radius: [ExtentClosestSide] or
	// [ExtentFarthestSide]; [ExtentExplicit] uses Args.
	RKw, RKwY RadialExtent
	PosX      Length
	PosY      Length
	Pts       []Length // polygon x, y pairs
	// PolyRound is the corner radius of polygon(round <length>, ...); zero
	// leaves the corners sharp.
	PolyRound Length
	EvenOdd   bool
	PathData  string
}

// MaskLayerSpec is one mask layer.
type MaskLayerSpec struct {
	Image        BgImage
	Mode         MaskMode
	ModeAuto     bool // match-source
	Composite    MaskComposite
	SizeW, SizeH Length
	SizeKw       SizeKeyword
	PosX, PosY   BgPos
	RepeatX      Repeat
	RepeatY      Repeat
	Clip, Origin Area
	NoClip       bool
}

// BorderImageSpec is the computed border-image.
type BorderImageSpec struct {
	Source    BgImage
	Slice     [4]Length // numbers as px, or percentages
	SliceFill bool
	Width     [4]Length // auto, a number (WidthNum), a length or a percentage
	WidthNum  [4]bool
	Outset    [4]Length
	OutsetNum [4]bool
	RepeatX   BorderImageRepeat
	RepeatY   BorderImageRepeat
}

// PaintStyle holds the computed values only painting reads.
type PaintStyle struct {
	Layers     []BgLayer
	BoxShadow  []ShadowSpec
	TextShadow []ShadowSpec
	Outline    OutlineSpec
	Deco       DecorationSpec
	Filter     []FilterOp
	// FilterRef is the id of the filter element when the filter property is a
	// single url(); empty for any other value.
	FilterRef         string
	Backdrop          []FilterOp
	Blend             BlendMode
	Clip              *ClipShape
	Masks             []MaskLayerSpec
	BorderImage       *BorderImageSpec
	ObjectFit         ObjectFit
	ObjectPos         [2]BgPos
	Pixelated         bool
	ScrollbarColor    [2]Color
	ScrollbarColorSet bool
	// HostScope is the value of the --host-scope custom property; an element
	// that sets it paints as one unit inside a host scope.
	HostScope    int32
	HasHostScope bool
	// TextOverflow is what replaces the end of a line that overflows a
	// clipping block container (CSS Overflow 4 section 3.3 text-overflow):
	// "" for clip, "\u2026" for ellipsis, or the author's string.
	TextOverflow string
	// ClipMargin is how far overflow: clip reaches past ClipMarginBox
	// (CSS Overflow 4 section 3.2, overflow-clip-margin); ClipMarginBox is
	// AreaPadding (the default), AreaContent or AreaBorder.
	ClipMargin float64
	// Perspective is the perspective distance in px for the element's
	// children (0 for none), seen from PerspectiveOrigin; BackfaceHidden is
	// backface-visibility: hidden.
	Perspective       float64
	PerspectiveOrigin [2]Length
	BackfaceHidden    bool
	// Preserve3D is transform-style: preserve-3d as computed. Whether it
	// takes effect is decided where the element is painted: an element that
	// clips, fades, filters, masks or blends flattens its children anyway
	// (CSS Transforms 2 section 8.2).
	Preserve3D bool
	// TransformBox is the reference box of transform-origin: AreaBorder (also
	// for view-box, fill-box and stroke-box on HTML elements), AreaPadding or
	// AreaContent.
	TransformBox  Area
	ClipMarginBox Area
	// CornerShape holds the superellipse parameter of each corner (top-left,
	// top-right, bottom-right, bottom-left) when CornerShaped is set: 1 is
	// round, 0 bevel, -1 scoop, +Inf square and -Inf notch (CSS Borders 4
	// section 3.7).
	CornerShape  [4]float64
	CornerShaped bool
	// BorderShape is the border-shape, nil for none; it makes border-radius
	// and corner-shape count for nothing (CSS Borders 4 section 7.5.1).
	BorderShape *BorderShapeSpec
	// InitialLetter is initial-letter: the size in lines and the sink in
	// lines, both zero for normal (CSS Inline 3 section 5.1).
	InitialLetter [2]float64
}

// ---- small lexing helpers ----

func paintSplit(s string, sep byte) []string {
	var out []string
	depth, start := 0, 0
	var quote byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		if quote != 0 {
			if c == '\\' {
				i++
			} else if c == quote {
				quote = 0
			}
			continue
		}
		switch c {
		case '"', '\'':
			quote = c
		case '(':
			depth++
		case ')':
			depth--
		case sep:
			if depth == 0 {
				out = append(out, trimSpace(s[start:i]))
				start = i + 1
			}
		}
	}
	return append(out, trimSpace(s[start:]))
}

func fieldsTop(s string) []string {
	var out []string
	depth, start := 0, -1
	var quote byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		if quote != 0 {
			if c == '\\' {
				i++
			} else if c == quote {
				quote = 0
			}
			continue
		}
		if c == '"' || c == '\'' {
			quote = c
		}
		if c == '(' {
			depth++
		} else if c == ')' {
			depth--
		}
		sp := (c == ' ' || c == '\t' || c == '\n') && depth == 0 && quote == 0
		if sp {
			if start >= 0 {
				out = append(out, s[start:i])
				start = -1
			}
		} else if start < 0 {
			start = i
		}
	}
	if start >= 0 {
		out = append(out, s[start:])
	}
	return out
}

// cssColor parses any CSS colour; currentcolor becomes cur.
func cssColor(s string, cur Color) (Color, bool) { return cssColorIn(s, cur, false) }

// cssColorIn is cssColor; wide keeps components outside the sRGB range, as a
// gradient stop needs when its colour space has a wider gamut (CSS Color 4
// section 12: gamut mapping happens when the colour is painted).
func cssColorIn(s string, cur Color, wide bool) (Color, bool) {
	s = trimSpace(s)
	switch s {
	case "":
		return Color{}, false
	case "transparent":
		return Color{}, true
	case "currentcolor", "currentColor":
		return cur, true
	}
	c, err := parseCSSColor(s)
	if err != nil {
		return Color{}, false
	}
	if c.IsCurrentColor() {
		return cur, true
	}
	if c2, err := c.Convert(css.SRGB); err == nil {
		c = c2
	}
	r, _ := c.Component(0)
	g, _ := c.Component(1)
	b, _ := c.Component(2)
	a, _ := c.Alpha()
	col := Color{float32(r), float32(g), float32(b), float32(a)}
	if wide {
		col.A = clampColor(col).A
		return col, true
	}
	return clampColor(col), true
}

func isNumStart(s string) bool {
	if s == "" {
		return false
	}
	c := s[0]
	return c >= '0' && c <= '9' || c == '.' || c == '-' || c == '+' || hasPrefix(s, "calc(")
}

func parseAngle(s string) (float64, bool) {
	units := [...]struct {
		u string
		f float64
	}{{"deg", math.Pi / 180}, {"grad", math.Pi / 200}, {"rad", 1}, {"turn", 2 * math.Pi}}
	for _, u := range units {
		if len(s) > len(u.u) && s[len(s)-len(u.u):] == u.u {
			v, err := strconv.ParseFloat(s[:len(s)-len(u.u)], 64)
			if err == nil {
				return float64(v * u.f), true
			}
		}
	}
	if v, err := strconv.ParseFloat(s, 64); err == nil && v == 0 {
		return 0, true
	}
	return 0, false
}

func parsePx(s string) (float64, bool) {
	if len(s) > 2 && s[len(s)-2:] == "px" {
		v, err := strconv.ParseFloat(s[:len(s)-2], 64)
		return v, err == nil
	}
	if v, err := strconv.ParseFloat(s, 64); err == nil {
		return v, true
	}
	return 0, false
}

// parsePxCalc is parsePx that also reads a calc() or math function that
// reduces to one px length.
func parsePxCalc(s string) (float64, bool) {
	if v, ok := parsePx(s); ok {
		return v, true
	}
	if l, ok := ParseLength(trimSpace(s)); ok && l.Kind == LengthPx {
		return l.Px, true
	}
	return 0, false
}

// ---- gradients ----

func parseGradient(s string, cur Color) (*GradientSpec, bool) {
	s = trimSpace(s)
	open := -1
	for i := 0; i < len(s); i++ {
		if s[i] == '(' {
			open = i
			break
		}
	}
	if open < 0 || s[len(s)-1] != ')' {
		return nil, false
	}
	g := &GradientSpec{}
	switch s[:open] {
	case "linear-gradient", "-webkit-linear-gradient":
		g.Kind = PaintLinear
	case "repeating-linear-gradient":
		g.Kind, g.Repeating = PaintLinear, true
	case "radial-gradient":
		g.Kind = PaintRadial
	case "repeating-radial-gradient":
		g.Kind, g.Repeating = PaintRadial, true
	case "conic-gradient":
		g.Kind = PaintConic
	case "repeating-conic-gradient":
		g.Kind, g.Repeating = PaintConic, true
	default:
		return nil, false
	}
	args := paintSplit(s[open+1:len(s)-1], ',')
	g.PosX, g.PosY = PercentLength(50), PercentLength(50)
	g.SizeKw = ExtentFarthestCorner
	// The first argument is a configuration when it holds no colour stop:
	// it starts with a direction, a shape, a size or "from"/"at"/"in".
	f := fieldsTop(args[0])
	isCfg := false
	for _, w := range f {
		switch w {
		case "to", "circle", "ellipse", "closest-side", "farthest-side", "closest-corner", "farthest-corner", "at", "from", "in":
			isCfg = true
		}
	}
	if !isCfg && len(f) == 1 {
		if _, ok := parseAngle(f[0]); ok && g.Kind == PaintLinear {
			isCfg = true
		}
	}
	if !isCfg && g.Kind == PaintRadial && len(f) >= 1 && len(f) <= 2 {
		// explicit size without a keyword: "40px" or "40px 20px"
		allLen := true
		for _, w := range f {
			if _, ok := ParseLength(w); !ok || !isNumStart(w) {
				allLen = false
			}
		}
		if allLen && !isColorWord(f[0], cur) {
			isCfg = true
		}
	}
	if isCfg {
		args = args[1:]
		for i := 0; i+1 < len(f); i++ {
			if f[i] == "in" { // interpolation space and hue method
				g.Interp = f[i+1]
				cut := 2
				if i+3 < len(f) && f[i+3] == "hue" {
					g.Hue = f[i+2]
					cut = 4
				}
				f = append(f[:i:i], f[i+cut:]...)
				break
			}
		}
		at := -1
		for i, w := range f {
			if w == "at" {
				at = i
				break
			}
		}
		head := f
		if at >= 0 {
			head = f[:at]
			g.PosX, g.PosY = parsePosPair(f[at+1:])
		}
		switch g.Kind {
		case PaintLinear:
			if len(head) > 0 && head[0] == "to" {
				g.ToSet = true
				for _, w := range head[1:] {
					switch w {
					case "left":
						g.ToX = -1
					case "right":
						g.ToX = 1
					case "top":
						g.ToY = -1
					case "bottom":
						g.ToY = 1
					}
				}
			} else if len(head) == 1 {
				g.Angle, _ = parseAngle(head[0])
			} else {
				g.Angle = math.Pi
			}
		case PaintRadial:
			var lens []Length
			for _, w := range head {
				switch w {
				case "circle":
					g.Circle = true
				case "ellipse":
				case "closest-side":
					g.SizeKw = ExtentClosestSide
				case "farthest-side":
					g.SizeKw = ExtentFarthestSide
				case "closest-corner":
					g.SizeKw = ExtentClosestCorner
				case "farthest-corner":
					g.SizeKw = ExtentFarthestCorner
				default:
					if l, ok := ParseLength(w); ok {
						lens = append(lens, l)
					}
				}
			}
			if len(lens) > 0 {
				g.SizeKw = ExtentExplicit
				g.RX, g.RY = lens[0], lens[0]
				if len(lens) > 1 {
					g.RY = lens[1]
				} else {
					g.Circle = true
				}
			}
		case PaintConic:
			if len(head) == 2 && head[0] == "from" {
				g.From, _ = parseAngle(head[1])
			}
		}
	} else if g.Kind == PaintLinear {
		g.Angle = math.Pi
	}
	modern := false
	for _, a := range args {
		fs := fieldsTop(a)
		if len(fs) == 0 {
			continue
		}
		var st StopSpec
		have := false
		for _, w := range fs {
			if isNumStart(w) {
				l, ok := ParseLength(w)
				if inf, isInf := infiniteLength(w); isInf {
					// CSS Values 4 section 10.9: a division by zero or the
					// infinity constant is an infinite length, which a stop
					// position clamps to a very distant one.
					l, ok = PxLength(inf), true
				}
				if !ok {
					if ang, ok2 := parseAngle(w); ok2 {
						l, ok = PercentLength(float64(ang/(2*math.Pi))*100), true
					}
				}
				if ok {
					if st.HasPos { // two positions make two stops of one colour
						g.Stops = append(g.Stops, st)
					}
					st.Pos, st.HasPos = l, true
					continue
				}
			}
			if c, ok := cssColorIn(w, cur, true); ok {
				st.Color, have = c, true
				modern = modern || nonLegacyColorWord(w)
			}
		}
		st.Hint = !have
		g.Stops = append(g.Stops, st)
	}
	if len(g.Stops) == 0 {
		return nil, false
	}
	if modern && g.Interp == "" {
		// CSS Images 4 section 3.5.1 and CSS Color 4 section 12.2: with no
		// space named, colours written in the newer syntaxes interpolate in
		// Oklab.
		g.Interp = "oklab"
	}
	return g, true
}

// nonLegacyColorWord reports whether a colour is written in one of the
// functions that are not CSS Color 4's legacy syntax (hex, names, rgb() and
// hsl()).
func nonLegacyColorWord(w string) bool {
	l := asciiLower(w)
	for _, p := range [...]string{"color(", "lab(", "lch(", "oklab(", "oklch(", "hwb("} {
		if hasPrefix(l, p) {
			return true
		}
	}
	// A missing component (none) exists only in the modern syntax.
	if hasPrefix(l, "rgb(") || hasPrefix(l, "rgba(") || hasPrefix(l, "hsl(") || hasPrefix(l, "hsla(") {
		return indexOf(l, "none") >= 0
	}
	return false
}

func isColorWord(w string, cur Color) bool {
	_, ok := cssColor(w, cur)
	return ok
}

func parsePosPair(f []string) (Length, Length) {
	x, y := PercentLength(50), PercentLength(50)
	a, b := posToLengths(f)
	if a != nil {
		x = *a
	}
	if b != nil {
		y = *b
	}
	return x, y
}

// posToLengths reads a one or two value position as lengths of the box.
func posToLengths(f []string) (x, y *Length) {
	kw := func(w string) (Length, int) { // 0 any, 1 x only, 2 y only
		switch w {
		case "left":
			return PercentLength(0), 1
		case "right":
			return PercentLength(100), 1
		case "top":
			return PercentLength(0), 2
		case "bottom":
			return PercentLength(100), 2
		case "center":
			return PercentLength(50), 0
		}
		l, ok := ParseLength(w)
		if !ok {
			return PercentLength(50), 0
		}
		return l, 0
	}
	if len(f) == 0 {
		return nil, nil
	}
	if len(f) >= 3 {
		return edgePosition(f)
	}
	if len(f) == 1 {
		l, ax := kw(f[0])
		if ax == 2 {
			y = &l
		} else {
			x = &l
		}
		return
	}
	l0, a0 := kw(f[0])
	l1, a1 := kw(f[1])
	if a0 == 2 || a1 == 1 {
		return &l1, &l0
	}
	return &l0, &l1
}

// edgePosition reads the three and four value forms of a position, where a
// keyword may carry an offset from its edge: "bottom 1px right 2px" (CSS
// Values 4 section 7.3.2). An offset from the right or bottom edge pulls the
// box inward. It reports nothing for a list it cannot read.
func edgePosition(f []string) (x, y *Length) {
	type axisVal struct {
		set bool
		l   Length
	}
	var xv, yv axisVal
	for i := 0; i < len(f); i++ {
		w := f[i]
		var axis *axisVal
		base := 0.0
		sign := 1.0
		horiz, vert := false, false
		switch w {
		case "left":
			horiz = true
		case "right":
			horiz, base, sign = true, 100, -1
		case "top":
			vert = true
		case "bottom":
			vert, base, sign = true, 100, -1
		case "center":
			horiz, vert, base = true, true, 50
		default:
			return nil, nil
		}
		var off Length
		if i+1 < len(f) {
			if l, ok := ParseLength(f[i+1]); ok && w != "center" {
				off = l
				i++
			}
		}
		l := Length{Kind: LengthCalc, Pct: base + float64(sign*off.Pct), Px: sign * off.Px}
		switch {
		case horiz && vert: // center fills the axis that is still free
			if !xv.set {
				axis = &xv
			} else {
				axis = &yv
			}
		case horiz:
			axis = &xv
		default:
			axis = &yv
		}
		if axis.set {
			return nil, nil
		}
		axis.set, axis.l = true, l
	}
	if xv.set {
		x = &xv.l
	}
	if yv.set {
		y = &yv.l
	}
	return x, y
}

func bgPosOf(l Length) BgPos {
	switch l.Kind {
	case LengthPercent:
		return BgPos{Pct: l.Pct}
	case LengthPx:
		return BgPos{Px: l.Px}
	case LengthCalc:
		return BgPos{Pct: l.Pct, Px: l.Px}
	}
	return BgPos{Pct: 50}
}

// parsePosition reads a one or two component position into x and y.
func parsePosition(f []string) (BgPos, BgPos) {
	x, y := parsePosPair(f)
	return bgPosOf(x), bgPosOf(y)
}

// parseAxisPos reads one axis of background-position-x or -y, including the
// edge-offset form ("right 10px").
func parseAxisPos(s string) BgPos {
	f := fieldsTop(s)
	if len(f) == 0 {
		return BgPos{}
	}
	one := func(w string) BgPos {
		switch w {
		case "left", "top":
			return BgPos{Pct: 0}
		case "right", "bottom":
			return BgPos{Pct: 100}
		case "center":
			return BgPos{Pct: 50}
		}
		l, ok := ParseLength(w)
		if !ok {
			return BgPos{}
		}
		return BgPos{Pct: l.Pct, Px: l.Px}
	}
	p := one(f[0])
	if len(f) == 2 {
		off := one(f[1])
		if f[0] == "right" || f[0] == "bottom" {
			p.Px -= off.Px
			p.Pct -= off.Pct
		} else {
			p.Px += off.Px
			p.Pct += off.Pct
		}
	}
	return p
}

// ---- backgrounds ----

func parseImageValue(s string, cur Color) BgImage { return parseImageValueDPR(s, cur, 1) }

// parseImageValueDPR reads an image value; an image-set() picks the option
// that suits a display of dpr device pixels per CSS px.
func parseImageValueDPR(s string, cur Color, dpr float64) BgImage {
	s = trimSpace(s)
	if len(s) > 11 && asciiLower(s[:11]) == "cross-fade(" && s[len(s)-1] == ')' {
		return parseCrossFade(s[11:len(s)-1], cur, dpr)
	}
	if hasPrefix(s, "url(") && s[len(s)-1] == ')' {
		u := trimSpace(s[4 : len(s)-1])
		if len(u) >= 2 && (u[0] == '"' || u[0] == '\'') && u[len(u)-1] == u[0] {
			// The cascade serializes a string with its quotes escaped (CSSOM), so
			// the address of an inline data: image keeps backslashes to undo.
			u = cssUnescape(u[1 : len(u)-1])
		}
		return BgImage{URL: u}
	}
	if hasPrefix(s, "image-set(") || hasPrefix(s, "-webkit-image-set(") {
		o := 0
		for s[o] != '(' {
			o++
		}
		var cands []BgImage
		for _, alt := range paintSplit(s[o+1:len(s)-1], ',') {
			im, ok := parseImageSetOption(alt, cur)
			if !ok {
				return BgImage{}
			}
			if !im.IsNone() {
				cands = append(cands, im)
			}
		}
		return pickImageSet(cands, dpr)
	}
	if len(s) > 7 && asciiLower(s[:6]) == "image(" && s[len(s)-1] == ')' {
		// CSS Images 4 section 2.3.1: image(<color>) is a solid image of
		// that colour, which a gradient of one colour draws the same.
		if c := trimSpace(s[6 : len(s)-1]); c != "" && !containsByte(c, ',') && !containsByte(c, '"') && !containsByte(c, '\'') {
			if g, ok := parseGradient("linear-gradient("+c+", "+c+")", cur); ok {
				return BgImage{Gradient: g}
			}
		}
		return BgImage{}
	}
	if g, ok := parseGradient(s, cur); ok {
		return BgImage{Gradient: g}
	}
	return BgImage{}
}

func listAt[T any](l []T, i int, def T) T {
	if len(l) == 0 {
		return def
	}
	return l[i%len(l)]
}

func repeatOf(w string) Repeat {
	switch w {
	case "space":
		return RepeatSpace
	case "round":
		return RepeatRound
	case "no-repeat":
		return RepeatNone
	}
	return RepeatRepeat
}

func areaOf(w string) Area {
	switch w {
	case "padding-box":
		return AreaPadding
	case "content-box", "fill-box":
		// CSS Masking 1 section 6.2: for an element with a CSS layout box,
		// fill-box is the content box, and stroke-box and view-box (like
		// any other word here) the border box.
		return AreaContent
	case "text":
		return AreaText
	case "border-area":
		return AreaBorderArea
	case "border-area text", "text border-area":
		return AreaBorderAreaText
	}
	return AreaBorder
}

func parseBgSize(s string) (w, h Length, kw SizeKeyword) {
	switch s {
	case "cover":
		return Length{}, Length{}, SizeCover
	case "contain":
		return Length{}, Length{}, SizeContain
	}
	f := fieldsTop(s)
	if len(f) > 0 {
		w, _ = ParseLength(f[0])
	}
	if len(f) > 1 {
		h, _ = ParseLength(f[1])
	}
	return
}

func parseRepeatPair(s string) (Repeat, Repeat) {
	rf := fieldsTop(s)
	switch {
	case len(rf) == 0:
		return RepeatRepeat, RepeatRepeat
	case rf[0] == "repeat-x":
		return RepeatRepeat, RepeatNone
	case rf[0] == "repeat-y":
		return RepeatNone, RepeatRepeat
	}
	x := repeatOf(rf[0])
	y := x
	if len(rf) > 1 {
		y = repeatOf(rf[1])
	}
	return x, y
}

func parseBackgrounds(ps *PaintStyle, get func(string) string, cur Color, dpr float64) {
	imgs := paintSplit(get("background-image"), ',')
	// A layer with no image still carries background-clip, which cuts the
	// background colour (Backgrounds 3 section 2.2), so only the default
	// clip lets an image-less list be skipped.
	if len(imgs) == 1 && (imgs[0] == "none" || imgs[0] == "") && listAt(paintSplit(get("background-clip"), ','), 0, "border-box") == "border-box" {
		return
	}
	sizes := paintSplit(get("background-size"), ',')
	px := paintSplit(get("background-position-x"), ',')
	py := paintSplit(get("background-position-y"), ',')
	reps := paintSplit(get("background-repeat"), ',')
	clips := paintSplit(get("background-clip"), ',')
	origs := paintSplit(get("background-origin"), ',')
	atts := paintSplit(get("background-attachment"), ',')
	blends := paintSplit(get("background-blend-mode"), ',')
	for i, im := range imgs {
		var l BgLayer
		l.Image = parseImageValueDPR(im, cur, dpr)
		l.SizeW, l.SizeH, l.SizeKw = parseBgSize(listAt(sizes, i, "auto"))
		l.PosX = parseAxisPos(listAt(px, i, "0%"))
		l.PosY = parseAxisPos(listAt(py, i, "0%"))
		l.RepeatX, l.RepeatY = parseRepeatPair(listAt(reps, i, "repeat"))
		l.Clip = areaOf(listAt(clips, i, "border-box"))
		l.Origin = areaOf(listAt(origs, i, "padding-box"))
		if l.Origin == AreaText {
			l.Origin = AreaBorder
		}
		switch listAt(atts, i, "scroll") {
		case "fixed":
			l.AttachFixed = true
		case "local":
			l.AttachLocal = true
		}
		if b, ok := ParseBlendMode(listAt(blends, i, "normal")); ok {
			l.Blend = b
		}
		ps.Layers = append(ps.Layers, l)
	}
}

// ---- shadows ----

func parseShadows(s string, cur Color, text bool) []ShadowSpec {
	s = trimSpace(s)
	if s == "" || s == "none" {
		return nil
	}
	var out []ShadowSpec
	for _, one := range paintSplit(s, ',') {
		sp := ShadowSpec{Color: cur}
		var nums []float64
		for _, w := range fieldsTop(one) {
			if w == "inset" {
				sp.Inset = true
			} else if v, ok := parsePx(w); ok {
				nums = append(nums, v)
			} else if c, ok := cssColor(w, cur); ok {
				sp.Color = c
			}
		}
		if len(nums) < 2 {
			continue
		}
		sp.X, sp.Y = nums[0], nums[1]
		if len(nums) > 2 {
			sp.Blur = math.Max(nums[2], 0)
		}
		if len(nums) > 3 && !text {
			sp.Spread = nums[3]
		}
		out = append(out, sp)
	}
	return out
}

// ---- filters ----

func parseFilterList(s string, cur Color) []FilterOp {
	s = trimSpace(s)
	if s == "" || s == "none" {
		return nil
	}
	var out []FilterOp
	for _, fn := range fieldsTop(s) {
		open := -1
		for i := 0; i < len(fn); i++ {
			if fn[i] == '(' {
				open = i
				break
			}
		}
		if open < 0 || fn[len(fn)-1] != ')' {
			continue
		}
		name, arg := fn[:open], trimSpace(fn[open+1:len(fn)-1])
		amount := func(def float64) float64 {
			if arg == "" {
				return def
			}
			if arg[len(arg)-1] == '%' {
				if v, err := strconv.ParseFloat(arg[:len(arg)-1], 64); err == nil {
					return v / 100
				}
				return def
			}
			if v, err := strconv.ParseFloat(arg, 64); err == nil {
				return v
			}
			return def
		}
		clamp01 := func(v float64) float64 { return math.Min(math.Max(v, 0), 1) }
		switch name {
		case "blur":
			v, _ := parsePx(arg)
			out = append(out, FilterOp{Kind: FilterBlur, A: math.Min(math.Max(v, 0), ListMaxBlur)})
		case "brightness":
			out = append(out, FilterOp{Kind: FilterBrightness, A: math.Max(amount(1), 0)})
		case "contrast":
			out = append(out, FilterOp{Kind: FilterContrast, A: math.Max(amount(1), 0)})
		case "grayscale":
			out = append(out, FilterOp{Kind: FilterGrayscale, A: clamp01(amount(1))})
		case "invert":
			out = append(out, FilterOp{Kind: FilterInvert, A: clamp01(amount(1))})
		case "opacity":
			out = append(out, FilterOp{Kind: FilterOpacity, A: clamp01(amount(1))})
		case "saturate":
			out = append(out, FilterOp{Kind: FilterSaturate, A: math.Max(amount(1), 0)})
		case "sepia":
			out = append(out, FilterOp{Kind: FilterSepia, A: clamp01(amount(1))})
		case "hue-rotate":
			a, _ := parseAngle(arg)
			out = append(out, FilterOp{Kind: FilterHueRotate, A: a})
		case "drop-shadow":
			if sp := parseShadows(arg, cur, true); len(sp) > 0 {
				out = append(out, FilterOp{Kind: FilterDropShadow, A: sp[0].X, B: sp[0].Y, C: math.Min(sp[0].Blur, ListMaxBlur), Color: sp[0].Color})
			}
		}
	}
	if len(out) > ListMaxFilterOps {
		out = out[:ListMaxFilterOps]
	}
	return out
}

// ---- clip-path ----

func quad(ls []Length) [4]Length {
	switch len(ls) {
	case 0:
		return [4]Length{}
	case 1:
		return [4]Length{ls[0], ls[0], ls[0], ls[0]}
	case 2:
		return [4]Length{ls[0], ls[1], ls[0], ls[1]}
	case 3:
		return [4]Length{ls[0], ls[1], ls[2], ls[1]}
	}
	return [4]Length{ls[0], ls[1], ls[2], ls[3]}
}

func parseRadiusList(s string) [8]Length {
	var out [8]Length
	parts := paintSplit(s, '/')
	fill := func(fs []string) [4]Length {
		var ls []Length
		for _, f := range fs {
			l, _ := ParseLength(f)
			ls = append(ls, l)
		}
		return quad(ls)
	}
	h := fill(fieldsTop(parts[0]))
	v := h
	if len(parts) > 1 {
		v = fill(fieldsTop(parts[1]))
	}
	for i := 0; i < 4; i++ {
		out[2*i], out[2*i+1] = h[i], v[i]
	}
	return out
}

// filterURLRef returns the id in a filter value that is one url(#id), or "".
func filterURLRef(s string) string {
	s = trimSpace(s)
	if !hasPrefix(s, "url(") || s[len(s)-1] != ')' || indexOf(s, ")") != len(s)-1 {
		return ""
	}
	ref := trimSpace(s[4 : len(s)-1])
	if n := len(ref); n >= 2 && (ref[0] == '"' || ref[0] == '\'') && ref[n-1] == ref[0] {
		ref = ref[1 : n-1]
	}
	if len(ref) > 1 && ref[0] == '#' {
		return ref[1:]
	}
	return ""
}

func parseClipPath(s string) *ClipShape {
	s = trimSpace(s)
	if s == "" || s == "none" {
		return nil
	}
	c := &ClipShape{PosX: PercentLength(50), PosY: PercentLength(50), Box: areaUnset}
	if hasPrefix(s, "url(") {
		// a reference to an SVG clipPath element in the document
		if end := indexOf(s, ")"); end > 4 {
			ref := trimSpace(s[4:end])
			if n := len(ref); n >= 2 && (ref[0] == '"' || ref[0] == '\'') && ref[n-1] == ref[0] {
				ref = ref[1 : n-1]
			}
			if len(ref) > 1 && ref[0] == '#' {
				c.Kind, c.Ref = ClipShapeURL, ref[1:]
				return c
			}
		}
		return nil
	}
	for _, w := range fieldsTop(s) {
		switch w {
		case "border-box", "stroke-box", "view-box":
			c.Box = AreaBorder
			c.ViewBox = w == "view-box"
			continue
		case "padding-box":
			c.Box = AreaPadding
			continue
		case "content-box", "fill-box":
			c.Box = AreaContent
			continue
		case "margin-box":
			c.Box = AreaMargin
			continue
		}
		open := -1
		for i := 0; i < len(w); i++ {
			if w[i] == '(' {
				open = i
				break
			}
		}
		if open < 0 || w[len(w)-1] != ')' {
			continue
		}
		name, arg := w[:open], trimSpace(w[open+1:len(w)-1])
		switch name {
		case "inset":
			c.Kind = ClipShapeInset
			head := arg
			var rnd string
			if i := indexOf(arg, " round "); i >= 0 {
				head, rnd = arg[:i], arg[i+7:]
			}
			var ls []Length
			for _, f := range fieldsTop(head) {
				l, _ := ParseLength(f)
				ls = append(ls, l)
			}
			c.Args = quad(ls)
			if rnd != "" {
				c.Round = parseRadiusList(rnd)
			}
		case "xywh", "rect":
			// xywh(x y w h) and rect(top right bottom left) are inset() in
			// other terms (CSS Shapes 1 sections 3.1.3 and 3.1.4).
			c.Kind = ClipShapeInset
			head := arg
			var rnd string
			if i := indexOf(arg, " round "); i >= 0 {
				head, rnd = arg[:i], arg[i+7:]
			}
			var ls [4]Length
			fs := fieldsTop(head)
			ok := len(fs) == 4
			for i := 0; ok && i < 4; i++ {
				if fs[i] == "auto" && name == "rect" {
					ls[i] = PxLength(0)
					if i == 1 || i == 2 {
						ls[i] = PercentLength(100)
					}
					continue
				}
				var l Length
				l, ok = ParseLength(fs[i])
				ok = ok && l.expr == nil && l.IsLengthPercentage()
				ls[i] = l
			}
			if !ok {
				return nil
			}
			far := func(a, b Length) Length { // 100% - a - b
				return Length{Kind: LengthCalc, Px: -(a.Px + b.Px), Pct: 100 - a.Pct - b.Pct}
			}
			if name == "xywh" {
				x, y, w, h := ls[0], ls[1], ls[2], ls[3]
				c.Args = [4]Length{y, far(x, w), far(y, h), x}
			} else {
				t, r, b, l := ls[0], ls[1], ls[2], ls[3]
				neg := func(a Length) Length { return Length{Kind: LengthCalc, Px: -a.Px, Pct: 100 - a.Pct} }
				c.Args = [4]Length{t, neg(r), neg(b), l}
			}
			if rnd != "" {
				c.Round = parseRadiusList(rnd)
			}
		case "circle", "ellipse":
			c.Kind = ClipShapeCircle
			if name == "ellipse" {
				c.Kind = ClipShapeEllipse
			}
			head := arg
			if i := indexOf(arg, "at "); i >= 0 {
				head = trimSpace(arg[:i])
				c.PosX, c.PosY = parsePosPair(fieldsTop(arg[i+3:]))
			}
			kwOf := func(w string) RadialExtent {
				switch w {
				case "closest-side":
					return ExtentClosestSide
				case "farthest-side":
					return ExtentFarthestSide
				case "closest-corner":
					return ExtentClosestCorner
				case "farthest-corner":
					return ExtentFarthestCorner
				}
				return ExtentExplicit
			}
			rs := fieldsTop(head)
			if len(rs) > 0 {
				c.RKw = kwOf(rs[0])
				c.Args[0], _ = ParseLength(rs[0])
				c.Args[1], c.RKwY = c.Args[0], c.RKw
				if len(rs) > 1 {
					c.RKwY = kwOf(rs[1])
					c.Args[1], _ = ParseLength(rs[1])
				}
			} else {
				c.RKw, c.RKwY = 1, 1
			}
		case "polygon":
			c.Kind = ClipShapePolygon
			parts := paintSplit(arg, ',')
			if len(parts) > 0 {
				// CSS Shapes 1 section 3.1.5: [<fill-rule> || round <length>]?
				// leads the points.
				head := fieldsTop(parts[0])
				lead, n := false, 0
				for n < len(head) {
					if head[n] == "evenodd" || head[n] == "nonzero" {
						c.EvenOdd = head[n] == "evenodd"
						lead = true
						n++
					} else if head[n] == "round" && n+1 < len(head) {
						if l, ok := ParseLength(head[n+1]); ok && l.IsLengthPercentage() && !l.HasPercent() {
							c.PolyRound = l
						}
						lead = true
						n += 2
					} else {
						break
					}
				}
				if lead && n == len(head) {
					parts = parts[1:]
				}
			}
			if len(parts) > maxPolygonPoints {
				// An absurd point count is dropped as invalid instead of
				// being walked at every paint.
				return nil
			}
			for _, p := range parts {
				if xy := fieldsTop(p); len(xy) == 2 {
					x, _ := ParseLength(xy[0])
					y, _ := ParseLength(xy[1])
					c.Pts = append(c.Pts, x, y)
				}
			}
		case "shape":
			c.Kind = ClipShapeShape
			body := arg
			for _, rule := range [...]string{"evenodd", "nonzero"} {
				if len(body) > len(rule) && body[:len(rule)] == rule && (body[len(rule)] == ' ' || body[len(rule)] == '\t') {
					c.EvenOdd = rule == "evenodd"
					body = trimSpace(body[len(rule):])
				}
			}
			var probe PathBuilder
			if !shapeFunctionPath(&probe, body, Rect{W: 100, H: 100}) {
				return nil
			}
			c.PathData = body
		case "path":
			c.Kind = ClipShapePath
			parts := paintSplit(arg, ',')
			if len(parts) > 1 && (parts[0] == "evenodd" || parts[0] == "nonzero") {
				c.EvenOdd = parts[0] == "evenodd"
				parts = parts[1:]
			}
			d := parts[0]
			if len(d) >= 2 && (d[0] == '\'' || d[0] == '"') {
				d = d[1 : len(d)-1]
			}
			c.PathData = d
		}
	}
	if c.Kind == ClipShapeNone {
		if c.Box == areaUnset {
			return nil
		}
		c.Kind = ClipShapeBox
	}
	if c.Box == areaUnset {
		c.Box = AreaBorder
	}
	return c
}

// ---- masks and border images ----

func parseMasks(ps *PaintStyle, get func(string) string, cur Color) {
	imgText := get("mask-image")
	short := get("mask")
	if (imgText == "none" || imgText == "") && short != "" && short != "none" {
		// onehtml leaves the mask shorthand unexpanded: read its layers here
		for _, layer := range paintSplit(short, ',') {
			ps.Masks = append(ps.Masks, parseMaskShorthandLayer(layer, cur))
		}
		// A longhand declared after the shorthand overrides its part of every
		// layer, repeating its list over them (CSS Masking 1 section 7.1). The
		// initial value stands for a longhand nobody declared.
		over := func(name, initial string) []string {
			if v := get(name); v != "" && v != initial {
				return paintSplit(v, ',')
			}
			return nil
		}
		poss, sizes, reps := over("mask-position", "0% 0%"), over("mask-size", "auto"), over("mask-repeat", "repeat")
		clips, origs := over("mask-clip", "border-box"), over("mask-origin", "border-box")
		for i := range ps.Masks {
			m := &ps.Masks[i]
			if poss != nil {
				m.PosX, m.PosY = parsePosition(fieldsTop(listAt(poss, i, "0% 0%")))
			}
			if sizes != nil {
				m.SizeW, m.SizeH, m.SizeKw = parseBgSize(listAt(sizes, i, "auto"))
			}
			if reps != nil {
				m.RepeatX, m.RepeatY = parseRepeatPair(listAt(reps, i, "repeat"))
			}
			if clips != nil {
				m.Clip = areaOf(listAt(clips, i, "border-box"))
				m.NoClip = listAt(clips, i, "") == "no-clip"
			}
			if origs != nil {
				m.Origin = areaOf(listAt(origs, i, "border-box"))
			}
		}
	} else if imgText != "" && imgText != "none" {
		imgs := paintSplit(imgText, ',')
		modes := paintSplit(get("mask-mode"), ',')
		poss := paintSplit(get("mask-position"), ',')
		sizes := paintSplit(get("mask-size"), ',')
		reps := paintSplit(get("mask-repeat"), ',')
		clips := paintSplit(get("mask-clip"), ',')
		origs := paintSplit(get("mask-origin"), ',')
		for i, im := range imgs {
			m := MaskLayerSpec{Image: parseImageValue(im, cur), ModeAuto: true}
			switch listAt(modes, i, "match-source") {
			case "alpha":
				m.ModeAuto = false
			case "luminance":
				m.ModeAuto, m.Mode = false, MaskLuminance
			}
			m.PosX, m.PosY = parsePosition(fieldsTop(listAt(poss, i, "0% 0%")))
			m.SizeW, m.SizeH, m.SizeKw = parseBgSize(listAt(sizes, i, "auto"))
			m.RepeatX, m.RepeatY = parseRepeatPair(listAt(reps, i, "repeat"))
			m.Clip = areaOf(listAt(clips, i, "border-box"))
			m.NoClip = listAt(clips, i, "") == "no-clip"
			m.Origin = areaOf(listAt(origs, i, "border-box"))
			ps.Masks = append(ps.Masks, m)
		}
	} else {
		return
	}
	if c := get("mask-composite"); c != "" {
		comps := paintSplit(c, ',')
		for i := range ps.Masks {
			switch listAt(comps, i, "add") {
			case "subtract":
				ps.Masks[i].Composite = MaskCompositeSubtract
			case "intersect":
				ps.Masks[i].Composite = MaskCompositeIntersect
			case "exclude":
				ps.Masks[i].Composite = MaskCompositeExclude
			}
		}
	}
}

func parseMaskShorthandLayer(s string, cur Color) MaskLayerSpec {
	m := MaskLayerSpec{ModeAuto: true, Origin: AreaBorder}
	m.RepeatX, m.RepeatY = RepeatRepeat, RepeatRepeat
	var posf []string
	var sizeText string
	slash := false
	boxes := 0
	for _, w := range fieldsTop(spaceSlashes(s)) {
		switch w {
		case "/":
			slash = true
			continue
		case "alpha":
			m.ModeAuto = false
			continue
		case "luminance":
			m.ModeAuto, m.Mode = false, MaskLuminance
			continue
		case "add":
			continue
		case "subtract":
			m.Composite = MaskCompositeSubtract
			continue
		case "intersect":
			m.Composite = MaskCompositeIntersect
			continue
		case "exclude":
			m.Composite = MaskCompositeExclude
			continue
		case "repeat", "no-repeat", "repeat-x", "repeat-y", "space", "round":
			m.RepeatX, m.RepeatY = parseRepeatPair(w)
			if w == "space" || w == "round" {
				m.RepeatX, m.RepeatY = repeatOf(w), repeatOf(w)
			}
			continue
		case "border-box", "padding-box", "content-box", "fill-box", "stroke-box", "view-box":
			if boxes == 0 {
				m.Origin = areaOf(w)
				m.Clip = m.Origin
			} else {
				m.Clip = areaOf(w)
			}
			boxes++
			continue
		case "no-clip":
			m.NoClip = true
			continue
		}
		if hasPrefix(w, "url(") || w == "none" || indexOf(w, "gradient(") >= 0 || hasPrefix(w, "image-set(") {
			m.Image = parseImageValue(w, cur)
			continue
		}
		if slash {
			sizeText += w + " "
		} else {
			posf = append(posf, w)
		}
	}
	if len(posf) > 0 {
		m.PosX, m.PosY = parsePosition(posf)
	}
	if sizeText != "" {
		m.SizeW, m.SizeH, m.SizeKw = parseBgSize(trimSpace(sizeText))
	}
	return m
}

func repeatWord(w string) (BorderImageRepeat, bool) {
	switch w {
	case "stretch":
		return BorderImageRepeatStretch, true
	case "repeat":
		return BorderImageRepeatRepeat, true
	case "round":
		return BorderImageRepeatRound, true
	case "space":
		return BorderImageRepeatSpace, true
	}
	return 0, false
}

// newBorderImageSpec is a border image with the initial slice, width and
// outset and no source.
func newBorderImageSpec() *BorderImageSpec {
	b := &BorderImageSpec{}
	for i := range b.Slice {
		b.Slice[i] = PercentLength(100)
		b.Width[i] = PxLength(1)
		b.WidthNum[i] = true
	}
	return b
}

func parseBorderImage(get func(string) string, cur Color) *BorderImageSpec {
	src := get("border-image-source")
	raw := get("border-image")
	if (src == "" || src == "none") && (raw == "" || raw == "none") {
		return nil // no image: the common case builds nothing
	}
	b := newBorderImageSpec()
	var reps []BorderImageRepeat
	if (src == "" || src == "none") && raw != "" && raw != "none" {
		// the shorthand: <source> || <slice> [/ <width> [/ <outset>]] || <repeat>
		var rest string
		for _, p := range fieldsTop(raw) {
			if hasPrefix(p, "url(") || indexOf(p, "gradient(") >= 0 || hasPrefix(p, "image-set(") {
				b.Source = parseImageValue(p, cur)
			} else {
				rest += p + " "
			}
		}
		sections := paintSplit(rest, '/')
		words := func(sec string) []string {
			var out []string
			for _, w := range fieldsTop(sec) {
				if v, ok := repeatWord(w); ok {
					reps = append(reps, v)
				} else if w == "fill" {
					b.SliceFill = true
				} else {
					out = append(out, w)
				}
			}
			return out
		}
		parseBISlice(b, words(sections[0]))
		if len(sections) > 1 {
			parseBIQuad(words(sections[1]), &b.Width, &b.WidthNum)
		} else if w := get("border-image-width"); w != "" && w != "1" {
			// A longhand written after the shorthand, or one whose value the
			// cascade substituted later, sets the width the shorthand left out.
			parseBIQuad(fieldsTop(w), &b.Width, &b.WidthNum)
		}
		if len(sections) > 2 {
			parseBIQuad(words(sections[2]), &b.Outset, &b.OutsetNum)
		} else if o := get("border-image-outset"); o != "" && o != "0" && o != "0px" {
			// A longhand written after the shorthand sets what it left out.
			parseBIQuad(fieldsTop(o), &b.Outset, &b.OutsetNum)
		}
	} else if src != "" && src != "none" {
		b.Source = parseImageValue(src, cur)
		var sl []string
		for _, w := range fieldsTop(get("border-image-slice")) {
			if w == "fill" {
				b.SliceFill = true
			} else {
				sl = append(sl, w)
			}
		}
		parseBISlice(b, sl)
		parseBIQuad(fieldsTop(get("border-image-width")), &b.Width, &b.WidthNum)
		parseBIQuad(fieldsTop(get("border-image-outset")), &b.Outset, &b.OutsetNum)
		for _, w := range fieldsTop(get("border-image-repeat")) {
			if v, ok := repeatWord(w); ok {
				reps = append(reps, v)
			}
		}
	}
	if len(reps) > 0 {
		b.RepeatX, b.RepeatY = reps[0], reps[0]
		if len(reps) > 1 {
			b.RepeatY = reps[1]
		}
	}
	if b.Source.IsNone() {
		return nil
	}
	return b
}

func parseBISlice(b *BorderImageSpec, f []string) {
	var ls []Length
	for _, w := range f {
		l, ok := ParseLength(w)
		if !ok {
			if v, err := strconv.ParseFloat(w, 64); err == nil {
				l = PxLength(v)
			}
		}
		ls = append(ls, l)
	}
	if len(ls) > 0 {
		b.Slice = quad(ls)
	}
}

func parseBIQuad(f []string, dst *[4]Length, num *[4]bool) {
	if len(f) == 0 {
		return
	}
	ls := make([]Length, 0, 4)
	ns := make([]bool, 0, 4)
	for _, w := range f {
		if w == "auto" {
			ls, ns = append(ls, Length{}), append(ns, false)
		} else if v, err := strconv.ParseFloat(w, 64); err == nil {
			ls, ns = append(ls, PxLength(v)), append(ns, true)
		} else {
			l, _ := ParseLength(w)
			ls, ns = append(ls, l), append(ns, false)
		}
	}
	*dst = quad(ls)
	idx := [4]int{0, 1, 2, 3}
	switch len(ls) {
	case 1:
		idx = [4]int{0, 0, 0, 0}
	case 2:
		idx = [4]int{0, 1, 0, 1}
	case 3:
		idx = [4]int{0, 1, 2, 1}
	}
	for i := range num {
		num[i] = ns[idx[i]]
	}
}

// ---- entry ----

// parsePaintStyle fills st.Paint from the computed style. getPx reads a
// property with font-relative lengths converted to px.
func parsePaintStyle(st *Style, get func(string) string, getPx func(string) string, dpr float64) {
	ps := &st.Paint
	cur := st.Color
	bgGet := get
	if v := get("background-image"); strings.Contains(v, "calc(") && !strings.Contains(v, "url(") {
		// A calc() colour-stop position in em or another font-relative unit
		// is measured with the element's font (CSS Images 3 section 3.4).
		bgGet = func(n string) string {
			if n == "background-image" {
				return getPx(n)
			}
			return get(n)
		}
	}
	parseBackgrounds(ps, bgGet, cur, dpr)
	ps.BoxShadow = parseShadows(getPx("box-shadow"), cur, false)
	ps.TextShadow = parseShadows(getPx("text-shadow"), cur, true)
	if s := get("outline-style"); s != "" && s != "none" {
		ps.Outline.Style = BorderStyle(enumIndex(s, "none", "hidden", "solid", "dotted", "dashed", "double", "groove", "ridge", "inset", "outset"))
		if s == "auto" {
			ps.Outline.Style = BorderSolid
			ps.Outline.Auto = true
		}
		ps.Outline.Width = pxOr(getPx("outline-width"), 3)
		ps.Outline.Color = parseColor(get("outline-color"))
		if ps.Outline.Auto && ps.Outline.Width <= 0 {
			// CSS UI 4 section 3.1: outline-width is ignored for an auto
			// outline, which is drawn at its own width even when 0.
			ps.Outline.Width = 3
		}
		ps.Outline.Offset = pxOr(getPx("outline-offset"), 0)
		if trimSpace(get("outline-offset")) == "inset" {
			// CSS UI 4 section 3.3: inset pulls the outline inside by its own
			// width, as the negative of the width does.
			ps.Outline.Offset = -ps.Outline.Width
		}
	}
	parseShapeStyle(ps, get)
	parseInitialLetter(ps, get)
	ps.TextOverflow = parseTextOverflow(get("text-overflow"))
	switch get("transform-box") {
	case "content-box":
		ps.TransformBox = AreaContent
	case "padding-box":
		ps.TransformBox = AreaPadding
	default:
		ps.TransformBox = AreaBorder
	}
	ps.Perspective = 0
	if l, ok := ParseLength(getPx("perspective")); ok && l.Kind == LengthPx && l.Px >= 0 {
		// CSS Transforms 2 section 13: a perspective below 1px is used as 1px.
		ps.Perspective = math.Max(l.Px, 1)
	}
	ps.PerspectiveOrigin = [2]Length{PercentLength(50), PercentLength(50)}
	var poBuf [4]string
	ps.PerspectiveOrigin[0], ps.PerspectiveOrigin[1] = parseOriginPair(appendSpaces(poBuf[:0], get("perspective-origin")), ps.PerspectiveOrigin[0], ps.PerspectiveOrigin[1])
	ps.BackfaceHidden = get("backface-visibility") == "hidden"
	ps.Preserve3D = get("transform-style") == "preserve-3d"
	ps.ClipMargin, ps.ClipMarginBox = 0, AreaPadding
	for _, w := range fieldsTop(getPx("overflow-clip-margin")) {
		switch w {
		case "content-box":
			ps.ClipMarginBox = AreaContent
		case "padding-box":
			ps.ClipMarginBox = AreaPadding
		case "border-box":
			ps.ClipMarginBox = AreaBorder
		default:
			if l, ok := ParseLength(w); ok && l.Kind == LengthPx {
				ps.ClipMargin = l.Px
			}
		}
	}
	d := &ps.Deco
	for _, w := range fieldsTop(get("text-decoration-line")) {
		switch w {
		case "underline":
			d.Lines |= DecoUnderline
		case "overline":
			d.Lines |= DecoOverline
		case "line-through":
			d.Lines |= DecoLineThrough
		}
	}
	if d.Lines != 0 {
		switch get("text-decoration-style") {
		case "double":
			d.Style = BorderDouble
		case "dotted":
			d.Style = BorderDotted
		case "dashed":
			d.Style = BorderDashed
		case "wavy":
			d.Wavy = true
			d.Style = BorderSolid
		default:
			d.Style = BorderSolid
		}
		d.Color = parseColor(get("text-decoration-color"))
		// Percentages, also inside calc(), are of the font size (CSS Text
		// Decoration 4 sections 2.3 and 3.3).
		d.FromFont = asciiLower(trimSpace(get("text-decoration-thickness"))) == "from-font"
		if t := get("text-decoration-thickness"); t != "" && t != "auto" && t != "from-font" {
			if v, ok := decoLength(getPx("text-decoration-thickness"), st.FontSize); ok {
				d.Thickness = v
			}
		}
		d.Offset = math.NaN()
		if o := get("text-underline-offset"); o != "" && o != "auto" {
			if v, ok := decoLength(getPx("text-underline-offset"), st.FontSize); ok {
				d.Offset = v
			}
		}
		d.Under = hasWord(get("text-underline-position"), "under")
		switch up := get("text-underline-position"); {
		case hasWord(up, "left"):
			d.UnderSide = 1
		case hasWord(up, "right"):
			d.UnderSide = 2
		}
		d.SkipInk = parseSkipInk(get("text-decoration-skip-ink"))
		parseDecoInset(d, getPx("text-decoration-inset"))
	}
	ps.Filter = parseFilterList(getPx("filter"), cur)
	ps.FilterRef = filterURLRef(get("filter"))
	ps.Backdrop = parseFilterList(getPx("backdrop-filter"), cur)
	if b, ok := ParseBlendMode(get("mix-blend-mode")); ok {
		ps.Blend = b
	}
	ps.Clip = parseClipPath(get("clip-path"))
	if ps.Clip == nil && (get("position") == "absolute" || get("position") == "fixed") {
		ps.Clip = parseClipProperty(get("clip"))
	}
	parseMasks(ps, get, cur)
	ps.BorderImage = parseBorderImage(get, cur)
	switch get("object-fit") {
	case "contain":
		ps.ObjectFit = ObjectFitContain
	case "cover":
		ps.ObjectFit = 2
	case "none":
		ps.ObjectFit = 3
	case "scale-down":
		ps.ObjectFit = 4
	}
	ps.ObjectPos[0], ps.ObjectPos[1] = BgPos{Pct: 50}, BgPos{Pct: 50}
	if op := get("object-position"); op != "" {
		ps.ObjectPos[0], ps.ObjectPos[1] = parsePosition(fieldsTop(op))
	}
	switch get("image-rendering") {
	case "pixelated", "crisp-edges", "-webkit-optimize-contrast":
		ps.Pixelated = true
	}
	if sc := fieldsTop(get("scrollbar-color")); len(sc) == 2 {
		a, ok1 := cssColor(sc[0], cur)
		b, ok2 := cssColor(sc[1], cur)
		if ok1 && ok2 {
			ps.ScrollbarColor, ps.ScrollbarColorSet = [2]Color{a, b}, true
		}
	}
	if h := trimSpace(get(hostScopeProperty)); h != "" {
		if v, err := strconv.ParseInt(h, 10, 32); err == nil {
			ps.HostScope, ps.HasHostScope = int32(v), true
		}
	}
}

// parseTextOverflow reads text-overflow: one or two of clip, ellipsis and a
// string; the last value is the line end's (CSS UI 4 section 6.2: a single
// value sets the end, two set start then end).
func parseTextOverflow(v string) string {
	v = trimSpace(v)
	out := ""
	for v != "" {
		switch {
		case v[0] == '"' || v[0] == '\'':
			str, n, ok := readCSSString(v)
			if !ok {
				return ""
			}
			out, v = collapseOverflowString(str), trimSpace(v[n:])
		case hasPrefix(v, "ellipsis"):
			out, v = "\u2026", trimSpace(v[len("ellipsis"):])
		case hasPrefix(v, "clip"):
			out, v = "", trimSpace(v[len("clip"):])
		default:
			return ""
		}
	}
	return out
}

// collapseOverflowString applies white space collapsing to a text-overflow or
// block-ellipsis string, as the string is processed like text (CSS Overflow 4,
// text-overflow <string>): a run of spaces, tabs and segment breaks becomes one
// space, and a segment break between wide East Asian characters is removed
// (CSS Text 3 section 4.1.2), so a line feed never draws as a control
// character.
func collapseOverflowString(s string) string {
	// ws reports a white space or segment break character; brk the ones that
	// are segment breaks (line feed, carriage return, next line, line and
	// paragraph separators).
	ws := func(r rune) bool {
		return r == ' ' || r >= '\t' && r <= '\r' || r == 0x85 || r == 0x2028 || r == 0x2029
	}
	brk := func(r rune) bool { return r == '\n' || r == '\r' || r == 0x85 || r == 0x2028 || r == 0x2029 }
	out := make([]byte, 0, len(s))
	for i := 0; i < len(s); {
		r, n := utf8.DecodeRuneInString(s[i:])
		if !ws(r) {
			out = append(out, s[i:i+n]...)
			i += n
			continue
		}
		breaks := false
		for i < len(s) {
			r, n := utf8.DecodeRuneInString(s[i:])
			if !ws(r) {
				break
			}
			breaks = breaks || brk(r)
			i += n
		}
		if breaks && segmentBreakRemoved(out, s[i:]) {
			continue
		}
		out = append(out, ' ')
	}
	return string(out)
}

// spaceSlashes puts spaces around the slashes outside parentheses and
// quotes, so "0 0/50% 100%" reads as position, slash, size.
func spaceSlashes(s string) string {
	var b []byte
	depth := 0
	var quote byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '(':
			depth++
		case c == ')':
			depth--
		case c == '/' && depth == 0:
			if b == nil {
				b = append(b, s[:i]...)
			}
			b = append(b, " / "...)
			continue
		}
		if b != nil {
			b = append(b, c)
		}
	}
	if b == nil {
		return s
	}
	return string(b)
}

// parseClipProperty reads the clip property (CSS Masking 1 section 5.1, CSS 2.2
// section 11.1.2) as the polygon of its rectangle: the four offsets are from
// the top left of the border box, and auto stands for the box's own edge. It
// is nil for auto and for anything that is not rect(). The caller applies it
// only to absolutely positioned boxes, the only ones clip affects.
func parseClipProperty(v string) *ClipShape {
	v = trimSpace(v)
	if !hasPrefix(v, "rect(") || v[len(v)-1] != ')' {
		return nil
	}
	args := paintSplit(v[5:len(v)-1], ',')
	if len(args) == 1 {
		args = fieldsTop(args[0])
	}
	if len(args) != 4 {
		return nil
	}
	var l [4]Length
	for i, a := range args {
		a = trimSpace(a)
		if a == "auto" {
			if i == 1 || i == 2 {
				l[i] = PercentLength(100)
			}
			continue
		}
		x, ok := ParseLength(a)
		if !ok || x.Kind != LengthPx {
			return nil
		}
		l[i] = x
	}
	top, right, bottom, left := l[0], l[1], l[2], l[3]
	if right.Kind == LengthPx && left.Kind == LengthPx && right.Px <= left.Px || bottom.Kind == LengthPx && top.Kind == LengthPx && bottom.Px <= top.Px {
		// CSS Masking 1 section 5.2: an edge before its opposite leaves
		// nothing visible.
		return &ClipShape{Kind: ClipShapePolygon, Box: AreaBorder, Pts: []Length{{}, {}, {}, {}, {}, {}, {}, {}}}
	}
	return &ClipShape{Kind: ClipShapePolygon, Box: AreaBorder, Pts: []Length{left, top, right, top, right, bottom, left, bottom}}
}

// parseSkipInk reads text-decoration-skip-ink; anything else is auto.
func parseSkipInk(v string) SkipInk {
	switch asciiLower(trimSpace(v)) {
	case "none":
		return SkipInkNone
	case "all":
		return SkipInkAll
	}
	return SkipInkAuto
}

// infiniteLength reports whether a calc() word evaluates to an infinite
// length, and the finite stand-in used for it.
func infiniteLength(w string) (float64, bool) {
	if !hasPrefix(asciiLower(w), "calc(") {
		return 0, false
	}
	v, ok := evalMath(w, unitCtx{})
	if !ok || v.dim != dimLength || !math.IsInf(v.v, 0) {
		return 0, false
	}
	if v.v < 0 {
		return -1e9, true
	}
	return 1e9, true
}

// maxCrossFadeImages bounds the images of one cross-fade().
const maxCrossFadeImages = 16

// parseCrossFade reads the arguments of a cross-fade(): images, each with an
// optional percentage, which may come before or after it. A colour stands for
// a solid image. Images without a percentage share what the others leave of
// 100%; shares that add up to more than 100% are scaled down to fit (CSS
// Images 4 section 2.6.1).
func parseCrossFade(args string, cur Color, dpr float64) BgImage {
	parts := paintSplit(args, ',')
	if len(parts) == 0 || len(parts) > maxCrossFadeImages {
		return BgImage{}
	}
	cf := &CrossFade{}
	var sum float64
	unset := 0
	for _, p := range parts {
		w := -1.0
		var rest []string
		for _, f := range fieldsTop(p) {
			if n := len(f); n > 1 && f[n-1] == '%' && w < 0 {
				v, ok := parseNum(f[:n-1])
				if !ok || v < 0 || v > 100 {
					return BgImage{}
				}
				w = v / 100
				continue
			}
			rest = append(rest, f)
		}
		txt := strings.Join(rest, " ")
		im := parseImageValueDPR(txt, cur, dpr)
		if im.IsNone() {
			c, ok := cssColor(txt, cur)
			if !ok {
				return BgImage{}
			}
			im = BgImage{Gradient: &GradientSpec{Kind: PaintLinear, Angle: math.Pi, Stops: []StopSpec{{Color: c}, {Color: c}}}}
		}
		if w < 0 {
			unset++
		} else {
			sum += w
		}
		cf.Images = append(cf.Images, im)
		cf.Weights = append(cf.Weights, w)
	}
	share := 0.0
	if unset > 0 && sum < 1 {
		share = (1 - sum) / float64(unset)
	}
	sum = 0
	for i, w := range cf.Weights {
		if w < 0 {
			w = share
		}
		cf.Weights[i] = w
		sum += w
	}
	if sum > 1 {
		for i := range cf.Weights {
			cf.Weights[i] /= sum
		}
	}
	return BgImage{Fade: cf}
}

// decoLength reads a length, a percentage or a calc() of both, resolving a
// percentage against basis.
func decoLength(s string, basis float64) (float64, bool) {
	if v, ok := parsePxCalc(s); ok {
		return v, true
	}
	if l, ok := ParseLength(trimSpace(s)); ok && l.IsLengthPercentage() {
		return l.Resolve(basis), true
	}
	return 0, false
}

// decoWithInset returns d with text-decoration-inset read from v.
func decoWithInset(d DecorationSpec, v string) DecorationSpec {
	d.InsetAuto, d.InsetStart, d.InsetEnd, d.InsetStartPct, d.InsetEndPct = false, 0, 0, 0, 0
	parseDecoInset(&d, v)
	return d
}

// parseDecoInset reads text-decoration-inset: one or two lengths or
// percentages (the second defaults to the first), or auto. A value it cannot
// read leaves the initial zero.
func parseDecoInset(d *DecorationSpec, v string) {
	w := fieldsTop(trimSpace(v))
	if len(w) == 1 && asciiLower(w[0]) == "auto" {
		d.InsetAuto = true
		return
	}
	if len(w) == 0 || len(w) > 2 {
		return
	}
	var px, pct [2]float64
	for i, t := range w {
		if n := len(t); n > 1 && t[n-1] == '%' {
			f, err := strconv.ParseFloat(t[:n-1], 64)
			if err != nil {
				return
			}
			pct[i] = f
		} else if f, ok := parsePx(t); ok {
			px[i] = f
		} else if l, ok := ParseLength(t); ok && l.IsLengthPercentage() {
			// A calc() or math function is linear in the percentage basis, so
			// its value at 0 and at 100 give the px and percentage parts.
			px[i] = l.Resolve(0)
			pct[i] = l.Resolve(100) - px[i]
		} else {
			return
		}
	}
	if len(w) == 1 {
		px[1], pct[1] = px[0], pct[0]
	}
	d.InsetStart, d.InsetEnd, d.InsetStartPct, d.InsetEndPct = px[0], px[1], pct[0], pct[1]
}
