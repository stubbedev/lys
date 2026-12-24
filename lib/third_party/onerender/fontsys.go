package onerender

import (
	"slices"
	"sync"
	"unicode"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/text"
	"github.com/stubbedev/lys/lib/third_party/typesetting/font"
)

// SystemFonts is a host's window onto the fonts installed on its machine. The
// library reads no files and lists no directories; it asks the provider for
// one family or one grapheme cluster at a time, and only when the document needs
// it, so a machine with thousands of fonts costs nothing until a page names
// one.
type SystemFonts interface {
	// Family returns the faces of the installed family the name selects, or
	// nil when the family is not installed. The name is the style sheet's,
	// or the one [Fonts.SetGeneric] was given, lower-cased in ASCII.
	Family(name string) []*SystemFace
	// Fallback returns a face that draws cluster, one grapheme cluster, or
	// as much of it as an installed face can, and nil when none has its
	// first character. It is asked for the clusters no face of the page's
	// fonts draws whole, and for none more than once.
	Fallback(cluster string) *SystemFace
	// Default returns the generic keyword whose family draws text set in
	// families, in the order the style sheet lists them, where none of them
	// is installed or has the character: the first of the page's default
	// fonts, which without a provider is serif.
	Default(families []string) string
}

// SystemFace is an installed face as a provider describes it. Of a family's
// faces only those a text is set in are opened. A provider that hands the
// same SystemFace to every page has it opened and parsed once for all of
// them, on whichever goroutine a page needs it first.
type SystemFace struct {
	// FaceOptions is what font matching reads: the weight, style and
	// stretch. Its Family is not read.
	FaceOptions
	// Index is the face's place in a collection, 0 in a file of one font.
	Index int
	// Open returns the font file. It is called once, when a page first draws
	// with the face, and the bytes must not change afterwards.
	Open func() ([]byte, error)
	// Failed is told why the face cannot be used. The page draws with the
	// next best face instead.
	Failed func(error)

	loadOnce sync.Once
	face     *FontFace

	fontOnce sync.Once
	font     *font.Font
	fontErr  error
}

// load is the face every page's copy starts from, nil for one that cannot
// be used.
func (sf *SystemFace) load() *FontFace {
	sf.loadOnce.Do(func() {
		face, err := sf.read()
		if err != nil {
			sf.Failed(err)
			return
		}
		sf.face = face
	})
	return sf.face
}

func (sf *SystemFace) read() (*FontFace, error) {
	data, err := sf.Open()
	if err != nil {
		return nil, err
	}
	sfnt, err := unwrapFont(data, FontLimits{}.filled(), true)
	if err != nil {
		return nil, err
	}
	face, err := parseSfntFace(sfnt, sf.Index)
	if err != nil {
		return nil, err
	}
	opts := sf.FaceOptions
	opts.StyleSet = true
	ff := newFontFace(face, sfntFile{data: sfnt, index: sf.Index}, opts)
	ff.takeAxisRanges(true, true, true)
	ff.sync()
	ff.sys = sf
	return ff, nil
}

// parsed is the font lib/render's typefaces of the face are made of.
func (sf *SystemFace) parsed(file sfntFile) (*font.Font, error) {
	sf.fontOnce.Do(func() { sf.font, sf.fontErr = render.ParseFont(file.data, file.index) })
	return sf.font, sf.fontErr
}

// described is a page's face for sf before it is opened: what matching reads
// of it and nothing else.
func (sf *SystemFace) described(family string, order int) *FontFace {
	ff := &FontFace{Family: family, sys: sf, order: order, style: sf.Style, over: noOverrides}
	ff.wMin, ff.wMax = sf.Weight, sf.Weight
	ff.sMin, ff.sMax = sf.Stretch, sf.Stretch
	ff.oMin, ff.oMax = defaultOblique, defaultOblique
	ff.sync()
	return ff
}

// usable reports whether the face is open or can be opened.
func (ff *FontFace) usable() bool { return ff.sys == nil || ff.sys.load() != nil }

// open completes a described face from its file.
func (ff *FontFace) open() {
	if ff.sys == nil || ff.Face != nil {
		return
	}
	loaded := *ff.sys.load()
	loaded.Family, loaded.order, loaded.fallback = ff.Family, ff.order, ff.fallback
	loaded.lys = newLysFace()
	*ff = loaded
}

// matchUsable is matchFaceAngle over the faces that can be opened: a face
// whose file is gone or broken leaves its place to the next best one. It
// opens the file and changes nothing of the page's.
func matchUsable(faces []*FontFace, weight float64, style FontStyle, angle, stretch float64) *FontFace {
	for {
		ff := matchFaceAngle(faces, weight, style, angle, stretch)
		if ff == nil || ff.usable() {
			return ff
		}
		faces = slices.DeleteFunc(slices.Clone(faces), func(f *FontFace) bool { return f == ff })
	}
}

// matchStyle is the face of a family for a style, opened.
func matchStyle(faces []*FontFace, st *Style) *FontFace {
	ff := matchUsable(faces, st.FontWeight, st.FontStyle, st.FontObliqueAngle, st.FontStretch)
	if ff != nil {
		ff.open()
	}
	return ff
}

// maxSystemFallbackAsks bounds how many clusters one [Fonts] asks its
// system provider about: text made of every code point must not turn into a
// million calls.
const maxSystemFallbackAsks = 1 << 14

// maxSystemFallbackFaces bounds the faces one [Fonts] takes for them.
const maxSystemFallbackFaces = 256

// SetSystemFonts sets the provider of installed fonts, or removes it with
// nil. Registered faces and @font-face rules answer first: the provider is
// asked for a family only when no registered face carries the name, and for a
// grapheme cluster only when no face of the chain draws it whole, so the default fonts
// stay in charge of everything they can draw. Generic keywords never reach
// the provider; map one to an installed family with [Fonts.SetGeneric].
//
// With a provider set, laying out a page can add faces to the Fonts, so the
// Fonts is not safe to share between pages used at the same time.
func (f *Fonts) SetSystemFonts(s SystemFonts) {
	f.sys = s
	f.sysFam, f.sysAsked, f.sysFB = nil, nil, nil
	f.gen++
}

// systemFaces returns the faces the provider has for a family (lower-cased
// key), asking once per name.
func (f *Fonts) systemFaces(key string) []*FontFace {
	if f.sys == nil {
		return nil
	}
	if fs, ok := f.sysFam[key]; ok {
		return fs
	}
	if f.sysFam == nil {
		f.sysFam = map[string][]*FontFace{}
	}
	if len(f.sysFam) >= MaxFontFaces {
		return nil
	}
	order := 1<<20 + len(f.sysFam)
	var out []*FontFace
	for _, sf := range f.sys.Family(key) {
		out = append(out, sf.described(key, order))
	}
	f.sysFam[key] = out
	return out
}

// coverSystem asks the provider about the grapheme clusters of text that no
// face of the chain draws whole and, when it supplies a face that draws one
// better, adds it to the fallback faces. It reports whether the set of faces
// changed, so the caller resolves the chain again.
func (s *fontSet) coverSystem(text string, c *fontChain) bool {
	f := s.host
	if f.sys == nil || isASCII(text) {
		return false
	}
	changed := false
	for cl := range c.chain.clusters(text) {
		if !asksSystem(cl) || f.sysAsked[string(cl)] || len(f.sysAsked) >= maxSystemFallbackAsks || len(f.sysFB) >= maxSystemFallbackFaces {
			continue
		}
		_, fit := render.FaceFor(c.chain, cl)
		if fit == render.FitWhole {
			continue
		}
		_, sysFit := render.FaceFor(f.sysFB, cl)
		if fit = max(fit, sysFit); fit == render.FitWhole {
			continue
		}
		if f.sysAsked == nil {
			f.sysAsked = map[string]bool{}
		}
		f.sysAsked[string(cl)] = true
		sf := f.sys.Fallback(string(cl))
		if sf == nil {
			continue
		}
		ff := sf.described("", 1<<21+len(f.sysFB))
		ff.fallback = true
		if !ff.usable() {
			continue
		}
		ff.open()
		if _, got := render.FaceFor(faceList{ff}, cl); got <= fit {
			continue
		}
		f.sysFB = append(f.sysFB, ff)
		f.gen++
		changed = true
	}
	return changed
}

// asksSystem reports whether a cluster has a character worth asking the
// provider for: neither ASCII nor a space or a control nor for private use.
func asksSystem(cluster []rune) bool {
	return slices.ContainsFunc(cluster, func(r rune) bool { return r >= 0xa0 && !unicode.IsSpace(r) && !text.IsPrivateUse(r) })
}
