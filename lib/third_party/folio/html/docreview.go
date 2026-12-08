package html

import (
	"encoding/binary"
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/stubbedev/lys/lib/cfb"
)

// The indexes of the review structures' FibRgFcLcb97 pairs.
const (
	fibPlcfandRef      = 4
	fibPlcfandTxt      = 5
	fibGrpXstAtnOwners = 36
	fibSttbfAtnBkmk    = 37
	fibPlcfAtnBkf      = 42
	fibPlcfAtnBkl      = 43
	fibSttbfRMark      = 51
)

// docComment is a comment: its author, its text, where its range starts
// and ends in the main text (its reference's position for both when it
// has none), and whether its balloon has been pinned.
type docComment struct {
	author     string
	text       docText
	start, end int
	pinned     bool
}

// docReview is what a document's review marks need: its revision
// authors (SttbfRMark), its comments by their references' positions, and
// each reviewer's colour.
type docReview struct {
	revisers []string
	comments map[int]*docComment
	authors  map[string]int
}

// xsts reads a run of Xst strings: each a 16-bit count and UTF-16 units.
func xsts(b []byte) []string {
	le := binary.LittleEndian
	var out []string
	for at := 0; at+2 <= len(b); {
		n := int(le.Uint16(b[at:]))
		at += 2
		if at+2*n > len(b) {
			break
		}
		units := make([]uint16, n)
		for i := range units {
			units[i] = le.Uint16(b[at+2*i:])
		}
		out = append(out, string(utf16.Decode(units)))
		at += 2 * n
	}
	return out
}

// sttb reads an extended STTB's strings and each string's extra data.
func sttb(b []byte) ([]string, [][]byte) {
	le := binary.LittleEndian
	if len(b) < 6 || le.Uint16(b) != 0xFFFF {
		return nil, nil
	}
	n, extra := int(le.Uint16(b[2:])), int(le.Uint16(b[4:]))
	var names []string
	var extras [][]byte
	at := 6
	for range n {
		if at+2 > len(b) {
			break
		}
		cch := int(le.Uint16(b[at:]))
		at += 2
		if at+2*cch+extra > len(b) {
			break
		}
		units := make([]uint16, cch)
		for i := range units {
			units[i] = le.Uint16(b[at+2*i:])
		}
		names = append(names, string(utf16.Decode(units)))
		at += 2 * cch
		extras = append(extras, b[at:at+extra])
		at += extra
	}
	return names, extras
}

// readReview reads the revision authors and the comments: each
// reference's author (ATRDPre10's ibst into GrpXstAtnOwners), its text in
// the comment story, and its range from its bookmark (lTagBkmk, matched
// to SttbfAtnBkmk's tags, PlcfAtnBkf's starts and PlcfAtnBkl's ends).
func (w *wordBin) readReview() {
	le := binary.LittleEndian
	w.review = docReview{comments: map[int]*docComment{}, authors: map[string]int{}}
	w.review.revisers, _ = sttb(w.info.span(w.table, fibSttbfRMark))
	refs := w.info.span(w.table, fibPlcfandRef)
	cps := plc(refs, 30)
	texts := plc(w.info.span(w.table, fibPlcfandTxt), 0)
	owners := xsts(w.info.span(w.table, fibGrpXstAtnOwners))
	_, tags := sttb(w.info.span(w.table, fibSttbfAtnBkmk))
	starts := plc(w.info.span(w.table, fibPlcfAtnBkf), 4)
	ends := plc(w.info.span(w.table, fibPlcfAtnBkl), 0)
	bkf := w.info.span(w.table, fibPlcfAtnBkf)
	ranges := map[uint32][2]int{}
	for i, extra := range tags {
		if len(extra) >= 6 && i+1 < len(starts) {
			at := 4*len(starts) + 4*i
			if at+2 > len(bkf) {
				continue
			}
			end := int(le.Uint16(bkf[at:]))
			if end < len(ends) {
				ranges[le.Uint32(extra[2:])] = [2]int{starts[i], ends[end]}
			}
		}
	}
	story := w.info.ccpText + w.info.ccpFtn + w.info.ccpHdd
	for k := 0; k+1 < len(cps) && k+1 < len(texts); k++ {
		atrd := refs[4*len(cps)+30*k:]
		owner := int(int16(le.Uint16(atrd[20:])))
		c := &docComment{start: cps[k], end: cps[k], text: w.story(story+texts[k], story+texts[k+1])}
		if owner >= 0 && owner < len(owners) {
			c.author = owners[owner]
		}
		if r, ok := ranges[le.Uint32(atrd[26:])]; ok && r[0] <= cps[k] {
			c.start, c.end = r[0], r[1]
		}
		w.review.comments[cps[k]] = c
	}
}

// docRevision is a run's revision marks: inserted or deleted, and by
// whom.
type docRevision struct {
	inserted, deleted bool
	author            string
}

// revision reads a run's revision marks (sprmCFRMarkIns, sprmCFRMarkDel,
// sprmCIbstRMark, sprmCIbstRMarkDel).
func (w *wordBin) revision(grpprl []byte) docRevision {
	var r docRevision
	who := func(i int) string {
		if i >= 0 && i < len(w.review.revisers) {
			return w.review.revisers[i]
		}
		return ""
	}
	for _, s := range sprms(grpprl) {
		switch s.code {
		case 0x0801:
			r.inserted = s.u8()&1 != 0
		case 0x0800:
			r.deleted = s.u8()&1 != 0
		case 0x4804:
			if r.author == "" || !r.deleted {
				r.author = who(s.i16())
			}
		case 0x4863:
			r.author = who(s.i16())
		}
	}
	return r
}

// css is the CSS that marks a revision as Word shows it with all markup:
// inserted text underlined, deleted text struck through, in its author's
// colour; "" for none.
func (w *wordBin) revisionCSS(r docRevision) string {
	switch {
	case r.deleted:
		return "color:" + reviewerColor(w.review.authors, r.author) + ";text-decoration:line-through"
	case r.inserted:
		return "color:" + reviewerColor(w.review.authors, r.author) + ";text-decoration:underline"
	}
	return ""
}

// changed reports a paragraph with revision marks, which a change bar
// marks in its margin.
func (w *wordBin) changed(p paragraph) bool {
	for _, fc := range p.text.fcs {
		if cr := runAt(w.chpx, fc); cr != nil {
			if r := w.revision(cr.grpprl); r.inserted || r.deleted {
				return true
			}
		}
	}
	return false
}

// commentAt is the comment whose range holds character position cp, the
// latest starting, nil for none.
func (w *wordBin) commentAt(cp int) *docComment {
	var at *docComment
	for _, ref := range slices.Sorted(maps.Keys(w.review.comments)) {
		c := w.review.comments[ref]
		if cp >= c.start && cp < c.end && (at == nil || c.start >= at.start) {
			at = c
		}
	}
	return at
}

// commentMark is the markup a comment reference or range start at cp
// carries: the anchor its balloon lies beside, its balloon pinned there
// in the comment pane; "" where no comment starts.
func (w *wordBin) commentMark(cp int) string {
	var out string
	for _, ref := range slices.Sorted(maps.Keys(w.review.comments)) {
		c := w.review.comments[ref]
		if c.pinned || c.start != cp && ref != cp {
			continue
		}
		c.pinned = true
		anchor := "lys-comment-" + strconv.Itoa(ref)
		col := reviewerColor(w.review.authors, c.author)
		text := w.capture(func() { w.write(c.text) })
		w.pins = append(w.pins, balloonPin(w.head(), c.author, col, text, anchor, w.page))
		out += `<a id="` + anchor + `"></a>`
	}
	return out
}

// readSummary reads the title and author the document's summary
// information property set gives (MS-OLEPS, PIDSI_TITLE and
// PIDSI_AUTHOR, strings in Windows-1252 or UTF-16 by its code page).
func readSummary(f *cfb.Reader) Metadata {
	le := binary.LittleEndian
	b, err := f.ReadFile("\x05SummaryInformation", 1<<20)
	if err != nil || len(b) < 48 {
		return Metadata{}
	}
	at := int(le.Uint32(b[44:]))
	if at+8 > len(b) {
		return Metadata{}
	}
	set := b[at:]
	n := int(le.Uint32(set[4:]))
	codepage := 1252
	values := map[uint32][]byte{}
	for i := 0; i < n && 8+8*i+8 <= len(set); i++ {
		id, off := le.Uint32(set[8+8*i:]), int(le.Uint32(set[12+8*i:]))
		if off+8 <= len(set) {
			values[id] = set[off:]
		}
	}
	if v, ok := values[1]; ok && le.Uint32(v) == 2 {
		codepage = int(le.Uint16(v[4:]))
	}
	str := func(id uint32) string {
		v, ok := values[id]
		if !ok || le.Uint32(v) != 0x1E {
			return ""
		}
		size := int(le.Uint32(v[4:]))
		if 8+size > len(v) {
			return ""
		}
		raw := v[8 : 8+size]
		if codepage == 1200 {
			units := make([]uint16, len(raw)/2)
			for i := range units {
				units[i] = le.Uint16(raw[2*i:])
			}
			return strings.TrimRight(string(utf16.Decode(units)), "\x00")
		}
		if codepage == 65001 {
			return strings.TrimRight(string(raw), "\x00")
		}
		return strings.TrimRight(string(fromCP1252(raw)), "\x00")
	}
	return Metadata{Title: str(2), Author: str(4)}
}
