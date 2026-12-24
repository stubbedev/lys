package onerender

import (
	"context"
	"strings"

	"recursiveai.org/go/onefont"
)

// FaceOptions describe a face registered with [Fonts.AddFace]. A zero field
// is read from the font file itself: the typographic family (name ID 16, else
// ID 1), the OS/2 weight class, the italic flags and the OS/2 width class.
type FaceOptions struct {
	// Family is the name the face answers to in font-family.
	Family string
	// Weight is the face's weight, 1 to 1000: a variable font keeps the one
	// weight it is registered with. Zero reads it from the font, and a
	// variable font then has every weight of its axis.
	Weight float64
	// Style is the face's font-style, used when StyleSet is true; otherwise
	// the style is read from the font's own tables.
	Style FontStyle
	// StyleSet says Style is meant, so that an explicit normal can differ
	// from "read it from the font".
	StyleSet bool
	// Stretch is the face's width as a percentage (100 is normal); zero reads
	// it from the font as Weight does.
	Stretch float64
}

// FontFace is one registered font face with the properties font matching
// reads. It is created by [Fonts.Add], [Fonts.AddFace] or an @font-face rule.
type FontFace struct {
	// Face is the parsed font.
	Face *onefont.Face
	// Family is the family name the face was registered under, lower-cased
	// in ASCII for matching.
	Family string
	// Weight is the face's weight (the lightest of a range), Italic whether
	// it is slanted, Stretch its width as a percentage (the narrowest of a
	// range).
	Weight  int
	Italic  bool
	Stretch float64

	// palette is the colour palette of a variant made for font-palette; nil
	// draws the font's first palette.
	palette []Color
	// inst is the variation instance a run draws its outlines with; nil for
	// the font file's default design.
	inst onefont.Font
	// fileBold says the font file itself is bold: a request for bold never
	// emboldens it again, whatever the @font-face rule declares.
	fileBold bool
	// autoWeight says the weight range comes from the font's wght axis (an
	// @font-face rule without a font-weight, or auto): a request beyond the
	// range is clamped, never synthesised.
	autoWeight bool

	// color holds the colour glyph layers and palettes of the font file; nil
	// for a font without them. Variants of a face share it.
	color *colorTables

	// file is the font file the face was read from, kept for drawing the
	// text of inline SVG, whose renderer reads font files, and for lys's
	// typeface of the face.
	file sfntFile
	// lys is the lib/render typeface the face's glyphs are drawn with.
	lys *lysFace
	// sys is the installed face this one stands for, nil for a face the
	// host registered or a rule declared. Until it is opened Face is nil and
	// only what matching reads is set.
	sys *SystemFace

	key    uint64 // FaceKey, computed on first use
	keySet bool

	wMin, wMax float64
	sMin, sMax float64
	style      FontStyle
	oMin, oMax float64 // oblique angle range in degrees
	ranges     []uniRange
	fallback   bool // chosen by character only, never by name
	colored    bool // has colour glyphs, as an emoji font has
	optional   bool // from an opt-in package
	webFont    bool // from an @font-face rule
	varAxes    []onefont.Axis
	vm         *vertMetrics
	insts      map[string]onefont.Font
	instVars   []onefont.Variation
	instKey    []byte
	over       metricOverrides
	// features are the default feature settings of an @font-face rule (its
	// font-feature-settings descriptor); the style's own settings win.
	features []FontFeature
	// vars are the default variation settings of an @font-face rule; the
	// style's own settings win.
	vars     []FontVariation
	order    int
	upem     float64
	aspects  [6]float64 // see aspect
	gsubTags map[string]bool
	halt     map[rune]float64 // see haltTrim
	haltU    map[rune]float64 // see haltTrimUnits
	m        onefont.Metrics
	full, ps string // lower-case full and PostScript names, for local()
}

// metricOverrides are the @font-face metric descriptors. A negative value is
// unset; sizeAdjust is a factor (1 when unset).
type metricOverrides struct {
	ascent, descent, lineGap float64
	sizeAdjust               float64
}

var noOverrides = metricOverrides{ascent: -1, descent: -1, lineGap: -1, sizeAdjust: 1}

// Fonts is the set of faces a page can use. The host fills it; nothing is
// read from the system. The zero value is empty and ready to use.
//
// A Fonts is not safe for concurrent use while it is being filled. Once
// filled it is only read, so pages built on it may be used one per goroutine,
// provided no page is running while another call adds to it.
type Fonts struct {
	faces    []*FontFace
	byName   map[string][]*FontFace
	fallback []*FontFace
	generic  map[string]string
	aliases  map[string]string // see SetAlias
	files    map[string]bool   // package files added, by name
	gen      int

	// sys is the host's provider of installed fonts; sysFam holds what it
	// gave per family (nil for none), sysAsked the grapheme clusters it was
	// asked about and sysFB the faces it gave for them.
	sys      SystemFonts
	sysFam   map[string][]*FontFace
	sysAsked map[string]bool
	sysFB    faceList
}

// MaxFontFaces is the most faces a [Fonts] takes; [Fonts.Add] and friends
// return [ErrTooManyFaces] past it.
const MaxFontFaces = 4096

// ErrTooManyFaces is returned when a Fonts is full. It matches [ErrLimit].
var ErrTooManyFaces error = &limitError{"onerender: too many font faces"}

// Len returns the number of registered faces, fallback-only faces included.
func (f *Fonts) Len() int { return len(f.faces) + len(f.fallback) }

// Add registers every face of a TrueType, OpenType or collection file (WOFF
// and WOFF2 too) under the family names the fonts state, with the weight,
// style and width they state. It returns the number of faces added. The bytes
// must not change afterwards. A file that cannot be read gives a
// *[FontLoadError]; a file none of whose faces is usable gives [ErrNoFonts].
func (f *Fonts) Add(data []byte) (int, error) {
	return f.add(context.Background(), data, FaceOptions{}, false, false)
}

// AddContext is [Fonts.Add] that stops when ctx is done and returns the
// context's error with the number of faces added so far. The context is
// checked before the container is unpacked and before each face of a
// collection is read; unpacking one WOFF2 file, which the limits keep to
// 64 MiB, is not interrupted. A nil ctx never cancels.
func (f *Fonts) AddContext(ctx context.Context, data []byte) (int, error) {
	return f.add(ctx, data, FaceOptions{}, false, false)
}

// AddFace registers the first face of a font file under the properties in o;
// a zero field in o is read from the font. A WOFF or WOFF2 file is unpacked.
func (f *Fonts) AddFace(data []byte, o FaceOptions) error {
	_, err := f.add(context.Background(), data, o, false, false)
	return err
}

// AddFallback registers the faces of a file as fallback-only: they supply
// characters the listed families and the other registered faces lack, and no
// alias or generic keyword selects them; only a font-family that spells their
// exact family name does. The default symbol font is registered this way.
func (f *Fonts) AddFallback(data []byte) (int, error) {
	return f.add(context.Background(), data, FaceOptions{}, true, false)
}

func (f *Fonts) add(ctx context.Context, data []byte, o FaceOptions, fallback, optional bool) (int, error) {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
	}
	sfnt, err := unwrapFont(data, FontLimits{}.filled(), true)
	if err != nil {
		return 0, err
	}
	n := 1
	if be32(sfnt, 0) == sigTTCF {
		n, err = onefont.NumFaces(sfnt)
		if err != nil {
			return 0, fontErr(FontInvalidFont, "", err)
		}
		if n > 64 {
			n = 64
		}
	}
	if (o.Family != "" || o.Weight != 0) && n > 1 {
		n = 1
	}
	var firstErr error
	added := 0
	for i := 0; i < n; i++ {
		if ctx != nil {
			if err := ctx.Err(); err != nil {
				return added, err
			}
		}
		if f.Len() >= MaxFontFaces {
			return added, ErrTooManyFaces
		}
		face, err := parseSfntFace(sfnt, i)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		ff := newFontFace(face, sfntFile{data: sfnt, index: i}, o)
		ff.fallback, ff.optional = fallback, optional
		f.insert(ff)
		added++
	}
	if added == 0 {
		if firstErr != nil && n == 1 {
			return 0, firstErr
		}
		return 0, ErrNoFonts
	}
	return added, nil
}

func (f *Fonts) insert(ff *FontFace) {
	ff.order = len(f.faces) + len(f.fallback)
	if ff.fallback {
		f.fallback = append(f.fallback, ff)
	} else {
		if f.byName == nil {
			f.byName = map[string][]*FontFace{}
		}
		f.faces = append(f.faces, ff)
		f.byName[ff.Family] = append(f.byName[ff.Family], ff)
	}
	f.gen++
}

// newFontFace fills a FontFace from the font, the file it was read from and
// the options.
func newFontFace(face *onefont.Face, file sfntFile, o FaceOptions) *FontFace {
	m := face.Metrics()
	ff := &FontFace{Face: face, file: file, lys: newLysFace(), upem: float64(m.UnitsPerEm), m: m, over: noOverrides, vm: newVertMetrics(face), color: parseColorTables(face)}
	name := o.Family
	if name == "" {
		name = face.Family()
	}
	ff.Family = asciiLower(name)
	ff.full, ff.ps = asciiLower(face.FullName()), asciiLower(face.PostScriptName())
	w := o.Weight
	if w <= 0 {
		w = float64(m.Weight)
		if w == 0 {
			w = 400
			if m.IsBold {
				w = 700
			}
		}
	}
	ff.wMin, ff.wMax = w, w
	ff.fileBold = m.IsBold || m.Weight >= 600
	s := o.Stretch
	if s <= 0 {
		s = widthClassPercent(m.Width)
	}
	ff.sMin, ff.sMax = s, s
	ff.style = o.Style
	if !o.StyleSet {
		ff.style = FontStyleNormal
		if m.IsItalic {
			ff.style = FontStyleItalic
			if m.ItalicAngle != 0 && face.Subfamily() != "" && containsFold(face.Subfamily(), "oblique") {
				ff.style = FontStyleOblique
			}
		}
	}
	ff.oMin, ff.oMax = 14, 14
	if ff.style == FontStyleOblique && m.ItalicAngle != 0 {
		a := -float64(m.ItalicAngle)
		ff.oMin, ff.oMax = a, a
	}
	ff.varAxes = face.Axes()
	ff.takeAxisRanges(o.Weight <= 0, o.Stretch <= 0, !o.StyleSet)
	ff.colored = hasColorGlyphs(face)
	ff.sync()
	return ff
}

// takeAxisRanges gives the face the ranges of its font's own axes, for those
// of its weight, its width and its style nothing else states (CSS Fonts 4
// section 5.2): a bold request sets the wght axis instead of being clamped to
// the file's default, a stretch request the wdth axis, and a slnt axis makes
// an upright face oblique over its angles (the axis runs opposite to the CSS
// angle) or an ital axis makes it italic.
func (ff *FontFace) takeAxisRanges(weight, stretch, style bool) {
	style = style && ff.style == FontStyleNormal
	for _, ax := range ff.varAxes {
		switch ax.Tag.String() {
		case "wght":
			if weight {
				ff.wMin, ff.wMax = float64(ax.Min), float64(ax.Max)
			}
		case "wdth":
			if stretch {
				ff.sMin, ff.sMax = float64(ax.Min), float64(ax.Max)
			}
		case "slnt":
			if style {
				ff.style, ff.oMin, ff.oMax = FontStyleOblique, float64(-ax.Max), float64(-ax.Min)
			}
		}
	}
	if style && ff.style == FontStyleNormal && hasAxis(ff.varAxes, "ital") {
		ff.style = FontStyleItalic
	}
}

// sync derives the exported summary fields from the ranges.
func (ff *FontFace) sync() {
	ff.Weight = int(ff.wMin)
	ff.Stretch = ff.sMin
	ff.Italic = ff.style != FontStyleNormal
}

func widthClassPercent(c int) float64 {
	switch c {
	case 1:
		return 50
	case 2:
		return 62.5
	case 3:
		return 75
	case 4:
		return 87.5
	case 6:
		return 112.5
	case 7:
		return 125
	case 8:
		return 150
	case 9:
		return 200
	}
	return 100
}

func containsFold(s, sub string) bool {
	s, sub = asciiLower(s), asciiLower(sub)
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

// genericKeywords are the generic family keywords (CSS Fonts 4 section 2.1.1)
// a host may map to a family.
var genericKeywords = map[string]bool{
	"serif": true, "sans-serif": true, "monospace": true, "cursive": true, "fantasy": true, "system-ui": true,
	"ui-serif": true, "ui-sans-serif": true, "ui-monospace": true, "ui-rounded": true, "math": true, "emoji": true, "fangsong": true,
}

// SetGeneric maps a generic family keyword (serif, sans-serif, monospace,
// cursive, fantasy, system-ui, ui-serif, ui-sans-serif, ui-monospace,
// ui-rounded, math, emoji, fangsong) to a family, a registered one or one the
// provider of [Fonts.SetSystemFonts] has. Without a mapping the generics resolve to the Liberation families when those are
// registered. Names compare ASCII case-insensitively; other keywords are
// ignored.
func (f *Fonts) SetGeneric(keyword, family string) {
	k := asciiLower(keyword)
	if !genericKeywords[k] {
		return
	}
	if f.generic == nil {
		f.generic = map[string]string{}
	}
	f.generic[k] = asciiLower(family)
	f.gen++
}

// SetAlias has text set in the family name, when it is neither registered nor
// installed, drawn with another family, before any the library knows a
// stand-in of. Names compare ASCII case-insensitively.
func (f *Fonts) SetAlias(name, family string) {
	if f.aliases == nil {
		f.aliases = map[string]string{}
	}
	f.aliases[asciiLower(name)] = asciiLower(family)
	f.gen++
}

// defaultAliases are the names that stand for a Liberation, Carlito or
// Caladea family when nothing the host registered answers to them: the
// generic keywords of the base set and the common metric-compatible names.
var defaultAliases = map[string]string{
	"sans-serif": "liberation sans", "system-ui": "liberation sans", "ui-sans-serif": "liberation sans",
	"-apple-system": "liberation sans", "blinkmacsystemfont": "liberation sans", "arial": "liberation sans", "helvetica": "liberation sans",
	"serif": "liberation serif", "ui-serif": "liberation serif", "times new roman": "liberation serif", "times": "liberation serif",
	"monospace": "liberation mono", "ui-monospace": "liberation mono", "courier new": "liberation mono", "courier": "liberation mono",
	"calibri": "carlito", "cambria": "caladea",
}

// mappedFaces returns the faces of the family m maps key to: those
// registered, else those the provider has.
func (f *Fonts) mappedFaces(m map[string]string, key string) []*FontFace {
	family, ok := m[key]
	if !ok {
		return nil
	}
	if fs := f.byName[family]; len(fs) > 0 {
		return fs
	}
	return f.systemFaces(family)
}

// hostFaces returns the faces a family name selects among those registered:
// a generic mapping first, then the family itself, then the host's alias of
// it, then the default aliases.
func (f *Fonts) hostFaces(key string) []*FontFace {
	if fs := f.mappedFaces(f.generic, key); len(fs) > 0 {
		return fs
	}
	if fs := f.byName[key]; len(fs) > 0 {
		return fs
	}
	if fs := f.mappedFaces(f.aliases, key); len(fs) > 0 {
		return fs
	}
	if a, ok := defaultAliases[key]; ok {
		return f.byName[a]
	}
	// Installed families are compared ignoring spaces, as the system font
	// matcher browsers use on Linux does. A fallback-only face answers to its
	// exact family name here, and to nothing else.
	if sq := squashSpaces(key); sq != "" {
		var out []*FontFace
		for _, ff := range f.faces {
			if squashSpaces(ff.Family) == sq {
				out = append(out, ff)
			}
		}
		for _, ff := range f.fallback {
			if squashSpaces(ff.Family) == sq {
				out = append(out, ff)
			}
		}
		return out
	}
	return nil
}

// squashSpaces removes the spaces of a family name.
func squashSpaces(s string) string {
	if !strings.Contains(s, " ") {
		return s
	}
	return strings.ReplaceAll(s, " ", "")
}

// registeredOrder returns the families in registration order, each once.
func (f *Fonts) registeredOrder() []string {
	var out []string
	seen := map[string]bool{}
	for _, ff := range f.faces {
		if !seen[ff.Family] {
			seen[ff.Family] = true
			out = append(out, ff.Family)
		}
	}
	return out
}

// maxSVGFontFiles bounds how many font files an inline SVG's text may draw
// with, so a document with thousands of faces does not parse them all.
const maxSVGFontFiles = 32

// sourceFiles lists the font files behind the registered faces, primary faces
// first, then those of the generic families' installed faces and of the faces
// found for a character, each file once, up to maxSVGFontFiles.
func (f *Fonts) sourceFiles() [][]byte {
	var out [][]byte
	seen := map[*byte]bool{}
	add := func(list []*FontFace) {
		for _, ff := range list {
			if len(ff.file.data) == 0 || len(out) >= maxSVGFontFiles || seen[&ff.file.data[0]] {
				continue
			}
			seen[&ff.file.data[0]] = true
			out = append(out, ff.file.data)
		}
	}
	add(f.faces)
	add(f.fallback)
	for _, g := range []string{"sans-serif", "serif", "monospace"} {
		for _, weight := range []float64{400, 700} {
			for _, style := range []FontStyle{FontStyleNormal, FontStyleItalic} {
				if ff := matchUsable(f.hostFaces(g), weight, style, defaultOblique, 100); ff != nil && ff.sys != nil {
					add([]*FontFace{ff.sys.load()})
				}
			}
		}
	}
	add(f.sysFB)
	return out
}
