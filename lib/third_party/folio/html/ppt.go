package html

import (
	"encoding/binary"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/stubbedev/lys/lib/cfb"
	"github.com/stubbedev/lys/lib/symbolfont"
)

// The PowerPoint 97–2003 records (MS-PPT 2.13) a presentation is read
// from.
const (
	pptDocument       = 0x03E8
	pptDocumentAtom   = 0x03E9
	pptSlide          = 0x03EE
	pptSlideAtom      = 0x03EF
	pptEnvironment    = 0x03F2
	pptSlidePersist   = 0x03F3
	pptMainMaster     = 0x03F8
	pptDrawingGroup   = 0x040B
	pptDrawing        = 0x040C
	pptColorScheme    = 0x07F0
	pptFontCollection = 0x07D5
	pptPlaceholder    = 0x0BC3
	pptOutlineTextRef = 0x0F9E
	pptTextHeader     = 0x0F9F
	pptTextChars      = 0x0FA0
	pptStyleTextProp  = 0x0FA1
	pptMasterStyle    = 0x0FA3
	pptTextCFDefault  = 0x0FA4
	pptTextPFDefault  = 0x0FA5
	pptTextBytes      = 0x0FA8
	pptFontEntity     = 0x0FB7
	pptSlideList      = 0x0FF0
	pptUserEdit       = 0x0FF5
	pptCurrentUser    = 0x0FF6
	pptPersistDir     = 0x1772
)

// pptMaxEdits bounds the edits a presentation's chain of saves is
// followed through.
const pptMaxEdits = 1 << 10

// pptUnitsPerPixel is the master units (576 to an inch) in a CSS pixel.
const pptUnitsPerPixel = 6

// The text types (TextHeaderAtom) whose master styles a text takes:
// a title's, a body's, or another text's.
const (
	pptTitle       = 0
	pptBody        = 1
	pptOther       = 4
	pptCenterBody  = 5
	pptCenterTitle = 6
	pptHalfBody    = 7
	pptQuarterBody = 8
)

// The masks of a paragraph's (PFMasks) and a run's (CFMasks) properties.
const (
	pfHasBullet   = 0x000001
	pfBulletFlags = 0x00000F
	pfBulletFont  = 0x000010
	pfBulletColor = 0x000020
	pfBulletSize  = 0x000040
	pfBulletChar  = 0x000080
	pfLeftMargin  = 0x000100
	pfIndent      = 0x000400
	pfAlign       = 0x000800
	pfLineSpacing = 0x001000
	pfSpaceBefore = 0x002000
	pfSpaceAfter  = 0x004000
	pfTabSize     = 0x008000
	pfFontAlign   = 0x010000
	pfWrapFlags   = 0x0E0000
	pfTabStops    = 0x100000
	pfDirection   = 0x200000

	cfBold      = 0x0000001
	cfItalic    = 0x0000002
	cfUnderline = 0x0000004
	cfStyle     = 0x0003EB7
	cfFont      = 0x0010000
	cfSize      = 0x0020000
	cfColor     = 0x0040000
	cfPosition  = 0x0080000
	cfPP10      = 0x0100000
	cfOldEAFont = 0x0200000
	cfANSIFont  = 0x0400000
	cfSymFont   = 0x0800000
	cfNewEAFont = 0x1000000
	cfCSFont    = 0x2000000
	cfPP11      = 0x4000000
)

// pptColor is a colour of a text (ColorIndexStruct): its red, green and
// blue, or an index into the slide's colour scheme.
type pptColor struct {
	rgb    uint32
	scheme int
}

// pptPF is a paragraph's properties (TextPFException): those its mask
// says it sets.
type pptPF struct {
	mask                                 uint32
	bullet                               bool
	bulletChar                           rune
	bulletFont                           int
	bulletSize                           int
	bulletColor                          pptColor
	align                                int
	lineSpacing, spaceBefore, spaceAfter int
	leftMargin, indent                   int
}

// pptCF is a run's properties (TextCFException): those its mask says it
// sets.
type pptCF struct {
	mask     uint32
	style    uint16
	font     int
	size     int
	color    pptColor
	position int
}

// over is base with the properties pf sets put over it.
func (pf pptPF) over(base pptPF) pptPF {
	out := base
	out.mask |= pf.mask
	set := func(m uint32) bool { return pf.mask&m != 0 }
	if set(pfHasBullet) {
		out.bullet = pf.bullet
	}
	if set(pfBulletChar) {
		out.bulletChar = pf.bulletChar
	}
	if set(pfBulletFont) {
		out.bulletFont = pf.bulletFont
	}
	if set(pfBulletSize) {
		out.bulletSize = pf.bulletSize
	}
	if set(pfBulletColor) {
		out.bulletColor = pf.bulletColor
	}
	if set(pfAlign) {
		out.align = pf.align
	}
	if set(pfLineSpacing) {
		out.lineSpacing = pf.lineSpacing
	}
	if set(pfSpaceBefore) {
		out.spaceBefore = pf.spaceBefore
	}
	if set(pfSpaceAfter) {
		out.spaceAfter = pf.spaceAfter
	}
	if set(pfLeftMargin) {
		out.leftMargin = pf.leftMargin
	}
	if set(pfIndent) {
		out.indent = pf.indent
	}
	return out
}

// over is base with the properties cf sets put over it.
func (cf pptCF) over(base pptCF) pptCF {
	out := base
	out.mask |= cf.mask
	for _, bit := range []uint16{cfBold, cfItalic, cfUnderline} {
		if cf.mask&uint32(bit) != 0 {
			out.style = out.style&^bit | cf.style&bit
		}
	}
	if cf.mask&cfFont != 0 {
		out.font = cf.font
	}
	if cf.mask&cfSize != 0 {
		out.size = cf.size
	}
	if cf.mask&cfColor != 0 {
		out.color = cf.color
	}
	if cf.mask&cfPosition != 0 {
		out.position = cf.position
	}
	return out
}

// pptReader reads the fields of a record's data in turn, ok false once
// one runs past its end.
type pptReader struct {
	b  []byte
	at int
	ok bool
}

func (r *pptReader) take(n int) []byte {
	if !r.ok || n < 0 || r.at+n > len(r.b) {
		r.ok = false
		return nil
	}
	b := r.b[r.at : r.at+n]
	r.at += n
	return b
}

func (r *pptReader) u16() int {
	if b := r.take(2); b != nil {
		return int(binary.LittleEndian.Uint16(b))
	}
	return 0
}

func (r *pptReader) i16() int {
	if b := r.take(2); b != nil {
		return int(int16(binary.LittleEndian.Uint16(b)))
	}
	return 0
}

func (r *pptReader) u32() uint32 {
	if b := r.take(4); b != nil {
		return binary.LittleEndian.Uint32(b)
	}
	return 0
}

// color reads a ColorIndexStruct.
func (r *pptReader) color() pptColor {
	b := r.take(4)
	if b == nil {
		return pptColor{scheme: -1}
	}
	if b[3] == 0xFE {
		return pptColor{rgb: uint32(b[0]) | uint32(b[1])<<8 | uint32(b[2])<<16, scheme: -1}
	}
	if b[3] < 8 {
		return pptColor{scheme: int(b[3])}
	}
	return pptColor{scheme: 1}
}

// pf reads a TextPFException (MS-PPT 2.9.18).
func (r *pptReader) pf() pptPF {
	pf := pptPF{mask: r.u32()}
	m := pf.mask
	if m&pfBulletFlags != 0 {
		pf.bullet = r.u16()&1 != 0
	}
	if m&pfBulletChar != 0 {
		pf.bulletChar = rune(r.u16())
	}
	if m&pfBulletFont != 0 {
		pf.bulletFont = r.u16()
	}
	if m&pfBulletSize != 0 {
		pf.bulletSize = r.i16()
	}
	if m&pfBulletColor != 0 {
		pf.bulletColor = r.color()
	}
	if m&pfAlign != 0 {
		pf.align = r.u16()
	}
	if m&pfLineSpacing != 0 {
		pf.lineSpacing = r.i16()
	}
	if m&pfSpaceBefore != 0 {
		pf.spaceBefore = r.i16()
	}
	if m&pfSpaceAfter != 0 {
		pf.spaceAfter = r.i16()
	}
	if m&pfLeftMargin != 0 {
		pf.leftMargin = r.u16()
	}
	if m&pfIndent != 0 {
		pf.indent = r.u16()
	}
	if m&pfTabSize != 0 {
		r.u16()
	}
	if m&pfTabStops != 0 {
		r.take(4 * r.u16())
	}
	if m&pfFontAlign != 0 {
		r.u16()
	}
	if m&pfWrapFlags != 0 {
		r.u16()
	}
	if m&pfDirection != 0 {
		r.u16()
	}
	return pf
}

// cf reads a TextCFException (MS-PPT 2.9.13).
func (r *pptReader) cf() pptCF {
	cf := pptCF{mask: r.u32(), color: pptColor{scheme: -1}}
	m := cf.mask
	if m&cfStyle != 0 {
		cf.style = uint16(r.u16())
	}
	if m&cfFont != 0 {
		cf.font = r.u16()
	}
	for _, f := range []uint32{cfOldEAFont, cfANSIFont, cfSymFont} {
		if m&f != 0 {
			r.u16()
		}
	}
	if m&cfSize != 0 {
		cf.size = r.u16()
	}
	if m&cfColor != 0 {
		cf.color = r.color()
	}
	if m&cfPosition != 0 {
		cf.position = r.i16()
	}
	if m&cfPP10 != 0 {
		r.take(4)
	}
	for _, f := range []uint32{cfNewEAFont, cfCSFont} {
		if m&f != 0 {
			r.u16()
		}
	}
	if m&cfPP11 != 0 {
		r.take(4)
	}
	return cf
}

// pptLevel is a level of a master's text style: its paragraphs' and its
// runs' properties.
type pptLevel struct {
	pf pptPF
	cf pptCF
}

// readMasterStyle reads a TxMasterStyleAtom of text type kind: its
// levels, each with its own level number for the types past the fourth.
func readMasterStyle(b []byte, kind int) []pptLevel {
	r := &pptReader{b: b, ok: true}
	n := min(r.u16(), 5)
	out := make([]pptLevel, 5)
	for i := range n {
		lvl := i
		if kind >= pptCenterBody {
			lvl = r.u16()
		}
		l := pptLevel{pf: r.pf(), cf: r.cf()}
		if !r.ok {
			break
		}
		if lvl >= 0 && lvl < 5 {
			out[lvl] = l
		}
	}
	return out
}

// pptRun is a stretch of a text in one paragraph's or one run's
// properties, and the level of a paragraph's.
type pptRun struct {
	n     int
	level int
	pf    pptPF
	cf    pptCF
}

// readTextStyle reads a StyleTextPropAtom over a text of n characters:
// its paragraph runs, then its character runs, each set covering the
// text and its ending mark.
func readTextStyle(b []byte, n int) (paras, chars []pptRun) {
	r := &pptReader{b: b, ok: true}
	for got := 0; got <= n && r.ok; {
		run := pptRun{n: int(r.u32()), level: r.u16()}
		run.pf = r.pf()
		if !r.ok || run.n <= 0 {
			break
		}
		paras = append(paras, run)
		got += run.n
	}
	for got := 0; got <= n && r.ok; {
		run := pptRun{n: int(r.u32())}
		run.cf = r.cf()
		if !r.ok || run.n <= 0 {
			break
		}
		chars = append(chars, run)
		got += run.n
	}
	return paras, chars
}

// pptText is a text a shape shows: its type, its characters, and their
// paragraphs' and runs' properties.
type pptText struct {
	kind         int
	chars        []rune
	paras, runs  []pptRun
	hasCharacter bool
}

// readTexts reads the texts of a run of records: each TextHeaderAtom
// with the characters and the style after it.
func readTexts(records []artRecord) []pptText {
	var out []pptText
	for _, r := range records {
		switch r.kind {
		case pptTextHeader:
			kind := pptOther
			if len(r.body) >= 4 {
				kind = int(binary.LittleEndian.Uint32(r.body))
			}
			out = append(out, pptText{kind: kind})
		case pptTextChars, pptTextBytes:
			if len(out) == 0 {
				continue
			}
			t := &out[len(out)-1]
			if r.kind == pptTextChars {
				units := make([]uint16, len(r.body)/2)
				for i := range units {
					units[i] = binary.LittleEndian.Uint16(r.body[2*i:])
				}
				t.chars = utf16.Decode(units)
			} else {
				t.chars = make([]rune, len(r.body))
				for i, c := range r.body {
					t.chars[i] = rune(c)
				}
			}
			t.hasCharacter = true
		case pptStyleTextProp:
			if len(out) == 0 {
				continue
			}
			t := &out[len(out)-1]
			t.paras, t.runs = readTextStyle(r.body, len(t.chars))
		}
	}
	return out
}

// pptMaster is a master: its colour scheme, its text styles by text
// type, its drawing's shapes and background; and for a title master,
// the main master it is based on (parentID) and takes the text styles
// it has none of from.
type pptMaster struct {
	scheme     []uint32
	styles     map[int][]pptLevel
	shapes     []*artShape
	background *artShape
	parentID   uint32
	parent     *pptMaster
}

// stylesOf are the master's text styles of a type: its own, else those
// of the master it is based on.
func (m *pptMaster) stylesOf(kind int) ([]pptLevel, bool) {
	for at, depth := m, 0; at != nil && depth < 2; at, depth = at.parent, depth+1 {
		if l, ok := at.styles[kind]; ok {
			return l, true
		}
	}
	return nil, false
}

// pptSlideInfo is a slide: its master, whether it takes its master's
// shapes, scheme and background, its own scheme, its drawing, and the
// texts its outline keeps for its placeholders.
type pptSlideInfo struct {
	master                     *pptMaster
	masterShapes, masterScheme bool
	masterBackground           bool
	scheme                     []uint32
	shapes                     []*artShape
	background                 *artShape
	outline                    []pptText
}

// pptDeck is a presentation being read: its stream, its persist
// objects' offsets, its fonts, its default text properties, its blip
// store and the pictures it is drawn from.
type pptDeck struct {
	stream  []byte
	persist map[uint32]int
	fonts   []string
	basePF  pptPF
	baseCF  pptCF
	art     docArt
	media   map[string]docPicture
	w, h    float64
}

// record is the record at offset at of the stream, false for none.
func (d *pptDeck) record(at int) (artRecord, bool) {
	if at < 0 || at >= len(d.stream) {
		return artRecord{}, false
	}
	rs := artRecords(d.stream[at:])
	if len(rs) == 0 {
		return artRecord{}, false
	}
	return rs[0], true
}

// object is the record a persist identifier names, false for none.
func (d *pptDeck) object(id uint32) (artRecord, bool) {
	at, ok := d.persist[id]
	if !ok {
		return artRecord{}, false
	}
	return d.record(at)
}

// readPersist reads the persist directory the chain of edits from the
// one at offset at builds, the latest edit's entries over the earlier
// ones', and the document's persist identifier.
func (d *pptDeck) readPersist(at int) (uint32, error) {
	le := binary.LittleEndian
	d.persist = map[uint32]int{}
	var doc uint32
	seen := map[int]bool{}
	for i := 0; i < pptMaxEdits && at > 0 && !seen[at]; i++ {
		seen[at] = true
		edit, ok := d.record(at)
		if !ok || edit.kind != pptUserEdit || len(edit.body) < 20 {
			return 0, fmt.Errorf("%w: no UserEditAtom at %d", ErrInvalid, at)
		}
		if i == 0 {
			doc = le.Uint32(edit.body[16:])
		}
		if dir, ok := d.record(int(le.Uint32(edit.body[12:]))); ok && dir.kind == pptPersistDir {
			b := dir.body
			for len(b) >= 4 {
				head := le.Uint32(b)
				id, n := head&0xFFFFF, int(head>>20)
				b = b[4:]
				for k := 0; k < n && len(b) >= 4; k++ {
					if _, done := d.persist[id+uint32(k)]; !done {
						d.persist[id+uint32(k)] = int(le.Uint32(b))
					}
					b = b[4:]
				}
			}
		}
		at = int(le.Uint32(edit.body[8:]))
	}
	return doc, nil
}

// scheme reads a SlideSchemeColorSchemeAtom: its eight colours.
func scheme(b []byte) []uint32 {
	if len(b) < 32 {
		return nil
	}
	out := make([]uint32, 8)
	for i := range out {
		out[i] = binary.LittleEndian.Uint32(b[4*i:]) & 0xFFFFFF
	}
	return out
}

// readMaster reads a main master (or a title master, whose styles and
// shapes it keeps as a master's).
func (d *pptDeck) readMaster(c artRecord) *pptMaster {
	m := &pptMaster{styles: map[int][]pptLevel{}}
	for _, r := range artRecords(c.body) {
		switch r.kind {
		case pptColorScheme:
			if r.inst == 1 || m.scheme == nil {
				m.scheme = scheme(r.body)
			}
		case pptMasterStyle:
			m.styles[int(r.inst)] = readMasterStyle(r.body, int(r.inst))
		case pptDrawing:
			if dg := artRecords(r.body); len(dg) > 0 && dg[0].kind == escherDgContainer {
				m.shapes, m.background = readDrawing(dg[0].body)
			}
		case pptSlideAtom:
			if c.kind == pptSlide && len(r.body) >= 16 {
				m.parentID = binary.LittleEndian.Uint32(r.body[12:])
			}
		}
	}
	return m
}

// readSlide reads a slide's container.
func (d *pptDeck) readSlide(c artRecord, masters map[uint32]*pptMaster) pptSlideInfo {
	s := pptSlideInfo{masterShapes: true, masterScheme: true, masterBackground: true}
	for _, r := range artRecords(c.body) {
		switch r.kind {
		case pptSlideAtom:
			if len(r.body) >= 22 {
				le := binary.LittleEndian
				s.master = masters[le.Uint32(r.body[12:])]
				flags := le.Uint16(r.body[20:])
				s.masterShapes, s.masterScheme, s.masterBackground = flags&1 != 0, flags&2 != 0, flags&4 != 0
			}
		case pptColorScheme:
			if s.scheme == nil {
				s.scheme = scheme(r.body)
			}
		case pptDrawing:
			if dg := artRecords(r.body); len(dg) > 0 && dg[0].kind == escherDgContainer {
				s.shapes, s.background = readDrawing(dg[0].body)
			}
		}
	}
	return s
}

// colorScheme is the colour scheme a slide is drawn in: its master's
// where it takes it, else its own.
func (s pptSlideInfo) colorScheme() []uint32 {
	if (s.masterScheme || s.scheme == nil) && s.master != nil && s.master.scheme != nil {
		return s.master.scheme
	}
	if s.scheme != nil {
		return s.scheme
	}
	return []uint32{0xFFFFFF, 0, 0x808080, 0, 0xFFFFFF, 0x808080, 0xFF0000, 0x808080}
}

// openPPT reads a PowerPoint 97–2003 presentation: its slides, each
// drawn as a page of its master's background and shapes and its own,
// their geometry, pictures and texts in their master's styles; its
// title and author from its summary information.
func openPPT(f *cfb.Reader) (*Document, error) {
	stream, err := f.ReadFile("PowerPoint Document", docMaxStream)
	if err != nil {
		return nil, fmt.Errorf("%w: reading the PowerPoint Document stream: %w", ErrInvalid, err)
	}
	user, err := f.ReadFile("Current User", 1<<16)
	if err != nil {
		return nil, fmt.Errorf("%w: reading the Current User stream: %w", ErrInvalid, err)
	}
	cu := artRecords(user)
	if len(cu) == 0 || cu[0].kind != pptCurrentUser || len(cu[0].body) < 12 {
		return nil, fmt.Errorf("%w: the Current User stream holds no CurrentUserAtom", ErrInvalid)
	}
	le := binary.LittleEndian
	if le.Uint32(cu[0].body[4:]) == 0xF3D1C4DF {
		return nil, fmt.Errorf("%w: the presentation is encrypted", ErrUnsupported)
	}
	d := &pptDeck{stream: stream, media: map[string]docPicture{}, w: 960, h: 720}
	if _, err := f.Stat("Pictures"); err == nil {
		if d.art.delay, err = f.ReadFile("Pictures", docMaxStream); err != nil {
			return nil, fmt.Errorf("%w: reading the Pictures stream: %w", ErrInvalid, err)
		}
	}
	docID, err := d.readPersist(int(le.Uint32(cu[0].body[8:])))
	if err != nil {
		return nil, err
	}
	doc, ok := d.object(docID)
	if !ok || doc.kind != pptDocument {
		return nil, fmt.Errorf("%w: the presentation has no DocumentContainer", ErrInvalid)
	}
	type listed struct {
		persist, id uint32
		texts       []pptText
	}
	var slides, masters []listed
	for _, r := range artRecords(doc.body) {
		switch r.kind {
		case pptDocumentAtom:
			if len(r.body) >= 8 {
				if w, h := int32(le.Uint32(r.body)), int32(le.Uint32(r.body[4:])); w > 0 && h > 0 {
					d.w, d.h = float64(float64(w)/pptUnitsPerPixel), float64(float64(h)/pptUnitsPerPixel)
				}
			}
		case pptEnvironment:
			d.readEnvironment(r.body)
		case pptDrawingGroup:
			if dgg := artRecords(r.body); len(dgg) > 0 && dgg[0].kind == escherDggContainer {
				d.art.store = readStore(dgg[0].body)
			}
		case pptSlideList:
			if r.inst > 1 {
				continue
			}
			var list []listed
			var group []artRecord
			flush := func() {
				if len(list) > 0 {
					list[len(list)-1].texts = readTexts(group)
				}
				group = nil
			}
			for _, k := range artRecords(r.body) {
				if k.kind == pptSlidePersist && len(k.body) >= 16 {
					flush()
					list = append(list, listed{persist: le.Uint32(k.body), id: le.Uint32(k.body[12:])})
					continue
				}
				group = append(group, k)
			}
			flush()
			if r.inst == 0 {
				slides = list
			} else {
				masters = list
			}
		}
	}
	byID := map[uint32]*pptMaster{}
	for _, m := range masters {
		if c, ok := d.object(m.persist); ok && (c.kind == pptMainMaster || c.kind == pptSlide) {
			byID[m.id] = d.readMaster(c)
		}
	}
	for id, m := range byID {
		if p := byID[m.parentID]; m.parentID != 0 && m.parentID != id {
			m.parent = p
		}
	}
	out := &Document{kind: KindPPT, natural: LayoutOptions{Width: float32(d.w), Height: float32(d.h)}, meta: readSummary(f)}
	pages := map[string][]byte{}
	for i, sl := range slides {
		if len(out.spine) >= pptxMaxSlide {
			break
		}
		c, ok := d.object(sl.persist)
		if !ok || c.kind != pptSlide {
			continue
		}
		info := d.readSlide(c, byID)
		info.outline = sl.texts
		name := slideName(len(out.spine))
		pages[name] = d.slidePage(info)
		item := Item{Path: name, Type: "application/xhtml+xml", Linear: true}
		out.spine = append(out.spine, item)
		out.manifest = append(out.manifest, item)
		out.outline = append(out.outline, Outline{Title: slideTitle(sl.texts, i), Path: name})
	}
	if len(out.spine) == 0 {
		return nil, fmt.Errorf("%w: the presentation has no slides", ErrInvalid)
	}
	sheet := slidesSheet(d.w, d.h)
	out.manifest = append(out.manifest, Item{Path: pptxSheet, Type: "text/css"})
	for _, name := range slices.Sorted(maps.Keys(d.media)) {
		out.manifest = append(out.manifest, Item{Path: name, Type: d.media[name].kind})
	}
	out.read = func(p string) ([]byte, error) {
		if b, ok := pages[p]; ok {
			return b, nil
		}
		if p == pptxSheet {
			return sheet, nil
		}
		if m, ok := d.media[p]; ok {
			return m.data, nil
		}
		return nil, fmt.Errorf("%w: %s", ErrNotFound, p)
	}
	return out, nil
}

// slideTitle is a slide's title: the text of its title placeholder, or
// its number.
func slideTitle(texts []pptText, i int) string {
	for _, t := range texts {
		if t.kind == pptTitle || t.kind == pptCenterTitle {
			if v := strings.Join(strings.Fields(strings.NewReplacer("\r", " ", "\v", " ").Replace(string(t.chars))), " "); v != "" {
				return v
			}
		}
	}
	return "Slide " + strconv.Itoa(i+1)
}

// readEnvironment reads the document's fonts and its default text
// properties.
func (d *pptDeck) readEnvironment(b []byte) {
	for _, r := range artRecords(b) {
		switch r.kind {
		case pptFontCollection:
			for _, e := range artRecords(r.body) {
				if e.kind != pptFontEntity || len(e.body) < 64 {
					continue
				}
				units := make([]uint16, 0, 32)
				for i := 0; i < 32; i++ {
					u := binary.LittleEndian.Uint16(e.body[2*i:])
					if u == 0 {
						break
					}
					units = append(units, u)
				}
				d.fonts = append(d.fonts, string(utf16.Decode(units)))
			}
		case pptTextCFDefault:
			d.baseCF = (&pptReader{b: r.body, ok: true}).cf()
		case pptTextPFDefault:
			if len(r.body) >= 2 {
				d.basePF = (&pptReader{b: r.body[2:], ok: true}).pf()
			}
		}
	}
}

// keep keeps a picture the presentation shows, by the name it is given.
func (d *pptDeck) keep(p docPicture) string {
	name := "media/image" + strconv.Itoa(len(d.media)+1) + p.name
	p.name = name
	d.media[name] = p
	return name
}

// slidePage is the page of a slide: its background, its master's shapes
// that fill no placeholder where it takes them, and its own shapes.
func (d *pptDeck) slidePage(s pptSlideInfo) []byte {
	sch := s.colorScheme()
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="utf-8"?>` + "\n" + `<html xmlns="http://www.w3.org/1999/xhtml"><head>` +
		`<link rel="stylesheet" type="text/css" href="` + pptxSheet + `"/></head><body><div class="slide">`)
	bg := s.background
	if (s.masterBackground || bg == nil) && s.master != nil && s.master.background != nil {
		bg = s.master.background
	}
	p := artPainter{keep: d.keep, blip: d.art.blip, scheme: sch, text: func(*artShape) (string, bool) { return "", false }}
	if bg != nil {
		if inner, _ := p.draw(bg, d.w, d.h, 0); inner != "" {
			b.WriteString(`<div class="shape" style="left:0;top:0;width:` + px(d.w) + "px;height:" + px(d.h) + `px">` + inner + "</div>")
		}
	}
	if s.masterShapes && s.master != nil {
		for _, sh := range s.master.shapes {
			if placeholderOf(sh) == 0 {
				d.shape(&b, sh, s, nil, sch)
			}
		}
	}
	for _, sh := range s.shapes {
		d.shape(&b, sh, s, s.outline, sch)
	}
	b.WriteString("</div></body></html>")
	return []byte(b.String())
}

// placeholderOf is the placeholder a shape fills (OEPlaceholderAtom's
// placementId), 0 for none.
func placeholderOf(s *artShape) int {
	for _, r := range artRecords(s.data) {
		if r.kind == pptPlaceholder && len(r.body) >= 5 {
			return int(r.body[4])
		}
	}
	return 0
}

// shape writes a top-level shape where its anchor places it, its texts
// those of its text box or, for a placeholder, its slide's outline.
func (d *pptDeck) shape(b *strings.Builder, s *artShape, slide pptSlideInfo, outline []pptText, sch []uint32) {
	if !s.anchored {
		return
	}
	x, y, w, h := unturned(s, float64(s.client[0]/pptUnitsPerPixel), float64(s.client[1]/pptUnitsPerPixel), float64((s.client[2]-s.client[0])/pptUnitsPerPixel), float64((s.client[3]-s.client[1])/pptUnitsPerPixel))
	p := artPainter{keep: d.keep, blip: d.art.blip, scheme: sch, text: func(sh *artShape) (string, bool) {
		t, ok := pptShapeText(sh, outline)
		if !ok {
			return "", false
		}
		return d.textMarkup(t, slide, sch), true
	}}
	inner, _ := p.draw(s, w, h, 0)
	if inner == "" {
		return
	}
	b.WriteString(`<div class="shape" style="left:` + px(round2(x)) + "px;top:" + px(round2(y)) + "px;width:" + px(round2(w)) + "px;height:" +
		px(round2(h)) + `px">` + inner + "</div>")
}

// pptShapeText is the text a shape shows: that of its text box, or of the
// outline's text its OutlineTextRefAtom names; false for none.
func pptShapeText(s *artShape, outline []pptText) (pptText, bool) {
	records := artRecords(s.textBox)
	for _, r := range records {
		if r.kind == pptOutlineTextRef && len(r.body) >= 4 {
			i := int(binary.LittleEndian.Uint32(r.body))
			if i >= 0 && i < len(outline) && outline[i].hasCharacter {
				return outline[i], true
			}
			return pptText{}, false
		}
	}
	texts := readTexts(records)
	if len(texts) == 0 || !texts[0].hasCharacter {
		return pptText{}, false
	}
	return texts[0], true
}

// masterLevel is the master style of a text type at a level: the
// type's own over the one it is based on (a centred or a half body's
// over the body's, a centred title's over the title's), over the
// document's defaults.
func (d *pptDeck) masterLevel(m *pptMaster, kind, level int) pptLevel {
	l := pptLevel{pf: d.basePF, cf: d.baseCF}
	if m == nil {
		return l
	}
	base := map[int]int{pptCenterBody: pptBody, pptHalfBody: pptBody, pptQuarterBody: pptBody, pptCenterTitle: pptTitle}
	chain := []int{kind}
	if b, ok := base[kind]; ok {
		chain = []int{b, kind}
	}
	if _, ok := m.stylesOf(kind); !ok && len(chain) == 1 {
		chain = []int{pptOther}
	}
	for _, k := range chain {
		levels, _ := m.stylesOf(k)
		if level < len(levels) {
			l.pf = levels[level].pf.over(l.pf)
			l.cf = levels[level].cf.over(l.cf)
		}
	}
	return l
}

// textMarkup is the paragraphs of a text in its master's styles with
// its own properties over them.
func (d *pptDeck) textMarkup(t pptText, slide pptSlideInfo, sch []uint32) string {
	var b strings.Builder
	colorOf := func(c pptColor, def string) string {
		switch {
		case c.scheme < 0:
			return colorRef(c.rgb)
		case c.scheme < len(sch):
			return colorRef(sch[c.scheme])
		}
		return def
	}
	runAt := func(runs []pptRun, i int) (pptRun, bool) {
		for _, r := range runs {
			if i < r.n {
				return r, true
			}
			i -= r.n
		}
		return pptRun{}, false
	}
	start := 0
	for start <= len(t.chars) {
		end := start
		for end < len(t.chars) && t.chars[end] != '\r' {
			end++
		}
		para, _ := runAt(t.paras, start)
		lvl := d.masterLevel(slide.master, t.kind, min(max(para.level, 0), 4))
		pf := para.pf.over(lvl.pf)
		base := lvl.cf
		size := func(cf pptCF) float64 {
			if cf.size > 0 {
				return float64(cf.size)
			}
			return 18
		}
		css := []string{"text-align:" + [...]string{"left", "center", "right", "justify", "justify", "left", "justify"}[min(pf.align, 6)],
			"padding-left:" + px(round2(float64(float64(pf.leftMargin)/pptUnitsPerPixel))) + "px",
			"text-indent:" + px(round2(float64(float64(pf.indent-pf.leftMargin)/pptUnitsPerPixel))) + "px"}
		first, _ := runAt(t.runs, start)
		lineSize := size(first.cf.over(base))
		if pf.lineSpacing > 0 && pf.lineSpacing != 100 {
			css = append(css, "line-height:"+px(round2(float64(float64(float64(pf.lineSpacing)/100)*1.2))))
		}
		for _, sp := range []struct {
			name string
			v    int
		}{{"margin-top", pf.spaceBefore}, {"margin-bottom", pf.spaceAfter}} {
			switch {
			case sp.v > 0:
				css = append(css, sp.name+":"+px(round2(float64(float64(float64(float64(float64(float64(sp.v)/100)*lineSize)*4)/3)*1.2)))+"px")
			case sp.v < 0:
				css = append(css, sp.name+":"+px(round2(float64(float64(-sp.v)/pptUnitsPerPixel)))+"px")
			}
		}
		b.WriteString(`<p style="` + esc(strings.Join(css, ";")) + `">`)
		if pf.bullet && end > start {
			ch := pf.bulletChar
			if ch == 0 {
				ch = '•'
			}
			font := ""
			if run := first.cf.over(base); pf.mask&pfBulletFont != 0 && pf.bulletFont < len(d.fonts) {
				font = d.fonts[pf.bulletFont]
			} else if run.mask&cfFont != 0 && run.font < len(d.fonts) {
				font = d.fonts[run.font]
			}
			text := string(ch)
			if ch >= 0xF000 && ch <= 0xF0FF {
				text = string(ch - 0xF000)
			}
			bcss := []string{"font-size:" + px(round2(float64(float64(lineSize*4)/3))) + "px", "color:" + colorOf(first.cf.over(base).color, colorRef(sch[1]))}
			if symbols, ok := symbolfont.Named(font); ok {
				text = symbols.Unicode(string(ch))
			} else if font != "" {
				bcss = append(bcss, "font-family:"+cssFamily(font))
			}
			if pf.mask&pfBulletColor != 0 {
				bcss[1] = "color:" + colorOf(pf.bulletColor, colorRef(sch[1]))
			}
			if pf.mask&pfBulletSize != 0 && pf.bulletSize > 0 {
				bcss[0] = "font-size:" + px(round2(float64(float64(float64(float64(lineSize*4)/3)*float64(pf.bulletSize))/100))) + "px"
			}
			gap := "&#160;"
			if pf.leftMargin > pf.indent {
				bcss = append(bcss, "display:inline-block;text-indent:0;width:"+px(round2(float64(float64(pf.leftMargin-pf.indent)/pptUnitsPerPixel)))+"px")
				gap = ""
			}
			b.WriteString(`<span style="` + esc(strings.Join(bcss, ";")) + `">` + esc(text) + "</span>" + gap)
		}
		wrote := false
		for i := start; i < end; {
			run, _ := runAt(t.runs, i)
			cf := run.cf.over(base)
			j := i + 1
			for j < end {
				next, _ := runAt(t.runs, j)
				if next.cf != run.cf {
					break
				}
				j++
			}
			rcss := []string{"font-size:" + px(round2(float64(float64(size(cf)*4)/3))) + "px", "color:" + colorOf(cf.color, colorRef(sch[1]))}
			if cf.mask&cfFont != 0 && cf.font < len(d.fonts) {
				rcss = append(rcss, "font-family:"+cssFamily(d.fonts[cf.font]))
			}
			if cf.style&cfBold != 0 {
				rcss = append(rcss, "font-weight:bold")
			}
			if cf.style&cfItalic != 0 {
				rcss = append(rcss, "font-style:italic")
			}
			if cf.style&cfUnderline != 0 {
				rcss = append(rcss, "text-decoration:underline")
			}
			switch {
			case cf.position > 0:
				rcss = append(rcss, "vertical-align:super")
			case cf.position < 0:
				rcss = append(rcss, "vertical-align:sub")
			}
			var text strings.Builder
			for _, r := range t.chars[i:j] {
				switch r {
				case '\v':
					text.WriteString("<br/>")
				case '\t':
					text.WriteString("&#9;")
				default:
					text.WriteString(esc(string(r)))
				}
			}
			b.WriteString(`<span style="` + esc(strings.Join(rcss, ";")) + `">` + text.String() + "</span>")
			wrote = true
			i = j
		}
		if !wrote {
			b.WriteString(`<span style="font-size:` + px(round2(float64(float64(lineSize*4)/3))) + `px">&#160;</span>`)
		}
		b.WriteString("</p>")
		if end >= len(t.chars) {
			break
		}
		start = end + 1
	}
	return b.String()
}

// colorRef is a COLORREF's colour as CSS.
func colorRef(c uint32) string {
	return fmt.Sprintf("#%02x%02x%02x", c&0xFF, c>>8&0xFF, c>>16&0xFF)
}
