package html

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"maps"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/text/encoding/htmlindex"

	"github.com/stubbedev/lys/lib/symbolfont"
)

// The parts an RTF document is served as.
const (
	rtfBody  = "document.xhtml"
	rtfSheet = "document.css"
)

// rtfMaxDepth bounds the groups an RTF document nests.
const rtfMaxDepth = 1 << 10

// rtfDest is what the text of a group goes to.
type rtfDest uint8

const (
	rtfText rtfDest = iota
	rtfSkip
	rtfFonts
	rtfColors
	rtfInfo
	rtfFieldInst
	rtfPicture
	rtfAttachment
)

// rtfChar is a run's properties: its font, size in half-points, colours
// (indexes of the colour table, 0 automatic), and its emphasis.
type rtfChar struct {
	font, size, color, back             int
	bold, italic, underline, strike     bool
	super, sub, caps, smallCaps, hidden bool
}

// rtfPara is a paragraph's properties: its alignment, indents and
// spacing in twips, its line spacing (a multiple in 240ths, or exact or
// at least twips), and whether it lies in a table.
type rtfPara struct {
	align                  string
	left, right, first     int
	before, after, spacing int
	multiple, inTable      bool
}

// rtfState is what a group carries: its runs' and its paragraph's
// properties, where its text goes, the characters to skip after a
// Unicode character, and what to do once it closes.
type rtfState struct {
	char    rtfChar
	para    rtfPara
	dest    rtfDest
	uc      int
	onClose []func()
	info    string
}

// rtfPict is a picture being read: its kind, its size and its scale.
type rtfPict struct {
	kind               string
	w, h, goalW, goalH int
	scaleX, scaleY     int
	hex                bytes.Buffer
	bin                []byte
}

// rtfCell is a table cell's right boundary in twips and its borders
// (top, left, bottom, right).
type rtfCell struct {
	right   int
	borders [4]string
}

// rtfDoc is an RTF document being read into the markup of a document.
type rtfDoc struct {
	// attach reads an RTFD bundle's attachment by its name, nil for an
	// RTF document, which has none; attachment is the one being read: its
	// name while naming, and its size in twips, and dropMark reports the
	// attachment character after it, which the attachment stands for.
	attach     func(name string) ([]byte, error)
	attachment struct {
		name   strings.Builder
		naming bool
		w, h   int
	}
	dropMark   bool
	src        []byte
	at         int
	stack      []rtfState
	st         rtfState
	codepage   string
	defFont    int
	fonts      map[int]rtfFont
	fontNum    int
	fontName   strings.Builder
	colors     []string
	rgb        [3]int
	pending    []byte
	skip       int
	meta       Metadata
	info       strings.Builder
	instr      strings.Builder
	pict       *rtfPict
	media      map[string]docPicture
	body       *strings.Builder
	runs       strings.Builder
	runCSS     string
	run        strings.Builder
	wrote      bool
	links      int
	cell       strings.Builder
	cells      []string
	rowDef     []rtfCell
	pendingDef *rtfCell
	border     *string
	table      strings.Builder
	page       [6]int
	headers    map[string]string
	notes      []footnote
	noteN      int
	inNote     bool
	running    bool
	titlePage  bool
	facing     bool
}

// rtfFont is a font of the font table: its name, the generic family
// its family names, and its code page.
type rtfFont struct {
	name, generic string
	codepage      string
}

// family is the CSS font family list of the font: its name, then its
// generic family.
func (f rtfFont) family() string {
	out := cssFamily(f.name)
	if f.generic != "" {
		out += "," + f.generic
	}
	return out
}

// rtfCharsets are the code pages of the font character sets.
var rtfCharsets = map[int]string{
	77: "macintosh", 128: "shift_jis", 129: "euc-kr", 134: "gbk", 136: "big5", 161: "windows-1253", 162: "windows-1254",
	163: "windows-1258", 177: "windows-1255", 178: "windows-1256", 186: "windows-1257", 204: "windows-1251", 222: "windows-874",
	238: "windows-1250",
}

// rtfCodepages are the encodings of the \ansicpg code pages.
var rtfCodepages = map[int]string{
	874: "windows-874", 932: "shift_jis", 936: "gbk", 949: "euc-kr", 950: "big5", 1250: "windows-1250", 1251: "windows-1251",
	1252: "windows-1252", 1253: "windows-1253", 1254: "windows-1254", 1255: "windows-1255", 1256: "windows-1256",
	1257: "windows-1257", 1258: "windows-1258", 10000: "macintosh",
}

// isRTF reports the head of a file that is an RTF document.
func isRTF(b []byte) bool { return bytes.HasPrefix(b, []byte(`{\rtf`)) }

// openRTF reads an RTF document: its paragraphs and runs in their
// properties, tables, fields' results with their hyperlinks, pictures,
// bookmarks, footnotes at the foot of their page, headers and footers,
// its page and its title and author.
func openRTF(r io.ReaderAt, size int64) (*Document, error) {
	src, err := readAll(r, size)
	if err != nil {
		return nil, err
	}
	return readRTF(src, nil)
}

// rtfdText is the RTF an RTFD bundle keeps its text in.
const rtfdText = "TXT.rtf"

// OpenRTFD reads an RTFD bundle, the directory dir: its text, TXT.rtf, as
// an RTF document, the pictures its \NeXTGraphic attachments name read
// from the bundle and from nowhere outside it.
func OpenRTFD(dir string) (*Document, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fmt.Errorf("%w: opening the bundle %s: %w", ErrInvalid, dir, err)
	}
	defer root.Close()
	read := func(name string) ([]byte, error) {
		f, err := root.Open(name)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		fi, err := f.Stat()
		if err != nil {
			return nil, err
		}
		if !fi.Mode().IsRegular() || fi.Size() > maxPartBytes {
			return nil, fmt.Errorf("%w: %s is no file of at most %d bytes", ErrInvalid, name, maxPartBytes)
		}
		return io.ReadAll(io.LimitReader(f, maxPartBytes))
	}
	src, err := read(rtfdText)
	if err != nil {
		return nil, fmt.Errorf("%w: reading the bundle's %s: %w", ErrInvalid, rtfdText, err)
	}
	if !isRTF(src) {
		return nil, fmt.Errorf("%w: the bundle's %s is not RTF", ErrInvalid, rtfdText)
	}
	return readRTF(src, read)
}

// readRTF reads the RTF src, an RTFD bundle's attachments through attach
// (nil for an RTF document).
func readRTF(src []byte, attach func(name string) ([]byte, error)) (*Document, error) {
	d := &rtfDoc{src: src, attach: attach, codepage: "windows-1252", fonts: map[int]rtfFont{}, media: map[string]docPicture{},
		body: &strings.Builder{}, page: [6]int{12240, 15840, 1800, 1440, 1800, 1440}, headers: map[string]string{}}
	d.st = rtfState{char: rtfChar{size: 24}, uc: 1}
	if err := d.read(); err != nil {
		return nil, err
	}
	d.endParagraph(false)
	d.closeTable()
	tw := func(v int) float32 { return float32(round2(float64(float64(v) / twipsPerPixel))) }
	page := LayoutOptions{Width: tw(d.page[0]), Height: tw(d.page[1]), Margins: [4]float32{tw(d.page[3]), tw(d.page[4]), tw(d.page[5]), tw(d.page[2])}}
	body := []byte(d.head() + d.body.String() + "</body></html>")
	sheet := "body{margin:0;-lys-tab-interval:48px 0px;font-size:16px}\np{margin:0}\ntable{border-collapse:collapse}\n" +
		"td{border:none;padding:0 7.2px;vertical-align:top}\n" + noteSheet
	if f := d.fontOf(d.defFont); f.name != "" && !symbolfont.IsName(f.name) {
		sheet += "body{font-family:" + f.family() + "}\n"
	}
	doc := &Document{kind: KindRTF, natural: page, meta: d.meta}
	if m := d.runningMatter(); m != nil {
		doc.running = map[string]*runningMatter{rtfBody: m}
	}
	doc.read = func(p string) ([]byte, error) {
		switch p {
		case rtfBody:
			return body, nil
		case rtfSheet:
			return []byte(sheet), nil
		}
		if m, ok := d.media[p]; ok {
			return m.data, nil
		}
		return nil, fmt.Errorf("%w: %s", ErrNotFound, p)
	}
	doc.spine = []Item{{Path: rtfBody, Type: "application/xhtml+xml", Linear: true}}
	doc.manifest = []Item{doc.spine[0], {Path: rtfSheet, Type: "text/css"}}
	for _, name := range slices.Sorted(maps.Keys(d.media)) {
		doc.manifest = append(doc.manifest, Item{Path: name, Type: d.media[name].kind})
	}
	return doc, nil
}

// head is the markup a part of the document opens with.
func (d *rtfDoc) head() string {
	return `<?xml version="1.0" encoding="utf-8"?>` + "\n" + `<html xmlns="http://www.w3.org/1999/xhtml"><head>` +
		`<link rel="stylesheet" type="text/css" href="` + rtfSheet + `"/><title>` + esc(d.meta.Title) + `</title></head><body>`
}

// runningMatter is the document's headers and footers, and its
// footnotes; nil for a document of none.
func (d *rtfDoc) runningMatter() *runningMatter {
	if len(d.headers) == 0 && len(d.notes) == 0 {
		return nil
	}
	m := &runningMatter{path: rtfBody, header: map[string]runningPart{}, footer: map[string]runningPart{}, headerAt: 48, footerAt: 48,
		titlePg: d.titlePage, evenOdd: d.facing, footnotes: d.notes}
	for key, markup := range d.headers {
		part, kind, _ := strings.Cut(key, ":")
		set := m.header
		if part == "footer" {
			set = m.footer
		}
		set[kind] = runningPart{markup: d.head() + markup + "</body></html>"}
	}
	return m
}

// fontOf is the font of number n, the default font's for none.
func (d *rtfDoc) fontOf(n int) rtfFont {
	if f, ok := d.fonts[n]; ok {
		return f
	}
	return d.fonts[d.defFont]
}

// read reads the document's tokens.
func (d *rtfDoc) read() error {
	for d.at < len(d.src) {
		c := d.src[d.at]
		switch c {
		case '{':
			d.flush()
			d.at++
			if len(d.stack) >= rtfMaxDepth {
				return fmt.Errorf("%w: groups nested past %d", ErrUnsupported, rtfMaxDepth)
			}
			d.stack = append(d.stack, d.st)
			d.st.onClose = nil
		case '}':
			d.flush()
			d.at++
			d.skip = 0
			for _, f := range slices.Backward(d.st.onClose) {
				f()
			}
			if len(d.stack) == 0 {
				return nil
			}
			d.st = d.stack[len(d.stack)-1]
			d.stack = d.stack[:len(d.stack)-1]
		case '\\':
			d.at++
			if err := d.control(); err != nil {
				return err
			}
		case '\r', '\n':
			d.at++
		default:
			d.at++
			d.textByte(c)
		}
	}
	return nil
}

// textByte takes a byte of text, in the code page of the run's font.
func (d *rtfDoc) textByte(c byte) {
	if d.skip > 0 {
		d.skip--
		return
	}
	if d.st.dest == rtfPicture {
		if isHex(c) {
			d.pict.hex.WriteByte(c)
		}
		return
	}
	d.pending = append(d.pending, c)
}

func isHex(c byte) bool { return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F' }

// flush decodes the bytes of text taken in the run's font's code page.
func (d *rtfDoc) flush() {
	if len(d.pending) == 0 {
		return
	}
	b := d.pending
	d.pending = nil
	font := d.fontOf(d.st.char.font)
	if symbols, ok := symbolfont.Named(font.name); ok {
		var out []byte
		for _, c := range b {
			out = symbols.AppendUnicode(out, symbolfont.PrivateOf(c))
		}
		d.text(string(out))
		return
	}
	cp := font.codepage
	if cp == "" {
		cp = d.codepage
	}
	d.text(decodeCodepage(cp, b))
}

// decodeCodepage decodes text in a code page, as Windows-1252 for one
// unknown.
func decodeCodepage(name string, b []byte) string {
	if enc, err := htmlindex.Get(name); err == nil {
		if out, err := enc.NewDecoder().Bytes(b); err == nil {
			return string(out)
		}
	}
	return string(fromCP1252(b))
}

// word reads a control word's name and parameter.
func (d *rtfDoc) word() (string, int, bool) {
	start := d.at
	for d.at < len(d.src) && (d.src[d.at] >= 'a' && d.src[d.at] <= 'z' || d.src[d.at] >= 'A' && d.src[d.at] <= 'Z') {
		d.at++
	}
	name := string(d.src[start:d.at])
	numStart := d.at
	if d.at < len(d.src) && d.src[d.at] == '-' {
		d.at++
	}
	for d.at < len(d.src) && d.src[d.at] >= '0' && d.src[d.at] <= '9' && d.at-numStart < 10 {
		d.at++
	}
	param, has := 0, d.at > numStart
	if has {
		if v, err := strconv.Atoi(string(d.src[numStart:d.at])); err == nil {
			param = v
		} else {
			has = false
		}
	}
	if d.at < len(d.src) && d.src[d.at] == ' ' {
		d.at++
	}
	return name, param, has
}

// control reads a control word or symbol after its backslash.
func (d *rtfDoc) control() error {
	if d.at >= len(d.src) {
		return nil
	}
	c := d.src[d.at]
	switch {
	case c == '\'':
		if d.at+3 <= len(d.src) {
			if b, err := hex.DecodeString(string(d.src[d.at+1 : d.at+3])); err == nil {
				d.at += 3
				d.textByte(b[0])
				return nil
			}
		}
		d.at++
		return nil
	case c == '*':
		d.at++
		d.flush()
		return d.star()
	case c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z':
		d.flush()
		name, param, has := d.word()
		d.skip = 0
		return d.apply(name, param, has)
	}
	d.at++
	d.flush()
	switch c {
	case '\\', '{', '}':
		d.textByte(c)
		d.flush()
	case '~':
		d.text(" ")
	case '-':
		d.text("­")
	case '_':
		d.text("‑")
	case '\r', '\n':
		d.endParagraph(true)
	case '\t':
		d.text("\t")
	}
	return nil
}

// star reads the destination a \* marks: one the reader knows of, else
// a group whose text it skips.
func (d *rtfDoc) star() error {
	if d.at >= len(d.src) || d.src[d.at] != '\\' {
		d.st.dest = rtfSkip
		return nil
	}
	save := d.at
	d.at++
	name, param, has := d.word()
	switch name {
	case "shppict", "fldinst", "bkmkstart", "bkmkend", "footnote":
		return d.apply(name, param, has)
	}
	d.at = save
	d.st.dest = rtfSkip
	return nil
}

// text writes text where the group's destination sends it.
func (d *rtfDoc) text(s string) {
	if d.dropMark {
		d.dropMark = false
		s = strings.TrimPrefix(strings.TrimPrefix(s, "\u00ac"), "\ufffc")
	}
	switch d.st.dest {
	case rtfAttachment:
		if d.attachment.naming {
			d.attachment.name.WriteString(s)
		}
	case rtfText:
		if d.st.char.hidden {
			return
		}
		css := d.charCSS()
		if css != d.runCSS {
			d.flushRun()
			d.runCSS = css
		}
		for _, r := range s {
			switch r {
			case '\t':
				d.run.WriteString("&#9;")
			default:
				d.run.WriteString(esc(string(r)))
			}
		}
		d.wrote = true
	case rtfFonts:
		for _, r := range s {
			if r == ';' {
				d.endFont(d.fontNum)
				continue
			}
			d.fontName.WriteRune(r)
		}
	case rtfInfo:
		d.info.WriteString(s)
	case rtfFieldInst:
		d.instr.WriteString(s)
	case rtfColors:
		if strings.Contains(s, ";") {
			for range strings.Count(s, ";") {
				if d.rgb == [3]int{-1, -1, -1} {
					d.colors = append(d.colors, "")
				} else {
					d.colors = append(d.colors, fmt.Sprintf("#%02x%02x%02x", max(d.rgb[0], 0), max(d.rgb[1], 0), max(d.rgb[2], 0)))
				}
				d.rgb = [3]int{-1, -1, -1}
			}
		}
	}
}

// flushRun writes the run of text gathered in its properties.
func (d *rtfDoc) flushRun() {
	if d.run.Len() == 0 {
		return
	}
	if d.runCSS != "" {
		d.runs.WriteString(`<span style="` + esc(d.runCSS) + `">` + d.run.String() + "</span>")
	} else {
		d.runs.WriteString(d.run.String())
	}
	d.run.Reset()
}

// markup writes markup into the paragraph, between its runs.
func (d *rtfDoc) markup(s string) {
	d.flushRun()
	d.runs.WriteString(s)
}

// charCSS is the CSS of the run's properties.
func (d *rtfDoc) charCSS() string {
	c := d.st.char
	var css []string
	if f, ok := d.fonts[c.font]; ok && c.font != d.defFont && f.name != "" && !symbolfont.IsName(f.name) {
		css = append(css, "font-family:"+f.family())
	}
	if c.size > 0 && c.size != 24 {
		css = append(css, "font-size:"+px(round2(float64(float64(float64(float64(c.size)/2)*4)/3)))+"px")
	}
	if c.bold {
		css = append(css, "font-weight:bold")
	}
	if c.italic {
		css = append(css, "font-style:italic")
	}
	var lines []string
	if c.underline {
		lines = append(lines, "underline")
	}
	if c.strike {
		lines = append(lines, "line-through")
	}
	if len(lines) > 0 {
		css = append(css, "text-decoration:"+strings.Join(lines, " "))
	}
	if col := d.color(c.color); col != "" {
		css = append(css, "color:"+col)
	}
	if col := d.color(c.back); col != "" {
		css = append(css, "background-color:"+col)
	}
	switch {
	case c.super:
		css = append(css, "vertical-align:super;font-size:smaller")
	case c.sub:
		css = append(css, "vertical-align:sub;font-size:smaller")
	}
	if c.caps {
		css = append(css, "text-transform:uppercase")
	}
	if c.smallCaps {
		css = append(css, "font-variant:small-caps")
	}
	return strings.Join(css, ";")
}

// color is the colour of index i of the colour table, "" for automatic.
func (d *rtfDoc) color(i int) string {
	if i > 0 && i < len(d.colors) {
		return d.colors[i]
	}
	return ""
}

// paraCSS is the CSS of the paragraph's properties.
func (d *rtfDoc) paraCSS() string {
	p := d.st.para
	var css []string
	if p.align != "" {
		css = append(css, "text-align:"+p.align)
	}
	tw := func(v int) string { return px(round2(float64(float64(v)/twipsPerPixel))) + "px" }
	for _, v := range []struct {
		name string
		v    int
	}{{"margin-left", p.left}, {"margin-right", p.right}, {"text-indent", p.first}, {"margin-top", p.before}, {"margin-bottom", p.after}} {
		if v.v != 0 {
			css = append(css, v.name+":"+tw(v.v))
		}
	}
	switch {
	case p.spacing != 0 && p.multiple:
		css = append(css, "line-height:"+px(round2(float64(float64(float64(p.spacing)/240)*1.15))))
	case p.spacing != 0:
		css = append(css, "line-height:"+tw(abs(p.spacing)))
	}
	return strings.Join(css, ";")
}

// endParagraph ends the paragraph: written where it lies, in a table's
// cell or the text; one of no text written as a line of its own where
// whole (a \par), dropped where it is what is left at the end.
func (d *rtfDoc) endParagraph(whole bool) {
	d.flushRun()
	if !whole && d.runs.Len() == 0 {
		return
	}
	content := d.runs.String()
	if !d.wrote {
		content += "<br/>"
	}
	p := "<p" + styleAttr(d.paraCSS()) + ">" + content + "</p>"
	d.runs.Reset()
	d.runCSS, d.wrote = "", false
	if d.st.para.inTable && !d.running && !d.inNote {
		d.cell.WriteString(p)
		return
	}
	d.closeTable()
	d.body.WriteString(p)
}

// endCell ends a table cell, its last paragraph with it.
func (d *rtfDoc) endCell() {
	d.flushRun()
	if d.runs.Len() > 0 || d.wrote {
		d.endParagraph(true)
	}
	d.cells = append(d.cells, d.cell.String())
	d.cell.Reset()
}

// endRow writes a table row of the cells gathered, each as wide and
// with the borders the row's definition gives it.
func (d *rtfDoc) endRow() {
	if d.table.Len() == 0 {
		d.table.WriteString("<table>")
	}
	d.table.WriteString("<tr>")
	left := 0
	for i, c := range d.cells {
		var css []string
		if i < len(d.rowDef) {
			def := d.rowDef[i]
			if w := def.right - left; w > 0 {
				css = append(css, "width:"+px(round2(float64(float64(w)/twipsPerPixel)))+"px")
			}
			left = def.right
			for k, side := range []string{"top", "left", "bottom", "right"} {
				if def.borders[k] != "" {
					css = append(css, "border-"+side+":"+def.borders[k])
				}
			}
		}
		d.table.WriteString("<td" + styleAttr(strings.Join(css, ";")) + ">" + c + "</td>")
	}
	d.table.WriteString("</tr>")
	d.cells = nil
}

// closeTable writes the table being gathered, if any, into the text.
func (d *rtfDoc) closeTable() {
	if d.table.Len() == 0 {
		return
	}
	d.body.WriteString(d.table.String() + "</table>")
	d.table.Reset()
}

// capture writes what follows into a body of its own, apart from the
// paragraph being written, until the function it returns ends it and is
// what was written.
func (d *rtfDoc) capture() func() string {
	d.flushRun()
	body, runs, css, wrote := d.body, d.runs.String(), d.runCSS, d.wrote
	d.runs.Reset()
	d.runCSS, d.wrote = "", false
	d.body = &strings.Builder{}
	return func() string {
		d.endParagraph(false)
		out := d.body.String()
		d.body = body
		d.runs.Reset()
		d.runs.WriteString(runs)
		d.runCSS, d.wrote = css, wrote
		return out
	}
}

// apply applies a control word.
func (d *rtfDoc) apply(name string, param int, has bool) error {
	c, p := &d.st.char, &d.st.para
	d.attachment.naming = false
	on := !has || param != 0
	switch name {
	case "ansicpg":
		if cp, ok := rtfCodepages[param]; ok {
			d.codepage = cp
		}
	case "deff":
		d.defFont = param
		if !d.inFonts() {
			c.font = param
		}
	case "fonttbl":
		d.st.dest = rtfFonts
	case "f":
		if d.st.dest == rtfFonts {
			d.fontNum = param
			d.fontName.Reset()
			return nil
		}
		c.font = param
	case "froman", "fswiss", "fmodern", "fscript":
		if d.st.dest == rtfFonts {
			f := d.fonts[d.fontNum]
			f.generic = map[string]string{"froman": "serif", "fswiss": "sans-serif", "fmodern": "monospace", "fscript": "cursive"}[name]
			d.fonts[d.fontNum] = f
		}
	case "fcharset":
		if d.st.dest == rtfFonts {
			f := d.fonts[d.fontNum]
			f.codepage = rtfCharsets[param]
			d.fonts[d.fontNum] = f
		}
	case "colortbl":
		d.st.dest = rtfColors
		d.rgb = [3]int{-1, -1, -1}
	case "red", "green", "blue":
		if d.st.dest == rtfColors {
			d.rgb[map[string]int{"red": 0, "green": 1, "blue": 2}[name]] = param
		}
	case "stylesheet", "listtable", "listoverridetable", "revtbl", "rsidtbl", "generator", "nonshppict", "xmlnstbl", "objdata",
		"themedata", "colorschememapping", "latentstyles", "datastore", "pgdsctbl", "fldtype", "bkmkend", "pn", "shpinst", "mmathPr":
		d.st.dest = rtfSkip
	case "info":
		d.st.dest = rtfInfo
	case "title", "author", "subject", "doccomm":
		if d.st.dest == rtfInfo {
			d.info.Reset()
			field := name
			d.st.onClose = append(d.st.onClose, func() {
				v := strings.TrimSpace(d.info.String())
				switch field {
				case "title":
					d.meta.Title = v
				case "author":
					d.meta.Author = v
				case "subject", "doccomm":
					d.meta.Description = v
				}
			})
		}
	case "operator", "company", "keywords", "category", "manager", "creatim", "revtim", "printim", "buptim":
		if d.st.dest == rtfInfo {
			d.st.dest = rtfSkip
		}
	case "paperw":
		d.page[0] = param
	case "paperh":
		d.page[1] = param
	case "margl":
		d.page[2] = param
	case "margr":
		d.page[4] = param
	case "margt":
		d.page[3] = param
	case "margb":
		d.page[5] = param
	case "titlepg":
		d.titlePage = true
	case "facingp":
		d.facing = true
	case "plain":
		*c = rtfChar{size: 24, font: d.defFont}
	case "b":
		c.bold = on
	case "i":
		c.italic = on
	case "ul", "uld", "uldb", "ulw", "uldash", "ulth":
		c.underline = on
	case "ulnone":
		c.underline = false
	case "strike", "striked":
		c.strike = on
	case "super":
		c.super, c.sub = on, false
	case "sub":
		c.sub, c.super = on, false
	case "nosupersub":
		c.super, c.sub = false, false
	case "caps":
		c.caps = on
	case "scaps":
		c.smallCaps = on
	case "v":
		c.hidden = on
	case "fs":
		c.size = param
	case "cf":
		c.color = param
	case "cb", "highlight", "chcbpat":
		c.back = param
	case "uc":
		d.st.uc = param
	case "u":
		if param < math.MinInt16 || param > math.MaxUint16 {
			return fmt.Errorf("%w: a \\u code of %d", ErrInvalid, param)
		}
		d.text(string(rune(param & 0xffff)))
		d.skip = d.st.uc
	case "pard":
		*p = rtfPara{}
	case "ql":
		p.align = ""
	case "qc":
		p.align = "center"
	case "qr":
		p.align = "right"
	case "qj", "qd":
		p.align = "justify"
	case "li":
		p.left = param
	case "ri":
		p.right = param
	case "fi":
		p.first = param
	case "sb":
		p.before = param
	case "sa":
		p.after = param
	case "sl":
		p.spacing = param
	case "slmult":
		p.multiple = param == 1
	case "intbl":
		p.inTable = true
	case "par":
		d.endParagraph(true)
	case "line":
		d.markup("<br/>")
		d.wrote = true
	case "tab":
		d.text("\t")
	case "page":
		d.endParagraph(false)
		d.closeTable()
		d.body.WriteString(`<div style="page-break-after:always"></div>`)
	case "emdash":
		d.text("—")
	case "endash":
		d.text("–")
	case "bullet":
		d.text("•")
	case "lquote":
		d.text("‘")
	case "rquote":
		d.text("’")
	case "ldblquote":
		d.text("“")
	case "rdblquote":
		d.text("”")
	case "emspace", "enspace", "qmspace":
		d.text(" ")
	case "cell", "nestcell":
		d.endCell()
	case "row", "nestrow":
		d.endRow()
	case "trowd":
		d.rowDef, d.border = nil, nil
	case "cellx":
		if len(d.rowDef) < xlsxMaxCols {
			d.rowDef = append(d.rowDef, d.pendingCell())
			d.rowDef[len(d.rowDef)-1].right = param
		}
	case "clbrdrt", "clbrdrl", "clbrdrb", "clbrdrr":
		side := map[string]int{"clbrdrt": 0, "clbrdrl": 1, "clbrdrb": 2, "clbrdrr": 3}[name]
		d.border = &d.nextCell().borders[side]
		*d.border = "1px solid #000000"
	case "brdrnone", "brdrnil":
		if d.border != nil {
			*d.border = ""
		}
	case "brdrw":
		if d.border != nil && *d.border != "" {
			*d.border = px(max(1, round2(float64(float64(param)/twipsPerPixel)))) + "px solid " + strings.Fields(*d.border)[2]
		}
	case "brdrcf":
		if d.border != nil && *d.border != "" {
			if col := d.color(param); col != "" {
				f := strings.Fields(*d.border)
				*d.border = f[0] + " " + f[1] + " " + col
			}
		}
	case "NeXTGraphic":
		d.st.dest = rtfAttachment
		d.attachment.name.Reset()
		d.attachment.naming, d.attachment.w, d.attachment.h = true, 0, 0
		d.st.onClose = append(d.st.onClose, d.attached)
	case "width", "height":
		if d.st.dest == rtfAttachment {
			if name == "width" {
				d.attachment.w = param
			} else {
				d.attachment.h = param
			}
		}
	case "pict":
		d.st.dest = rtfPicture
		d.pict = &rtfPict{scaleX: 100, scaleY: 100}
		pict := d.pict
		d.st.onClose = append(d.st.onClose, func() { d.picture(pict) })
	case "pngblip", "jpegblip", "emfblip", "wmetafile", "dibitmap", "wbitmap", "macpict":
		if d.pict != nil {
			d.pict.kind = name
		}
	case "picw", "pich", "picwgoal", "pichgoal", "picscalex", "picscaley":
		if d.pict != nil && d.st.dest == rtfPicture {
			*map[string]*int{"picw": &d.pict.w, "pich": &d.pict.h, "picwgoal": &d.pict.goalW, "pichgoal": &d.pict.goalH,
				"picscalex": &d.pict.scaleX, "picscaley": &d.pict.scaleY}[name] = param
		}
	case "bin":
		n := max(param, 0)
		end := min(d.at+n, len(d.src))
		if d.st.dest == rtfPicture && d.pict != nil {
			d.pict.bin = append(d.pict.bin, d.src[d.at:end]...)
		}
		d.at = end
	case "shppict", "result", "shprslt", "fldrslt":
		if d.st.dest == rtfSkip {
			d.st.dest = rtfText
		}
		if name == "fldrslt" {
			d.fieldResult()
		}
	case "object", "shp":
		d.st.dest = rtfSkip
	case "field":
		d.instr.Reset()
	case "fldinst":
		d.st.dest = rtfFieldInst
		d.instr.Reset()
	case "bkmkstart":
		d.st.dest = rtfInfo
		d.info.Reset()
		d.st.onClose = append(d.st.onClose, func() {
			if name := strings.TrimSpace(d.info.String()); name != "" {
				d.markup(`<a id="` + esc(name) + `"></a>`)
			}
		})
	case "header", "headerr", "headerl", "headerf", "footer", "footerr", "footerl", "footerf":
		d.runningPart(name)
	case "footnote":
		d.footnote()
	case "chftn":
		if d.inNote {
			d.markup("<sup>" + strconv.Itoa(d.noteN) + "</sup>")
		}
	}
	return nil
}

// inFonts reports the font table being read.
func (d *rtfDoc) inFonts() bool { return d.st.dest == rtfFonts }

// endFont keeps font num with the name read for it.
func (d *rtfDoc) endFont(num int) {
	f := d.fonts[num]
	f.name = strings.TrimSpace(d.fontName.String())
	d.fonts[num] = f
	d.fontName.Reset()
}

// nextCell is the definition of the cell the row's next \cellx closes.
func (d *rtfDoc) nextCell() *rtfCell {
	if d.pendingDef == nil {
		d.pendingDef = &rtfCell{}
	}
	return d.pendingDef
}

// pendingCell is the definition gathered for the next \cellx, which it
// takes.
func (d *rtfDoc) pendingCell() rtfCell {
	c := rtfCell{}
	if d.pendingDef != nil {
		c = *d.pendingDef
	}
	d.pendingDef, d.border = nil, nil
	return c
}

// fieldResult opens a field's result: a hyperlink's a link, closed with
// the result's group; a page count's the token the page fills in.
func (d *rtfDoc) fieldResult() {
	code, args := fieldCode(d.instr.String())
	if token, ok := countTokens[code]; ok && d.running {
		d.markup("<span" + styleAttr(d.charCSS()) + ">" + token + "</span>")
		d.st.dest = rtfSkip
		return
	}
	if code != "HYPERLINK" || len(args) == 0 {
		return
	}
	href := args[0]
	if anchor := fieldSwitch(args, `\l`); anchor != "" {
		href = "#" + anchor
	}
	if href == `\l` {
		return
	}
	d.markup(`<a href="` + esc(href) + `">`)
	d.st.onClose = append(d.st.onClose, func() { d.markup("</a>") })
}

// picture writes a picture read: a PNG, a JPEG, an EMF or WMF metafile,
// or a device independent bitmap made a BMP file, at the size it is
// set at.
func (d *rtfDoc) picture(p *rtfPict) {
	data := p.bin
	if len(data) == 0 {
		raw := p.hex.Bytes()
		data = make([]byte, len(raw)/2)
		if _, err := hex.Decode(data, raw[:len(data)*2]); err != nil {
			return
		}
	}
	pic := docPicture{data: data}
	switch p.kind {
	case "pngblip":
		pic.kind, pic.name = "image/png", ".png"
	case "jpegblip":
		pic.kind, pic.name = "image/jpeg", ".jpg"
	case "emfblip":
		pic.kind, pic.name = "image/emf", ".emf"
	case "wmetafile":
		pic.kind, pic.name = "image/wmf", ".wmf"
	case "dibitmap":
		bmp, ok := dibFile(data)
		if !ok {
			return
		}
		pic.data, pic.kind, pic.name = bmp, "image/bmp", ".bmp"
	default:
		return
	}
	w, h := p.goalW, p.goalH
	if w <= 0 || h <= 0 {
		w, h = p.w*15, p.h*15
	}
	w, h = w*p.scaleX/100, h*p.scaleY/100
	if w <= 0 || h <= 0 {
		return
	}
	name := "media/image" + strconv.Itoa(len(d.media)+1) + pic.name
	pic.name = name
	d.media[name] = pic
	d.markup(`<img src="` + name + `" style="width:` + px(round2(float64(float64(w)/twipsPerPixel))) + "px;height:" +
		px(round2(float64(float64(h)/twipsPerPixel))) + `px"/>`)
	d.wrote = true
}

// attached writes the picture an RTFD's attachment is, at the size its
// \NeXTGraphic gives it, or its own; the attachment character after it
// is dropped. An attachment of an RTF document, or one the bundle does
// not hold, writes nothing.
func (d *rtfDoc) attached() {
	d.dropMark = true
	name := strings.TrimSpace(d.attachment.name.String())
	if d.attach == nil || name == "" {
		return
	}
	data, err := d.attach(name)
	if err != nil {
		return
	}
	kind := chmType(name)
	if !strings.HasPrefix(kind, "image/") {
		return
	}
	path := "media/image" + strconv.Itoa(len(d.media)+1) + strings.ToLower(filepath.Ext(name))
	d.media[path] = docPicture{data: data, kind: kind, name: path}
	style := ""
	if w, h := d.attachment.w, d.attachment.h; w > 0 && h > 0 {
		style = ` style="width:` + px(round2(float64(float64(w)/twipsPerPixel))) + "px;height:" + px(round2(float64(float64(h)/twipsPerPixel))) + `px"`
	}
	d.markup(`<img src="` + path + `"` + style + `/>`)
	d.wrote = true
}

// dibFile is a device independent bitmap made a BMP file.
func dibFile(img []byte) ([]byte, bool) {
	if len(img) < 40 {
		return nil, false
	}
	le := binary.LittleEndian
	head := le.Uint32(img)
	colors := int(le.Uint32(img[32:]))
	bits := int(le.Uint16(img[14:]))
	if colors == 0 && bits <= 8 {
		colors = 1 << bits
	}
	if uint64(head) > uint64(len(img)) || colors < 0 || colors > 1<<16 {
		return nil, false
	}
	file := []byte("BM")
	file = le.AppendUint32(file, uint32(14+len(img)))
	file = append(file, 0, 0, 0, 0)
	file = le.AppendUint32(file, uint32(14+int(head)+4*colors))
	return append(file, img...), true
}

// runningPart reads a header or footer into the part of its kind: the
// right page's (or both's) the default, the left page's the even's, the
// first page's the first's.
func (d *rtfDoc) runningPart(name string) {
	part, kind := "header", "default"
	if strings.HasPrefix(name, "footer") {
		part = "footer"
	}
	switch name[len(name)-1] {
	case 'l':
		kind = "even"
	case 'f':
		kind = "first"
	}
	d.running = true
	done := d.capture()
	d.st.onClose = append(d.st.onClose, func() {
		d.headers[part+":"+kind] = done()
		d.running = false
	})
}

// footnote reads a footnote: its text kept for the foot of the page its
// reference lands on, its reference a superscript number.
func (d *rtfDoc) footnote() {
	d.noteN++
	n := strconv.Itoa(d.noteN)
	ref := "lys-fnref-" + n
	d.markup(`<a class="note-ref" id="` + ref + `"><sup>` + n + `</sup></a>`)
	d.wrote = true
	d.inNote = true
	done := d.capture()
	d.st.onClose = append(d.st.onClose, func() {
		text := done()
		d.inNote = false
		d.notes = append(d.notes, footnote{fragment: ref, markup: d.head() + `<div class="footnote">` + text + `</div></body></html>`})
	})
}
