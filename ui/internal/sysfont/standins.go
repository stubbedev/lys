package sysfont

import (
	"slices"
	"strings"

	"github.com/stubbedev/lys/lib/third_party/typesetting/font"
	"github.com/stubbedev/lys/lib/third_party/typesetting/fontscan"
)

// InterfaceFamilies are the names a document asks for the interface font of
// another system by, for which the desktop's own is what it means.
var InterfaceFamilies = []string{
	"-apple-system", "BlinkMacSystemFont", "San Francisco", "SF Pro", "SF Pro Display", "SF Pro Text", ".SFNSText-Regular",
	"Segoe UI", "Segoe UI Variable", "Segoe UI Web (West European)",
}

// classes are the generic families of the families fontconfig's rules do not
// know and whose names do not say.
var classes = map[string][]string{
	fontscan.Monospace: {"Menlo", "Monaco", "SFMono-Regular", "Lucida Console", "Lucida Sans Typewriter"},
	fontscan.Serif: {
		"Baskerville", "Book Antiqua", "Charter", "Didot", "Hoefler Text", "Iowan Old Style", "Lora", "Merriweather", "Playfair Display",
	},
	fontscan.SansSerif: InterfaceFamilies,
}

// Class is the generic family (sans-serif, serif, monospace) family belongs
// to, installed or not, and false for one nothing says it of.
func Class(family string) (generic string, ok bool) {
	key := font.NormalizeFamily(family)
	for _, generic := range generics {
		if slices.ContainsFunc(classes[generic], func(name string) bool { return font.NormalizeFamily(name) == key }) {
			return generic, true
		}
	}
	if _, generic := fontscan.StandIns(family); generic != "" {
		return generic, true
	}
	words := strings.Fields(strings.ToLower(family))
	switch {
	case slices.Contains(words, "mono"), slices.Contains(words, "code"):
		return fontscan.Monospace, true
	case slices.Contains(words, "sans"):
		return fontscan.SansSerif, true
	case slices.Contains(words, "serif"):
		return fontscan.Serif, true
	}
	return "", false
}

// decorative are the generic families a system may have no font of, for which
// the matcher would give one of another kind.
var decorative = []string{fontscan.Cursive, fontscan.Fantasy}

// facesOrStandIns is the installed faces of family, else those of the first
// family installed that stands in for it, which for a decorative generic is
// one of its kind. Caller holds s.mu.
func (s *store) facesOrStandIns(family string) []Face {
	if faces := s.installedFaces(family); len(faces) > 0 {
		return faces
	}
	if key := font.NormalizeFamily(family); matcherFamilies[key] && !slices.Contains(decorative, key) {
		return nil
	}
	standIns, _ := fontscan.StandIns(family)
	for _, name := range standIns {
		if faces := s.installedFaces(name); len(faces) > 0 {
			return faces
		}
	}
	return nil
}
