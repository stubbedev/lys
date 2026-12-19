package onerender

import (
	"errors"
	"fmt"
	"iter"
	"math"
	"strconv"
)

// The display list is what the painter produces and every backend consumes:
// a flat, ordered, retained list of paint items for one frame or page, back to
// front. A backend (the CPU rasterizer, a PDF writer, a GPU renderer) can be
// written from this file and displaylist_damage.go alone; it never needs the
// layout trees or the style system.
//
// Space and units. Coordinates are CSS px in the root space of the page: x to
// the right, y downward, origin at the top-left of the viewport or page. A
// transform item changes the space of its content until its pop. The list
// knows nothing of device pixels; a backend multiplies by its device pixel
// ratio. Colours are sRGB with straight alpha. Rectangles with a zero,
// negative or NaN size are empty and paint nothing.
//
// Structure. Leaf items paint. Scope items come in a push and a pop and nest
// strictly like brackets, at most [ListMaxScopeDepth] deep; any clip push closes
// with [ItemPopClip], a 3D transform with [ItemPopTransform]. Nothing in the
// list recurses on nesting depth.
//
// Versions. Major is [DisplayListMajor]; a reader of another major must refuse
// the list. A minor release only adds kinds, properties and enum members.
// [DisplayList.RequiredMinor] is the lowest minor a reader needs for one
// particular list; a reader of a lower minor must refuse it, because masks,
// filters and host scopes change what everything inside them looks like.

// Format version of the display list.
const (
	DisplayListMajor = 1
	DisplayListMinor = 3
)

// Limits of one list; a refused add leaves the list as it was.
const (
	ListMaxScopeDepth    = 256
	ListMaxItems         = 1 << 20
	ListMaxPathVerbs     = 1 << 20
	ListMaxVerbs         = 8 << 20
	ListMaxGlyphs        = 4 << 20
	ListMaxText          = 8 << 20
	ListMaxGradientStops = 1024
	ListMaxGradients     = 1 << 18
	ListMaxFaces         = 4096
	ListMaxCoordinate    = 1e9
	ListMaxFilterOps     = 32
	ListMaxMaskLayers    = 16
	ListMaxStrings       = 1 << 20
	ListMaxBlur          = 4096
	maxSVGMarkup         = 1 << 20
)

// ItemKind says what an [Item] is. The numbers are part of the format.
type ItemKind uint8

// The item kinds. 1 to 15 are leaves, 16 to 31 the original scopes, 32 to 63
// the effects added after 1.0.
const (
	ItemFillRect        ItemKind = 1
	ItemFillRoundedRect ItemKind = 2
	ItemFillPath        ItemKind = 3
	ItemBorder          ItemKind = 4
	ItemBoxShadow       ItemKind = 5
	ItemImage           ItemKind = 6
	ItemGlyphRun        ItemKind = 7
	ItemSVG             ItemKind = 8
	ItemPushClipRect    ItemKind = 16
	ItemPushClipRRect   ItemKind = 17
	ItemPushClipPath    ItemKind = 18
	ItemPopClip         ItemKind = 19
	ItemPushTransform   ItemKind = 20
	ItemPopTransform    ItemKind = 21
	ItemPushGroup       ItemKind = 22
	ItemPopGroup        ItemKind = 23
	ItemBeginTag        ItemKind = 24
	ItemEndTag          ItemKind = 25
	ItemPushFilter      ItemKind = 32
	ItemPopFilter       ItemKind = 33
	ItemPushMask        ItemKind = 34
	ItemPopMask         ItemKind = 35
	ItemPushMaskLayer   ItemKind = 36
	ItemPopMaskLayer    ItemKind = 37
	ItemBackdropFilter  ItemKind = 38
	ItemPushTransform3D ItemKind = 40
	ItemPushHost        ItemKind = 41
	ItemPopHost         ItemKind = 42
)

var itemKindNames = map[ItemKind]string{
	ItemFillRect: "FillRect", ItemFillRoundedRect: "FillRoundedRect", ItemFillPath: "FillPath",
	ItemBorder: "Border", ItemBoxShadow: "BoxShadow", ItemImage: "Image", ItemGlyphRun: "GlyphRun", ItemSVG: "SVG",
	ItemPushClipRect: "PushClipRect", ItemPushClipRRect: "PushClipRRect", ItemPushClipPath: "PushClipPath",
	ItemPopClip: "PopClip", ItemPushTransform: "PushTransform", ItemPopTransform: "PopTransform",
	ItemPushGroup: "PushGroup", ItemPopGroup: "PopGroup", ItemBeginTag: "BeginTag", ItemEndTag: "EndTag",
	ItemPushFilter: "PushFilter", ItemPopFilter: "PopFilter", ItemPushMask: "PushMask", ItemPopMask: "PopMask",
	ItemPushMaskLayer: "PushMaskLayer", ItemPopMaskLayer: "PopMaskLayer", ItemBackdropFilter: "BackdropFilter",
	ItemPushTransform3D: "PushTransform3D", ItemPushHost: "PushHost", ItemPopHost: "PopHost",
}

// String returns the name of the kind without the Item prefix, such as
// "FillRect", and "ItemKind(n)" for a number that is no kind.
func (k ItemKind) String() string {
	if n, ok := itemKindNames[k]; ok {
		return n
	}
	return "ItemKind(" + strconv.Itoa(int(k)) + ")"
}

// IsPush reports whether the kind opens a scope.
func (k ItemKind) IsPush() bool {
	switch k {
	case ItemPushClipRect, ItemPushClipRRect, ItemPushClipPath, ItemPushTransform, ItemPushGroup, ItemBeginTag,
		ItemPushFilter, ItemPushMask, ItemPushMaskLayer, ItemPushTransform3D, ItemPushHost:
		return true
	}
	return false
}

// IsPop reports whether the kind closes a scope.
func (k ItemKind) IsPop() bool {
	switch k {
	case ItemPopClip, ItemPopTransform, ItemPopGroup, ItemEndTag, ItemPopFilter, ItemPopMask, ItemPopMaskLayer, ItemPopHost:
		return true
	}
	return false
}

// PopOf returns the pop kind that closes a push kind (0 for other kinds).
func PopOf(k ItemKind) ItemKind {
	switch k {
	case ItemPushClipRect, ItemPushClipRRect, ItemPushClipPath:
		return ItemPopClip
	case ItemPushTransform, ItemPushTransform3D:
		return ItemPopTransform
	case ItemPushGroup:
		return ItemPopGroup
	case ItemBeginTag:
		return ItemEndTag
	case ItemPushFilter:
		return ItemPopFilter
	case ItemPushMask:
		return ItemPopMask
	case ItemPushMaskLayer:
		return ItemPopMaskLayer
	case ItemPushHost:
		return ItemPopHost
	}
	return 0
}

// minor returns the format minor an item kind needs.
func (k ItemKind) minor() int {
	switch k {
	case ItemSVG, ItemPushFilter, ItemPopFilter, ItemPushMask, ItemPopMask, ItemPushMaskLayer, ItemPopMaskLayer, ItemBackdropFilter, ItemPushTransform3D:
		return 2
	case ItemPushHost, ItemPopHost:
		return 3
	}
	return 0
}

// ItemID identifies an item. Zero is reserved and means none. The painter
// chooses ids so that repainting an unchanged box emits the same id; by
// convention an id packs owner<<32 | part<<16 | sub (see [MakeItemID]).
type ItemID uint64

// MakeItemID packs an owner (one per box or text run), a part (one per thing
// the owner paints) and a sub-index (one per repeat).
func MakeItemID(owner uint32, part, sub uint16) ItemID {
	return ItemID(owner)<<32 | ItemID(part)<<16 | ItemID(sub)
}

// Owner, Part and Sub unpack an id made by [MakeItemID].
func (id ItemID) Owner() uint32 { return uint32(id >> 32) }

// Part is the part number of a packed id.
func (id ItemID) Part() uint16 { return uint16(id >> 16) }

// Sub is the sub-index of a packed id.
func (id ItemID) Sub() uint16 { return uint16(id) }

// Radii are the eight corner radii of a rounded rectangle: a horizontal and a
// vertical radius for the top-left, top-right, bottom-right and bottom-left
// corners, in that order. The list stores them already limited as CSS
// Backgrounds 3 section 5.5 says, so a backend draws them as they are. A corner
// whose horizontal or vertical radius is zero is square.
type Radii [8]float64

// IsZero reports whether every corner is square.
func (r Radii) IsZero() bool {
	for i := 0; i < 8; i += 2 {
		if r[i] > 0 && r[i+1] > 0 {
			return false
		}
	}
	return true
}

// Limit returns the radii after CSS Backgrounds 3 section 5.5: negative radii
// become zero, and when the radii on any side add up to more than the side,
// all are multiplied by the one factor that makes the worst side fit. w and h
// are the rectangle's size.
func (r Radii) Limit(w, h float64) Radii {
	for i := range r {
		if !(r[i] > 0) {
			r[i] = 0
		}
	}
	f := 1.0
	side := func(a, b, l float64) {
		if s := a + b; s > l && s > 0 {
			if v := l / s; v < f {
				f = v
			}
		}
	}
	side(r[0], r[2], w)
	side(r[6], r[4], w)
	side(r[1], r[7], h)
	side(r[3], r[5], h)
	if f < 1 {
		if f < 0 {
			f = 0
		}
		for i := range r {
			r[i] = float64(r[i] * f)
		}
	}
	return r
}

// Matrix is a 2D affine transform: x' = a*x + c*y + e, y' = b*x + d*y + f,
// stored as [a b c d e f], the order of CSS matrix(), SVG and canvas
// transforms. A point is a column vector multiplied from the left, and
// [Matrix.Mul] composes in the usual way, so m.Mul(n) applies n first. It
// holds the same six numbers in the same order as oneimage's Matrix3x2, but
// composes the other way round: oneimage's m.Mul(n) applies m first. A
// transform item's matrix maps the content's space to its parent's;
// transform-origin is already folded in.
//
// [Matrix3D] lists its sixteen numbers in the order of CSS matrix3d(), which
// is column by column, and the two types agree: a Matrix [a b c d e f] is the
// Matrix3D [a b 0 0, c d 0 0, 0 0 1 0, e f 0 1].
type Matrix [6]float64

// IdentityMatrix is the matrix that changes nothing.
var IdentityMatrix = Matrix{1, 0, 0, 1, 0, 0}

// Mul returns the matrix that applies n first and then m.
func (m Matrix) Mul(n Matrix) Matrix { return Matrix(affine(m).mul(affine(n))) }

// Apply maps a point.
func (m Matrix) Apply(x, y float64) (float64, float64) { return affine(m).apply(x, y) }

// Matrix3D is a 4x4 transform. Its sixteen numbers are in the order CSS
// matrix3d() lists them: the first four are the first column, and so on, so
// the translation is [12], [13], [14]. Read as a row-major matrix (element
// [4*r+c]) it is in row-vector form: a point (x, y, z, 1) is multiplied from
// the left, x' = x*m[0] + y*m[4] + z*m[8] + m[12]. [Matrix3D.Mul] composes as
// [Matrix.Mul] does.
type Matrix3D [16]float64

// IdentityMatrix3D is the matrix that changes nothing.
var IdentityMatrix3D = Matrix3D{1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1}

// Mul returns the matrix that applies n first and then m.
func (m Matrix3D) Mul(n Matrix3D) Matrix3D { return Matrix3D(mat4(m).mul(mat4(n))) }

// Apply maps the point (x, y, z) and returns the homogeneous result
// (x', y', z', w). Divide by w for the projected point; w is 1 unless the
// matrix has perspective, and is not positive for a point behind the viewer.
func (m Matrix3D) Apply(x, y, z float64) (px, py, pz, w float64) {
	px = float64(m[0]*x) + float64(m[4]*y) + float64(m[8]*z) + m[12]
	py = float64(m[1]*x) + float64(m[5]*y) + float64(m[9]*z) + m[13]
	pz = float64(m[2]*x) + float64(m[6]*y) + float64(m[10]*z) + m[14]
	w = float64(m[3]*x) + float64(m[7]*y) + float64(m[11]*z) + m[15]
	return
}

// PaintKind says how a fill is coloured.
type PaintKind uint8

// The paint kinds.
const (
	PaintSolid PaintKind = iota
	PaintLinear
	PaintRadial
	PaintConic
)

// Paint is a solid colour or a gradient created on the same list with
// [DisplayList.AddGradient]. A gradient paint is valid only for its list and
// until the list is cleared.
type Paint struct {
	Kind PaintKind
	// Color is the colour of a solid paint.
	Color Color
	// Gradient indexes the list's gradients when Kind is not PaintSolid.
	Gradient int32
}

// SolidPaint returns a solid paint.
func SolidPaint(c Color) Paint { return Paint{Color: c} }

// Gradient describes a gradient in the coordinates of the item that uses it:
// the painter has already resolved the gradient box, the ending shape, angles
// and calc() lengths.
//
// Linear: From to To is the gradient line; t is the projection of the point on
// it, 0 at From and 1 at To (CSS Images 3 section 3.1). Radial: From is the
// centre and To holds the radii (rx, ry); t is the elliptical distance
// (section 3.2). Conic: From is the centre and Angle the start angle in
// radians, clockwise from up; t is the angle in turns (CSS Images 4 section
// 3.3).
//
// Stops hold (offset, colour) after the colour-stop fix-up of CSS Images 3
// section 3.4.3 with transition hints expanded; the list only raises an offset
// that is below its predecessor. Colours interpolate linearly in premultiplied
// sRGB between stops; before the first and after the last stop the end colours
// hold unless Repeating. A zero-length linear line or a zero radius paints the
// last stop everywhere; a repeating gradient whose first and last offsets
// coincide paints the average colour.
type Gradient struct {
	Kind      PaintKind
	From, To  [2]float64
	Angle     float64
	Repeating bool
	stops     [2]int32 // start, count in the list's stop pool
}

// GradientStop is one stop of a gradient.
type GradientStop struct {
	Offset float64
	Color  Color
}

// BlendMode is a CSS mix-blend-mode.
type BlendMode uint8

// The blend modes, in the order of CSS Compositing 1 section 10 plus the
// non-separable ones and plus-lighter.
const (
	BlendNormal BlendMode = iota
	BlendMultiply
	BlendScreen
	BlendOverlay
	BlendDarken
	BlendLighten
	BlendColorDodge
	BlendColorBurn
	BlendHardLight
	BlendSoftLight
	BlendDifference
	BlendExclusion
	BlendHue
	BlendSaturation
	BlendColor
	BlendLuminosity
	BlendPlusLighter
	blendCount
)

var blendNames = [...]string{"normal", "multiply", "screen", "overlay", "darken", "lighten", "color-dodge", "color-burn",
	"hard-light", "soft-light", "difference", "exclusion", "hue", "saturation", "color", "luminosity", "plus-lighter"}

// String returns the CSS keyword.
func (b BlendMode) String() string {
	if int(b) < len(blendNames) {
		return blendNames[b]
	}
	return "normal"
}

// ParseBlendMode maps a mix-blend-mode keyword to a mode.
func ParseBlendMode(s string) (BlendMode, bool) {
	for i, n := range blendNames {
		if n == s {
			return BlendMode(i), true
		}
	}
	return BlendNormal, false
}

// Sampling is how an image is resampled.
type Sampling uint8

// The sampling modes.
const (
	// SampleSmooth is bilinear or better.
	SampleSmooth Sampling = iota
	// SamplePixelated is nearest neighbour (image-rendering: pixelated and
	// crisp-edges).
	SamplePixelated
)

// FillRule is a path fill rule.
type FillRule uint8

// The fill rules.
const (
	FillNonZero FillRule = iota
	FillEvenOdd
)

// PathVerb is a path verb.
type PathVerb uint8

// The path verbs and the number of coordinates each takes: Move 2, Line 2,
// Quad 4 (control, end), Cubic 6 (control 1, control 2, end), Close 0.
const (
	VerbMove PathVerb = iota
	VerbLine
	VerbQuad
	VerbCubic
	VerbClose
)

// Coords returns how many numbers the verb takes.
func (v PathVerb) Coords() int {
	switch v {
	case VerbMove, VerbLine:
		return 2
	case VerbQuad:
		return 4
	case VerbCubic:
		return 6
	}
	return 0
}

// Path is a sequence of figures: each starts with a Move and may end with a
// Close; after a Close the next figure starts with a new Move. The slices
// returned by a list belong to the list and stay valid until it is cleared.
type Path struct {
	Verbs  []PathVerb
	Coords []float64
}

// PathBuilder builds a [Path]; reuse one with Reset to avoid allocation.
type PathBuilder struct{ P Path }

// Reset empties the builder and keeps its storage.
func (b *PathBuilder) Reset() { b.P.Verbs, b.P.Coords = b.P.Verbs[:0], b.P.Coords[:0] }

// MoveTo starts a figure.
func (b *PathBuilder) MoveTo(x, y float64) {
	b.P.Verbs = append(b.P.Verbs, VerbMove)
	b.P.Coords = append(b.P.Coords, x, y)
}

// LineTo adds a line.
func (b *PathBuilder) LineTo(x, y float64) {
	b.P.Verbs = append(b.P.Verbs, VerbLine)
	b.P.Coords = append(b.P.Coords, x, y)
}

// QuadTo adds a quadratic curve.
func (b *PathBuilder) QuadTo(cx, cy, x, y float64) {
	b.P.Verbs = append(b.P.Verbs, VerbQuad)
	b.P.Coords = append(b.P.Coords, cx, cy, x, y)
}

// CubicTo adds a cubic curve.
func (b *PathBuilder) CubicTo(c1x, c1y, c2x, c2y, x, y float64) {
	b.P.Verbs = append(b.P.Verbs, VerbCubic)
	b.P.Coords = append(b.P.Coords, c1x, c1y, c2x, c2y, x, y)
}

// Close closes the figure.
func (b *PathBuilder) Close() { b.P.Verbs = append(b.P.Verbs, VerbClose) }

// Bounds returns the bounding box of every control point.
func (p Path) Bounds() Rect {
	if len(p.Coords) < 2 {
		return Rect{}
	}
	x0, y0, x1, y1 := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for i := 0; i+1 < len(p.Coords); i += 2 {
		x, y := p.Coords[i], p.Coords[i+1]
		x0, x1 = math.Min(x0, x), math.Max(x1, x)
		y0, y1 = math.Min(y0, y), math.Max(y1, y)
	}
	return Rect{x0, y0, x1 - x0, y1 - y0}
}

func (p Path) check() error {
	n := 0
	started := false
	for _, v := range p.Verbs {
		switch v {
		case VerbMove:
			started = true
		case VerbLine, VerbQuad, VerbCubic:
			if !started {
				return fmt.Errorf("%w: a figure must start with a move", ErrListStructure)
			}
		case VerbClose:
			if !started {
				return fmt.Errorf("%w: close without a figure", ErrListStructure)
			}
			started = false
		default:
			return fmt.Errorf("%w: unknown path verb %d", ErrListStructure, v)
		}
		n += v.Coords()
	}
	if n != len(p.Coords) {
		return fmt.Errorf("%w: %d coordinates for the verbs, want %d", ErrListStructure, len(p.Coords), n)
	}
	if len(p.Verbs) > ListMaxPathVerbs {
		return fmt.Errorf("%w: path has %d verbs", ErrLimit, len(p.Verbs))
	}
	for _, c := range p.Coords {
		if !okCoord(c) {
			return fmt.Errorf("%w: path coordinate %v", ErrListRange, c)
		}
	}
	return nil
}

// BorderSide is one side of a border: a CSS border-style, a width in px and
// a colour. A side that paints nothing has style [BorderNone] and width 0.
type BorderSide struct {
	Style BorderStyle
	Width float64
	Color Color
}

// BorderData is the payload of a [ItemBorder]: the ring between the border
// edge (the item's Rect and Radii) and the padding edge (the rect pulled in by
// the side widths, with each radius reduced by the adjacent width), after CSS
// Backgrounds 3 sections 4 and 5. Sides are top, right, bottom, left. Each
// side owns the part of the ring on its side of the corner diagonals. A side
// is not drawn when its width is zero, its style is none or hidden, or its
// colour is transparent. When all four sides are solid with one colour the
// ring is one shape with no seams.
type BorderData struct{ Sides [4]BorderSide }

// ShadowData is the payload of an [ItemBoxShadow] (CSS Backgrounds 3 section
// 7). Outer: Rect and Radii are the border box; the shadow shape is the rect
// moved by Offset and grown by Spread, each non-zero radius grown by Spread
// and floored at zero, blurred and painted in Color, but not inside the border
// box. Inset: Rect and Radii are the padding box; the shadow is the part of the
// padding box outside the hole (the rect moved by Offset and shrunk by Spread),
// blurred and clipped to the padding box. The blur is a Gaussian of standard
// deviation Blur/2; zero is a hard edge.
type ShadowData struct {
	Color  Color
	Offset [2]float64
	Blur   float64
	Spread float64
	Inset  bool
}

// ImageHandle names an image the host resolved; the list never holds pixels.
// The host maps handles to pixels or textures when it draws, and says when the
// pixels behind a handle changed ([DisplayList.InvalidateImage]).
type ImageHandle int32

// ImageData is the payload of an [ItemImage]: the part Src (in the image's own
// pixels; empty means the whole image) is scaled to fill the item's Rect
// exactly. A backend never samples outside Src: the edge texels repeat. When
// Tiled, Rect is the tile and it repeats across TileArea: tile (i, j) is Rect
// moved by (i*(w+Gap[0]), j*(h+Gap[1])) for every integer i and j, and only the
// part inside TileArea is drawn.
//
// Host is the opaque handle the host's [ImageInfo] gave for the image (zero
// when it gave none): a GPU host looks its texture up by it and never needs
// the page's pixels.
type ImageData struct {
	Image    ImageHandle
	Host     uint64
	Src      Rect
	Sampling Sampling
	Tiled    bool
	TileArea Rect
	Gap      [2]float64
}

// SVGData is the payload of an [ItemSVG]: serialized inline <svg> markup drawn
// as an image exactly the size of the item's Rect (the backend replaces the
// root's width and height and keeps viewBox and preserveAspectRatio);
// currentColor is Color. Key is a 64-bit content key over the markup and the
// colour, the same in every list and process, for host-side caching.
type SVGData struct {
	Markup string
	Color  Color
	Key    uint64
}

// RunData is the payload of an [ItemGlyphRun]: glyphs of one face, size and
// colour. Glyph i has id Glyph(i) and its pen position is
// (Origin[0]+X[i], Origin[1]+Y[i]) with Y positive downward; glyphs are in
// visual order, left to right on screen. The face's outline for the glyph id,
// in font units with y up, scales by Size/unitsPerEm and flips to y down; fill
// with the non-zero rule in Color. Text is the source text in logical order and
// Clusters[i] the byte index into Text of the cluster that produced glyph i;
// glyphs of one cluster share a value, values do not decrease along the glyphs
// of a left-to-right run and do not increase along those of a right-to-left
// one (RTL). Blur, when above zero, makes the run a text-shadow: drawn
// blurred by a Gaussian of standard deviation Blur/2. SynthBold and
// SynthSlant say the run's face stands in for a bold or italic one the font
// family lacks (CSS Fonts 4 section 5.1, font-synthesis): a drawer widens each
// outline evenly by between a thirty-second and a twenty-fourth of Size (the
// smaller the type, the more) and shears it right about the baseline by
// SynthSlant (the tangent of the slant angle; zero for none); colour bitmap
// glyphs are sheared but not widened. Both leave the advances alone. A reader
// that does not know them draws the plain face.
type RunData struct {
	Face      *FontFace
	FaceIndex int32
	Size      float64
	Origin    [2]float64
	Color     Color
	Text      string
	RTL       bool
	Blur      float64
	SynthBold bool
	// SynthSlant is the tangent of the slant given to a face with no italic.
	SynthSlant float64
	first, n   int32
}

// TagRole is a PDF structure type (ISO 32000-2 section 14.8.4) or Artifact.
type TagRole string

// Tag roles the painter emits.
const (
	TagDocument   TagRole = "Document"
	TagPart       TagRole = "Part"
	TagSect       TagRole = "Sect"
	TagDiv        TagRole = "Div"
	TagP          TagRole = "P"
	TagSpan       TagRole = "Span"
	TagL          TagRole = "L"
	TagLI         TagRole = "LI"
	TagLbl        TagRole = "Lbl"
	TagLBody      TagRole = "LBody"
	TagTable      TagRole = "Table"
	TagTR         TagRole = "TR"
	TagTH         TagRole = "TH"
	TagTD         TagRole = "TD"
	TagTHead      TagRole = "THead"
	TagTBody      TagRole = "TBody"
	TagTFoot      TagRole = "TFoot"
	TagFigure     TagRole = "Figure"
	TagCaption    TagRole = "Caption"
	TagLink       TagRole = "Link"
	TagBlockQuote TagRole = "BlockQuote"
	TagCode       TagRole = "Code"
	TagForm       TagRole = "Form"
	TagNote       TagRole = "Note"
	TagReference  TagRole = "Reference"
	TagTOC        TagRole = "TOC"
	TagTOCI       TagRole = "TOCI"
	TagFormula    TagRole = "Formula"
	TagArtifact   TagRole = "Artifact"
)

// TagData is the payload of an [ItemBeginTag]: structure, no pixels. Alt is
// the alternative text, Link the destination of a Link, Lang a BCP 47 tag when
// it differs from the parent's. ColSpan and RowSpan (1 when zero) are the spans
// of a TH or TD. Tags never change what is drawn and are not part of the
// context hash, so changing one causes no damage.
type TagData struct {
	Role            TagRole
	Alt, Link, Lang string
	// Scope is the scope attribute of a TH ("row", "col", "rowgroup",
	// "colgroup"), lower-cased, empty when absent.
	Scope string
	// Element is the HTML element name the tag was made for ("pre", "dd",
	// "th"), or "::marker" for a list marker; empty for a tag a program
	// built itself. Writers that map elements to structure types more
	// finely than Role read it.
	Element          string
	ColSpan, RowSpan int
}

// FilterKind is a filter function.
type FilterKind uint8

// The filter functions of Filter Effects 1 section 5.
const (
	FilterBlur FilterKind = iota
	FilterBrightness
	FilterContrast
	FilterGrayscale
	FilterInvert
	FilterOpacity
	FilterSaturate
	FilterSepia
	FilterHueRotate
	FilterDropShadow
	// FilterSVG runs the SVG filter element named by Ref, whose markup is in
	// Defs, over the content (Filter Effects 1 section 4).
	FilterSVG
)

// FilterOp is one operation of a filter chain. A is the standard deviation in
// CSS px for blur (at most 4096), the amount for the colour functions, the
// angle in radians for hue-rotate and the x offset for drop-shadow; B is the y
// offset and C the standard deviation of a drop-shadow, whose colour is Color.
//
// A FilterSVG operation uses the other fields: Ref is the filter element's id,
// Defs the markup of the element and what it references, Box the reference
// box (the element's border box, which objectBoundingBox units refer to) and
// Region a rectangle that holds the filter region, both in the local space of
// the scope.
type FilterOp struct {
	Kind    FilterKind
	A, B, C float64
	Color   Color
	Ref     string
	Defs    string
	Box     Rect
	Region  Rect
}

// outset returns how far the operation reaches beyond its input, in px.
func (o FilterOp) outset() float64 {
	switch o.Kind {
	case FilterBlur:
		return 3 * o.A
	case FilterDropShadow:
		return float64(3*o.C) + math.Max(math.Abs(o.A), math.Abs(o.B))
	}
	return 0
}

// MaskMode says how a mask layer's image gives coverage.
type MaskMode uint8

// The mask modes: coverage is the alpha, or the luminance times the alpha.
const (
	MaskAlpha MaskMode = iota
	MaskLuminance
)

// MaskComposite says how a mask layer combines with the layers before it
// (CSS Masking 1 section 6.2): source over, source out, source in, xor.
type MaskComposite uint8

// The mask composite operators.
const (
	MaskCompositeAdd MaskComposite = iota
	MaskCompositeSubtract
	MaskCompositeIntersect
	MaskCompositeExclude
)

// Item is one entry of a display list. Which fields mean something depends on
// Kind:
//
//	FillRect, FillRoundedRect, FillPath: Rect (the path's bounds for a path),
//	  Radii (rounded rect), Paint, Rule (path), Bleed (rounded rect)
//	Border: Rect (border box), Radii (outer)
//	BoxShadow, Image, SVG, GlyphRun, BackdropFilter: Rect, Radii (shadow,
//	  backdrop)
//	PushClipRect/RRect/Path: Rect, Radii, Rule
//	PushTransform: Matrix; PushTransform3D: see [DisplayList.Matrix3D]
//	PushGroup: Opacity (0..1), Blend
//	PushMaskLayer: Mode, Composite
//	PushHost: Host
//
// The rest of each payload sits in a side table read through the list's
// accessors with the item's index. Derived fields are filled in as items are
// added and by patching; read them, never write them.
type Item struct {
	Kind ItemKind
	ID   ItemID
	// Node is the element the item was painted for, NoNode when none.
	Node  NodeID
	Rect  Rect
	Radii Radii
	Paint Paint
	// Bleed is how far inside Rect a backend draws the edge of a rounded
	// fill, in CSS px; see [DisplayList.FillRoundedRectBleed].
	Bleed     float64
	Opacity   float64
	Blend     BlendMode
	Matrix    Matrix
	Host      int32
	Mode      MaskMode
	Composite MaskComposite
	Rule      FillRule

	// Local is the area the item can touch in the space it is painted in
	// (for a clip push, its shape), conservative: never smaller than the ink.
	// Root is Local through the enclosing transforms intersected with the
	// enclosing clips, empty when nothing can show; only items that paint have
	// one. Layer is Local through the enclosing transforms, widened by the
	// enclosing filters' reach and not clipped, for sizing layers.
	Local, Root, Layer Rect
	// Parent is the index of the innermost enclosing push, or -1. Match is
	// the index of the pop of a push, or of the push of a pop, or -1 while open.
	Parent, Match int32
	// Content hashes the item's own payload; Context hashes the kinds and
	// parameters of every enclosing clip, transform, group, filter, mask and
	// host scope (not tags). Equal hashes mean unchanged.
	Content, Context uint64

	aux int32
}

// Errors of the list. Every error from this package's list operations wraps
// one of them, or [ErrLimit] when a limit of the list stopped it; test with
// errors.Is.
var (
	ErrListUnclosed    = errors.New("onerender: display list has an open scope")
	ErrListMismatch    = errors.New("onerender: display list pop does not close the innermost scope")
	ErrListID          = errors.New("onerender: display list id is zero or duplicate")
	ErrListRange       = errors.New("onerender: display list coordinate is not finite or beyond 1e9")
	ErrListStructure   = errors.New("onerender: display list structure is invalid")
	ErrListPatchTarget = errors.New("onerender: display list patch target is missing, of another kind, or open")
)

func okCoord(v float64) bool {
	return !math.IsNaN(v) && v >= -ListMaxCoordinate && v <= ListMaxCoordinate
}

func okRect(r Rect) bool { return okCoord(r.X) && okCoord(r.Y) && okCoord(r.W) && okCoord(r.H) }

// scope is one open push on the build stack, with the state derived for the
// items inside it.
type scope struct {
	idx     int32
	kind    ItemKind
	m       affine
	proj    int32 // index into the 3D pool of the projection in force, or -1
	clip    Rect
	hasClip bool
	ctx     uint64
	outset  float64
	layerM  affine // transform up to the nearest projection
	layers  int32  // mask layers opened directly inside a mask
}

// DisplayList is an ordered list of items with pooled storage. Clear resets
// the counts and keeps the arrays, so refilling a list of the same shape
// allocates nothing. A DisplayList is not safe for concurrent use.
//
// The zero DisplayList is an empty list ready to use; [NewDisplayList] is the
// same thing as a pointer.
type DisplayList struct {
	items []Item
	stack []scope
	tmp   []scope
	ids   map[ItemID]int32
	node  NodeID
	err   error // the first error an adder returned

	gradients []Gradient
	stops     []GradientStop
	verbs     []PathVerb
	coords    []float64
	borders   []BorderData
	shadows   []ShadowData
	images    []ImageData
	svgs      []SVGData
	runs      []RunData
	glyphs    []uint16
	gx, gy    []float64
	clusters  []int32
	tags      []TagData
	filters   []FilterOp
	ranges    [][2]int32 // filter ranges and path ranges by aux
	mats3     []Matrix3D
	faces     []*FontFace

	// hbias is added to the image handles stored while a nested document is
	// painted, and frames says the list holds such documents.
	hbias  ImageHandle
	frames bool

	textUnits int
	strings   int // alternative texts, link targets and languages of tags
	minor     int
	pathVerbs int

	// stamp counts the changes made to the list, and paintedBy and mark say
	// which page paint made it as it is: a page whose state has not moved
	// since then has nothing to paint again.
	stamp     uint64
	paintedBy *Page
	mark      paintMark
}

// NewDisplayList returns an empty list.
func NewDisplayList() *DisplayList {
	return &DisplayList{ids: map[ItemID]int32{}}
}

// Clear empties the list and keeps its storage.
func (l *DisplayList) Clear() {
	l.stamp++
	l.paintedBy = nil
	l.hbias, l.frames = 0, false
	l.items = l.items[:0]
	l.stack = l.stack[:0]
	clear(l.ids)
	l.gradients, l.stops = l.gradients[:0], l.stops[:0]
	l.verbs, l.coords = l.verbs[:0], l.coords[:0]
	l.borders, l.shadows, l.images, l.svgs = l.borders[:0], l.shadows[:0], l.images[:0], l.svgs[:0]
	l.glyphs, l.gx, l.gy, l.clusters = l.glyphs[:0], l.gx[:0], l.gy[:0], l.clusters[:0]
	for i := range l.runs {
		l.runs[i] = RunData{}
	}
	l.runs = l.runs[:0]
	for i := range l.tags {
		l.tags[i] = TagData{}
	}
	l.tags = l.tags[:0]
	for i := range l.svgs[:cap(l.svgs)] {
		l.svgs[:cap(l.svgs)][i] = SVGData{}
	}
	l.filters, l.ranges, l.mats3 = l.filters[:0], l.ranges[:0], l.mats3[:0]
	for i := range l.faces {
		l.faces[i] = nil
	}
	l.faces = l.faces[:0]
	l.textUnits, l.minor, l.pathVerbs, l.strings = 0, 0, 0, 0
	l.node = NoNode
	l.err = nil
}

// Len returns the number of items.
func (l *DisplayList) Len() int { return len(l.items) }

// Item returns the item at index i. The pointer is valid until the list is
// next changed.
func (l *DisplayList) Item(i int) *Item { return &l.items[i] }

// Items returns every item in paint order. The slice belongs to the list.
func (l *DisplayList) Items() []Item { return l.items }

// All returns the items in paint order with their indexes, for a range loop;
// the index is what the payload accessors ([DisplayList.BorderOf] and the
// like) take. The *Item points into the list and is valid until the list
// changes; the list must not be changed during the loop.
func (l *DisplayList) All() iter.Seq2[int, *Item] {
	return func(yield func(int, *Item) bool) {
		for i := range l.items {
			if !yield(i, &l.items[i]) {
				return
			}
		}
	}
}

// OpenDepth returns the number of scopes still open.
func (l *DisplayList) OpenDepth() int { return len(l.stack) }

// RequiredMinor returns the lowest format minor a reader needs to draw this
// list; a list of 1.0 items only has 0 whatever library made it.
func (l *DisplayList) RequiredMinor() int { return l.minor }

// SetNode sets the element the following items are painted for; NoNode clears
// it.
func (l *DisplayList) SetNode(n NodeID) { l.node = n }

// Find returns the index of the item with the id, or -1.
func (l *DisplayList) Find(id ItemID) int {
	if i, ok := l.ids[id]; ok {
		return int(i)
	}
	return -1
}

// Validate reports the first error an adder returned since the list was last
// cleared ([DisplayList.Err]), and an error matching [ErrListUnclosed] when a
// scope is still open; with both, the error matches both.
func (l *DisplayList) Validate() error {
	if len(l.stack) > 0 {
		open := fmt.Errorf("%w: %d open", ErrListUnclosed, len(l.stack))
		if l.err != nil {
			return errors.Join(l.err, open)
		}
		return open
	}
	return l.err
}

// settleErr ends a page paint: the painter drops what a limit refuses, as
// documented for each limit, so only an open scope makes the list invalid.
func (l *DisplayList) settleErr() error {
	l.err = nil
	return l.Validate()
}

// Err returns the first error that an adder or patch method returned since
// the list was created or last cleared, nil when there was none. Every adder
// also returns its error, so a painter may ignore the returns while it builds
// and check once at the end, as with a bufio.Writer. A failed adder changes
// nothing in the list. A pop that does not match the innermost scope is not
// kept: the scope it failed to close shows as an open scope in
// [DisplayList.Validate].
func (l *DisplayList) Err() error { return l.err }

// fail records err as the sticky error unless one is already kept.
func (l *DisplayList) fail(err error) error {
	if l.err == nil {
		l.err = err
	}
	return err
}

// errf is fmt.Errorf that also records the error as the sticky one.
func (l *DisplayList) errf(format string, a ...any) error {
	return l.fail(fmt.Errorf(format, a...))
}

// kindAt returns the aux index of item i when it is of kind k (or of kind k2),
// and -1 for an index outside the list or an item of another kind.
func (l *DisplayList) kindAt(i int, k, k2 ItemKind) int32 {
	if i < 0 || i >= len(l.items) {
		return -1
	}
	it := &l.items[i]
	if it.Kind != k && it.Kind != k2 {
		return -1
	}
	return it.aux
}

// PathOf returns the path of a FillPath or PushClipPath item. It returns the
// empty path for an index outside the list or an item of another kind.
func (l *DisplayList) PathOf(i int) Path {
	a := l.kindAt(i, ItemFillPath, ItemPushClipPath)
	if a < 0 {
		return Path{}
	}
	v, c := l.ranges[a], l.ranges[a+1]
	return Path{Verbs: l.verbs[v[0] : v[0]+v[1] : v[0]+v[1]], Coords: l.coords[c[0] : c[0]+c[1] : c[0]+c[1]]}
}

// BorderOf returns the payload of the Border item at index i, or nil for an
// index outside the list or an item of another kind. The pointer is valid
// until the list changes.
func (l *DisplayList) BorderOf(i int) *BorderData {
	if a := l.kindAt(i, ItemBorder, ItemBorder); a >= 0 {
		return &l.borders[a]
	}
	return nil
}

// ShadowOf returns the payload of the BoxShadow item at index i, or nil for an
// index outside the list or an item of another kind. The pointer is valid
// until the list changes.
func (l *DisplayList) ShadowOf(i int) *ShadowData {
	if a := l.kindAt(i, ItemBoxShadow, ItemBoxShadow); a >= 0 {
		return &l.shadows[a]
	}
	return nil
}

// ImageOf returns the payload of the Image item at index i, or nil for an
// index outside the list or an item of another kind. The pointer is valid
// until the list changes.
func (l *DisplayList) ImageOf(i int) *ImageData {
	if a := l.kindAt(i, ItemImage, ItemImage); a >= 0 {
		return &l.images[a]
	}
	return nil
}

// SVGOf returns the payload of the SVG item at index i, or nil for an index
// outside the list or an item of another kind. The pointer is valid until the
// list changes.
func (l *DisplayList) SVGOf(i int) *SVGData {
	if a := l.kindAt(i, ItemSVG, ItemSVG); a >= 0 {
		return &l.svgs[a]
	}
	return nil
}

// RunOf returns the payload of the GlyphRun item at index i, or nil for an
// index outside the list or an item of another kind. The pointer is valid
// until the list changes.
func (l *DisplayList) RunOf(i int) *RunData {
	if a := l.kindAt(i, ItemGlyphRun, ItemGlyphRun); a >= 0 {
		return &l.runs[a]
	}
	return nil
}

// GlyphsOf returns the glyph ids, pen x offsets, pen y offsets and cluster
// indexes of the GlyphRun item at index i, all of one length, and nil slices
// for an index outside the list or an item of another kind. The slices are
// valid until the list changes.
func (l *DisplayList) GlyphsOf(i int) (ids []uint16, x, y []float64, clusters []int32) {
	a := l.kindAt(i, ItemGlyphRun, ItemGlyphRun)
	if a < 0 {
		return nil, nil, nil, nil
	}
	r := &l.runs[a]
	f, e := r.first, r.first+r.n
	return l.glyphs[f:e:e], l.gx[f:e:e], l.gy[f:e:e], l.clusters[f:e:e]
}

// TagOf returns the payload of the BeginTag item at index i, or nil for an
// index outside the list or an item of another kind. The pointer is valid
// until the list changes.
func (l *DisplayList) TagOf(i int) *TagData {
	if a := l.kindAt(i, ItemBeginTag, ItemBeginTag); a >= 0 {
		return &l.tags[a]
	}
	return nil
}

// FilterOf returns the chain of the PushFilter or BackdropFilter item at index
// i, and nil for an index outside the list or an item of another kind. The
// slice is valid until the list changes.
func (l *DisplayList) FilterOf(i int) []FilterOp {
	a := l.kindAt(i, ItemPushFilter, ItemBackdropFilter)
	if a < 0 {
		return nil
	}
	r := l.ranges[a]
	return l.filters[r[0] : r[0]+r[1] : r[0]+r[1]]
}

// Matrix3D returns the matrix of the PushTransform3D item at index i, or nil
// for an index outside the list or an item of another kind. The pointer is
// valid until the list changes.
func (l *DisplayList) Matrix3D(i int) *Matrix3D {
	if a := l.kindAt(i, ItemPushTransform3D, ItemPushTransform3D); a >= 0 {
		return &l.mats3[a]
	}
	return nil
}

// GradientOf returns the gradient with the given index (the index of a
// [Paint] that [DisplayList.AddGradient] made) and its stops, and nil, nil for
// an index the list does not have.
func (l *DisplayList) GradientOf(index int32) (*Gradient, []GradientStop) {
	if index < 0 || int(index) >= len(l.gradients) {
		return nil, nil
	}
	g := &l.gradients[index]
	return g, l.stops[g.stops[0] : g.stops[0]+g.stops[1] : g.stops[0]+g.stops[1]]
}

// AddGradient creates a gradient on the list and returns the paint that uses
// it. Stop offsets below their predecessor are raised to it.
func (l *DisplayList) AddGradient(g Gradient, stops []GradientStop) (Paint, error) {
	if len(stops) == 0 {
		return Paint{}, l.errf("%w: a gradient needs a stop", ErrListStructure)
	}
	if len(stops) > ListMaxGradientStops || len(l.gradients) >= ListMaxGradients {
		return Paint{}, l.errf("%w: gradient", ErrLimit)
	}
	for _, c := range [...]float64{g.From[0], g.From[1], g.To[0], g.To[1], g.Angle} {
		if !okCoord(c) {
			return Paint{}, l.errf("%w: gradient geometry", ErrListRange)
		}
	}
	for _, s := range stops {
		if math.IsNaN(s.Offset) || math.IsInf(s.Offset, 0) {
			return Paint{}, l.errf("%w: gradient stop offset", ErrListRange)
		}
	}
	g.stops = [2]int32{int32(len(l.stops)), int32(len(stops))}
	prev := math.Inf(-1)
	for _, s := range stops {
		if s.Offset < prev {
			s.Offset = prev
		}
		prev = s.Offset
		s.Color = clampColor(s.Color)
		l.stops = append(l.stops, s)
	}
	l.gradients = append(l.gradients, g)
	if g.Kind == PaintSolid {
		g.Kind = PaintLinear
		l.gradients[len(l.gradients)-1].Kind = PaintLinear
	}
	return Paint{Kind: g.Kind, Gradient: int32(len(l.gradients) - 1)}, nil
}

func clampColor(c Color) Color {
	f := func(v float32) float32 {
		if !(v > 0) {
			return 0
		}
		if v > 1 {
			return 1
		}
		return v
	}
	return Color{f(c.R), f(c.G), f(c.B), f(c.A)}
}

// check validates an add before anything changes.
func (l *DisplayList) precheck(id ItemID, push bool) error {
	if len(l.items) >= ListMaxItems {
		return l.errf("%w: %d items", ErrLimit, len(l.items))
	}
	if id == 0 {
		return l.errf("%w: zero", ErrListID)
	}
	if _, dup := l.ids[id]; dup {
		return l.errf("%w: %#x is already in the list", ErrListID, uint64(id))
	}
	if push && len(l.stack) >= ListMaxScopeDepth {
		return l.errf("%w: more than %d open scopes", ErrLimit, ListMaxScopeDepth)
	}
	return nil
}

func (l *DisplayList) paintCheck(p Paint) error {
	if p.Kind != PaintSolid && (p.Gradient < 0 || int(p.Gradient) >= len(l.gradients)) {
		return l.errf("%w: paint names a gradient this list does not have", ErrListStructure)
	}
	return nil
}

func (l *DisplayList) top() *scope {
	if len(l.stack) == 0 {
		return nil
	}
	return &l.stack[len(l.stack)-1]
}

// state returns the derived state in force for the next item.
func (l *DisplayList) state() scope {
	if t := l.top(); t != nil {
		return *t
	}
	return scope{idx: -1, m: identityAffine, proj: -1, layerM: identityAffine}
}

// append stores an item with its derived fields.
func (l *DisplayList) append(it Item, st scope, local Rect, paints bool) int {
	l.stamp++
	it.Node = l.node
	it.Local = local
	it.Parent, it.Match = st.idx, -1
	it.Context = st.ctx
	if paints {
		it.Root, it.Layer = l.rootBounds(local, &st)
	} else {
		it.Root, it.Layer = Rect{}, Rect{}
	}
	l.items = append(l.items, it)
	if l.ids == nil {
		l.ids = map[ItemID]int32{}
	}
	l.ids[it.ID] = int32(len(l.items) - 1)
	if m := it.Kind.minor(); m > l.minor {
		l.minor = m
	}
	return len(l.items) - 1
}

func (l *DisplayList) leaf(it Item, local Rect, content uint64) error {
	st := l.state()
	it.Content = content
	l.append(it, st, local, true)
	return nil
}

// rootBounds maps local bounds through the enclosing transforms and clips.
func (l *DisplayList) rootBounds(local Rect, st *scope) (root, layer Rect) {
	if !(local.W > 0 && local.H > 0) {
		return Rect{}, Rect{}
	}
	lay := st.layerM.bounds(local)
	if st.outset > 0 {
		o := st.outset
		lay = Rect{lay.X - o, lay.Y - o, lay.W + 2*o, lay.H + 2*o}
	}
	root = st.m.bounds(local)
	if st.proj >= 0 {
		root = project3D(&l.mats3[st.proj], st.m, local)
	}
	if st.outset > 0 && st.proj < 0 {
		o := st.outset
		root = Rect{root.X - o, root.Y - o, root.W + 2*o, root.H + 2*o}
	}
	if st.hasClip {
		root = intersectRect(root, st.clip)
	}
	return root, lay
}

func intersectRect(a, b Rect) Rect {
	x0, y0 := math.Max(a.X, b.X), math.Max(a.Y, b.Y)
	x1, y1 := math.Min(a.X+a.W, b.X+b.W), math.Min(a.Y+a.H, b.Y+b.H)
	if x1 <= x0 || y1 <= y0 {
		return Rect{}
	}
	return Rect{x0, y0, x1 - x0, y1 - y0}
}

func unionRect(a, b Rect) Rect {
	if a.W <= 0 || a.H <= 0 {
		return b
	}
	if b.W <= 0 || b.H <= 0 {
		return a
	}
	x0, y0 := math.Min(a.X, b.X), math.Min(a.Y, b.Y)
	x1, y1 := math.Max(a.X+a.W, b.X+b.W), math.Max(a.Y+a.H, b.Y+b.H)
	return Rect{x0, y0, x1 - x0, y1 - y0}
}

// project3D returns the bounding box in root space of a local rectangle
// mapped by m inside the projection p; a corner at or behind the viewer makes
// the box unbounded (the whole coordinate range), which is conservative.
func project3D(p *Matrix3D, m affine, r Rect) Rect {
	xs := [4]float64{r.X, r.X + r.W, r.X, r.X + r.W}
	ys := [4]float64{r.Y, r.Y, r.Y + r.H, r.Y + r.H}
	x0, y0, x1, y1 := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for i := range xs {
		x, y := m.apply(xs[i], ys[i])
		w := float64(x*p[3]) + float64(y*p[7]) + p[15]
		if !(w > 1e-6) {
			return Rect{-ListMaxCoordinate, -ListMaxCoordinate, 2 * ListMaxCoordinate, 2 * ListMaxCoordinate}
		}
		px := (float64(x*p[0]) + float64(y*p[4]) + p[12]) / w
		py := (float64(x*p[1]) + float64(y*p[5]) + p[13]) / w
		x0, x1 = math.Min(x0, px), math.Max(x1, px)
		y0, y1 = math.Min(y0, py), math.Max(y1, py)
	}
	return Rect{x0, y0, x1 - x0, y1 - y0}
}

// ---- hashing ----

const (
	fnvOff   = 14695981039346656037
	fnvPrime = 1099511628211
)

type hasher uint64

func newHasher(kind ItemKind) hasher { return hasher(fnvOff) ^ hasher(kind)*fnvPrime }

// u64 folds a word in with one multiply to spread it and one to mix it in,
// which is enough for change detection and far cheaper than hashing bytes.
func (h *hasher) u64(v uint64) {
	v *= 0x9e3779b97f4a7c15
	v ^= v >> 32
	*h = (*h ^ hasher(v)) * fnvPrime
	*h ^= *h >> 29
}
func (h *hasher) f(v float64) {
	if v == 0 {
		v = 0 // fold -0
	}
	h.u64(math.Float64bits(v))
}
func (h *hasher) rect(r Rect) { h.f(r.X); h.f(r.Y); h.f(r.W); h.f(r.H) }
func (h *hasher) col(c Color) {
	h.f(float64(c.R))
	h.f(float64(c.G))
	h.f(float64(c.B))
	h.f(float64(c.A))
}
func (h *hasher) str(s string) {
	for i := 0; i < len(s); i++ {
		*h = (*h ^ hasher(s[i])) * fnvPrime
	}
	*h = (*h ^ 0xfe) * fnvPrime
}
func (h *hasher) radii(r Radii) {
	for _, v := range r {
		h.f(v)
	}
}
func (h *hasher) mat(m Matrix) {
	for _, v := range m {
		h.f(v)
	}
}
func (l *DisplayList) paintHash(h *hasher, p Paint) {
	h.u64(uint64(p.Kind))
	if p.Kind == PaintSolid {
		h.col(p.Color)
		return
	}
	g, stops := l.GradientOf(p.Gradient)
	h.f(g.From[0])
	h.f(g.From[1])
	h.f(g.To[0])
	h.f(g.To[1])
	h.f(g.Angle)
	if g.Repeating {
		h.u64(1)
	}
	for _, s := range stops {
		h.f(s.Offset)
		h.col(s.Color)
	}
}

// ---- leaf items ----

// FillRect adds a filled rectangle.
func (l *DisplayList) FillRect(id ItemID, r Rect, p Paint) error {
	if err := l.precheck(id, false); err != nil {
		return err
	}
	if !okRect(r) {
		return l.errf("%w: rect", ErrListRange)
	}
	if err := l.paintCheck(p); err != nil {
		return err
	}
	h := newHasher(ItemFillRect)
	h.rect(r)
	l.paintHash(&h, p)
	return l.leaf(Item{Kind: ItemFillRect, ID: id, Rect: r, Paint: p}, r, uint64(h))
}

// FillRoundedRect adds a filled rounded rectangle; the radii are limited on
// entry.
func (l *DisplayList) FillRoundedRect(id ItemID, r Rect, radii Radii, p Paint) error {
	return l.FillRoundedRectBleed(id, r, radii, 0, p)
}

// FillRoundedRectBleed is [DisplayList.FillRoundedRect] for a fill that an
// opaque border is drawn over: a backend that rasterizes it draws its edge
// bleed CSS px inside r, so the anti-aliased fringe of the outline shows the
// border and not the fill (what browsers do to avoid background bleed).
// The item still reports r as its rectangle. A bleed of 0, or one that would
// leave nothing, draws the fill at r; a negative or non-finite bleed is an
// error.
func (l *DisplayList) FillRoundedRectBleed(id ItemID, r Rect, radii Radii, bleed float64, p Paint) error {
	if !(bleed >= 0) || math.IsInf(bleed, 0) {
		return l.errf("%w: bleed", ErrListRange)
	}
	if err := l.precheck(id, false); err != nil {
		return err
	}
	if !okRect(r) || !radiiOK(radii) {
		return l.errf("%w: rounded rect", ErrListRange)
	}
	if err := l.paintCheck(p); err != nil {
		return err
	}
	radii = radii.Limit(r.W, r.H)
	h := newHasher(ItemFillRoundedRect)
	h.rect(r)
	h.radii(radii)
	if bleed > 0 {
		h.f(bleed)
	}
	l.paintHash(&h, p)
	return l.leaf(Item{Kind: ItemFillRoundedRect, ID: id, Rect: r, Radii: radii, Paint: p, Bleed: bleed}, r, uint64(h))
}

func radiiOK(r Radii) bool {
	for _, v := range r {
		if !okCoord(v) {
			return false
		}
	}
	return true
}

func matrixOK(m Matrix) bool {
	for _, v := range m {
		if !okCoord(v) {
			return false
		}
	}
	return true
}

func (l *DisplayList) addPath(p Path) (int32, error) {
	if err := p.check(); err != nil {
		return 0, l.fail(err)
	}
	if l.pathVerbs+len(p.Verbs) > ListMaxVerbs {
		return 0, l.errf("%w: path verbs in the list", ErrLimit)
	}
	l.pathVerbs += len(p.Verbs)
	l.ranges = append(l.ranges, [2]int32{int32(len(l.verbs)), int32(len(p.Verbs))}, [2]int32{int32(len(l.coords)), int32(len(p.Coords))})
	l.verbs = append(l.verbs, p.Verbs...)
	l.coords = append(l.coords, p.Coords...)
	return int32(len(l.ranges) - 2), nil
}

func pathHash(h *hasher, p Path, rule FillRule) {
	h.u64(uint64(rule))
	for _, v := range p.Verbs {
		h.u64(uint64(v))
	}
	for _, c := range p.Coords {
		h.f(c)
	}
}

// FillPath adds a filled path. Its Local bounds are the bounding box of every
// control point.
func (l *DisplayList) FillPath(id ItemID, p Path, rule FillRule, paint Paint) error {
	if err := l.precheck(id, false); err != nil {
		return err
	}
	if err := l.paintCheck(paint); err != nil {
		return err
	}
	aux, err := l.addPath(p)
	if err != nil {
		return err
	}
	b := p.Bounds()
	h := newHasher(ItemFillPath)
	pathHash(&h, p, rule)
	l.paintHash(&h, paint)
	st := l.state()
	it := Item{Kind: ItemFillPath, ID: id, Rect: b, Paint: paint, Rule: rule, aux: aux, Content: uint64(h)}
	l.append(it, st, b, true)
	return nil
}
