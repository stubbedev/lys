package sysfont

import (
	"context"
	"fmt"
	"os"
	"slices"

	"github.com/stubbedev/lys/lib/third_party/typesetting/fontscan"
	"github.com/stubbedev/lys/lib/third_party/typesetting/language"
)

// FamilyFiles returns the contents of the font files family is drawn
// from, one per file (a collection is one file): the embedded file of
// an embedded family, the files of every installed face otherwise, and
// none for a family that is neither.
func FamilyFiles(family string) ([][]byte, error) {
	if e, ok := embeddedFamily(family); ok {
		return [][]byte{e.data}, nil
	}
	return system.familyFiles(family)
}

func (s *store) familyFiles(family string) ([][]byte, error) {
	if _, err := s.fontmap(context.Background()); err != nil {
		return nil, err
	}
	s.mu.Lock()
	faces := s.installedFaces(family)
	s.mu.Unlock()
	var paths []string
	for _, f := range faces {
		if !slices.Contains(paths, f.loc.File) {
			paths = append(paths, f.loc.File)
		}
	}
	out := make([][]byte, 0, len(paths))
	for _, p := range paths {
		data, err := readFontFile(p)
		if err != nil {
			return nil, fmt.Errorf("sysfont: family %q: %w", family, err)
		}
		out = append(out, data)
	}
	return out, nil
}

// FallbackFile returns the contents of a font file with a glyph for r,
// picked as Fallback picks a face for it, and nil when no face has one.
func FallbackFile(r rune) ([]byte, error) { return system.fallbackFile(r) }

func (s *store) fallbackFile(r rune) ([]byte, error) {
	fm, err := s.fontmap(context.Background())
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	fm.SetQuery(fontscan.Query{Families: fallbackFamilies, Aspect: regAspect})
	fm.SetScript(language.LookupScript(r))
	face := fm.ResolveFace(r)
	var loc fontscan.Location
	if face != nil {
		loc = fm.FontLocation(face.Font)
	}
	s.mu.Unlock()
	if face == nil {
		return nil, nil
	}
	if _, ok := face.NominalGlyph(r); !ok {
		return nil, nil
	}
	for _, e := range []embeddedFont{embeddedSans, embeddedMono} {
		if loc == e.location() {
			return e.data, nil
		}
	}
	data, err := readFontFile(loc.File)
	if err != nil {
		return nil, fmt.Errorf("sysfont: fallback for %U: %w", r, err)
	}
	return data, nil
}

var generics = []string{fontscan.SansSerif, fontscan.Serif, fontscan.Monospace}

// GenericFamily is the installed family the CSS generic keyword
// (sans-serif, serif, monospace) resolves to.
func GenericFamily(keyword string) (string, error) {
	if !slices.Contains(generics, keyword) {
		return "", fmt.Errorf("sysfont: %q is not one of the generic families %v", keyword, generics)
	}
	tf, err := system.lookup(keyword, regAspect)
	if err != nil {
		return "", err
	}
	return tf.Family(), nil
}

func readFontFile(path string) ([]byte, error) {
	data, err := os.ReadFile(path) //nolint:gosec // a font file fontscan's index of the installed font directories names
	if err != nil {
		return nil, err
	}
	if len(data) > FileLimit {
		return nil, fmt.Errorf("font file %s: %d bytes, past %d", path, len(data), FileLimit)
	}
	return data, nil
}
