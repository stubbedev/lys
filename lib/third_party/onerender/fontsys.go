package onerender

import (
	"unicode"

	"recursiveai.org/go/onefont"
)

// SystemFonts is a host's window onto the fonts installed on its machine. The
// library reads no files and lists no directories; it asks the provider for
// one family or one character at a time, and only when the document needs
// it, so a machine with thousands of fonts costs nothing until a page names
// one.
type SystemFonts interface {
	// Family returns the font files of the installed family the name
	// selects, one entry per file (a collection is one file), or nil when
	// the family is not installed. The name is as the style sheet spells it
	// with quotes removed. The files are read when the family is first used
	// and must not change afterwards.
	Family(name string) [][]byte
	// Fallback returns a font file that has a glyph for r, or nil. It is
	// asked for characters no face of the page's fonts covers, and for no
	// character more than once.
	Fallback(r rune) []byte
}

// maxSystemFallbackAsks bounds how many characters one [Fonts] asks its
// system provider about: text made of every code point must not turn into a
// million calls.
const maxSystemFallbackAsks = 1 << 14

// SetSystemFonts sets the provider of installed fonts, or removes it with
// nil. Registered faces and @font-face rules answer first: the provider is
// asked for a family only when no registered face carries the name, and for a
// character only when no face of the chain covers it, so the default fonts
// stay in charge of everything they can draw. Generic keywords never reach
// the provider; map one to an installed family with [Fonts.SetGeneric] after
// registering its faces.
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
	var out []*FontFace
	if len(f.sysFam) < MaxFontFaces {
		for _, data := range f.sys.Family(key) {
			out = append(out, f.parseSystem(data, false)...)
			if len(out) >= 64 {
				break
			}
		}
		for _, ff := range out {
			ff.order = 1<<20 + len(f.sysFam)
		}
		f.sysFam[key] = out
	}
	return out
}

// parseSystem reads the faces of a provider's file; a file that cannot be
// read gives none.
func (f *Fonts) parseSystem(data []byte, fallback bool) []*FontFace {
	sfnt, err := unwrapFont(data, FontLimits{}.filled(), true)
	if err != nil {
		return nil
	}
	n := 1
	if be32(sfnt, 0) == sigTTCF {
		n = 0
		if c, err := onefont.NumFaces(sfnt); err == nil {
			n = min(c, 64)
		}
	}
	var out []*FontFace
	for i := 0; i < n; i++ {
		face, err := parseSfntFace(sfnt, i)
		if err != nil {
			continue
		}
		ff := newFontFace(face, sfntFile{data: sfnt, index: i}, FaceOptions{})
		ff.fallback = fallback
		out = append(out, ff)
	}
	return out
}

// coverSystem asks the provider about the characters of text that no face of
// the chain covers and, when it supplies a face, adds it to the fallback
// faces. It reports whether the set of faces changed, so the caller resolves
// the chain again.
func (s *fontSet) coverSystem(text string, c *fontChain) bool {
	f := s.host
	if f.sys == nil {
		return false
	}
	changed := false
	for _, r := range text {
		if r < 0x80 && r >= 0x20 || unicode.IsSpace(r) || r < 0x20 || (r >= 0x7f && r < 0xa0) {
			continue
		}
		if f.sysAsked[r] || len(f.sysAsked) >= maxSystemFallbackAsks {
			continue
		}
		if c.anyCovers(r) || f.sysCovers(r) {
			continue
		}
		if f.sysAsked == nil {
			f.sysAsked = map[rune]bool{}
		}
		f.sysAsked[r] = true
		data := f.sys.Fallback(r)
		if len(data) == 0 {
			continue
		}
		fs := f.parseSystem(data, true)
		if len(fs) == 0 || len(f.sysFB) >= 256 {
			continue
		}
		added := false
		for _, ff := range fs {
			if ff.Face.GlyphIndex(r) != 0 {
				ff.order = 1<<21 + len(f.sysFB)
				f.sysFB = append(f.sysFB, ff)
				added = true
			}
		}
		if added {
			f.gen++
			changed = true
		}
	}
	return changed
}

// sysCovers reports whether a face the provider already supplied for
// fallback covers r.
func (f *Fonts) sysCovers(r rune) bool {
	for _, ff := range f.sysFB {
		if ff.Face.GlyphIndex(r) != 0 {
			return true
		}
	}
	return false
}
