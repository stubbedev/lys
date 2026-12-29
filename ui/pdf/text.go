package pdf

import (
	"fmt"
	"math"
	"strings"
	"unicode/utf16"
)

// Glyph is a rune where it is drawn: its left edge and its width.
type Glyph struct {
	Rune rune
	X, W Points
}

// Run is glyphs of one size on a baseline, which lies Y under the top of the
// page.
type Run struct {
	Y, Size Points
	Glyphs  []Glyph
}

// Link is an area of the page, from its top left corner, that leads to an
// address on the web or of mail.
type Link struct {
	X, Y, W, H Points
	URI        string
}

const (
	// fontCodes is how many glyphs a font has room for.
	fontCodes = 256
	// emUnits is how finely an em is divided, and widthStep how finely the
	// widths of glyphs are told apart.
	emUnits   = 1000
	widthStep = 10
	// ascentUnits and descentUnits are how far text reaches over and under its
	// baseline.
	ascentUnits, descentUnits = 900, -250
)

// inkless is a rune as a font of the document has it, w units wide.
type inkless struct {
	r rune
	w int
}

// inklessFont is a font of glyphs that draw nothing: the image of a page shows
// its text, over which this lies to be selected, searched and read out.
type inklessFont struct {
	obj    int
	glyphs []inkless
}

// place is the font and the code that have g, which are made for it if need be.
func (w *Writer) place(g inkless) (font, code int) {
	at, ok := w.codes[g]
	if !ok {
		if at = len(w.codes); at%fontCodes == 0 {
			w.fonts = append(w.fonts, &inklessFont{obj: w.alloc()})
		}
		w.codes[g] = at
		f := w.fonts[at/fontCodes]
		f.glyphs = append(f.glyphs, g)
	}
	return at / fontCodes, at % fontCodes
}

// text is the operators that lay runs over a page of height, invisibly, and the
// fonts they use.
func (w *Writer) text(runs []Run, height Points) (ops string, fonts []int) {
	var b strings.Builder
	used := map[int]bool{}
	for _, r := range runs {
		if len(r.Glyphs) == 0 || r.Size <= 0 {
			continue
		}
		pen, current := r.Glyphs[0].X, -1
		fmt.Fprintf(&b, "\nBT 3 Tr 1 0 0 1 %s %s Tm", num(pen), num(height-r.Y))
		for _, g := range r.Glyphs {
			width := int(math.Round(float64(g.W/r.Size)*emUnits/widthStep)) * widthStep
			font, code := w.place(inkless{r: g.Rune, w: width})
			if font != current {
				if current >= 0 {
					b.WriteString("] TJ")
				}
				fmt.Fprintf(&b, " /F%d %s Tf [", font, num(r.Size))
				if current = font; !used[font] {
					used[font] = true
					fonts = append(fonts, font)
				}
			}
			if back := int(math.Round(float64((pen-g.X)/r.Size) * emUnits)); back != 0 {
				fmt.Fprintf(&b, "%d", back)
				pen -= Points(back) * r.Size / emUnits
			}
			fmt.Fprintf(&b, "<%02X>", code)
			pen += Points(width) * r.Size / emUnits
		}
		b.WriteString("] TJ ET")
	}
	return b.String(), fonts
}

// writeFonts writes the fonts the pages use.
func (w *Writer) writeFonts() {
	procs := map[int]int{}
	for _, f := range w.fonts {
		var named, glyphs, widths strings.Builder
		for code, g := range f.glyphs {
			proc, ok := procs[g.w]
			if !ok {
				proc = w.alloc()
				procs[g.w] = proc
				w.stream(proc, fmt.Sprintf("%d 0 d0", g.w))
			}
			fmt.Fprintf(&named, " /g%d", code)
			fmt.Fprintf(&glyphs, " /g%d %d 0 R", code, proc)
			fmt.Fprintf(&widths, " %d", g.w)
		}
		unicode := w.alloc()
		w.stream(unicode, f.unicode())
		w.begin(f.obj)
		w.out.printf("<< /Type /Font /Subtype /Type3 /FontBBox [0 %d %d %d] /FontMatrix [%v 0 0 %v 0 0] /FirstChar 0 /LastChar %d /Widths [%s ] /Encoding << /Type /Encoding /Differences [0%s] >> /CharProcs <<%s >> /Resources << >> /ToUnicode %d 0 R >>\nendobj\n",
			descentUnits, emUnits, ascentUnits, 1.0/emUnits, 1.0/emUnits, len(f.glyphs)-1, widths.String(), named.String(), glyphs.String(), unicode)
	}
}

// mappedAtOnce is how many codes one block of a CMap may map.
const mappedAtOnce = 100

// unicode is the CMap that has the runes of f's codes.
func (f *inklessFont) unicode() string {
	var b strings.Builder
	b.WriteString("/CIDInit /ProcSet findresource begin\n12 dict begin\nbegincmap\n/CIDSystemInfo << /Registry (Adobe) /Ordering (UCS) /Supplement 0 >> def\n/CMapName /Adobe-Identity-UCS def\n/CMapType 2 def\n1 begincodespacerange\n<00> <FF>\nendcodespacerange\n")
	for from := 0; from < len(f.glyphs); from += mappedAtOnce {
		block := f.glyphs[from:min(from+mappedAtOnce, len(f.glyphs))]
		fmt.Fprintf(&b, "%d beginbfchar\n", len(block))
		for i, g := range block {
			fmt.Fprintf(&b, "<%02X> <%s>\n", from+i, utf16Hex(string(g.r)))
		}
		b.WriteString("endbfchar\n")
	}
	b.WriteString("endcmap\nCMapName currentdict /CMap defineresource pop\nend\nend")
	return b.String()
}

func utf16Hex(s string) string {
	var b strings.Builder
	for _, u := range utf16.Encode([]rune(s)) {
		fmt.Fprintf(&b, "%04X", u)
	}
	return b.String()
}

// annotate writes the links of a page of height, and has their objects.
func (w *Writer) annotate(links []Link, height Points) []int {
	objs := make([]int, len(links))
	for i, l := range links {
		objs[i] = w.alloc()
		w.begin(objs[i])
		w.out.printf("<< /Type /Annot /Subtype /Link /Rect [%s %s %s %s] /Border [0 0 0] /A << /S /URI /URI <%X> >> >>\nendobj\n",
			num(l.X), num(height-l.Y-l.H), num(l.X+l.W), num(height-l.Y), l.URI)
	}
	return objs
}
