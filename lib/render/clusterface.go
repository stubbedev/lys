package render

import (
	"golang.org/x/text/unicode/norm"

	"github.com/stubbedev/lys/lib/text"
	"github.com/stubbedev/lys/lib/third_party/typesetting/harfbuzz"
)

// Faces is a list of font faces, in order of preference.
type Faces interface {
	Len() int
	// Covers reports whether face i has a glyph for r.
	Covers(i int, r rune) bool
	// Color reports whether face i has colour glyphs, as an emoji font has.
	Color(i int) bool
	// Named reports whether whoever wrote the text named face i for it,
	// rather than it being one to fall back on.
	Named(i int) bool
}

// FaceFit is how well a face draws a grapheme cluster, the best last.
type FaceFit uint8

// A face of another presentation than the cluster asks for draws it worse
// than any of the right one.
const (
	// FitNone is a face without a glyph for the cluster's first character.
	FitNone FaceFit = iota
	fitOtherBase
	fitOtherWhole
	fitBase
	// FitWhole is a face with a glyph for every character of the cluster, in
	// the presentation it asks for: no other face draws it better.
	FitWhole
)

// FaceFor is the face of faces that draws cluster, one grapheme cluster:
// the first of those that fit it best, and the first of all when none has a
// glyph for it. A cluster is drawn from one face, so one that has a letter
// and its marks goes before one that has the letter alone (CSS Fonts 4
// section 5.3), and a face of the presentation the cluster asks for before
// any other. An emoji font the text names draws an emoji that is text only by
// default.
func FaceFor(faces Faces, cluster []rune) (int, FaceFit) {
	best, fit := 0, FitNone
	c := needs{cluster: cluster, form: text.PresentationOf(cluster)}
	for i := range faces.Len() {
		if f := c.fitOf(faces, i); f > fit {
			best, fit = i, f
			if fit == FitWhole {
				break
			}
		}
	}
	return best, fit
}

// ClusterGlyphs are the characters of cluster a face has to have glyphs for: all
// but those that only say how the others are drawn, as a selector does.
func ClusterGlyphs(cluster []rune) []rune {
	out := make([]rune, 0, len(cluster))
	for _, r := range cluster {
		if !harfbuzz.IsDefaultIgnorable(r) {
			out = append(out, r)
		}
	}
	return out
}

// ComposedCluster is cluster with each letter and mark that have one character
// between them as that character (UAX #15, NFC), which a shaper draws them
// with where a face lacks the mark.
func ComposedCluster(cluster []rune) []rune { return []rune(norm.NFC.String(string(cluster))) }

// needs is what drawing a cluster takes, its composed form worked out for
// the first face that lacks a character of it as written.
type needs struct {
	cluster  []rune
	composed []rune
	form     text.Presentation
}

func (n *needs) fitOf(faces Faces, i int) FaceFit {
	whole, base := fitOtherWhole, fitOtherBase
	if n.form.Suits(faces.Color(i)) || n.form == text.DefaultTextPresentation && faces.Named(i) {
		whole, base = FitWhole, fitBase
	}
	if coversAll(faces, i, n.cluster) {
		return whole
	}
	if len(n.cluster) == 1 {
		return FitNone
	}
	if n.composed == nil {
		n.composed = ComposedCluster(n.cluster)
	}
	switch {
	case len(n.composed) < len(n.cluster) && coversAll(faces, i, n.composed):
		return whole
	case faces.Covers(i, n.cluster[0]):
		return base
	}
	return FitNone
}

func coversAll(faces Faces, i int, rs []rune) bool {
	for _, r := range rs {
		if !harfbuzz.IsDefaultIgnorable(r) && !faces.Covers(i, r) {
			return false
		}
	}
	return true
}
