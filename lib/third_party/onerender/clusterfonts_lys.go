package onerender

import (
	"iter"
	"slices"

	"recursiveai.org/go/onefont"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/text"
	"github.com/stubbedev/lys/lib/third_party/typesetting/font"
)

// clusterFonts is the fonts of a chain in order of preference. It picks a
// font for each grapheme cluster of a text, as render.FaceFor does, and
// shapes the text over them. It keeps buffers between calls, so it is not
// for concurrent use.
type clusterFonts struct {
	faces []*FontFace
	fonts []onefont.Font
	named int // how many of them, the first, are of the style's font-family
	seg   onefont.Segmenter
	ends  []int
	rs    []rune
	runs  []onefont.FontRun
	piece [1]onefont.TextRun
}

func (c *clusterFonts) Len() int { return len(c.fonts) }

// Covers has a private use character drawn by the fonts of the style's
// font-family alone: any other font means something else by it.
func (c *clusterFonts) Covers(i int, r rune) bool {
	return (i < c.named || !text.IsPrivateUse(r)) && c.fonts[i].GlyphIndex(r) != 0
}

func (c *clusterFonts) Color(i int) bool { return c.faces[i].colored }

func (c *clusterFonts) Named(i int) bool { return i < c.named }

// fontRuns are the stretches of text each drawn with one font. A cluster
// that shows nothing takes the font of the one before it. The slice is good
// until the next call.
func (c *clusterFonts) fontRuns(text string) []onefont.FontRun {
	c.runs = c.runs[:0]
	if len(c.fonts) == 0 || text == "" {
		return c.runs
	}
	if len(c.fonts) == 1 {
		c.runs = append(c.runs, onefont.FontRun{End: len(text)})
		return c.runs
	}
	start := 0
	for cl, end := range c.clusters(text) {
		n := len(c.runs)
		var picked int
		if n > 0 && showsNothing(cl[0]) {
			picked = c.runs[n-1].Font
		} else {
			picked, _ = render.FaceFor(c, cl)
		}
		if n > 0 && c.runs[n-1].Font == picked {
			c.runs[n-1].End = end
		} else {
			c.runs = append(c.runs, onefont.FontRun{Start: start, End: end, Font: picked})
		}
		start = end
	}
	return c.runs
}

// clusters are the grapheme clusters of text, each good until the next,
// with the offset it ends at.
func (c *clusterFonts) clusters(text string) iter.Seq2[[]rune, int] {
	return func(yield func([]rune, int) bool) {
		c.ends = c.ends[:0]
		if isASCII(text) {
			for i := range len(text) {
				if text[i] != '\r' || i+1 == len(text) || text[i+1] != '\n' {
					c.ends = append(c.ends, i+1)
				}
			}
		} else {
			c.ends = c.seg.AppendGraphemeBreaks(c.ends, text)
		}
		start := 0
		for _, end := range c.ends {
			c.rs = c.rs[:0]
			for _, r := range text[start:end] {
				c.rs = append(c.rs, r)
			}
			if !yield(c.rs, end) {
				return
			}
			start = end
		}
	}
}

// shapeRuns shapes text, each stretch of it with its font. Clusters and
// feature ranges are offsets in text.
func (c *clusterFonts) shapeRuns(s *onefont.Shaper, text string, opts []onefont.ShapeOption) iter.Seq2[onefont.ShapedRun, error] {
	return func(yield func(onefont.ShapedRun, error) bool) {
		for _, fr := range c.fontRuns(text) {
			c.piece[0] = onefont.TextRun{Start: fr.Start, End: fr.End}
			for run, err := range s.ShapeRuns(text, c.fonts[fr.Font], c.piece[:], opts...) {
				run.Font = fr.Font
				if !yield(run, err) || err != nil {
					return
				}
			}
		}
	}
}

// showsNothing reports whether a cluster starting with r has no glyph of its
// own.
func showsNothing(r rune) bool {
	switch {
	case r <= 0x1F, r >= 0x7F && r <= 0x9F, r == 0xAD, r == 0x61C,
		r >= 0x200B && r <= 0x200F, r >= 0x2028 && r <= 0x202E,
		r >= 0x2060 && r <= 0x2064, r >= 0x2066 && r <= 0x206F, r == 0xFEFF:
		return true
	}
	return false
}

func hasColorGlyphs(f *onefont.Face) bool {
	return slices.ContainsFunc(font.ColorTables[:], func(table string) bool { return f.HasTable(onefont.MakeTag(table)) })
}

// faceList is faces as they are in their files.
type faceList []*FontFace

func (l faceList) Len() int { return len(l) }

func (l faceList) Covers(i int, r rune) bool { return l[i].Face.GlyphIndex(r) != 0 }

func (l faceList) Color(i int) bool { return l[i].colored }

// Named is false: they are what the system answered with.
func (l faceList) Named(int) bool { return false }
