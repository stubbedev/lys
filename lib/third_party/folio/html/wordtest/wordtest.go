// Package wordtest writes Word 97–2003 (.doc) documents for tests: the
// File Information Block, a piece table, formatted disk pages of
// character and paragraph runs, a stylesheet, a font table, a section,
// footnotes and a header and footer, in a compound file.
package wordtest

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"strings"
	"unicode/utf16"

	"github.com/stubbedev/lys/lib/cfb/cfbtest"
	"github.com/stubbedev/lys/lib/intconv"
)

// The indexes of the FibRgFcLcb97 pairs (MS-DOC 2.5.6) the builder
// writes.
const (
	fibStshf       = 1
	fibPlcffndRef  = 2
	fibPlcffndTxt  = 3
	fibPlcfSed     = 6
	fibPlcfHdd     = 11
	fibPlcfBteChpx = 12
	fibPlcfBtePapx = 13
	fibSttbfFfn    = 15
	fibPlcfandRef  = 4
	fibPlcfandTxt  = 5
	fibClx         = 33
	fibAtnOwners   = 36
	fibSttbfRMark  = 51
	fibPlfLst      = 73
	fibPlfLfo      = 74
)

// Run is a run of a built Word document's text: its characters, the
// character modifiers it carries, and the picture (from one, of the
// document's Pictures) its \x01 character shows.
type Run struct {
	Text    string
	Grpprl  []byte
	Picture int
}

// Para is a paragraph of a built Word document: its runs, ending with
// its mark, its style and its paragraph modifiers; a compressed one is
// written a byte a character in Windows-1252, its text Latin-1 or
// Windows-1252 bytes.
type Para struct {
	Runs       []Run
	Istd       uint16
	Grpprl     []byte
	Compressed bool
}

// Doc is a built Word document: its main text; its footnotes, each the
// paragraphs a footnote reference (\x02) in the main text refers to in
// turn; its first section's default header and footer; its lists; the
// pictures its runs show; the authors its revision marks name by index
// (sprmCIbstRMark); its comments; and its title.
type Doc struct {
	Paras          []Para
	Footnotes      [][]Para
	Header, Footer []Para
	Lists          []List
	Pictures       []Picture
	Revisers       []string
	Comments       []Comment
	Title          string
}

// Comment is a comment a comment reference (\x05) in the main text
// refers to in turn: its author and its paragraphs.
type Comment struct {
	Author string
	Paras  []Para
}

// List is a list of a built Word document, its levels from the first;
// the paragraph modifiers sprmPIlfo and sprmPIlvl put a paragraph in the
// list of their index (from one) at a level.
type List struct {
	Levels []Level
}

// Level is a level of a list: its number format (nfc), its number text,
// in which a character below 9 stands for that level's number, the
// number it starts at, its left indent and hanging indent in twips, and,
// for a symbol font's bullet, the index of its font in the font table.
type Level struct {
	Format        byte
	Text          string
	Start         int
	Left, Hanging int
	Font          int
	SymbolFont    bool
}

// Picture is a picture, a PNG or else a WMF or EMF metafile written
// deflated, and the size it shows at, in twips.
type Picture struct {
	PNG, Metafile []byte
	W, H          int
}

// Sprm is a modifier: its code and operand.
func Sprm(code uint16, operand ...byte) []byte {
	return append(binary.LittleEndian.AppendUint16(nil, code), operand...)
}

// U16 is a little-endian 16-bit operand.
func U16(v int) []byte { return binary.LittleEndian.AppendUint16(nil, intconv.Must[uint16](v)) }

// u32 appends a little-endian 32-bit value.
func u32(b []byte, v int) []byte { return binary.LittleEndian.AppendUint32(b, intconv.Must[uint32](v)) }

// Grpprl joins modifiers into a grpprl.
func Grpprl(parts ...[]byte) []byte {
	var out []byte
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

// Build writes d as a Word 97 document: its stories' text in pieces,
// UTF-16 or compressed as each paragraph says, one formatted disk page
// of character runs and one of paragraphs, a stylesheet of a Normal
// paragraph style at 12 points in Arial and a heading 1 based on it,
// bold at 16 points, a font table, one section of a 576 by 384 pixel
// page with margins of 48, its footnotes and its header and footer.
func Build(d Doc) []byte {
	le := binary.LittleEndian
	const textAt, chpxPage, papxPage, sepxAt = 1024, 6, 7, 4096
	wd := make([]byte, 8192)
	type span struct {
		fc, end int
		grpprl  []byte
	}
	type piece struct {
		cp, end, fc int
		compressed  bool
	}
	var chars, paras []span
	var pieces []piece
	var dataStream []byte
	var pictureAt []int
	for _, pic := range d.Pictures {
		pictureAt = append(pictureAt, len(dataStream))
		dataStream = append(dataStream, picture(pic)...)
	}
	fc, cp := textAt, 0
	write := func(ps []Para) int {
		from := cp
		for _, p := range ps {
			start := fc
			for _, r := range p.Runs {
				runAt := fc
				var n int
				if p.Compressed {
					copy(wd[fc:], r.Text)
					n = len(r.Text)
					fc += n
				} else {
					units := utf16.Encode([]rune(r.Text))
					for i, u := range units {
						le.PutUint16(wd[fc+2*i:], u)
					}
					n = len(units)
					fc += 2 * n
				}
				grpprl := r.Grpprl
				if r.Picture > 0 {
					grpprl = Grpprl(grpprl, Sprm(0x6A03, u32(nil, pictureAt[r.Picture-1])...), Sprm(0x0855, 1))
				}
				chars = append(chars, span{runAt, fc, grpprl})
				if k := len(pieces) - 1; k >= 0 && pieces[k].compressed == p.Compressed && pieces[k].end == cp &&
					pieces[k].fc+(cp-pieces[k].cp)*map[bool]int{true: 1, false: 2}[p.Compressed] == runAt {
					pieces[k].end += n
				} else {
					pieces = append(pieces, piece{cp, cp + n, runAt, p.Compressed})
				}
				cp += n
			}
			paras = append(paras, span{start, fc, append(U16(int(p.Istd)), p.Grpprl...)})
		}
		return cp - from
	}
	ccpText := write(d.Paras)
	var noteAt []int
	for _, n := range d.Footnotes {
		noteAt = append(noteAt, cp-ccpText)
		write(n)
	}
	ccpFtn := cp - ccpText
	noteAt = append(noteAt, ccpFtn)
	header := write(d.Header)
	footer := write(d.Footer)
	ccpHdd := header + footer
	var commentAt []int
	atnStart := cp
	for _, c := range d.Comments {
		commentAt = append(commentAt, cp-atnStart)
		write(c.Paras)
	}
	ccpAtn := cp - atnStart
	commentAt = append(commentAt, ccpAtn)

	page := func(spans []span, para bool) []byte {
		b := make([]byte, 512)
		n := len(spans)
		for i, s := range spans {
			le.PutUint32(b[4*i:], intconv.Must[uint32](s.fc))
			le.PutUint32(b[4*i+4:], intconv.Must[uint32](s.end))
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
				free = (free - 2 - len(body)) &^ 1
				b[free], b[free+1] = 0, byte(len(body)/2)
				copy(b[free+2:], body)
				b[4*(n+1)+13*i] = byte(free / 2)
				continue
			}
			free = (free - 1 - len(s.grpprl)) &^ 1
			b[free] = byte(len(s.grpprl))
			copy(b[free+1:], s.grpprl)
			b[4*(n+1)+i] = byte(free / 2)
		}
		return b
	}
	copy(wd[chpxPage*512:], page(chars, false))
	copy(wd[papxPage*512:], page(paras, true))

	sepx := Grpprl(Sprm(0xB01F, U16(8640)...), Sprm(0xB020, U16(5760)...), Sprm(0xB021, U16(720)...),
		Sprm(0xB022, U16(720)...), Sprm(0x9023, U16(720)...), Sprm(0x9024, U16(720)...),
		Sprm(0xB017, U16(240)...), Sprm(0xB018, U16(240)...))
	le.PutUint16(wd[sepxAt:], intconv.Must[uint16](len(sepx)))
	copy(wd[sepxAt+2:], sepx)

	var table []byte
	pairs := make([]uint32, 2*93)
	put := func(i int, b []byte) {
		pairs[2*i], pairs[2*i+1] = intconv.Must[uint32](len(table)), intconv.Must[uint32](len(b))
		table = append(table, b...)
	}
	var plcPcd []byte
	for _, p := range pieces {
		plcPcd = u32(plcPcd, p.cp)
	}
	plcPcd = u32(plcPcd, cp)
	for _, p := range pieces {
		f := p.fc
		if p.compressed {
			f = f*2 | 0x40000000
		}
		plcPcd = append(plcPcd, 0, 0)
		plcPcd = u32(plcPcd, f)
		plcPcd = append(plcPcd, 0, 0)
	}
	put(fibClx, append(u32([]byte{2}, len(plcPcd)), plcPcd...))
	bte := func(pn int) []byte { return u32(u32(u32(nil, textAt), fc), pn) }
	put(fibPlcfBteChpx, bte(chpxPage))
	put(fibPlcfBtePapx, bte(papxPage))
	style := func(name string, sti, kind, base int, chpx []byte) []byte {
		std := Grpprl(U16(sti), U16(kind|base<<4), U16(2), make([]byte, 4), U16(len(name)))
		for _, u := range utf16.Encode([]rune(name)) {
			std = append(std, U16(int(u))...)
		}
		std = append(std, 0, 0)
		for _, upx := range [][]byte{U16(0), chpx} {
			if len(std)%2 != 0 {
				std = append(std, 0)
			}
			std = append(append(std, U16(len(upx))...), upx...)
		}
		return append(U16(len(std)), std...)
	}
	stsh := Grpprl(U16(18), U16(2), U16(10), make([]byte, 14),
		style("Normal", 0, 1, 0xFFF, Grpprl(Sprm(0x4A43, U16(24)...), Sprm(0x4A4F, U16(0)...))),
		style("heading 1", 1, 1, 0, Grpprl(Sprm(0x0835, 1), Sprm(0x4A43, U16(32)...))))
	put(fibStshf, stsh)
	var fonts []byte
	for _, name := range []string{"Arial", "Symbol"} {
		ffn := make([]byte, 40)
		for _, u := range utf16.Encode([]rune(name)) {
			ffn = append(ffn, U16(int(u))...)
		}
		ffn = append(ffn, 0, 0)
		ffn[0] = byte(len(ffn) - 1)
		fonts = append(fonts, ffn...)
	}
	put(fibSttbfFfn, Grpprl(U16(2), U16(0), fonts))
	if len(d.Lists) > 0 {
		lst, lvls, lfo := lists(d.Lists)
		put(fibPlfLst, lst)
		table = append(table, lvls...)
		put(fibPlfLfo, lfo)
	}
	put(fibPlcfSed, Grpprl(u32(u32(nil, 0), cp), []byte{0, 0}, u32(nil, sepxAt), make([]byte, 6)))
	if len(d.Footnotes) > 0 {
		var refs []int
		for i, r := range []rune(mainText(d.Paras)) {
			if r == 0x02 {
				refs = append(refs, i)
			}
		}
		ref := []byte{}
		for _, r := range refs {
			ref = u32(ref, r)
		}
		ref = u32(ref, ccpText)
		for range refs {
			ref = append(ref, 1, 0)
		}
		put(fibPlcffndRef, ref)
		txt := []byte{}
		for _, at := range noteAt {
			txt = u32(txt, at)
		}
		put(fibPlcffndTxt, txt)
	}
	if len(d.Revisers) > 0 {
		put(fibSttbfRMark, xsts(d.Revisers, true))
	}
	if len(d.Comments) > 0 {
		var owners []string
		index := map[string]int{}
		for _, c := range d.Comments {
			if _, ok := index[c.Author]; !ok {
				index[c.Author] = len(owners)
				owners = append(owners, c.Author)
			}
		}
		put(fibAtnOwners, xsts(owners, false))
		var refs []int
		for i, r := range []rune(mainText(d.Paras)) {
			if r == 0x05 {
				refs = append(refs, i)
			}
		}
		ref := []byte{}
		for _, r := range refs {
			ref = u32(ref, r)
		}
		ref = u32(ref, ccpText)
		for i := range refs {
			atrd := make([]byte, 30)
			if i < len(d.Comments) {
				binary.LittleEndian.PutUint16(atrd[20:], intconv.Must[uint16](index[d.Comments[i].Author]))
			}
			binary.LittleEndian.PutUint32(atrd[26:], 0xFFFFFFFF)
			ref = append(ref, atrd...)
		}
		put(fibPlcfandRef, ref)
		txt := []byte{}
		for _, at := range commentAt {
			txt = u32(txt, at)
		}
		put(fibPlcfandTxt, txt)
	}
	if ccpHdd > 0 {
		cps := []int{0, 0, 0, 0, 0, 0, 0, 0, header, header, header + footer, header + footer, header + footer, header + footer}
		hdd := []byte{}
		for _, v := range cps {
			hdd = u32(hdd, v)
		}
		put(fibPlcfHdd, hdd)
	}

	le.PutUint16(wd, 0xA5EC)
	le.PutUint16(wd[2:], 0xC1)
	le.PutUint16(wd[10:], 0x0200)
	at := 32
	le.PutUint16(wd[at:], 14)
	at += 2 + 28
	le.PutUint16(wd[at:], 22)
	for i, v := range []int{3: ccpText, 4: ccpFtn, 5: ccpHdd, 7: ccpAtn} {
		le.PutUint32(wd[at+2+4*i:], intconv.Must[uint32](v))
	}
	at += 2 + 88
	le.PutUint16(wd[at:], 93)
	at += 2
	for i, v := range pairs {
		le.PutUint32(wd[at+4*i:], v)
	}
	files := []cfbtest.File{{Path: "WordDocument", Data: wd}, {Path: "1Table", Data: table}}
	if d.Title != "" {
		files = append(files, cfbtest.File{Path: "\x05SummaryInformation", Data: summary(d.Title)})
	}
	if len(dataStream) > 0 {
		files = append(files, cfbtest.File{Path: "Data", Data: dataStream})
	}
	return cfbtest.Build(files, 9)
}

// picture is a picture as the Data stream holds it: its PICF, sized in
// twips at 100% scale, then an Office Art shape container holding a blip
// store entry with the PNG as its blip.
func picture(p Picture) []byte {
	record := func(verInst, kind int, body []byte) []byte {
		return append(u32(append(U16(verInst), U16(kind)...), len(body)), body...)
	}
	blip := record(0x6E00, 0xF01E, Grpprl(make([]byte, 16), []byte{0xFF}, p.PNG))
	if p.Metafile != nil {
		kind, inst := 0xF01B, 0x2160
		if len(p.Metafile) > 44 && string(p.Metafile[40:44]) == " EMF" {
			kind, inst = 0xF01A, 0x3D40
		}
		var z bytes.Buffer
		w := zlib.NewWriter(&z)
		if _, err := w.Write(p.Metafile); err != nil {
			panic(err)
		}
		if err := w.Close(); err != nil {
			panic(err)
		}
		header := Grpprl(u32(nil, len(p.Metafile)), make([]byte, 16), make([]byte, 8), u32(nil, z.Len()), []byte{0, 0xFE})
		blip = record(inst, kind, Grpprl(make([]byte, 16), header, z.Bytes()))
	}
	fbse := record(0x0062, 0xF007, Grpprl(make([]byte, 36), blip))
	art := Grpprl(record(0x000F, 0xF004, nil), fbse)
	picf := make([]byte, 68)
	le := binary.LittleEndian
	le.PutUint32(picf, intconv.Must[uint32](68+len(art)))
	le.PutUint16(picf[4:], 0x44)
	le.PutUint16(picf[6:], 0x64)
	le.PutUint16(picf[28:], intconv.Must[uint16](p.W))
	le.PutUint16(picf[30:], intconv.Must[uint16](p.H))
	le.PutUint16(picf[32:], 1000)
	le.PutUint16(picf[34:], 1000)
	return append(picf, art...)
}

// lists writes the list tables: PlfLst and the levels after it, then
// PlfLfo, one list format override for each list.
func lists(ls []List) (lst, lvls, lfo []byte) {
	lst = U16(len(ls))
	for i, l := range ls {
		lstf := u32(u32(nil, 100+i), 0)
		for range 9 {
			lstf = append(lstf, 0xFF, 0x0F)
		}
		lst = append(lst, append(lstf, 0, 0)...)
		for k := range 9 {
			lv := Level{Text: string(rune(k)) + ".", Start: 1}
			if k < len(l.Levels) {
				lv = l.Levels[k]
			}
			papx := Grpprl(Sprm(0x840F, U16(lv.Left)...), Sprm(0x8411, U16(-lv.Hanging&0xFFFF)...))
			var chpx []byte
			if lv.SymbolFont {
				chpx = Sprm(0x4A4F, U16(lv.Font)...)
			}
			lvlf := Grpprl(u32(nil, lv.Start), []byte{lv.Format, 0}, make([]byte, 9), []byte{0}, make([]byte, 8),
				[]byte{byte(len(chpx)), byte(len(papx)), 0, 0})
			text := utf16.Encode([]rune(lv.Text))
			lvl := Grpprl(lvlf, papx, chpx, U16(len(text)))
			for _, u := range text {
				lvl = append(lvl, U16(int(u))...)
			}
			lvls = append(lvls, lvl...)
		}
	}
	lfo = u32(nil, len(ls))
	for i := range ls {
		lfo = append(u32(lfo, 100+i), make([]byte, 12)...)
	}
	for range ls {
		lfo = u32(lfo, 0)
	}
	return lst, lvls, lfo
}

// field is a complex field of instruction instr showing result.
func field(instr, result string) string { return "\x13 " + instr + " \x14" + result + "\x15" }

// Sample is a Word 97 document: a heading, a paragraph with a bold run,
// a red run, a hyperlink field and a footnote reference, a centred
// paragraph, a two-cell table row with red table borders, a last
// paragraph compressed in Windows-1252 with curly quotes; its footnote;
// a header numbering its pages through a PAGE field and a footer.
func Sample() []byte {
	cell := Sprm(0x2416, 1)
	brc := []byte{8, 1, 6, 0}
	rowEnd := Grpprl(Sprm(0x2416, 1), Sprm(0x2417, 1),
		Sprm(0xD608, Grpprl(U16(8), []byte{2, 0, 0}, U16(2880), U16(5760))...),
		Sprm(0xD605, append([]byte{24}, Grpprl(brc, brc, brc, brc, brc, brc)...)...))
	return Build(Doc{
		Paras: []Para{
			{Istd: 1, Runs: []Run{{Text: "A Heading\r"}}},
			{Runs: []Run{{Text: "Plain then "}, {Text: "bold", Grpprl: Sprm(0x0835, 1)}, {Text: " and "}, {Text: "red", Grpprl: Sprm(0x2A42, 6)},
				{Text: " and " + field(`HYPERLINK "https://example.com/"`, "a link") + ".\x02\r"}}},
			{Grpprl: Sprm(0x2461, 1), Runs: []Run{{Text: "Centred\r"}}},
			{Grpprl: cell, Runs: []Run{{Text: "Cell one\x07"}}},
			{Grpprl: cell, Runs: []Run{{Text: "Cell two\x07"}}},
			{Grpprl: rowEnd, Runs: []Run{{Text: "\x07"}}},
			{Compressed: true, Runs: []Run{{Text: "Quoted \x93words\x94\r"}}},
		},
		Footnotes: [][]Para{{{Runs: []Run{{Text: "\x02 A footnote.\r"}}}}},
		Header:    []Para{{Runs: []Run{{Text: strings.Join([]string{"Page ", field("PAGE", "9"), "\r"}, "")}}}},
		Footer:    []Para{{Runs: []Run{{Text: "The footer\r"}}}},
	})
}

// mainText is the characters of paragraphs.
func mainText(paras []Para) string {
	var b strings.Builder
	for _, p := range paras {
		for _, r := range p.Runs {
			b.WriteString(r.Text)
		}
	}
	return b.String()
}

// xsts writes strings as Xst records, a 16-bit count and UTF-16 units
// each, as an extended STTB of no extra data when sttb is set.
func xsts(names []string, sttb bool) []byte {
	var out []byte
	if sttb {
		out = Grpprl(U16(0xFFFF), U16(len(names)), U16(0))
	}
	for _, n := range names {
		units := utf16.Encode([]rune(n))
		out = append(out, U16(len(units))...)
		for _, u := range units {
			out = append(out, U16(int(u))...)
		}
	}
	return out
}

// summary is a summary information property set of a title in
// Windows-1252.
func summary(title string) []byte {
	le := binary.LittleEndian
	head := make([]byte, 48)
	le.PutUint16(head, 0xFFFE)
	le.PutUint32(head[24:], 1)
	le.PutUint32(head[44:], 48)
	value := []byte(title + "\x00")
	for len(value)%4 != 0 {
		value = append(value, 0)
	}
	props := u32(u32(nil, 2), 1252)
	str := u32(u32(nil, 0x1E), len(title)+1)
	str = append(str, value...)
	set := u32(u32(nil, 0), 2)
	set = u32(u32(set, 1), 8+16)
	set = u32(u32(set, 2), 8+16+len(props))
	set = append(append(set, props...), str...)
	le.PutUint32(set, intconv.Must[uint32](len(set)))
	return append(head, set...)
}
