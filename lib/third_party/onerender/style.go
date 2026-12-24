package onerender

import "github.com/stubbedev/lys/lib/third_party/onehtml"

// Edge names a side of a box, and is the index into the four-sided arrays of
// [Style] (margin, padding, border, inset), in CSS order: top, right, bottom,
// left.
type Edge uint8

// The edges.
const (
	EdgeTop Edge = iota
	EdgeRight
	EdgeBottom
	EdgeLeft
)

// Display is the computed display of an element.
type Display uint8

// The display values. The zero value is inline.
const (
	DisplayInline Display = iota
	DisplayBlock
	DisplayInlineBlock
	DisplayFlowRoot
	DisplayListItem
	DisplayInlineListItem
	DisplayFlex
	DisplayInlineFlex
	DisplayGrid
	DisplayInlineGrid
	DisplayTable
	DisplayInlineTable
	DisplayTableRowGroup
	DisplayTableHeaderGroup
	DisplayTableFooterGroup
	DisplayTableRow
	DisplayTableCell
	DisplayTableColumn
	DisplayTableColumnGroup
	DisplayTableCaption
	DisplayContents
	DisplayNone
	DisplayRuby
	DisplayRubyText
	DisplayRubyBase
	DisplayRubyBaseContainer
	DisplayRubyTextContainer
)

// IsInlineLevel reports whether the display makes an inline-level box.
func (d Display) IsInlineLevel() bool {
	switch d {
	case DisplayInline, DisplayInlineBlock, DisplayInlineListItem, DisplayInlineFlex, DisplayInlineGrid, DisplayInlineTable, DisplayRuby:
		return true
	}
	return false
}

// Position is the computed position.
type Position uint8

// The position values. The zero value is static.
const (
	PositionStatic Position = iota
	PositionRelative
	PositionAbsolute
	PositionFixed
	PositionSticky
)

// Float is the computed float; logical values are already resolved to a side.
type Float uint8

// The float values.
const (
	FloatNone Float = iota
	FloatLeft
	FloatRight
)

// Clear is the computed clear; logical values are already resolved to a side.
type Clear uint8

// The clear values.
const (
	ClearNone Clear = iota
	ClearLeft
	ClearRight
	ClearBoth
)

// Overflow is the computed overflow of one axis.
type Overflow uint8

// The overflow values. The zero value is visible.
const (
	OverflowVisible Overflow = iota
	OverflowHidden
	OverflowClip
	OverflowScroll
	OverflowAuto
)

// Visibility is the computed visibility.
type Visibility uint8

// The visibility values. The zero value is visible.
const (
	VisibilityVisible Visibility = iota
	VisibilityHidden
	VisibilityCollapse
)

// TextAlign is the computed text-align with start and end resolved against the
// direction of the box.
type TextAlign uint8

// The text-align values. The zero value is left.
const (
	TextAlignLeft TextAlign = iota
	TextAlignRight
	TextAlignCenter
	TextAlignJustify
	TextAlignAuto // text-align-last only
	TextAlignMatchParent
	TextAlignStart
	TextAlignEnd
	TextAlignJustifyAll
)

// WhiteSpaceCollapse is the computed white-space-collapse.
type WhiteSpaceCollapse uint8

// The white-space-collapse values.
const (
	WhiteSpaceCollapseCollapse WhiteSpaceCollapse = iota
	WhiteSpaceCollapsePreserve
	WhiteSpaceCollapsePreserveBreaks
	WhiteSpaceCollapsePreserveSpaces
	WhiteSpaceCollapseBreakSpaces
)

// OverflowWrap is the computed overflow-wrap.
type OverflowWrap uint8

// The overflow-wrap values.
const (
	OverflowWrapNormal OverflowWrap = iota
	OverflowWrapBreakWord
	OverflowWrapAnywhere
)

// WordBreak is the computed word-break.
type WordBreak uint8

// The word-break values.
const (
	WordBreakNormal WordBreak = iota
	WordBreakBreakAll
	WordBreakKeepAll
	WordBreakBreakWord
	// WordBreakManual turns off the detection of word boundaries in scripts
	// written without spaces (Thai, Lao, Khmer, Myanmar).
	WordBreakManual
	// WordBreakAutoPhrase keeps ideographic text together like keep-all but
	// opens a break opportunity at each phrase boundary (CSS Text 4 section
	// 5.2).
	WordBreakAutoPhrase
)

// TextTransform is the computed text-transform (the case part).
type TextTransform uint8

// The text-transform values.
const (
	TextTransformNone TextTransform = iota
	TextTransformCapitalize
	TextTransformUppercase
	TextTransformLowercase
)

// VerticalAlignKind is the keyword of vertical-align.
type VerticalAlignKind uint8

// The vertical-align kinds.
const (
	VerticalAlignBaseline VerticalAlignKind = iota
	VerticalAlignSub
	VerticalAlignSuper
	VerticalAlignTextTop
	VerticalAlignTextBottom
	VerticalAlignMiddle
	VerticalAlignTop
	VerticalAlignBottom
	VerticalAlignLength // Length holds a length or percentage (of line-height)
	// VerticalAlignBaselineMiddle centres the box on the parent baseline
	// (-webkit-baseline-middle, what the align attribute of an image maps
	// middle to).
	VerticalAlignBaselineMiddle
	// VerticalAlignCenter centres the box on the line box (only through
	// baseline-shift: center, CSS Inline 3 section 4.4).
	VerticalAlignCenter
)

// VerticalAlign is the computed vertical-align.
type VerticalAlign struct {
	Kind   VerticalAlignKind
	Length Length
}

// FontVariation is one "tag" value pair of font-variation-settings.
type FontVariation struct {
	Tag   string
	Value float64
}

// FontStyle is the computed font-style.
type FontStyle uint8

// The font-style values.
const (
	FontStyleNormal FontStyle = iota
	FontStyleItalic
	FontStyleOblique
)

// BorderStyle is the computed border-style of one side.
type BorderStyle uint8

// The border styles. The zero value is none.
const (
	BorderNone BorderStyle = iota
	BorderHidden
	BorderSolid
	BorderDotted
	BorderDashed
	BorderDouble
	BorderGroove
	BorderRidge
	BorderInset
	BorderOutset
)

// borderStyleOf is the border style of a computed value, none for any other.
func borderStyleOf(v string) BorderStyle { return BorderStyle(enumIndex(v, borderStyleNames[:]...)) }

// bevelled reports whether the style draws the sides in two shades.
func (s BorderStyle) bevelled() bool {
	switch s {
	case BorderGroove, BorderRidge, BorderInset, BorderOutset:
		return true
	}
	return false
}

// shared is the style as a line between two boxes draws it in the collapsing
// border model: inset as ridge and outset as groove (CSS 2.2 section 17.6.3).
func (s BorderStyle) shared() BorderStyle {
	switch s {
	case BorderInset:
		return BorderRidge
	case BorderOutset:
		return BorderGroove
	}
	return s
}

// bevelColor is the colour of a bevelled border that is given none, except on
// the parts of a table, which take the text's (observed in browsers).
var bevelColor = rgb8(0xee, 0xee, 0xee)

// Direction is the computed direction.
type Direction uint8

// The direction values.
const (
	DirectionLTR Direction = iota
	DirectionRTL
)

// UnicodeBidi is the computed unicode-bidi.
type UnicodeBidi uint8

// The unicode-bidi values.
const (
	UnicodeBidiNormal UnicodeBidi = iota
	UnicodeBidiEmbed
	UnicodeBidiIsolate
	UnicodeBidiOverride
	UnicodeBidiIsolateOverride
	UnicodeBidiPlaintext
)

// WritingMode is the computed writing-mode (CSS Writing Modes 4 section 3.1).
// The zero value is horizontal-tb.
type WritingMode uint8

// The writing-mode values.
const (
	// WritingModeHorizontalTb lays lines out left to right or right to left and
	// stacks them top to bottom.
	WritingModeHorizontalTb WritingMode = iota
	// WritingModeVerticalRl runs lines top to bottom and stacks them from right
	// to left.
	WritingModeVerticalRl
	// WritingModeVerticalLr runs lines top to bottom and stacks them from left
	// to right.
	WritingModeVerticalLr
	// WritingModeSidewaysRl is vertical-rl with every glyph turned sideways.
	WritingModeSidewaysRl
	// WritingModeSidewaysLr runs lines bottom to top and stacks them from left
	// to right, glyphs turned sideways.
	WritingModeSidewaysLr
)

// Vertical reports whether lines run along the vertical axis.
func (m WritingMode) Vertical() bool { return m != WritingModeHorizontalTb }

// TextOrientation is the computed text-orientation (CSS Writing Modes 4
// section 5.1). The zero value is mixed.
type TextOrientation uint8

// The text-orientation values.
const (
	// TextOrientationMixed sets scripts that are vertical by nature upright and
	// turns the others sideways.
	TextOrientationMixed TextOrientation = iota
	// TextOrientationUpright sets every character upright.
	TextOrientationUpright
	// TextOrientationSideways turns every character sideways.
	TextOrientationSideways
)

// TextCombineUpright is the computed text-combine-upright (CSS Writing Modes
// 4 section 9.1). The zero value is none.
type TextCombineUpright uint8

// The text-combine-upright values.
const (
	// TextCombineUprightNone leaves the text as it is.
	TextCombineUprightNone TextCombineUpright = iota
	// TextCombineUprightAll sets all the element's text in one upright cell.
	TextCombineUprightAll
	// TextCombineUprightDigits2 sets runs of up to two digits in one cell.
	TextCombineUprightDigits2
	// TextCombineUprightDigits3 sets runs of up to three digits in one cell.
	TextCombineUprightDigits3
	// TextCombineUprightDigits4 sets runs of up to four digits in one cell.
	TextCombineUprightDigits4
)

// UserSelect is the computed user-select. The zero value is auto.
type UserSelect uint8

// The user-select values.
const (
	UserSelectAuto UserSelect = iota
	UserSelectNone
	UserSelectText
	UserSelectAll
	UserSelectContain
)

// PointerEvents is the computed pointer-events (HTML-level values only).
type PointerEvents uint8

// The pointer-events values. The zero value is auto.
const (
	PointerEventsAuto PointerEvents = iota
	PointerEventsNone
)

// BoxSizing is the computed box-sizing.
type BoxSizing uint8

// The box-sizing values.
const (
	BoxSizingContent BoxSizing = iota
	BoxSizingBorder
)

// Hyphens is the computed hyphens property (CSS Text 3 section 5.1). The zero
// value is manual.
type Hyphens uint8

// The hyphens values.
const (
	HyphensManual Hyphens = iota
	HyphensNone
	HyphensAuto
)

// ListStylePosition is the computed list-style-position (CSS Lists 3 section
// 3.2). The zero value is outside.
type ListStylePosition uint8

// The list-style-position values.
const (
	ListStylePositionOutside ListStylePosition = iota
	ListStylePositionInside
)

// Containment is the set of containment types of the contain property (CSS
// Containment 2 section 2), as bits. The zero value is none; strict and
// content are the bit sets they stand for.
type Containment uint8

// The containment bits.
const (
	ContainSize Containment = 1 << iota
	ContainLayout
	ContainPaint
	ContainStyle
	// ContainInlineSize is inline-size containment: the box sizes its
	// inline axis as if it had no content.
	ContainInlineSize
	// containQuery marks a query container (container-type size or
	// inline-size). It forms an independent formatting context, which is not
	// all that layout containment does: baselines still pass through it.
	containQuery
)

// WebkitAlign is the -webkit-left, -webkit-center or -webkit-right keyword of
// text-align, which also moves block-level children. The zero value is any
// other text-align.
type WebkitAlign uint8

// The -webkit- alignment keywords.
const (
	WebkitAlignNone WebkitAlign = iota
	WebkitAlignLeft
	WebkitAlignRight
	WebkitAlignCenter
)

// Color is an sRGB colour with straight alpha, components in 0..1. It is a
// [image/color.Color]; [ColorFrom] converts the other way.
type Color struct{ R, G, B, A float32 }

// Style holds the computed values of the properties layout, hit testing and
// paint read. A Style is a plain value; styles of elements that look alike
// are equal. Every front end produces one per element: the HTML front end
// parses what onehtml's cascade computed, a Go-built tree sets fields
// directly (start from [NewStyle], then [Style.InheritFrom]).
//
// Lengths of margin, padding, inset, width, height and their limits stay as
// computed (percentages unresolved); border widths and font sizes are px.
//
// Fields are added over time. Construct a Style with [NewStyle], which holds
// the initial value of every property, and set fields by name; an unkeyed
// literal does not compile and a zero Style is not the initial style. A
// *Style returned by a query ([Box.Style] and the like) is valid until the next
// [Page.Layout] or [Page.Update]; copy what you keep.
//
// A companion flag named XSet, HasX or Xed (ColumnWidthSet, ColumnHeightSet,
// CornerShaped, EmphasisSpec.HasColor) is true when the declaration is not the
// initial or auto value; while it is false the value beside it is ignored and
// may hold anything.
//
// The parsed painting values (gradients, shadows, outlines, decorations,
// clip shapes, mask layers and border images) are the types documented in
// the package overview under "Painting properties"; they are reached through
// [Style.Paint].
type Style struct {
	Display   Display
	Position  Position
	Float     Float
	Clear     Clear
	BoxSizing BoxSizing
	OverflowX Overflow
	OverflowY Overflow
	Direction Direction
	Bidi      UnicodeBidi
	// WritingMode, TextOrientation and TextCombine are the vertical text
	// properties (all inherited). Layout of a box with a vertical mode runs in
	// the logical frame of the mode and is mapped to physical coordinates
	// afterwards, so every geometry a caller sees is physical.
	WritingMode     WritingMode
	TextOrientation TextOrientation
	// CascadedTextOrientation is the text-orientation before the sideways
	// modes override it, for an inline box set in another mode than its own
	// (the root's generated content, Writing Modes 4 section 8).
	CascadedTextOrientation TextOrientation
	TextCombine             TextCombineUpright

	Width, Height       Length
	MinWidth, MinHeight Length // auto or a length
	MaxWidth, MaxHeight Length // none or a length
	Margin              [4]Length
	Padding             [4]Length
	Inset               [4]Length
	BorderWidth         [4]float64
	BorderStyle         [4]BorderStyle
	BorderColor         [4]Color
	// AspectRatio is width/height; zero means auto. AspectAuto records the
	// "auto" keyword given with a ratio.
	AspectRatio float64
	AspectAuto  bool

	// nat records how a form control was styled (see paint_controls.go).
	nat nativeLook

	ZIndex    int
	ZIndexSet bool // false for z-index: auto
	Opacity   float64
	Visible   Visibility
	// Flex holds the flexbox properties (see style_flex.go).
	Flex    FlexStyle
	Pointer PointerEvents
	// UserSelect is the computed user-select (CSS UI 4 section 6.2). Auto
	// resolves against the parent when the page selects text.
	UserSelect UserSelect
	// Grid holds the grid container and grid item properties (see
	// style_grid.go).
	Grid GridStyle

	Color Color
	// TextFill is the -webkit-text-fill-color, when it is not currentcolor.
	TextFill        Color
	HasTextFill     bool
	BackgroundColor Color
	// firstLineBG is the background of the ::first-line pseudo-element on a
	// style made for text on the first line; transparent elsewhere.
	firstLineBG Color

	// Font properties. FontFamily lists family names with generic keywords
	// lower-cased, quotes removed.
	FontFamily []string
	// Lang is the language of the element: its lang attribute, else its
	// parent's. It picks the regional CJK face when no family of the font list
	// is installed.
	Lang       string
	FontSize   float64
	FontWeight float64
	FontStyle  FontStyle
	// FontObliqueAngle is the angle in degrees of an oblique FontStyle: 14
	// unless the font-style value gives one.
	FontObliqueAngle float64
	FontStretch      float64 // percent, 100 is normal
	// FontNoSynthWeight and FontNoSynthStyle forbid synthetic bold and italic
	// (font-synthesis-weight: none, font-synthesis-style: none); FontNoKerning
	// disables kerning and FontNoLigatures disables common ligatures. The
	// flags are negated so that the zero value is the initial value.
	FontNoSynthWeight, FontNoSynthStyle bool
	FontNoKerning, FontNoLigatures      bool
	// FontOpticalNone is font-optical-sizing: none. FontVariations are the
	// font-variation-settings pairs, in order, later ones winning.
	FontOpticalNone bool
	// FontSizeAdjust is font-size-adjust (inherited).
	FontSizeAdjust FontSizeAdjust
	// FontCaps is font-variant-caps; FontNoSynthSmallCaps is
	// font-synthesis-small-caps: none.
	FontCaps FontCaps
	// FontPalette is font-palette (inherited): "" or "normal", "light", "dark"
	// or a dashed name of an @font-palette-values rule.
	FontPalette string
	// FontAlternates is font-variant-alternates as written (inherited); "" is
	// normal. The names it uses resolve against the font's @font-feature-values.
	FontAlternates string
	// FontLangOverride is font-language-override (inherited): the OpenType
	// language system tag as written; "" is normal.
	FontLangOverride string
	// Emph is text-emphasis and its longhands (all inherited).
	Emph EmphasisSpec
	// MathDepth and MathCompact are math-depth and math-style (both inherited).
	MathDepth   int
	MathCompact bool
	// RubyUnder is ruby-position: under (inherited); over and alternate are false.
	RubyUnder bool
	// RubyStart is ruby-align: start (inherited); the other values centre
	// the narrower of annotation and base, as browsers do.
	RubyStart bool
	// RubyBetween is ruby-align: space-between (inherited); browsers do not
	// let such annotations overhang.
	RubyBetween bool
	// RubyOverhangNone is ruby-overhang: none (inherited).
	RubyOverhangNone bool
	// RubyOverhangSpaces is ruby-overhang: spaces (inherited): annotations
	// overhang adjacent spaces only.
	RubyOverhangSpaces bool
	// rubySpan marks a ruby text container that holds no annotation element: its
	// content is one annotation over or under all the bases (CSS Ruby 1
	// section 2.4).
	rubySpan bool
	// rubyInternal marks the elements of ruby markup: their children are
	// inline-level.
	rubyInternal bool
	// TextSpacingTrim is text-spacing-trim (inherited).
	TextSpacingTrim TextSpacingTrim
	// HangingPunctuation is hanging-punctuation (inherited).
	HangingPunctuation HangingPunctuation
	// TextBoxTrim is text-box-trim (not inherited); TextBoxEdge is
	// text-box-edge (inherited).
	TextBoxTrim TextBoxTrim
	TextBoxEdge TextBoxEdge
	// MarginTrim is margin-trim (not inherited).
	MarginTrim MarginTrim
	// anchor is the anchor positioning part of the style (CSS Anchor
	// Positioning 1); nil when the box uses none of it.
	anchor *anchorStyle
	// LineClamp is max-lines: the number of lines a line-clamp container
	// shows before the rest is cut off (0 when max-lines names none).
	// LineClampAuto is the auto part of max-lines, which clamps where the
	// content would overflow the container's block size. Continue is the
	// continue property, and Clamp is set when this box is a line-clamp
	// container: a block container whose continue is collapse (or the
	// legacy value on a vertical -webkit-box). LineClampEllipsis is the
	// block overflow ellipsis that ends the last shown line (empty for
	// none).
	LineClamp     int
	LineClampAuto bool
	Continue      ContinueMode
	Clamp         bool
	// BlockStep is the block-step properties (CSS Rhythmic Sizing 1).
	BlockStep         BlockStep
	LineClampEllipsis string
	// TextAutospace is text-autospace (inherited). Browsers apply it only when
	// a style sheet or style attribute asks for it, so the initial value is
	// none here.
	TextAutospace        TextAutospace
	FontNoSynthSmallCaps bool
	// FontNoSynthPosition is font-synthesis-position: none, which forbids
	// synthesised subscripts and superscripts (CSS Fonts 4 section 5.1).
	FontNoSynthPosition bool
	// FontFeatures is the OpenType feature list the font-kerning,
	// font-variant-* and font-feature-settings properties give, in order;
	// a later entry for a tag overrides an earlier one.
	FontFeatures   []FontFeature
	FontVariations []FontVariation

	// LineHeightNormal is true for line-height: normal; otherwise LineHeight is
	// the used px (computed numbers are multiplied by the font size).
	LineHeightNormal bool
	LineHeight       float64
	LineHeightNumber float64 // the unitless factor, 0 when given as a length

	LetterSpacing                         float64 // px, 0 for normal
	WordSpacing                           float64 // px
	TextIndent                            Length
	TextIndentHanging, TextIndentEachLine bool
	TextAlign                             TextAlign
	// WebkitAlign is the -webkit- keyword of text-align, if it is one.
	WebkitAlign       WebkitAlign
	TextAlignLast     TextAlign
	TextJustifyNone   bool // text-justify: none turns justification off (inherited)
	Collapse          WhiteSpaceCollapse
	NoWrap            bool // text-wrap-mode: nowrap
	TextWrapBalance   bool // text-wrap-style: balance (inherited)
	OverflowWrap      OverflowWrap
	WordBreak         WordBreak
	LineBreakAnywhere bool
	LineBreak         LineBreak
	Hyphens           Hyphens
	// WordSpaceTransform replaces zero width spaces and <wbr> with a space
	// (1) or an ideographic space (2); zero leaves them (CSS Text 4 section
	// 2.2, inherited).
	WordSpaceTransform uint8
	// HyphenateChar is the string shown where a line breaks at a hyphenation
	// opportunity (CSS Text 4 section 5.4, inherited). HyphenateCharAuto means
	// the font's hyphen.
	HyphenateChar     string
	HyphenateCharAuto bool
	TextTransform     TextTransform
	// TextFullWidth and TextFullSizeKana are the full-width and
	// full-size-kana parts of text-transform.
	TextFullWidth, TextFullSizeKana bool
	TabSize                         float64 // px per tab stop when TabSizeIsLength, else spaces
	TabSizeIsLength                 bool
	VerticalAlign                   VerticalAlign
	TextOverflowEllipsis            bool

	// Transform is the specified transform list text, "none" as "". Origin
	// holds transform-origin.
	Transform         string
	motion            *motionSpec // the offset path properties; Transform holds motionToken where it applies
	TransformOrigin   [2]Length
	TransformOriginZ  float64      // the third transform-origin value, in px
	BorderRadius      [4][2]Length // top-left, top-right, bottom-right, bottom-left; horizontal, vertical
	Content           string       // the computed content property
	ListStylePosition ListStylePosition
	ListStyleType     string
	Isolation         bool
	// RunIn marks an inline-level box with display: run-in, which merges into
	// the block that follows it (CSS Display 3 section 5). Display holds inline.
	RunIn bool
	// InlineBlockItem marks an inline-block box that is also a list item
	// (display: inline flow-root list-item): it keeps its outside marker.
	InlineBlockItem bool
	// BidiDeclared marks a ::marker style whose unicode-bidi a rule set, so
	// the default isolation of markers does not replace it.
	BidiDeclared bool
	// SVGOverflowShown is set on an svg element whose author style says
	// overflow: visible; without one the element clips to its viewport
	// (SVG 2 section 8.8.2), which the cascade's sheet does not state. It is
	// set the same way on an img, embed, object or video element, whose
	// picture is cut at the content box unless the author says otherwise
	// (CSS Overflow 3 section 3, replaced elements).
	SVGOverflowShown bool
	ClipPath         string
	// ShapeOutside is the computed shape-outside text ("" for none); it is
	// read when a float is placed (see shapes.go). ShapeMargin is shape-margin
	// and ShapeThreshold shape-image-threshold, clamped to 0..1.
	ShapeOutside   string
	ShapeMargin    Length
	ShapeThreshold float64
	Contain        Containment
	// ContentHidden is content-visibility: hidden, whose contents make no boxes.
	ContentHidden bool
	// ContainIntrinsicW and ContainIntrinsicH are the lengths of
	// contain-intrinsic-width and -height in px, the size a box with size
	// containment has in place of its content's (zero for none).
	ContainIntrinsicW, ContainIntrinsicH float64
	// ContainIntrinsicWSet is true when contain-intrinsic-width is a length,
	// zero included, rather than none: a grid with size containment then takes
	// that width instead of the size of the tracks it declares.
	ContainIntrinsicWSet bool
	// ScrollbarWidth and ScrollbarGutter are the scrollbar-width and
	// scrollbar-gutter values; ContainsFixed marks a box that is the
	// containing block of fixed-position descendants (filter, will-change,
	// containment and the individual transform properties; transform is
	// read from Transform).
	ScrollbarWidth  ScrollbarWidth
	ScrollbarGutter ScrollbarGutter
	ContainsFixed   bool
	// BackdropRoot marks a box whose will-change names a property that forms
	// a backdrop root (Filter Effects 2 section 3.1), so that a backdrop-filter
	// inside it sees only what is painted inside the box.
	BackdropRoot bool
	// WillChangeContain marks a box whose will-change names contain, which
	// makes a stacking context as layout or paint containment would (CSS Will
	// Change 1 section 3).
	WillChangeContain bool
	// WillChangeFixed and WillChangePos mark will-change values that would
	// make the box a containing block for fixed (and absolute) descendants,
	// or for absolute ones only (position).
	WillChangeFixed, WillChangePos bool
	// WillChangeZ marks will-change: z-index, which makes a stacking context
	// only where a z-index other than auto would: on a positioned box or a
	// flex or grid item.
	WillChangeZ bool
	// OriginalInline is set on an out-of-flow box whose display was
	// inline-level before it was blockified.
	OriginalInline bool

	// Multi-column layout (CSS Multi-column 1). ColumnCount is 0 for auto;
	// ColumnWidth is meaningful when ColumnWidthSet. ColumnGap is auto for
	// normal (1em).
	ColumnCount    int
	ColumnWidth    float64
	ColumnWidthSet bool
	ColumnGap      Length
	ColumnFill     ColumnFill
	// ColumnHeight is column-height (CSS Multi-column 2) when ColumnHeightSet;
	// ColumnWrap is column-wrap.
	ColumnHeight    float64
	ColumnHeightSet bool
	ColumnWrap      ColumnWrap
	ColumnSpanAll   bool
	ColumnRuleWidth float64
	ColumnRuleStyle BorderStyle
	ColumnRuleColor Color
	// gap is the gap decoration (CSS Gap Decorations 1); nil when the element
	// declares none that paints.
	gap *gapStyle
	// Fragmentation (CSS Fragmentation 3). Orphans and Widows are inherited.
	BreakBefore, BreakAfter, BreakInside BreakValue
	Orphans, Widows                      int
	BoxDecorationClone                   bool

	// Generated content and lists (CSS Generated Content 3, CSS Lists 3):
	// the computed text of quotes, counter-reset, counter-increment and
	// counter-set, and of list-style-image.
	Quotes                                     string
	CounterReset, CounterIncrement, CounterSet string
	// CounterResetUA is set when counter-reset comes from the default style
	// sheet, so an ol's start and reversed attributes still apply (HTML
	// section 15.3.8); an author's own counter-reset overrides them.
	CounterResetUA bool
	ListStyleImage string

	// Replaced content (CSS Images 3): object-fit and object-position.
	ObjectFit ObjectFit
	// ImageOrientationNone is image-orientation: none, which draws images as
	// stored instead of turning them by their Exif orientation.
	ImageOrientationNone bool
	// ColorScheme is the computed color-scheme, as written.
	ColorScheme string
	// FrameSizing is the computed frame-sizing of a frame: auto,
	// content-width, content-height and the like (CSS Sizing 4).
	FrameSizing    string
	ObjectPosition [2]Length

	// Table holds the table properties.
	Table TableStyle

	// Paint holds the properties only painting reads (see style_paint.go).
	Paint PaintStyle

	// firstLine and firstLetter are the styles of the ::first-line and
	// ::first-letter pseudo-elements of a block container, nil when no rule
	// styles them.
	firstLine, firstLetter *Style

	// firstLetterOwn says which of the properties the letter takes from the
	// element it sits in, rather than from the block, the ::first-letter rules
	// themselves declare (the flOwn bits). It is set on the firstLetter style.
	firstLetterOwn uint8

	// firstLineAlt is the style an inline element has where it sits on the
	// first formatted line of a block that has a ::first-line style, when that
	// differs from its ordinary style: it inherits from the first-line style, so
	// lengths in em, ex and ch resolve against the first line's font (CSS
	// Pseudo-Elements 4 section 3.1).
	firstLineAlt *Style

	// zoom is the effective zoom (CSS Viewport zoom); zero is no zoom.
	zoom float64

	fontKw int8 // font-size keyword index + 1 when the size came from a keyword

	// src and srcDPR let a style be read again with another colour for
	// currentcolor (a ::first-line colour change repaints what the colour
	// reached). Nil for styles built without a computed style.
	src    *onehtml.ComputedStyle
	srcDPR float64
}

// NewStyle returns the initial values of every property.
func NewStyle() *Style {
	s := &Style{}
	s.setInitial()
	return s
}

func (s *Style) setInitial() {
	*s = Style{
		Width: Length{}, Height: Length{},
		MaxWidth: Length{Kind: LengthNone}, MaxHeight: Length{Kind: LengthNone},
		Opacity: 1, FontSize: 16, FontWeight: 400, FontStretch: 100,
		FontFamily: []string{"serif"}, LineHeightNormal: true,
		Color:             Color{0, 0, 0, 1},
		TabSize:           8,
		Orphans:           2,
		Widows:            2,
		ObjectPosition:    [2]Length{PercentLength(50), PercentLength(50)},
		TextAlign:         TextAlignStart,
		TextAlignLast:     TextAlignAuto,
		HyphenateCharAuto: true,
		TransformOrigin:   [2]Length{PercentLength(50), PercentLength(50)},
	}
	s.setFlexInitial()
	s.Grid.JustifySelf, s.Grid.AlignSelf = Alignment{Kind: AlignAuto}, Alignment{Kind: AlignAuto}
	for i := range s.Margin {
		s.Margin[i] = PxLength(0)
		s.Padding[i] = PxLength(0)
		s.BorderColor[i] = Color{0, 0, 0, 1}
	}
	for i := range s.BorderWidth {
		s.BorderWidth[i] = 3
	}
}

// InheritFrom copies the inherited properties of parent into s and leaves the
// rest as they are. Use it when building a styled tree by hand.
func (s *Style) InheritFrom(p *Style) {
	if p == nil {
		return
	}
	s.Direction = p.Direction
	// An anonymous box has the zoom of the box it belongs to, since the sizes
	// it inherits are already zoomed.
	s.zoom = p.zoom
	s.WritingMode, s.TextOrientation, s.TextCombine = p.WritingMode, p.TextOrientation, p.TextCombine
	s.Visible = p.Visible
	s.Pointer = p.Pointer
	s.Color = p.Color
	s.TextFill, s.HasTextFill = p.TextFill, p.HasTextFill
	s.FontFamily = p.FontFamily
	s.Lang = p.Lang
	s.FontSize, s.FontWeight, s.FontStyle, s.FontStretch = p.FontSize, p.FontWeight, p.FontStyle, p.FontStretch
	s.FontObliqueAngle = p.FontObliqueAngle
	s.FontNoSynthWeight, s.FontNoSynthStyle, s.FontNoKerning, s.FontNoLigatures = p.FontNoSynthWeight, p.FontNoSynthStyle, p.FontNoKerning, p.FontNoLigatures
	s.FontOpticalNone, s.FontVariations, s.FontFeatures = p.FontOpticalNone, p.FontVariations, p.FontFeatures
	s.FontSizeAdjust = p.FontSizeAdjust
	s.FontCaps, s.FontNoSynthSmallCaps = p.FontCaps, p.FontNoSynthSmallCaps
	s.FontNoSynthPosition = p.FontNoSynthPosition
	s.FontPalette, s.FontAlternates, s.FontLangOverride = p.FontPalette, p.FontAlternates, p.FontLangOverride
	s.TextSpacingTrim = p.TextSpacingTrim
	s.HangingPunctuation = p.HangingPunctuation
	s.Emph = p.Emph
	s.MathDepth, s.MathCompact = p.MathDepth, p.MathCompact
	s.RubyUnder = p.RubyUnder
	s.RubyStart = p.RubyStart
	s.RubyBetween = p.RubyBetween
	s.RubyOverhangNone = p.RubyOverhangNone
	s.RubyOverhangSpaces = p.RubyOverhangSpaces
	s.TextBoxEdge = p.TextBoxEdge
	s.TextAutospace = p.TextAutospace
	s.LineHeightNormal, s.LineHeight, s.LineHeightNumber = p.LineHeightNormal, p.LineHeight, p.LineHeightNumber
	if p.LineHeightNumber != 0 {
		s.LineHeight = p.LineHeightNumber * s.FontSize
	}
	s.LetterSpacing, s.WordSpacing = p.LetterSpacing, p.WordSpacing
	s.TextIndent, s.TextIndentHanging, s.TextIndentEachLine = p.TextIndent, p.TextIndentHanging, p.TextIndentEachLine
	s.TextAlign, s.TextAlignLast, s.TextJustifyNone = p.TextAlign, p.TextAlignLast, p.TextJustifyNone
	s.Collapse, s.NoWrap, s.OverflowWrap, s.WordBreak, s.LineBreakAnywhere = p.Collapse, p.NoWrap, p.OverflowWrap, p.WordBreak, p.LineBreakAnywhere
	s.LineBreak = p.LineBreak
	s.TextWrapBalance = p.TextWrapBalance
	s.HyphenateChar, s.HyphenateCharAuto = p.HyphenateChar, p.HyphenateCharAuto
	s.WordSpaceTransform = p.WordSpaceTransform
	s.Hyphens, s.TextTransform, s.TextFullWidth, s.TextFullSizeKana, s.TabSize, s.TabSizeIsLength = p.Hyphens, p.TextTransform, p.TextFullWidth, p.TextFullSizeKana, p.TabSize, p.TabSizeIsLength
	s.ListStylePosition, s.ListStyleType = p.ListStylePosition, p.ListStyleType
	s.ListStyleImage, s.Quotes = p.ListStyleImage, p.Quotes
	s.Orphans, s.Widows = p.Orphans, p.Widows
	s.ImageOrientationNone = p.ImageOrientationNone

	s.Table.inheritFrom(&p.Table)
}

// IsBlockLevel reports whether the display makes a block-level box.
func (s *Style) IsBlockLevel() bool {
	switch s.Display {
	case DisplayBlock, DisplayFlowRoot, DisplayListItem, DisplayFlex, DisplayGrid, DisplayTable:
		return true
	}
	return false
}

// IsOutOfFlow reports whether the box is absolutely positioned or floated.
func (s *Style) IsOutOfFlow() bool {
	return s.Position == PositionAbsolute || s.Position == PositionFixed || s.Float != FloatNone
}

// IsPositioned reports whether position is not static.
func (s *Style) IsPositioned() bool { return s.Position != PositionStatic }

// ComputedFrom returns the typed style of an element from onehtml's computed
// style. It is the HTML front end's single entry into style values.
func ComputedFrom(cs *onehtml.ComputedStyle, dpr float64) *Style {
	st := NewStyle()
	if cs != nil {
		parseComputed(st, cs, dpr)
	}
	return st
}

// computedFrom is ComputedFrom for a style of the page.
func (p *Page) computedFrom(cs *onehtml.ComputedStyle) *Style {
	st := ComputedFrom(cs, p.opts.DevicePixelRatio)
	if p.opts.Whole {
		st.unpin()
	}
	return st
}

// unpin has a box that a viewport would hold in place stay in the flow, still
// what the boxes in it are placed against, and its backgrounds with it.
func (s *Style) unpin() {
	if s.Position == PositionFixed || s.Position == PositionSticky {
		s.Position, s.Inset = PositionRelative, [4]Length{}
	}
	for i := range s.Paint.Layers {
		s.Paint.Layers[i].AttachFixed = false
	}
}

// isListItem reports whether the box generates a ::marker: a list item of any
// outer display type.
func (s *Style) isListItem() bool {
	return s.Display == DisplayListItem || s.Display == DisplayInlineListItem || s.InlineBlockItem && (s.Display == DisplayInlineBlock || s.Display == DisplayFlowRoot)
}
