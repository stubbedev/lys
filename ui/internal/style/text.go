package style

import (
	"cmp"
	"fmt"
	"maps"
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/stubbedev/lys/lib/fileuri"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/anim"
)

// Computed is one longhand of a computed style as CSS spells it.
type Computed struct{ Name, Value string }

// Listing is the longhands of set as v holds them, by name.
func (v *Values) Listing(set PropSet) []Computed {
	out := make([]Computed, 0, set.Len())
	set.Each(func(p Prop) { out = append(out, Computed{Name: p.Name(), Value: v.Text(p)}) })
	slices.SortFunc(out, func(a, b Computed) int { return cmp.Compare(a.Name, b.Name) })
	return out
}

// coverNames names each set of longhands a property covers, a shorthand
// too; of two properties covering the same, the first by name.
var coverNames = sync.OnceValue(func() map[PropSet]string {
	names := make(map[PropSet]string, len(propTable))
	for _, name := range slices.Sorted(maps.Keys(propTable)) {
		if _, alias := propAliases[name]; alias {
			continue
		}
		covers := propTable[name].covers
		if _, taken := names[covers]; !taken {
			names[covers] = name
		}
	}
	return names
})

// Name is the longhand's CSS property name.
func (p Prop) Name() string { return coverNames()[setOf(p)] }

// Text is longhand p's computed value as CSS: parsing it computes to the
// same value again.
func (v *Values) Text(p Prop) string {
	if write, ok := longhandTexts[p]; ok {
		return write(v)
	}
	kept := longhands[p].keep(nil, v)
	if names := keywords[p]; names != nil {
		return keywordText(reflect.ValueOf(kept).Elem(), names)
	}
	return valueText(kept)
}

// keywordText is the keyword k is the index of in names.
func keywordText(k reflect.Value, names []string) string {
	switch {
	case k.Kind() != reflect.Bool:
		return names[k.Uint()]
	case k.Bool():
		return names[1]
	}
	return names[0]
}

// valueText is a value whose type alone says how CSS spells it.
func valueText(kept any) string {
	switch x := kept.(type) {
	case *render.Color:
		return colorText(*x)
	case *int:
		return pxText(float64(*x))
	case *float64:
		return pxText(*x)
	case *string:
		return cmp.Or(*x, "none")
	case *Sizing:
		return x.text("auto")
	case *Length:
		return x.text()
	case *BoxAlign:
		return x.text()
	case *Shadows:
		return x.text()
	case *Xform:
		return x.text()
	case *render.Filters:
		return filtersText(x)
	case *ImageSource:
		return x.text()
	case *LayerSize:
		return x.text()
	case *[2]AxisPos:
		return positionText(*x)
	case *LayerRepeat:
		return x.text()
	case *[4]BorderImageLen:
		return joined(x[:], " ", BorderImageLen.text)
	case *[]ImageSource:
		return joined(*x, ", ", ImageSource.text)
	case *[]LayerSize:
		return joined(*x, ", ", LayerSize.text)
	case *[][2]AxisPos:
		return joined(*x, ", ", positionText)
	case *[]LayerRepeat:
		return joined(*x, ", ", LayerRepeat.text)
	case *[]LayerBox:
		return joined(*x, ", ", func(b LayerBox) string { return nameOf(boxNames, b) })
	case *[]LayerAttachment:
		return joined(*x, ", ", func(a LayerAttachment) string { return nameOf(attachNames, a) })
	case *[]TransitionTarget:
		return joined(*x, ", ", TransitionTarget.text)
	case *[]float64:
		return joined(*x, ", ", func(s float64) string { return numText(s) + "s" })
	case *[]Timing:
		return joined(*x, ", ", Timing.text)
	case *[]string:
		return joined(*x, ", ", func(s string) string { return cmp.Or(s, "none") })
	case *render.BlendMode:
		return x.String()
	case *render.ImageScale:
		return nameOf(objectFitNames, *x)
	case *render.DecorationLine:
		return flagsText(*x, decorationLines, "none")
	case *FontVariantNumeric:
		return flagsText(*x, numericWords, "normal")
	case *FontVariantEastAsian:
		return flagsText(*x, eastAsianWords, "normal")
	case *FontVariantLigatures:
		return flagsText(*x, ligatureWords, "normal")
	case *CursorSpec:
		return x.text()
	case *ClipShape:
		return x.text()
	case *SnapType:
		return x.text()
	case *SnapAlign:
		return snapEdgeNames[x.Block] + " " + snapEdgeNames[x.Inline]
	case **TrackList:
		return (*x).text()
	case **GridAreas:
		return (*x).text()
	case **AutoTracks:
		return (*x).text()
	case *GridAutoFlow:
		return x.text()
	case *GridLine:
		return x.text()
	}
	panic(fmt.Sprintf("style: no text for a computed %T", kept))
}

// longhandTexts are the longhands whose value reads by its property
// rather than by its type.
var longhandTexts = map[Prop]func(*Values) string{
	PropMaxWidth:        func(v *Values) string { return v.Layout.MaxWidth.text("none") },
	PropMaxHeight:       func(v *Values) string { return v.Layout.MaxHeight.text("none") },
	PropMarginTop:       marginText(0),
	PropMarginRight:     marginText(1),
	PropMarginBottom:    marginText(2),
	PropMarginLeft:      marginText(3),
	PropOpacity:         func(v *Values) string { return numText(v.Opacity) },
	PropFlexGrow:        func(v *Values) string { return numText(v.Layout.FlexGrow) },
	PropFlexShrink:      func(v *Values) string { return numText(v.Layout.FlexShrink) },
	PropAspectRatio:     func(v *Values) string { return zeroAs("auto", v.Layout.AspectRatio, numText) },
	PropFontWeight:      func(v *Values) string { return strconv.Itoa(v.FontWeight) },
	PropZIndex:          func(v *Values) string { return strconv.Itoa(v.Layout.ZIndex) },
	PropOrder:           func(v *Values) string { return strconv.Itoa(v.Layout.Order) },
	PropLineClamp:       func(v *Values) string { return zeroAs("none", v.LineClamp, strconv.Itoa) },
	PropPerspective:     func(v *Values) string { return zeroAs("none", v.Perspective, pxText) },
	PropFilter:          func(v *Values) string { return filtersText(&v.Filter) },
	PropLineHeight:      (*Values).lineHeightText,
	PropFontFamily:      func(v *Values) string { return strconv.Quote(v.FontFamily) },
	PropFontFeatures:    func(v *Values) string { return tagsText(v.Features) },
	PropFontVariations:  func(v *Values) string { return tagsText(v.Variations) },
	PropFontSynthesis:   func(v *Values) string { return flagsText(v.Synthesis, synthesisWords, "none") },
	PropVerticalAlign:   (*Values).verticalAlignText,
	PropTransformOrigin: (*Values).transformOriginText,
	PropBorderSpacing: func(v *Values) string {
		return pxText(float64(v.BorderSpacingH)) + " " + pxText(float64(v.BorderSpacingV))
	},
	PropBorderImageSlice: (*Values).borderImageSliceText,
	PropOutlineColor:     func(v *Values) string { return colorOr("auto", v.OutlineAuto, v.OutlineColor) },
	PropAccentColor:      func(v *Values) string { return colorOr("auto", v.AccentAuto, v.AccentColor) },
	PropCaretColor:       func(v *Values) string { return colorOr("auto", v.CaretColor == 0, v.CaretColor) },
	PropScrollbarColor:   (*Values).scrollbarColorText,
	PropScrollbarGutter:  (*Values).scrollbarGutterText,
	PropIconSource: func(v *Values) string {
		return zeroAs("none", v.IconSource, func(name string) string { return "-gtk-icontheme(" + strconv.Quote(name) + ")" })
	},
	PropIconPalette:        func(v *Values) string { return "success " + colorText(v.PaletteTint) },
	PropTouchAction:        (*Values).touchActionText,
	PropTransitionBehavior: func(v *Values) string { return flagListText(v.Transition.Discrete, "normal", "allow-discrete") },
	PropAnimationPlayState: func(v *Values) string { return flagListText(v.Anim.Running, "paused", "running") },
	PropAnimIteration: func(v *Values) string {
		return joined(v.Anim.Iterations, ", ", func(n float64) string {
			if math.IsInf(n, 1) {
				return "infinite"
			}
			return numText(n)
		})
	},
	PropAnimDirection:   func(v *Values) string { return namesText(v.Anim.Directions, animDirections) },
	PropAnimFill:        func(v *Values) string { return namesText(v.Anim.Fills, animFills) },
	PropAnimComposition: func(v *Values) string { return namesText(v.Anim.Compositions, animCompositions) },
}

// marginText is side i's margin, auto or a length.
func marginText(i int) func(*Values) string {
	return func(v *Values) string {
		if v.MarginAuto[i] {
			return "auto"
		}
		return pxText(float64(v.Margin.At(i)))
	}
}

func (v *Values) lineHeightText() string {
	if v.LineHeightFactor != 0 {
		return numText(v.LineHeightFactor)
	}
	return zeroAs("normal", v.LineHeight, pxText)
}

func (v *Values) verticalAlignText() string {
	switch {
	case v.VerticalAlign != VerticalAlignLength:
		return verticalAlignNames[v.VerticalAlign]
	case v.VerticalAlignPct:
		return percentText(v.VerticalAlignPx)
	}
	return pxText(v.VerticalAlignPx)
}

func (v *Values) transformOriginText() string {
	axis := func(i int) string { return AxisPos{Frac: v.OriginFrac[i], Px: v.OriginPx[i]}.text() }
	return axis(0) + " " + axis(1)
}

func (v *Values) borderImageSliceText() string {
	s := joined(v.BorderImage.Slice[:], " ", func(n NumVal) string {
		if n.Pct {
			return n.text()
		}
		return numText(n.V)
	})
	if v.BorderImage.Fill {
		s += " fill"
	}
	return s
}

func (v *Values) scrollbarColorText() string {
	if v.BarColorAuto {
		return "auto"
	}
	return colorText(v.BarThumb) + " " + colorText(v.BarTrack)
}

func (v *Values) scrollbarGutterText() string {
	switch {
	case v.BarGutter&GutterStable == 0:
		return "auto"
	case v.BarGutter&GutterBothEdges != 0:
		return "stable both-edges"
	}
	return "stable"
}

func (v *Values) touchActionText() string {
	switch v.TouchAction {
	case TouchAuto:
		return "auto"
	case TouchPanX:
		return "pan-x"
	case TouchPanY:
		return "pan-y"
	}
	return "none"
}

// joined writes a list, one entry through text; an empty one is none.
func joined[T any](l []T, sep string, text func(T) string) string {
	if len(l) == 0 {
		return "none"
	}
	parts := make([]string, len(l))
	for i, x := range l {
		parts[i] = text(x)
	}
	return strings.Join(parts, sep)
}

// zeroAs writes x through text, the zero value as the keyword it stands
// for.
func zeroAs[T comparable](keyword string, x T, text func(T) string) string {
	var zero T
	if x == zero {
		return keyword
	}
	return text(x)
}

func colorOr(keyword string, is bool, c render.Color) string {
	if is {
		return keyword
	}
	return colorText(c)
}

// nameOf is the name k has in names, the first by spelling of several.
func nameOf[K comparable](names map[string]K, k K) string {
	for _, name := range slices.Sorted(maps.Keys(names)) {
		if names[name] == k {
			return name
		}
	}
	panic(fmt.Sprintf("style: no keyword for the computed value %v", k))
}

func namesText[K comparable](l []K, names map[string]K) string {
	return joined(l, ", ", func(k K) string { return nameOf(names, k) })
}

func flagListText(l []bool, off, on string) string {
	return joined(l, ", ", func(b bool) string {
		if b {
			return on
		}
		return off
	})
}

// flagsText writes a flag set as its words, none meaning the empty set.
func flagsText[F ~uint8 | ~uint16](flags F, words map[string]F, none string) string {
	var parts []string
	for _, word := range slices.Sorted(maps.Keys(words)) {
		if words[word]&flags != 0 {
			parts = append(parts, word)
		}
	}
	if parts == nil {
		return none
	}
	return strings.Join(parts, " ")
}

// textPlaces is how many decimals a number is written with.
const textPlaces = 4

func numText(x float64) string {
	scale := math.Pow10(textPlaces)
	return strconv.FormatFloat(math.Round(x*scale)/scale, 'f', -1, 64)
}

func pxText(x float64) string { return numText(x) + "px" }

func degText(x float64) string { return numText(x) + "deg" }

// percentText writes a fraction as a percentage.
func percentText(frac float64) string { return numText(frac*100) + "%" }

func colorText(c render.Color) string {
	s := c.Straight()
	if s[3] == math.MaxUint8 {
		return fmt.Sprintf("#%02x%02x%02x", s[0], s[1], s[2])
	}
	return fmt.Sprintf("#%02x%02x%02x%02x", s[0], s[1], s[2], s[3])
}

func (n NumVal) text() string {
	if n.Pct {
		return numText(n.V) + "%"
	}
	return pxText(n.V)
}

// sumText writes a length beside a percentage, the pixels alone when
// there is none.
func sumText(px, pct float64) string {
	switch {
	case pct == 0:
		return pxText(px)
	case px == 0:
		return numText(pct) + "%"
	}
	return "calc(" + numText(pct) + "% + " + pxText(px) + ")"
}

func (l Length) text() string { return sumText(float64(l.Px), l.Pct) }

func (a AxisPos) text() string { return sumText(a.Px, a.Frac*100) }

// positionText writes a position: a point and, when an axis mixes a
// fraction with pixels, the edges they are offsets from.
func positionText(p [2]AxisPos) string {
	mixed := func(a AxisPos) bool { return a.Frac != 0 && a.Px != 0 }
	if !mixed(p[0]) && !mixed(p[1]) {
		return p[0].text() + " " + p[1].text()
	}
	edge := func(a AxisPos, near, far string) string {
		if mixed(a) {
			return far + " " + pxText(-a.Px)
		}
		return near + " " + a.text()
	}
	return edge(p[0], "left", "right") + " " + edge(p[1], "top", "bottom")
}

func (s Sizing) text(auto string) string {
	switch s.Kind {
	case SizingAuto:
		return auto
	case SizingLength:
		return s.Len.text()
	case SizingMinContent:
		return "min-content"
	case SizingMaxContent:
		return "max-content"
	case SizingContent:
		return "content"
	}
	if s.Len == (Length{Pct: 100}) {
		return "fit-content"
	}
	return "fit-content(" + s.Len.text() + ")"
}

func (a BoxAlign) text() string {
	switch {
	case a.Kind == BoxLastBaseline:
		return "last baseline"
	case a.Safe:
		return "safe " + nameOf(alignNames, a.Kind)
	}
	return nameOf(alignNames, a.Kind)
}

func (s *Shadows) text() string {
	return joined(s.List(), ", ", func(sh Shadow) string {
		text := joined([]int{sh.X, sh.Y, sh.Blur}, " ", func(n int) string { return pxText(float64(n)) })
		if sh.Spread != 0 {
			text += " " + pxText(float64(sh.Spread))
		}
		text += " " + colorText(sh.Color)
		if sh.Inset {
			text += " inset"
		}
		return text
	})
}

func (x *Xform) text() string { return joined(x.Parts, " ", XformPart.text) }

func (p XformPart) text() string {
	switch p.Op {
	case XformRotate:
		return "rotate(" + degText(p.N[0]) + ")"
	case XformScale:
		return "scale(" + joined(p.N[:2], ", ", numText) + ")"
	case XformTranslate:
		return "translate(" + joined(p.N[:2], ", ", pxText) + ")"
	case XformSkew:
		return "skew(" + joined(p.N[:2], ", ", degText) + ")"
	case XformPerspective:
		return "perspective(" + pxText(p.N[0]) + ")"
	case XformRotateX:
		return "rotateX(" + degText(p.N[0]) + ")"
	case XformRotateY:
		return "rotateY(" + degText(p.N[0]) + ")"
	case XformTranslateZ:
		return "translateZ(" + pxText(p.N[0]) + ")"
	}
	return "matrix(" + joined(p.N[:], ", ", numText) + ")"
}

func filtersText(f *render.Filters) string { return joined(f.Ops[:f.N], " ", filterText) }

func filterText(op render.FilterOp) string {
	switch op.Kind {
	case render.FilterBlur:
		return "blur(" + pxText(op.Amount) + ")"
	case render.FilterHueRotate:
		return "hue-rotate(" + degText(op.Amount) + ")"
	case render.FilterRefract:
		return "-lys-refract(" + pxText(op.Bezel) + " " + pxText(op.Amount) + ")"
	case render.FilterDropShadow:
		return "drop-shadow(" + joined([]float64{op.Shadow.DX, op.Shadow.DY, op.Shadow.Blur}, " ", pxText) +
			" " + colorText(op.Shadow.Color) + ")"
	}
	return nameOf(amountFilters, op.Kind) + "(" + numText(op.Amount) + ")"
}

func (s ImageSource) text() string {
	switch {
	case s.Gradient != nil:
		return s.Gradient.text()
	case s.URL != "":
		return "url(" + strconv.Quote(fileuri.FromPath(s.URL)) + ")"
	case s.Grain != 0:
		return "-lys-grain(" + numText(s.Grain) + ")"
	}
	return "none"
}

func (g *Gradient) text() string {
	args := make([]string, 0, g.N+1)
	at := "at " + percentText(g.CenterX) + " " + percentText(g.CenterY)
	switch g.Kind {
	case render.GradientLinear:
		args = append(args, degText(g.Angle))
	case render.GradientConic:
		args = append(args, "from "+degText(g.Angle)+" "+at)
	case render.GradientRadial:
		shape := "ellipse "
		if g.Circle {
			shape = "circle "
		}
		switch {
		case g.Size != render.RadiusExplicit:
			shape += nameOf(radialSizeNames, g.Size)
		case g.Circle:
			shape += pxText(g.RadiusX)
		default:
			shape += pxText(g.RadiusX) + " " + pxText(g.RadiusY)
		}
		args = append(args, shape+" "+at)
	}
	for _, s := range g.Stops[:g.N] {
		args = append(args, s.text())
	}
	return nameOf(gradientFuncs, gradientFunc{g.Kind, g.Repeat}) + "(" + strings.Join(args, ", ") + ")"
}

func (s GradientStop) text() string {
	at := percentText(s.Pos)
	if s.Px != 0 {
		at = sumText(s.Px, s.Pos*100)
	}
	switch {
	case s.Hint:
		return at
	case !s.At:
		return colorText(s.Color)
	}
	return colorText(s.Color) + " " + at
}

func (s LayerSize) text() string {
	switch s.Kind {
	case SizeCover:
		return "cover"
	case SizeContain:
		return "contain"
	case SizeExplicit:
		return s.W.text() + " " + s.H.text()
	}
	return "auto"
}

func (l LayerLength) text() string {
	if l.Auto {
		return "auto"
	}
	return l.Len.text()
}

func (r LayerRepeat) text() string {
	return joined(r[:], " ", func(k TileKind) string {
		if k == TileStretch {
			return "stretch"
		}
		return nameOf(repeatNames, k)
	})
}

func (l BorderImageLen) text() string {
	switch l.Kind {
	case ImageLenAuto:
		return "auto"
	case ImageLenLength:
		return pxText(l.V)
	case ImageLenPercent:
		return numText(l.V) + "%"
	}
	return numText(l.V)
}

// unknownTarget is a transition-property entry the engine has no
// property for: its name is not kept.
const unknownTarget = "unknown"

func (t TransitionTarget) text() string {
	if t.All {
		return "all"
	}
	return cmp.Or(coverNames()[t.Props], unknownTarget)
}

func (tm Timing) text() string {
	for _, name := range slices.Sorted(maps.Keys(timingKeywords)) {
		if timingKeywords[name] == tm {
			return name
		}
	}
	switch {
	case tm.Zeta > 0:
		return "-lys-spring(" + numText(anim.SpringBounce(tm.Zeta)) + ")"
	case tm.LinN > 0:
		return "linear(" + joined(tm.Lin[:tm.LinN], ", ", func(pt anim.LinearPt) string {
			return numText(pt.Value) + " " + percentText(pt.Pos)
		}) + ")"
	case tm.Steps > 0:
		return "steps(" + strconv.Itoa(tm.Steps) + ", " + jumpNames[tm.StepPos] + ")"
	}
	controls := tm.Bezier.Controls()
	return "cubic-bezier(" + joined(controls[:], ", ", numText) + ")"
}

func (c CursorSpec) text() string {
	name := cmp.Or(c.Name, "auto")
	if c.URL == "" {
		return name
	}
	return fmt.Sprintf("url(%q) %d %d, %s", fileuri.FromPath(c.URL), c.HotX, c.HotY, name)
}

func (c ClipShape) text() string {
	at := " at " + c.CenterX.text() + " " + c.CenterY.text() + ")"
	switch c.Kind {
	case ClipInset:
		return "inset(" + joined(c.Inset[:], " ", NumVal.text) + " round " + pxText(float64(c.InsetRad[0])) + ")"
	case ClipCircle:
		return "circle(" + c.Rad.text() + at
	case ClipEllipse:
		return "ellipse(" + c.RadX.text() + " " + c.RadY.text() + at
	case ClipPolygon:
		points := make([]string, 0, len(c.Poly)/2)
		for xy := range slices.Chunk(c.Poly, 2) {
			points = append(points, xy[0].text()+" "+xy[1].text())
		}
		return "polygon(" + strings.Join(points, ", ") + ")"
	case ClipPathData:
		return "path(" + strconv.Quote(c.Path) + ")"
	}
	return "none"
}

func (t SnapType) text() string {
	axis := ""
	switch {
	case t.Axis == SnapAxisNone:
		return "none"
	case t.Horizontal() && t.Vertical():
		axis = "both"
	case t.Horizontal():
		axis = "x"
	default:
		axis = "y"
	}
	if t.Mandatory {
		return axis + " mandatory"
	}
	return axis + " proximity"
}

func (b TrackBreadth) text() string {
	switch b.Kind {
	case TrackLength:
		return b.Len.text()
	case TrackFr:
		return numText(b.Fr) + "fr"
	case TrackMinContent:
		return "min-content"
	case TrackMaxContent:
		return "max-content"
	case TrackFitContent:
		return "fit-content(" + b.Len.text() + ")"
	}
	return "auto"
}

func (t TrackSize) text() string {
	switch {
	case t.Min == t.Max, t.Min.Kind == TrackAuto && (t.Max.Kind == TrackFr || t.Max.Kind == TrackFitContent):
		return t.Max.text()
	}
	return "minmax(" + t.Min.text() + ", " + t.Max.text() + ")"
}

func (r TrackRun) text() string {
	var parts []string
	for i, names := range r.Names {
		if len(names) > 0 {
			parts = append(parts, "["+strings.Join(names, " ")+"]")
		}
		if i < len(r.Sizes) {
			parts = append(parts, r.Sizes[i].text())
		}
	}
	return strings.Join(parts, " ")
}

func (t *TrackList) text() string {
	switch {
	case t == nil:
		return "none"
	case t.Subgrid:
		return "subgrid"
	case t.Repeat == RepeatNone:
		return t.Head.text()
	}
	count := "auto-fill"
	if t.Repeat == RepeatFit {
		count = "auto-fit"
	}
	return strings.TrimSpace(t.Head.text() + " repeat(" + count + ", " + t.Auto.text() + ") " + t.Tail.text())
}

func (g *GridAreas) text() string {
	if g == nil {
		return "none"
	}
	rows := make([]string, g.Rows)
	for r := range rows {
		cells := make([]string, g.Columns)
		for c := range cells {
			cells[c] = "."
			for _, a := range g.Areas {
				if a.Row.Start <= r && r < a.Row.End && a.Column.Start <= c && c < a.Column.End {
					cells[c] = a.Name
				}
			}
		}
		rows[r] = strconv.Quote(strings.Join(cells, " "))
	}
	return strings.Join(rows, " ")
}

func (a *AutoTracks) text() string {
	if a == nil {
		return "auto"
	}
	return joined(a.Sizes, " ", TrackSize.text)
}

func (f GridAutoFlow) text() string {
	axis := "row"
	if f.Column {
		axis = "column"
	}
	if f.Dense {
		return axis + " dense"
	}
	return axis
}

func (l GridLine) text() string {
	switch l.Kind {
	case GridLineIdent:
		return l.Name
	case GridLineNumber:
		return strings.TrimSpace(strconv.Itoa(l.N) + " " + l.Name)
	case GridLineSpan:
		return strings.TrimSpace("span " + strconv.Itoa(l.N) + " " + l.Name)
	}
	return "auto"
}

// tagsText writes a canonical `tag=value;...` list as CSS does.
func tagsText(list string) string {
	if list == "" {
		return "normal"
	}
	return joined(strings.Split(list, ";"), ", ", func(entry string) string {
		tag, value, _ := strings.Cut(entry, "=")
		return strconv.Quote(tag) + " " + value
	})
}
