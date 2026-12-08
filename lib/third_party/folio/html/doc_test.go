package html

import (
	"encoding/binary"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/stubbedev/lys/lib/cfb/cfbtest"
	"github.com/stubbedev/lys/lib/golden"
)

// docRunSpec is a run of a built Word document's text: its characters
// and the character modifiers it carries.
type docRunSpec struct {
	text   string
	grpprl []byte
}

// docParaSpec is a paragraph of a built Word document: its runs, ending
// with its mark, its style and its paragraph modifiers.
type docParaSpec struct {
	runs   []docRunSpec
	istd   uint16
	grpprl []byte
}

// sprmBytes is a modifier: its code and operand.
func sprmBytes(code uint16, operand ...byte) []byte {
	return append(binary.LittleEndian.AppendUint16(nil, code), operand...)
}

// u16 is a little-endian 16-bit operand.
func u16(v int) []byte { return binary.LittleEndian.AppendUint16(nil, uint16(v)) }

// buildDoc writes a Word 97 document of paras: the text in two pieces,
// the first in UTF-16 and the second compressed in Windows-1252 (for
// the last paragraph, whose text must be Latin-1 or Windows-1252), one
// formatted disk page of character runs and one of paragraphs, a
// stylesheet of a Normal paragraph style at 12 points in Arial and a
// heading 1 based on it, bold at 16 points, a font table, and one
// section of a 576 by 384 pixel page with margins of 48.
func buildDoc(t testing.TB, paras []docParaSpec) []byte {
	t.Helper()
	le := binary.LittleEndian
	const textAt, compressedAt, chpxPage, papxPage, sepxAt = 1024, 3072, 4, 5, 6144
	wd := make([]byte, 7168)
	var units []uint16
	var compressed []byte
	type span struct {
		fc, end int
		grpprl  []byte
	}
	var chars, parasAt []span
	for i, p := range paras {
		last := i == len(paras)-1
		start := 0
		for _, r := range p.runs {
			from := textAt + 2*len(units)
			if last {
				from = compressedAt + len(compressed)
			}
			if last {
				compressed = append(compressed, r.text...)
			} else {
				units = append(units, utf16.Encode([]rune(r.text))...)
			}
			to := textAt + 2*len(units)
			if last {
				to = compressedAt + len(compressed)
			}
			chars = append(chars, span{from, to, r.grpprl})
			if start == 0 {
				start = from
			}
		}
		end := textAt + 2*len(units)
		if last {
			end = compressedAt + len(compressed)
		}
		parasAt = append(parasAt, span{start, end, append(u16(int(p.istd)), p.grpprl...)})
	}
	for i, u := range units {
		le.PutUint16(wd[textAt+2*i:], u)
	}
	copy(wd[compressedAt:], compressed)

	page := func(spans []span, para bool) []byte {
		b := make([]byte, 512)
		n := len(spans)
		for i, s := range spans {
			le.PutUint32(b[4*i:], uint32(s.fc))
			le.PutUint32(b[4*i+4:], uint32(s.end))
		}
		b[511] = byte(n)
		free := 510
		for i, s := range spans {
			if len(s.grpprl) == 0 && !para {
				continue
			}
			if para {
				body := s.grpprl
				if len(body)%2 != 0 {
					body = append(body, 0)
				}
				size := 2 + len(body)
				free = (free - size) &^ 1
				b[free], b[free+1] = 0, byte(len(body)/2)
				copy(b[free+2:], body)
				b[4*(n+1)+13*i] = byte(free / 2)
				continue
			}
			size := 1 + len(s.grpprl)
			free = (free - size) &^ 1
			b[free] = byte(len(s.grpprl))
			copy(b[free+1:], s.grpprl)
			b[4*(n+1)+i] = byte(free / 2)
		}
		return b
	}
	copy(wd[chpxPage*512:], page(chars, false))
	copy(wd[papxPage*512:], page(parasAt, true))

	sepx := slices16(sprmBytes(0xB01F, u16(8640)...), sprmBytes(0xB020, u16(5760)...), sprmBytes(0xB021, u16(720)...),
		sprmBytes(0xB022, u16(720)...), sprmBytes(0x9023, u16(720)...), sprmBytes(0x9024, u16(720)...))
	le.PutUint16(wd[sepxAt:], uint16(len(sepx)))
	copy(wd[sepxAt+2:], sepx)

	var table []byte
	pairs := make([]uint32, 2*93)
	put := func(i int, b []byte) {
		pairs[2*i], pairs[2*i+1] = uint32(len(table)), uint32(len(b))
		table = append(table, b...)
	}
	ccp := len(units) + len(compressed)
	clx := []byte{2}
	plc := binary.LittleEndian.AppendUint32(nil, 0)
	plc = binary.LittleEndian.AppendUint32(plc, uint32(len(units)))
	plc = binary.LittleEndian.AppendUint32(plc, uint32(ccp))
	plc = append(plc, 0, 0)
	plc = binary.LittleEndian.AppendUint32(plc, textAt)
	plc = append(plc, 0, 0, 0, 0)
	plc = binary.LittleEndian.AppendUint32(plc, uint32(compressedAt*2)|0x40000000)
	plc = append(plc, 0, 0)
	clx = binary.LittleEndian.AppendUint32(clx, uint32(len(plc)))
	clx = append(clx, plc...)
	bte := func(fc, end, pn int) []byte {
		b := binary.LittleEndian.AppendUint32(nil, uint32(fc))
		b = binary.LittleEndian.AppendUint32(b, uint32(end))
		return binary.LittleEndian.AppendUint32(b, uint32(pn))
	}
	style := func(name string, sti, kind, base int, papx, chpx []byte) []byte {
		std := u16(sti)
		std = append(std, u16(kind|base<<4)...)
		std = append(std, u16(2)...)
		std = append(std, make([]byte, 4)...)
		std = append(std, u16(len(name))...)
		for _, u := range utf16.Encode([]rune(name)) {
			std = append(std, u16(int(u))...)
		}
		std = append(std, 0, 0)
		upx := func(b []byte) {
			if len(std)%2 != 0 {
				std = append(std, 0)
			}
			std = append(std, u16(len(b))...)
			std = append(std, b...)
		}
		upx(append(u16(0), papx...))
		upx(chpx)
		return append(u16(len(std)), std...)
	}
	stsh := append(u16(18), append(u16(2), append(u16(10), make([]byte, 14)...)...)...)
	stsh = append(stsh, style("Normal", 0, 1, 0xFFF, nil, slices16(sprmBytes(0x4A43, u16(24)...), sprmBytes(0x4A4F, u16(0)...)))...)
	stsh = append(stsh, style("heading 1", 1, 1, 0, nil, slices16(sprmBytes(0x0835, 1), sprmBytes(0x4A43, u16(32)...)))...)
	ffn := make([]byte, 40)
	for _, u := range utf16.Encode([]rune("Arial")) {
		ffn = append(ffn, u16(int(u))...)
	}
	ffn = append(ffn, 0, 0)
	ffn[0] = byte(len(ffn) - 1)
	fonts := append(append(u16(1), u16(0)...), ffn...)
	sed := binary.LittleEndian.AppendUint32(nil, 0)
	sed = binary.LittleEndian.AppendUint32(sed, uint32(ccp))
	sed = append(sed, 0, 0)
	sed = binary.LittleEndian.AppendUint32(sed, sepxAt)
	sed = append(sed, 0, 0, 0, 0, 0, 0)

	put(fibClx, clx)
	put(fibPlcfBteChpx, bte(textAt, compressedAt+len(compressed), chpxPage))
	put(fibPlcfBtePapx, bte(textAt, compressedAt+len(compressed), papxPage))
	put(fibStshf, stsh)
	put(fibSttbfFfn, fonts)
	put(fibPlcfSed, sed)

	le.PutUint16(wd, 0xA5EC)
	le.PutUint16(wd[2:], 0xC1)
	le.PutUint16(wd[10:], 0x0200)
	at := 32
	le.PutUint16(wd[at:], 14)
	at += 2 + 28
	le.PutUint16(wd[at:], 22)
	le.PutUint32(wd[at+2+4*3:], uint32(ccp))
	at += 2 + 88
	le.PutUint16(wd[at:], 93)
	at += 2
	for i, v := range pairs {
		le.PutUint32(wd[at+4*i:], v)
	}
	return cfbtest.Build([]cfbtest.File{{Path: "WordDocument", Data: wd}, {Path: "1Table", Data: table}}, 9)
}

// slices16 joins modifiers into a grpprl.
func slices16(parts ...[]byte) []byte {
	var out []byte
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

// sampleDoc is a Word 97 document: a heading, a paragraph with a bold
// run, a red run and a hyperlink field, a centred paragraph, a two-cell
// table row with red table borders, and a last paragraph in Windows-1252
// with curly quotes.
func sampleDoc(t testing.TB) []byte {
	t.Helper()
	cell := []byte(slices16(sprmBytes(0x2416, 1)))
	rowEnd := slices16(sprmBytes(0x2416, 1), sprmBytes(0x2417, 1),
		sprmBytes(0xD608, append(append(u16(8), 2, 0, 0), append(u16(2880), u16(5760)...)...)...),
		sprmBytes(0xD605, append([]byte{24}, slices16([]byte{8, 1, 6, 0}, []byte{8, 1, 6, 0}, []byte{8, 1, 6, 0}, []byte{8, 1, 6, 0}, []byte{8, 1, 6, 0}, []byte{8, 1, 6, 0})...)...))
	return buildDoc(t, []docParaSpec{
		{istd: 1, runs: []docRunSpec{{text: "A Heading\r"}}},
		{runs: []docRunSpec{{text: "Plain then "}, {text: "bold", grpprl: sprmBytes(0x0835, 1)}, {text: " and "}, {text: "red", grpprl: sprmBytes(0x2A42, 6)},
			{text: " and \x13 HYPERLINK \"https://example.com/\" \x14a link\x15.\r"}}},
		{grpprl: sprmBytes(0x2461, 1), runs: []docRunSpec{{text: "Centred\r"}}},
		{grpprl: cell, runs: []docRunSpec{{text: "Cell one\x07"}}},
		{grpprl: cell, runs: []docRunSpec{{text: "Cell two\x07"}}},
		{grpprl: rowEnd, runs: []docRunSpec{{text: "\x07"}}},
		{runs: []docRunSpec{{text: "Quoted \x93words\x94\r"}}},
	})
}

// A Word 97–2003 document reads as Word lays it out: its heading style
// a heading, bold at 16 points; its runs bold and red where they say;
// a hyperlink field's result a link; a centred paragraph centred; a
// table row of two cells with its red borders; text in both pieces,
// Windows-1252 decoded; its section's page. The page draws as its
// golden.
func TestAWordBinaryDocumentReads(t *testing.T) {
	d, err := Load(sampleDoc(t))
	if err != nil {
		t.Fatal(err)
	}
	if d.Kind() != KindDOC {
		t.Errorf("the document is %v, want DOC", d.Kind())
	}
	p, err := d.Page(0)
	if err != nil {
		t.Fatal(err)
	}
	if b := p.Bounds(); b.X1 != 576*pxPerPoint || b.Y1 != 384*pxPerPoint {
		t.Errorf("the page is %gx%g, want its section's 576x384", b.X1/pxPerPoint, b.Y1/pxPerPoint)
	}
	plain, _ := pageText(t, d, 0)
	for _, want := range []string{"A Heading", "Plain then bold and red and a link.", "Centred", "Cell one", "Cell two", "Quoted “words”"} {
		if !strings.Contains(plain, want) {
			t.Errorf("the page reads %q, want %q in it", plain, want)
		}
	}
	if strings.Contains(plain, "HYPERLINK") {
		t.Errorf("the page reads %q, with a field's instruction", plain)
	}
	body, _ := d.Read(docBody)
	for _, want := range []string{`<h1 class="ds-1">`, `font-weight:bold">bold<`, `color:#ff0000">red<`, `<a href="https://example.com/">a link</a>`,
		`text-align:center`, `<td style="width:192px;border-top:1.33px solid #ff0000;border-left:1.33px solid #ff0000`} {
		if !strings.Contains(string(body), want) {
			t.Errorf("the document's markup lacks %q:\n%s", want, body)
		}
	}
	var links []string
	for _, l := range p.Links() {
		links = append(links, l.URI)
	}
	if len(links) != 1 || links[0] != "https://example.com/" {
		t.Errorf("the page links %q, want the field's hyperlink", links)
	}
	golden.Check(t, "testdata", "doc-sample", pageImage(t, d, 0), golden.Tolerance{})
}

// A file that is not a Word 97 document, or is one of an older version
// or encrypted, is refused with the error that says so.
func TestAWordBinaryDocumentIsRefusedWhereItShould(t *testing.T) {
	good := sampleDoc(t)
	if _, err := Load(cfbtest.Build([]cfbtest.File{{Path: "Workbook", Data: []byte("not a document")}}, 9)); err == nil {
		t.Error("a compound file of no Word document loads")
	}
	if _, err := Load(good[:600]); err == nil {
		t.Error("a cut compound file loads")
	}
	for name, change := range map[string]func(wd []byte){
		"Word 95":   func(wd []byte) { binary.LittleEndian.PutUint16(wd[2:], 0x65) },
		"encrypted": func(wd []byte) { binary.LittleEndian.PutUint16(wd[10:], 0x0300) },
	} {
		wd := make([]byte, 7168)
		binary.LittleEndian.PutUint16(wd, 0xA5EC)
		binary.LittleEndian.PutUint16(wd[2:], 0xC1)
		change(wd)
		if _, err := Load(cfbtest.Build([]cfbtest.File{{Path: "WordDocument", Data: wd}}, 9)); err == nil || !strings.Contains(err.Error(), "unsupported") {
			t.Errorf("a %s document loads with %v, want unsupported", name, err)
		}
	}
}

// A Word 97 document, however damaged, opens or fails, and its pages lay
// out and draw.
func FuzzWordBinaryDocument(f *testing.F) {
	f.Add(sampleDoc(f))
	f.Fuzz(func(t *testing.T, data []byte) {
		d, err := Load(data)
		if err != nil {
			return
		}
		for i := range min(d.NumPages(), 2) {
			if p, err := d.Page(i); err == nil {
				if _, err := p.ImageDPI(24); err != nil {
					continue
				}
			}
		}
	})
}
