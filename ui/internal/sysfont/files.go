package sysfont

import (
	"context"
	"fmt"
	"slices"
	"sync"

	"github.com/stubbedev/lys/lib/assetfile"
	"github.com/stubbedev/lys/lib/third_party/typesetting/font"
	"github.com/stubbedev/lys/lib/third_party/typesetting/fontscan"
)

// Face is one installed or embedded face: where it is, and the aspect a
// family is matched by. Describing one opens nothing.
type Face struct {
	loc    fontscan.Location
	aspect font.Aspect
}

// Location is where the face lies.
func (f Face) Location() fontscan.Location { return f.loc }

// Aspect is the face's style, weight and stretch.
func (f Face) Aspect() font.Aspect { return f.aspect }

// Data is the contents of the file the face is in, at the index its
// Location names. The file is mapped, once for the process however many of
// its faces are asked for, and stays mapped: what is never read of it costs
// only address space.
func (f Face) Data() ([]byte, error) {
	for _, e := range embeddedFonts {
		if f.loc == e.location() {
			return e.data, nil
		}
	}
	return files.data(f.loc.File)
}

func (e embeddedFont) face() Face { return Face{loc: e.location(), aspect: defaultAspect} }

var defaultAspect = func() font.Aspect {
	var a font.Aspect
	a.SetDefaults()
	return a
}()

type mappedFiles struct {
	mu     sync.Mutex
	byPath map[string][]byte
}

var files = mappedFiles{byPath: map[string][]byte{}}

// data is the font file at path, refused unopened when it is no regular
// file or is larger than FileLimit. A file that fails is tried again by the
// next call.
func (m *mappedFiles) data(path string) ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if data, ok := m.byPath[path]; ok {
		return data, nil
	}
	mapping, err := assetfile.Map(path, FileLimit)
	if err != nil {
		return nil, fmt.Errorf("sysfont: font file: %w", err)
	}
	m.byPath[path] = mapping.Bytes()
	return m.byPath[path], nil
}

// FamilyFaces are the faces of family: the embedded one of an embedded
// family, every installed one otherwise, and none for a family that is
// neither.
func FamilyFaces(family string) ([]Face, error) {
	if e, ok := embeddedFamily(family); ok {
		return []Face{e.face()}, nil
	}
	return system.familyFaces(family)
}

func (s *store) familyFaces(family string) ([]Face, error) {
	if _, err := s.fontmap(context.Background()); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.installedFaces(family), nil
}

// FallbackFace is a face with a glyph for r, picked as Fallback picks one,
// and false when no face has one.
func FallbackFace(r rune) (Face, bool, error) { return system.coveringFace(r) }

func (s *store) coveringFace(r rune) (Face, bool, error) {
	fm, err := s.fontmap(context.Background())
	if err != nil {
		return Face{}, false, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	face := resolveRune(fm, fallbackFamilies, r, regAspect)
	if face == nil {
		return Face{}, false, nil
	}
	if _, ok := face.NominalGlyph(r); !ok {
		return Face{}, false, nil
	}
	_, aspect := fm.FontMetadata(face.Font)
	return Face{loc: fm.FontLocation(face.Font), aspect: aspect}, true, nil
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
