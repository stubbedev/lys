package sysfont

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"

	"github.com/stubbedev/lys/lib/assetfile"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/text"
	"github.com/stubbedev/lys/lib/third_party/typesetting/font"
	"github.com/stubbedev/lys/lib/third_party/typesetting/fontscan"
	"github.com/stubbedev/lys/lib/third_party/typesetting/language"
)

// Face is one installed or embedded face: where it is, and the aspect a
// family is matched by. Describing one opens nothing.
type Face struct {
	Location fontscan.Location
	Aspect   font.Aspect
}

// Data is the contents of the file the face is in, at the index its
// Location names. The file is mapped, once for the process however many of
// its faces are asked for, and stays mapped: what is never read of it costs
// only address space.
func (f Face) Data() ([]byte, error) {
	for _, e := range embeddedFonts {
		if f.Location == e.location() {
			return e.data, nil
		}
	}
	return files.data(f.Location.File)
}

func (e embeddedFont) face() Face { return Face{Location: e.location(), Aspect: defaultAspect} }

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
// family, every installed one otherwise, those of an installed family of the
// same metrics for one that is not (Liberation Sans for Arial) or of the kind
// for the generics cursive and fantasy, and none where there is neither.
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
	return s.facesOrStandIns(family), nil
}

// FallbackFace is a face that draws cluster, one grapheme cluster: with a
// glyph for every character of it where an installed face has them, else for
// its first, and false when none has. It is picked in the order Fallback
// picks faces in.
func FallbackFace(cluster string) (Face, bool, error) { return system.coveringFace(cluster) }

func (s *store) coveringFace(cluster string) (Face, bool, error) {
	rs := []rune(cluster)
	if len(rs) == 0 {
		return Face{}, false, errors.New("sysfont: a fallback for an empty cluster")
	}
	fm, err := s.fontmap(context.Background())
	if err != nil {
		return Face{}, false, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	face := clusterFace(fm, fallbackFamilies, rs, regAspect)
	if face == nil {
		return Face{}, false, nil
	}
	_, aspect := fm.FontMetadata(face.Font)
	return Face{Location: fm.FontLocation(face.Font), Aspect: aspect}, true, nil
}

// clusterFace is the first face, of families at aspect and then of any in fm,
// that has a glyph for every character of cluster, as it is written or
// composed, else for its first character, and nil when none has. A face of the
// presentation cluster asks for goes before any other. Caller holds the
// store's mu.
func clusterFace(fm *fontscan.FontMap, families []string, cluster []rune, aspect font.Aspect) *font.Face {
	fm.SetQuery(fontscan.Query{Families: families, Aspect: aspect})
	fm.SetScript(language.LookupScript(cluster[0]))
	written, composed := render.ClusterGlyphs(cluster), render.ClusterGlyphs(render.ComposedCluster(cluster))
	form := text.PresentationOf(cluster)
	for _, fits := range [...]func(*font.Face) bool{
		func(f *font.Face) bool { return form.Suits(f.HasColorGlyphs()) },
		func(*font.Face) bool { return true },
	} {
		if face := fm.ResolveFaceForAny(fits, written, composed); face != nil {
			return face
		}
		if face := fm.ResolveFaceForAny(fits, cluster[:1]); face != nil {
			return face
		}
	}
	return nil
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
