package html

import (
	"encoding/binary"
	"slices"
	"strconv"
	"strings"
)

// More indexes of the FibRgFcLcb97 pairs (MS-DOC 2.5.6).
const (
	fibPlcffndRef = 2
	fibPlcffndTxt = 3
	fibPlcfHdd    = 11
	fibDop        = 31
	fibPlcfendRef = 46
	fibPlcfendTxt = 47
)

// docSection is what a document's first section sets up: its page, its
// header's and footer's distances from the page's edges, and whether its
// first page takes headers of its own.
type docSection struct {
	page               LayoutOptions
	headerAt, footerAt float32
	titlePage          bool
}

// readSection reads the first section's properties (its SEPX): the
// page's size and margins, the header's and footer's distances and the
// title page, Word's defaults (Letter, margins of an inch and a quarter
// across and an inch down, headers and footers half an inch in) for any
// it leaves out.
func readSection(wd, plcfSed []byte) docSection {
	size := [2]int{12240, 15840}
	margins := [4]int{1440, 1800, 1440, 1800}
	header, footer := 720, 720
	var s docSection
	if len(plcfSed) >= 8+12 {
		fc := int(binary.LittleEndian.Uint32(plcfSed[8+2:]))
		if fc > 0 && fc+2 <= len(wd) {
			cb := int(binary.LittleEndian.Uint16(wd[fc:]))
			if fc+2+cb <= len(wd) {
				for _, m := range sprms(wd[fc+2 : fc+2+cb]) {
					switch m.code {
					case 0xB01F:
						size[0] = m.i16() & 0xFFFF
					case 0xB020:
						size[1] = m.i16() & 0xFFFF
					case 0x9023:
						margins[0] = abs(m.i16())
					case 0xB022:
						margins[1] = m.i16() & 0xFFFF
					case 0x9024:
						margins[2] = abs(m.i16())
					case 0xB021:
						margins[3] = m.i16() & 0xFFFF
					case 0xB017:
						header = m.i16() & 0xFFFF
					case 0xB018:
						footer = m.i16() & 0xFFFF
					case 0x300A:
						s.titlePage = m.u8() != 0
					}
				}
			}
		}
	}
	tw := func(v int) float32 { return float32(round2(float64(float64(v) / twipsPerPixel))) }
	s.page = LayoutOptions{Width: tw(size[0]), Height: tw(size[1]),
		Margins: [4]float32{tw(margins[0]), tw(margins[1]), tw(margins[2]), tw(margins[3])}}
	s.headerAt, s.footerAt = tw(header), tw(footer)
	return s
}

// head is the markup a part of the document opens with.
func (w *wordBin) head() string {
	return `<?xml version="1.0" encoding="utf-8"?>` + "\n" + `<html xmlns="http://www.w3.org/1999/xhtml"><head>` +
		`<link rel="stylesheet" type="text/css" href="` + docSheet + `"/><title>Document</title></head><body>`
}

// story is the text from cp to end, bounded by the WordDocument
// stream's length.
func (w *wordBin) story(cp, end int) docText {
	return text(w.wd, w.pieces, cp, min(end, cp+len(w.wd), cp+docMaxChars))
}

// capture is what write writes, apart from the body.
func (w *wordBin) capture(write func()) string {
	body := w.body
	w.body = &strings.Builder{}
	write()
	out := w.body.String()
	w.body = body
	return out
}

// plc reads the character positions of a PLC whose data are size bytes
// each: n+1 positions for n data.
func plc(b []byte, size int) []int {
	if len(b) < 4 {
		return nil
	}
	n := (len(b) - 4) / (4 + size)
	out := make([]int, n+1)
	for i := range out {
		out[i] = int(binary.LittleEndian.Uint32(b[4*i:]))
	}
	return out
}

// runningMatter is the headers and footers of the document's first
// section (PlcfHdd, MS-DOC 2.8.25): the default ones from its odd page
// stories, its even ones where the document lays out facing pages, its
// first page's where it has a title page; nil for a document of none.
func (w *wordBin) runningMatter(sect docSection) *runningMatter {
	cps := plc(w.info.span(w.table, fibPlcfHdd), 0)
	start := w.info.ccpText + w.info.ccpFtn
	m := &runningMatter{path: docBody, header: map[string]runningPart{}, footer: map[string]runningPart{},
		headerAt: sect.headerAt, footerAt: sect.footerAt, titlePg: sect.titlePage, evenOdd: w.facingPages()}
	body := w.pins
	for i, kind := range []struct {
		set  map[string]runningPart
		name string
	}{{m.header, "even"}, {m.header, "default"}, {m.footer, "even"}, {m.footer, "default"}, {m.header, "first"}, {m.footer, "first"}} {
		at := 6 + i
		if at+1 >= len(cps) || cps[at+1] <= cps[at] {
			continue
		}
		t := w.story(start+cps[at], start+cps[at+1])
		w.running, w.pins = true, nil
		markup := w.capture(func() {
			w.body.WriteString(w.head())
			w.write(t)
			w.body.WriteString("</body></html>")
		})
		kind.set[kind.name] = runningPart{markup: markup, pins: w.pins}
		w.running = false
	}
	w.pins = body
	m.footnotes, m.pins = w.footnotes, w.pins
	if len(m.header) == 0 && len(m.footer) == 0 && len(m.footnotes) == 0 && len(m.pins) == 0 {
		return nil
	}
	return m
}

// facingPages reports the document laid out as facing pages, whose even
// pages take headers and footers of their own (the Dop's fFacingPages).
func (w *wordBin) facingPages() bool {
	dop := w.info.span(w.table, fibDop)
	return len(dop) > 0 && dop[0]&0x01 != 0
}

// docNote is a footnote or an endnote: its number as it shows, its text,
// and the id its text is found by.
type docNote struct {
	mark, id string
	text     docText
}

// readNotes reads the footnotes and endnotes: each reference's position
// in the main text, and the text it refers to in its story, numbered
// 1, 2, 3 for footnotes and i, ii, iii for endnotes, as Word numbers them
// by default.
func (w *wordBin) readNotes() {
	w.notes = map[int]docNote{}
	read := func(ref, txt, start int, prefix string, mark func(int) string) {
		refs := plc(w.info.span(w.table, ref), 2)
		texts := plc(w.info.span(w.table, txt), 0)
		for k := 0; k+1 < len(refs) && k+1 < len(texts); k++ {
			if texts[k+1] <= texts[k] {
				continue
			}
			w.notes[refs[k]] = docNote{mark: mark(k + 1), id: prefix + strconv.Itoa(k+1), text: w.story(start+texts[k], start+texts[k+1])}
		}
	}
	read(fibPlcffndRef, fibPlcffndTxt, w.info.ccpText, "lys-fn-", strconv.Itoa)
	edn := w.info.ccpText + w.info.ccpFtn + w.info.ccpHdd + w.info.ccpAtn
	read(fibPlcfendRef, fibPlcfendTxt, edn, "lys-en-", func(n int) string { return strings.ToLower(romanNumber(n)) })
}

// noteMark is the markup of a note reference at character position cp:
// in a note its own number; in the main text a footnote's superscript
// number, its note kept for the foot of the page the reference lands
// on, or an endnote's superscript link to its note after the text.
func (w *wordBin) noteMark(cp int) string {
	if w.note != nil {
		return `<sup>` + esc(w.note.mark) + `</sup>`
	}
	n, ok := w.notes[cp]
	if !ok || w.running {
		return ""
	}
	if strings.HasPrefix(n.id, "lys-fn-") {
		ref := "lys-fnref-" + n.mark
		w.note = &n
		text := w.capture(func() { w.write(n.text) })
		w.note = nil
		w.footnotes = append(w.footnotes, footnote{fragment: ref, markup: w.head() + `<div class="footnote">` + text + `</div></body></html>`})
		return `<a class="note-ref" id="` + ref + `"><sup>` + esc(n.mark) + `</sup></a>`
	}
	return `<a class="note-ref" href="#` + n.id + `"><sup>` + esc(n.mark) + `</sup></a>`
}

// writeNotes writes the endnotes after the main text, in order, each
// found by its id, under a rule.
func (w *wordBin) writeNotes() {
	var order []int
	for cp, n := range w.notes {
		if strings.HasPrefix(n.id, "lys-en-") {
			order = append(order, cp)
		}
	}
	if len(order) == 0 {
		return
	}
	slices.Sort(order)
	w.body.WriteString(`<div class="notes">`)
	for _, cp := range order {
		n := w.notes[cp]
		w.note = &n
		w.body.WriteString(`<div class="note" id="` + n.id + `">`)
		w.write(n.text)
		w.body.WriteString(`</div>`)
	}
	w.note = nil
	w.body.WriteString(`</div>`)
}
