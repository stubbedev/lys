package html

import (
	"encoding/binary"
	"image/color"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/golden"
	"github.com/stubbedev/lys/lib/third_party/folio/html/wordtest"
)

// rgb is an Office Art colour of red, green and blue.
func rgb(r, g, b uint32) uint32 { return r | g<<8 | b<<16 }

// msoVertices is an IMsoArray of 16-bit vertices.
func msoVertices(pts ...int16) []byte {
	b := binary.LittleEndian.AppendUint16(nil, uint16(len(pts)/2))
	b = binary.LittleEndian.AppendUint16(b, uint16(len(pts)/2))
	b = binary.LittleEndian.AppendUint16(b, 0xFFF0)
	for _, p := range pts {
		b = binary.LittleEndian.AppendUint16(b, uint16(p))
	}
	return b
}

// msoPath is an IMsoArray of segments.
func msoPath(segs ...uint16) []byte {
	b := binary.LittleEndian.AppendUint16(nil, uint16(len(segs)))
	b = binary.LittleEndian.AppendUint16(b, uint16(len(segs)))
	b = binary.LittleEndian.AppendUint16(b, 2)
	for _, s := range segs {
		b = binary.LittleEndian.AppendUint16(b, s)
	}
	return b
}

// floatingDoc is a Word 97 document on a 576 by 384 pixel page with
// margins of 48 holding floating shapes: a blue ellipse outlined in red,
// 96 pixels square, squared on the right of its paragraph; a yellow
// text box 192 by 48 between two paragraphs, 96 pixels into the column;
// a green picture 48 pixels square pinned behind the text 300 pixels
// across the page and 240 down; a group in the page's top right corner
// of a red square and a green freeform triangle; an orange bar 96 by 24
// turned a quarter in the left margin; a hidden cyan square; and in its
// header a magenta square in the page's bottom right corner.
func floatingDoc(t *testing.T) []byte {
	t.Helper()
	noLine := wordtest.Prop{ID: 0x01FF, Value: 0x00080000}
	fill := func(c uint32) wordtest.Prop { return wordtest.Prop{ID: 0x0181, Value: c} }
	words := strings.Repeat("Words run round the ellipse. ", 7)
	para := func(text string) wordtest.Para { return wordtest.Para{Runs: []wordtest.Run{{Text: text}}} }
	return wordtest.Build(wordtest.Doc{
		Paras: []wordtest.Para{
			para("\x08" + words + "\r"),
			para("Above the box\r"),
			para("\x08Below the box\r"),
			para("\x08\x08\x08\x08Last\r"),
		},
		Header: []wordtest.Para{para("Header\x08\r")},
		Shapes: []wordtest.Shape{
			{Frame: [4]int{0, 0, 1440, 1440}, BX: 2, BY: 2, Wrap: 2, Kind: 3, Props: []wordtest.Prop{
				fill(rgb(0, 0, 255)), {ID: 0x01C0, Value: rgb(255, 0, 0)}, {ID: 0x01CB, Value: 12700},
				{ID: 0x0384}, {ID: 0x0386}, {ID: 0x038F, Value: 3},
			}},
			{Frame: [4]int{1440, 0, 4320, 720}, BX: 2, BY: 2, Wrap: 1, Kind: 202, Props: []wordtest.Prop{
				fill(rgb(255, 255, 0)), {ID: 0x01BF, Value: 0x00100010}, noLine,
			}, Text: []wordtest.Para{para("Boxed words\r")}},
			{Frame: [4]int{4500, 3600, 5220, 4320}, BX: 1, BY: 1, Wrap: 3, Behind: true, Kind: 75, Picture: 1},
			{Frame: [4]int{7200, 300, 8400, 1500}, BX: 1, BY: 1, Wrap: 3, Space: [4]int{0, 0, 1000, 1000}, Members: []wordtest.Shape{
				{Frame: [4]int{0, 0, 500, 500}, Kind: 1, Props: []wordtest.Prop{fill(rgb(255, 0, 0)), noLine}},
				{Frame: [4]int{500, 500, 1000, 1000}, Kind: 0, Props: []wordtest.Prop{
					fill(rgb(0, 255, 0)), noLine,
					{ID: 0xC145, Complex: msoVertices(0, 21600, 10800, 0, 21600, 21600)},
					{ID: 0xC146, Complex: msoPath(0x4000, 0x0002, 0x6001, 0x8000)},
				}},
			}},
			{Frame: [4]int{120, 2250, 480, 3690}, BX: 1, BY: 1, Wrap: 3, Kind: 1, Props: []wordtest.Prop{
				fill(rgb(255, 128, 0)), noLine, {ID: 0x0004, Value: 90 << 16},
			}},
			{Frame: [4]int{0, 0, 720, 720}, BX: 1, BY: 1, Wrap: 3, Kind: 1, Props: []wordtest.Prop{
				fill(rgb(0, 255, 255)), noLine, {ID: 0x03BF, Value: 0x00020002},
			}},
		},
		HeaderShapes: []wordtest.Shape{
			{Frame: [4]int{7920, 5040, 8640, 5760}, BX: 1, BY: 1, Wrap: 3, Kind: 1, Props: []wordtest.Prop{fill(rgb(255, 0, 255)), noLine}},
		},
		Pictures: []wordtest.Picture{{PNG: []byte(pngOf(t, 4, 4, color.NRGBA{0, 255, 0, 255}))}},
	})
}

// A Word 97 document's floating shapes lie where their anchors place
// them and draw as their properties say: an ellipse filled and outlined
// squared on the right of its paragraph, its text kept beside it; a
// text box's paragraphs in its fill between the paragraphs it wraps
// above and below it; a picture from the blip store pinned behind the
// text where the page puts it; a group's members where its coordinates
// place them, a freeform drawn by its path; a turned shape turned in its
// rectangle; a hidden shape nowhere; and a header's shape on its page.
// The page draws as its golden.
func TestAWordBinaryDocumentsFloatingShapesLieWhereAnchored(t *testing.T) {
	d, err := Load(floatingDoc(t))
	if err != nil {
		t.Fatal(err)
	}
	if n := d.NumPages(); n != 1 {
		t.Fatalf("the document lays out as %d pages, want 1", n)
	}
	img := pageImage(t, d, 0)
	at := func(x, y int) color.NRGBA { return img.NRGBAAt(x, y) }
	red, green, blue, yellow := color.NRGBA{255, 0, 0, 255}, color.NRGBA{0, 255, 0, 255}, color.NRGBA{0, 0, 255, 255}, color.NRGBA{255, 255, 0, 255}
	orange, cyan, magenta := color.NRGBA{255, 128, 0, 255}, color.NRGBA{0, 255, 255, 255}, color.NRGBA{255, 0, 255, 255}
	if c := at(480, 96); c != blue {
		t.Errorf("the ellipse's centre, right of the column's top, is %v, want blue", c)
	}
	if c := at(432, 96); c.R <= c.B || c.G > 60 {
		t.Errorf("the ellipse's left edge is %v, want its red outline", c)
	}
	if c := at(436, 52); c == blue {
		t.Error("the ellipse's box's corner is blue, want it an ellipse")
	}
	plain, _ := pageText(t, d, 0)
	words := wordsAt(t, d, 0)
	for _, b := range []string{"Words", "Boxed", "words", "Above", "Below", "Last", "Header"} {
		if _, ok := words[b]; !ok {
			t.Errorf("the page reads %q, want %q in it", plain, b)
		}
	}
	p, _ := d.Page(0)
	st, err := p.StructuredText()
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range st.Blocks {
		for _, l := range b.Lines {
			for _, ch := range l.Chars {
				if r := ch.Quad.Bounds(); r.Y0 < 144*pxPerPoint && r.Y1 > 48*pxPerPoint && r.X1 > 432*pxPerPoint+0.5 && ch.Rune != ' ' {
					t.Fatalf("%q runs to %g over the squared ellipse", ch.Rune, r.X1/pxPerPoint)
				}
			}
		}
	}
	top := -1
	for y := range 384 {
		if at(48+96+4, y) == yellow {
			top = y
			break
		}
	}
	if top < 0 {
		t.Fatal("the text box is not drawn")
	}
	if c := at(48+96-4, top+4); c == yellow {
		t.Error("the text box is drawn from the column's edge, want 96 pixels in")
	}
	boxed := words["Boxed"]
	if boxed.X0 < 144 || boxed.X1 > 336 || boxed.Y0 < float32(top) || boxed.Y1 > float32(top+48) {
		t.Errorf("the text box's words lie at %v, want inside its box at 144, %d, 192 by 48", boxed, top)
	}
	if above, below := words["Above"], words["Below"]; above.Y1 > float32(top)+1 || below.Y0 < float32(top+48)-1 {
		t.Errorf("the paragraphs around the text box at %d end at %g and start at %g, want above and below it", top, above.Y1, below.Y0)
	}
	if c := at(324, 264); c != green {
		t.Errorf("the picture's place, 300 across and 240 down the page, is %v, want green", c)
	}
	if c := at(500, 40); c != red {
		t.Errorf("the group's first member's place is %v, want red", c)
	}
	if c := at(540, 94); c != green {
		t.Errorf("the group's triangle's base is %v, want green", c)
	}
	if c := at(523, 63); c == green {
		t.Error("the group's triangle fills its box's corner, want it a triangle")
	}
	if c := at(20, 240); c != orange {
		t.Errorf("the turned bar's foot, in the left margin, is %v, want orange", c)
	}
	if c := at(20+20, 160); c == orange {
		t.Error("the turned bar lies across, want it turned upright")
	}
	if c := at(12, 12); c == cyan {
		t.Error("the hidden shape is drawn")
	}
	if c := at(576-12, 384-12); c != magenta {
		t.Errorf("the page's bottom right corner is %v, want the header's magenta square", c)
	}
	var kinds []string
	for _, it := range d.Manifest() {
		if strings.HasPrefix(it.Path, "media/") {
			kinds = append(kinds, it.Type)
		}
	}
	if !strings.Contains(strings.Join(kinds, " "), "image/png") || !strings.Contains(strings.Join(kinds, " "), "image/svg+xml") {
		t.Errorf("the manifest lists pictures of %q, want the PNG and the shapes' SVGs", kinds)
	}
	golden.Check(t, "testdata", "doc-floats", img, golden.Tolerance{})
}

// A shape anchor in a Word 97 document without drawings, or naming a
// shape its drawing lacks, draws nothing, and the text around it reads
// as it does.
func TestAWordBinaryDocumentsShapeAnchorOfNoShapeDrawsNothing(t *testing.T) {
	for name, doc := range map[string]wordtest.Doc{
		"no drawing": {Paras: []wordtest.Para{{Runs: []wordtest.Run{{Text: "Before\x08after\r"}}}}},
		"a drawing of other shapes": {
			Paras:        []wordtest.Para{{Runs: []wordtest.Run{{Text: "Before\x08after\r"}}}},
			HeaderShapes: []wordtest.Shape{{Frame: [4]int{0, 0, 720, 720}, BX: 1, BY: 1, Wrap: 3, Kind: 1}},
		},
	} {
		t.Run(name, func(t *testing.T) {
			d, err := Load(wordtest.Build(doc))
			if err != nil {
				t.Fatal(err)
			}
			plain, _ := pageText(t, d, 0)
			if !strings.Contains(plain, "Beforeafter") {
				t.Errorf("the page reads %q, want Beforeafter", plain)
			}
			for _, it := range d.Manifest() {
				if strings.HasPrefix(it.Path, "media/") {
					t.Errorf("the document keeps %s, want no drawing", it.Path)
				}
			}
			body, _ := d.Read(docBody)
			if strings.Contains(string(body), "position:relative") {
				t.Errorf("the paragraph is set for drawings it does not hold:\n%s", body)
			}
		})
	}
}
