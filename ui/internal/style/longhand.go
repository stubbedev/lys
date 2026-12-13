package style

import (
	"fmt"
	"reflect"

	"github.com/stubbedev/lys/lib/render"
)

// longhand is where one longhand's computed value lives in Values:
// copy moves it from one Values to another, keep stores it alone in a
// parse's arena, and load writes a kept value back.
type longhand interface {
	copy(dst, src *Values)
	keep(k *keeps, src *Values) any
	load(dst *Values, kept any)
}

// field is a longhand held in one field of Values.
type field[T any] func(*Values) *T

// at is the longhand held in the field f points at.
func at[T any](f func(*Values) *T) longhand { return field[T](f) }

func (f field[T]) copy(dst, src *Values) { *f(dst) = *f(src) }

func (f field[T]) keep(k *keeps, src *Values) any {
	x := keepIn[T](k)
	*x = *f(src)
	return x
}

func (f field[T]) load(dst *Values, kept any) {
	x, _ := kept.(*T)
	*f(dst) = *x
}

// fieldOf is the field longhand p is held in, a T.
func fieldOf[T any](p Prop) field[T] { return fieldIn[T](longhands[p], p) }

// partOf is part i of the pair of fields longhand p is held in, a T.
func partOf[T any](p Prop, i int) field[T] {
	pr, ok := longhands[p].(pair)
	if !ok {
		panic(fmt.Sprintf("style: longhand %d is not held in a pair of fields", p))
	}
	return fieldIn[T](pr[i], p)
}

func fieldIn[T any](l longhand, p Prop) field[T] {
	f, ok := l.(field[T])
	if !ok {
		panic(fmt.Sprintf("style: longhand %d is not held in a %s field", p, reflect.TypeFor[T]()))
	}
	return f
}

// pair is a longhand held in two parts of Values.
type pair [2]longhand

// both is the longhand held in a and b together.
func both(a, b longhand) longhand { return pair{a, b} }

func (p pair) copy(dst, src *Values) {
	p[0].copy(dst, src)
	p[1].copy(dst, src)
}

func (p pair) keep(k *keeps, src *Values) any {
	x := keepIn[[2]any](k)
	*x = [2]any{p[0].keep(k, src), p[1].keep(k, src)}
	return x
}

func (p pair) load(dst *Values, kept any) {
	x, _ := kept.(*[2]any)
	p[0].load(dst, x[0])
	p[1].load(dst, x[1])
}

// keeps holds the longhand values a parse keeps, one slab per field
// type, and each declaration's list of them. A nil keeps keeps each
// value in an allocation of its own, for a value kept outside a parse.
type keeps struct {
	slabs map[reflect.Type]any
	lists stack[any]
}

// keepIn is room for one kept T: in k's slab, or alone when k is nil.
func keepIn[T any](k *keeps) *T {
	if k == nil {
		return new(T)
	}
	return slabOf[T](k).new()
}

// slabOf is k's slab of T values.
func slabOf[T any](k *keeps) *slab[T] {
	t := reflect.TypeFor[T]()
	if s, ok := k.slabs[t].(*slab[T]); ok {
		return s
	}
	if k.slabs == nil {
		k.slabs = make(map[reflect.Type]any)
	}
	s := new(slab[T])
	k.slabs[t] = s
	return s
}

// keepCovered keeps the longhands of covers from src, in Prop order.
func (k *keeps) keepCovered(covers PropSet, src *Values) []any {
	mark := k.lists.mark()
	covers.Each(func(p Prop) { k.lists.push(longhands[p].keep(k, src)) })
	return k.lists.take(mark)
}

// keepAlone keeps the longhands of covers from src, in Prop order, each
// in an allocation of its own.
func keepAlone(covers PropSet, src *Values) []any {
	out := make([]any, 0, covers.Len())
	covers.Each(func(p Prop) { out = append(out, longhands[p].keep(nil, src)) })
	return out
}

// copyProp copies longhand p's computed value from src to dst.
func copyProp(dst, src *Values, p Prop) { longhands[p].copy(dst, src) }

// longhands are the longhands' places in Values, by Prop.
var longhands = [numProps]longhand{
	PropColor:                   at(func(v *Values) *render.Color { return &v.Color }),
	PropBackgroundColor:         at(func(v *Values) *render.Color { return &v.Background }),
	PropBackgroundImage:         at(func(v *Values) *[]ImageSource { return &v.Bg.Images }),
	PropBackgroundSize:          at(func(v *Values) *[]LayerSize { return &v.Bg.Sizes }),
	PropBackgroundPosition:      at(func(v *Values) *[][2]AxisPos { return &v.Bg.Positions }),
	PropBackgroundRepeat:        at(func(v *Values) *[]LayerRepeat { return &v.Bg.Repeats }),
	PropBackgroundClip:          at(func(v *Values) *[]LayerBox { return &v.Bg.Clips }),
	PropBackgroundOrigin:        at(func(v *Values) *[]LayerBox { return &v.Bg.Origins }),
	PropBackgroundAttachment:    at(func(v *Values) *[]LayerAttachment { return &v.Bg.Attachments }),
	PropBorderImageSource:       at(func(v *Values) *ImageSource { return &v.BorderImage.Source }),
	PropBorderImageSlice:        both(at(func(v *Values) *[4]NumVal { return &v.BorderImage.Slice }), at(func(v *Values) *bool { return &v.BorderImage.Fill })),
	PropBorderImageWidth:        at(func(v *Values) *[4]BorderImageLen { return &v.BorderImage.Width }),
	PropBorderImageOutset:       at(func(v *Values) *[4]BorderImageLen { return &v.BorderImage.Outset }),
	PropBorderImageRepeat:       at(func(v *Values) *LayerRepeat { return &v.BorderImage.Repeat }),
	PropOpacity:                 at(func(v *Values) *float64 { return &v.Opacity }),
	PropContainerType:           at(func(v *Values) *ContainerType { return &v.ContainerType }),
	PropContainerName:           at(func(v *Values) *string { return &v.ContainerNames }),
	PropFilter:                  both(at(func(v *Values) *float64 { return &v.Brightness }), at(func(v *Values) *render.Filters { return &v.Filter })),
	PropPaddingTop:              at(func(v *Values) *int { return &v.Padding.Top }),
	PropPaddingRight:            at(func(v *Values) *int { return &v.Padding.Right }),
	PropPaddingBottom:           at(func(v *Values) *int { return &v.Padding.Bottom }),
	PropPaddingLeft:             at(func(v *Values) *int { return &v.Padding.Left }),
	PropMarginTop:               both(at(func(v *Values) *int { return &v.Margin.Top }), at(func(v *Values) *bool { return &v.MarginAuto[0] })),
	PropMarginRight:             both(at(func(v *Values) *int { return &v.Margin.Right }), at(func(v *Values) *bool { return &v.MarginAuto[1] })),
	PropMarginBottom:            both(at(func(v *Values) *int { return &v.Margin.Bottom }), at(func(v *Values) *bool { return &v.MarginAuto[2] })),
	PropMarginLeft:              both(at(func(v *Values) *int { return &v.Margin.Left }), at(func(v *Values) *bool { return &v.MarginAuto[3] })),
	PropBorderTopWidth:          at(func(v *Values) *int { return &v.BorderWidth.Top }),
	PropBorderRightWidth:        at(func(v *Values) *int { return &v.BorderWidth.Right }),
	PropBorderBottomWidth:       at(func(v *Values) *int { return &v.BorderWidth.Bottom }),
	PropBorderLeftWidth:         at(func(v *Values) *int { return &v.BorderWidth.Left }),
	PropBorderTopStyle:          at(func(v *Values) *BorderStyle { return &v.BorderStyle[0] }),
	PropBorderRightStyle:        at(func(v *Values) *BorderStyle { return &v.BorderStyle[1] }),
	PropBorderBottomStyle:       at(func(v *Values) *BorderStyle { return &v.BorderStyle[2] }),
	PropBorderLeftStyle:         at(func(v *Values) *BorderStyle { return &v.BorderStyle[3] }),
	PropBorderTopColor:          at(func(v *Values) *render.Color { return &v.BorderColor[0] }),
	PropBorderRightColor:        at(func(v *Values) *render.Color { return &v.BorderColor[1] }),
	PropBorderBottomColor:       at(func(v *Values) *render.Color { return &v.BorderColor[2] }),
	PropBorderLeftColor:         at(func(v *Values) *render.Color { return &v.BorderColor[3] }),
	PropBorderTopLeftRadius:     at(func(v *Values) *int { return &v.Radius.TopLeft }),
	PropBorderTopRightRadius:    at(func(v *Values) *int { return &v.Radius.TopRight }),
	PropBorderBottomRightRadius: at(func(v *Values) *int { return &v.Radius.BottomRight }),
	PropBorderBottomLeftRadius:  at(func(v *Values) *int { return &v.Radius.BottomLeft }),
	PropBoxShadow:               at(func(v *Values) *Shadows { return &v.Shadow }),
	PropOutlineWidth:            at(func(v *Values) *int { return &v.OutlineWidth }),
	PropOutlineStyle:            at(func(v *Values) *BorderStyle { return &v.OutlineStyle }),
	PropOutlineColor:            both(at(func(v *Values) *render.Color { return &v.OutlineColor }), at(func(v *Values) *bool { return &v.OutlineAuto })),
	PropOutlineOffset:           at(func(v *Values) *int { return &v.OutlineOffset }),
	PropBorderSpacing:           both(at(func(v *Values) *int { return &v.BorderSpacingH }), at(func(v *Values) *int { return &v.BorderSpacingV })),
	PropFontFamily:              at(func(v *Values) *string { return &v.FontFamily }),
	PropFontSize:                at(func(v *Values) *float64 { return &v.FontSize }),
	PropFontWeight:              at(func(v *Values) *int { return &v.FontWeight }),
	PropFontStyle:               at(func(v *Values) *bool { return &v.Italic }),
	PropLetterSpacing:           at(func(v *Values) *float64 { return &v.LetterSpacing }),
	PropLineHeight:              both(at(func(v *Values) *float64 { return &v.LineHeight }), at(func(v *Values) *float64 { return &v.LineHeightFactor })),
	PropFontFeatures:            at(func(v *Values) *string { return &v.Features }),
	PropFontVariations:          at(func(v *Values) *string { return &v.Variations }),
	PropTransform:               at(func(v *Values) *Xform { return &v.Transform }),
	PropTransformOrigin:         both(at(func(v *Values) *[2]float64 { return &v.OriginFrac }), at(func(v *Values) *[2]float64 { return &v.OriginPx })),
	PropTextTransform:           at(func(v *Values) *TextTransform { return &v.TextTransform }),
	PropIconSize:                at(func(v *Values) *int { return &v.IconSize }),
	PropTransitionProperty:      at(func(v *Values) *[]TransitionTarget { return &v.Transition.Props }),
	PropTransitionDuration:      at(func(v *Values) *[]float64 { return &v.Transition.Durations }),
	PropTransitionTiming:        at(func(v *Values) *[]Timing { return &v.Transition.Timings }),
	PropTransitionDelay:         at(func(v *Values) *[]float64 { return &v.Transition.Delays }),
	PropAnimation:               at(func(v *Values) *[]string { return &v.Anim.Names }),
	PropAnimationPlayState:      at(func(v *Values) *[]bool { return &v.Anim.Running }),
	PropAnimDuration:            at(func(v *Values) *[]float64 { return &v.Anim.Durations }),
	PropAnimDelay:               at(func(v *Values) *[]float64 { return &v.Anim.Delays }),
	PropAnimDirection:           at(func(v *Values) *[]uint8 { return &v.Anim.Directions }),
	PropAnimFill:                at(func(v *Values) *[]uint8 { return &v.Anim.Fills }),
	PropAnimTiming:              at(func(v *Values) *[]Timing { return &v.Anim.Timings }),
	PropAnimIteration:           at(func(v *Values) *[]float64 { return &v.Anim.Iterations }),
	PropIconTransform:           at(func(v *Values) *Xform { return &v.IconXform }),
	PropIconSource:              at(func(v *Values) *string { return &v.IconSource }),
	PropIconPalette:             at(func(v *Values) *render.Color { return &v.PaletteTint }),
	PropCaretColor:              at(func(v *Values) *render.Color { return &v.CaretColor }),
	PropTextDecorationLine:      at(func(v *Values) *render.DecorationLine { return &v.Decoration.Lines }),
	PropTextDecorationStyle:     at(func(v *Values) *render.DecorationStyle { return &v.Decoration.Style }),
	PropTextDecorationColor:     at(func(v *Values) *render.Color { return &v.Decoration.Color }),
	PropTextShadow:              at(func(v *Values) *Shadows { return &v.TextShadow }),
	PropFontPalette:             at(func(v *Values) *FontPalette { return &v.Palette }),
	PropOverflowWrap:            at(func(v *Values) *OverflowWrapK { return &v.OverflowWrap }),
	PropCursor:                  at(func(v *Values) *CursorSpec { return &v.Cursor }),
	PropPointerEvents:           at(func(v *Values) *PointerEvents { return &v.PointerEvents }),
	PropUserSelect:              at(func(v *Values) *UserSelect { return &v.UserSelect }),
	PropCaretShape:              at(func(v *Values) *CaretShape { return &v.CaretShape }),
	PropAccentColor:             both(at(func(v *Values) *render.Color { return &v.AccentColor }), at(func(v *Values) *bool { return &v.AccentAuto })),
	PropAppearance:              at(func(v *Values) *Appearance { return &v.Appearance }),
	PropTouchAction:             at(func(v *Values) *TouchAction { return &v.TouchAction }),
	PropTextAlign:               at(func(v *Values) *TextAlign { return &v.TextAlign }),
	PropTextIndent:              at(func(v *Values) *float64 { return &v.TextIndent }),
	PropWhiteSpace:              at(func(v *Values) *WhiteSpace { return &v.WhiteSpace }),
	PropWordBreak:               at(func(v *Values) *WordBreak { return &v.WordBreak }),
	PropLineBreak:               at(func(v *Values) *LineBreakK { return &v.LineBreak }),
	PropHyphens:                 at(func(v *Values) *HyphensK { return &v.Hyphens }),
	PropWordSpacing:             at(func(v *Values) *float64 { return &v.WordSpacing }),
	PropVerticalAlign:           both(both(at(func(v *Values) *VerticalAlignK { return &v.VerticalAlign }), at(func(v *Values) *float64 { return &v.VerticalAlignPx })), at(func(v *Values) *bool { return &v.VerticalAlignPct })),
	PropLineClamp:               at(func(v *Values) *int { return &v.LineClamp }),
	PropTextOverflow:            at(func(v *Values) *TextOverflowK { return &v.Overflow }),
	PropFontVariantCaps:         at(func(v *Values) *FontVariantCaps { return &v.VariantCaps }),
	PropFontVariantNumeric:      at(func(v *Values) *FontVariantNumeric { return &v.VariantNumeric }),
	PropFontVariantLigatures:    at(func(v *Values) *FontVariantLigatures { return &v.VariantLig }),
	PropFontVariantEastAsian:    at(func(v *Values) *FontVariantEastAsian { return &v.VariantEA }),
	PropFontVariantPosition:     at(func(v *Values) *FontVariantPosition { return &v.VariantPos }),
	PropFontVariantAlternates:   at(func(v *Values) *FontVariantAlternates { return &v.VariantAlt }),
	PropFontSynthesis:           at(func(v *Values) *FontSynthesis { return &v.Synthesis }),
	PropFontOpticalSizing:       at(func(v *Values) *bool { return &v.OpticalSizing }),
	PropDirection:               at(func(v *Values) *uint8 { return &v.Direction }),
	PropUnicodeBidi:             at(func(v *Values) *UnicodeBidi { return &v.UnicodeBidi }),
	PropWritingMode:             at(func(v *Values) *WritingMode { return &v.WritingMode }),
	PropBackdropFilter:          at(func(v *Values) *render.Filters { return &v.Backdrop }),
	PropMixBlendMode:            at(func(v *Values) *render.BlendMode { return &v.Blend }),
	PropIsolation:               at(func(v *Values) *bool { return &v.Isolate }),
	PropClipPath:                at(func(v *Values) *ClipShape { return &v.Clip }),
	PropMaskImage:               at(func(v *Values) *ImageSource { return &v.Mask.Image }),
	PropMaskPosition:            at(func(v *Values) *[2]AxisPos { return &v.Mask.Pos }),
	PropMaskSize:                at(func(v *Values) *LayerSize { return &v.Mask.Size }),
	PropMaskRepeat:              at(func(v *Values) *LayerRepeat { return &v.Mask.Repeat }),
	PropMaskMode:                at(func(v *Values) *render.MaskMode { return &v.Mask.Mode }),
	PropPerspective:             at(func(v *Values) *float64 { return &v.Perspective }),
	PropTransformStyle:          at(func(v *Values) *bool { return &v.Preserve3D }),
	PropBackfaceVisibility:      at(func(v *Values) *bool { return &v.BackfaceHidden }),
	PropLayoutMotion:            at(func(v *Values) *LayoutMotion { return &v.LayoutMotion }),
	PropScrollBehavior:          at(func(v *Values) *bool { return &v.ScrollSmooth }),
	PropScrollMarginTop:         at(func(v *Values) *int { return &v.ScrollMargin.Top }),
	PropScrollMarginRight:       at(func(v *Values) *int { return &v.ScrollMargin.Right }),
	PropScrollMarginBottom:      at(func(v *Values) *int { return &v.ScrollMargin.Bottom }),
	PropScrollMarginLeft:        at(func(v *Values) *int { return &v.ScrollMargin.Left }),
	PropScrollPaddingTop:        at(func(v *Values) *int { return &v.ScrollPad.Top }),
	PropScrollPaddingRight:      at(func(v *Values) *int { return &v.ScrollPad.Right }),
	PropScrollPaddingBottom:     at(func(v *Values) *int { return &v.ScrollPad.Bottom }),
	PropScrollPaddingLeft:       at(func(v *Values) *int { return &v.ScrollPad.Left }),
	PropScrollSnapType:          at(func(v *Values) *SnapType { return &v.Snap }),
	PropScrollSnapAlign:         at(func(v *Values) *SnapAlign { return &v.SnapAlign }),
	PropScrollSnapStop:          at(func(v *Values) *bool { return &v.SnapStopAlways }),
	PropOverscrollX:             at(func(v *Values) *Overscroll { return &v.Overscroll[0] }),
	PropOverscrollY:             at(func(v *Values) *Overscroll { return &v.Overscroll[1] }),
	PropScrollbarColor:          both(both(at(func(v *Values) *render.Color { return &v.BarThumb }), at(func(v *Values) *render.Color { return &v.BarTrack })), at(func(v *Values) *bool { return &v.BarColorAuto })),
	PropScrollbarWidth:          at(func(v *Values) *uint8 { return &v.BarWidth }),
	PropScrollbarGutter:         at(func(v *Values) *uint8 { return &v.BarGutter }),
	PropTransitionBehavior:      at(func(v *Values) *[]bool { return &v.Transition.Discrete }),
	PropAnimComposition:         at(func(v *Values) *[]uint8 { return &v.Anim.Compositions }),
	PropDisplay:                 at(func(v *Values) *Display { return &v.Layout.Display }),
	PropPosition:                at(func(v *Values) *Position { return &v.Layout.Position }),
	PropTop:                     at(func(v *Values) *Sizing { return &v.Layout.Inset[0] }),
	PropRight:                   at(func(v *Values) *Sizing { return &v.Layout.Inset[1] }),
	PropBottom:                  at(func(v *Values) *Sizing { return &v.Layout.Inset[2] }),
	PropLeft:                    at(func(v *Values) *Sizing { return &v.Layout.Inset[3] }),
	PropZIndex:                  at(func(v *Values) *int { return &v.Layout.ZIndex }),
	PropWidth:                   at(func(v *Values) *Sizing { return &v.Layout.Width }),
	PropHeight:                  at(func(v *Values) *Sizing { return &v.Layout.Height }),
	PropMinWidth:                at(func(v *Values) *Sizing { return &v.Layout.MinWidth }),
	PropMinHeight:               at(func(v *Values) *Sizing { return &v.Layout.MinHeight }),
	PropMaxWidth:                at(func(v *Values) *Sizing { return &v.Layout.MaxWidth }),
	PropMaxHeight:               at(func(v *Values) *Sizing { return &v.Layout.MaxHeight }),
	PropBoxSizing:               at(func(v *Values) *BoxSizing { return &v.Layout.BoxSizing }),
	PropAspectRatio:             at(func(v *Values) *float64 { return &v.Layout.AspectRatio }),
	PropFlexDirection:           at(func(v *Values) *FlexDirection { return &v.Layout.FlexDirection }),
	PropFlexWrap:                at(func(v *Values) *FlexWrap { return &v.Layout.FlexWrap }),
	PropJustifyContent:          at(func(v *Values) *BoxAlign { return &v.Layout.JustifyContent }),
	PropAlignItems:              at(func(v *Values) *BoxAlign { return &v.Layout.AlignItems }),
	PropAlignSelf:               at(func(v *Values) *BoxAlign { return &v.Layout.AlignSelf }),
	PropAlignContent:            at(func(v *Values) *BoxAlign { return &v.Layout.AlignContent }),
	PropFlexGrow:                at(func(v *Values) *float64 { return &v.Layout.FlexGrow }),
	PropFlexShrink:              at(func(v *Values) *float64 { return &v.Layout.FlexShrink }),
	PropFlexBasis:               at(func(v *Values) *Sizing { return &v.Layout.FlexBasis }),
	PropOrder:                   at(func(v *Values) *int { return &v.Layout.Order }),
	PropRowGap:                  at(func(v *Values) *Length { return &v.Layout.RowGap }),
	PropColumnGap:               at(func(v *Values) *Length { return &v.Layout.ColumnGap }),
	PropOverflowX:               at(func(v *Values) *Overflow { return &v.Layout.OverflowX }),
	PropOverflowY:               at(func(v *Values) *Overflow { return &v.Layout.OverflowY }),
	PropVisibility:              at(func(v *Values) *Visibility { return &v.Layout.Visibility }),
	PropFloat:                   at(func(v *Values) *Float { return &v.Layout.Float }),
	PropClear:                   at(func(v *Values) *Clear { return &v.Layout.Clear }),
	PropGridTemplateColumns:     at(func(v *Values) **TrackList { return &v.Layout.GridTemplateColumns }),
	PropGridTemplateRows:        at(func(v *Values) **TrackList { return &v.Layout.GridTemplateRows }),
	PropGridTemplateAreas:       at(func(v *Values) **GridAreas { return &v.Layout.GridTemplateAreas }),
	PropGridAutoColumns:         at(func(v *Values) **AutoTracks { return &v.Layout.GridAutoColumns }),
	PropGridAutoRows:            at(func(v *Values) **AutoTracks { return &v.Layout.GridAutoRows }),
	PropGridAutoFlow:            at(func(v *Values) *GridAutoFlow { return &v.Layout.GridAutoFlow }),
	PropGridColumnStart:         at(func(v *Values) *GridLine { return &v.Layout.GridColumnStart }),
	PropGridColumnEnd:           at(func(v *Values) *GridLine { return &v.Layout.GridColumnEnd }),
	PropGridRowStart:            at(func(v *Values) *GridLine { return &v.Layout.GridRowStart }),
	PropGridRowEnd:              at(func(v *Values) *GridLine { return &v.Layout.GridRowEnd }),
	PropJustifyItems:            at(func(v *Values) *BoxAlign { return &v.Layout.JustifyItems }),
	PropJustifySelf:             at(func(v *Values) *BoxAlign { return &v.Layout.JustifySelf }),
	PropObjectFit:               at(func(v *Values) *render.ImageScale { return &v.Layout.ObjectFit }),
	PropObjectPosition:          at(func(v *Values) *[2]AxisPos { return &v.Layout.ObjectPosition }),
}
