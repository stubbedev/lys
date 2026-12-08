package html

import (
	"encoding/binary"
	"encoding/xml"
	"math"
	"strconv"
	"strings"
)

// The indexes of the floating drawings' FibRgFcLcb97 pairs.
const (
	fibPlcSpaMom      = 40
	fibPlcSpaHdr      = 41
	fibDggInfo        = 50
	fibPlcftxbxTxt    = 56
	fibPlcfHdrtxbxTxt = 58
)

// The Office Art records (MS-ODRAW 2.2) a document's drawings are read
// from.
const (
	escherDggContainer  = 0xF000
	escherBStore        = 0xF001
	escherDgContainer   = 0xF002
	escherSpgrContainer = 0xF003
	escherSpContainer   = 0xF004
	escherFSPGR         = 0xF009
	escherFSP           = 0xF00A
	escherFOPT          = 0xF00B
	escherClientTextbox = 0xF00D
	escherChildAnchor   = 0xF00F
	escherClientAnchor  = 0xF010
	escherClientData    = 0xF011
	escherSecondaryFOPT = 0xF121
	escherTertiaryFOPT  = 0xF122
)

// The shape properties (MS-ODRAW 2.3) folio draws a shape by.
const (
	artRotation       = 0x0004
	artTextLeft       = 0x0081
	artTextTop        = 0x0082
	artTextRight      = 0x0083
	artTextBottom     = 0x0084
	artAnchorText     = 0x0087
	artPib            = 0x0104
	artGeoLeft        = 0x0140
	artGeoTop         = 0x0141
	artGeoRight       = 0x0142
	artGeoBottom      = 0x0143
	artVertices       = 0x0145
	artSegments       = 0x0146
	artAdjust         = 0x0147
	artFillType       = 0x0180
	artFillColor      = 0x0181
	artFillOpacity    = 0x0182
	artFillBlip       = 0x0186
	artFillStyle      = 0x01BF
	artLineColor      = 0x01C0
	artLineOpacity    = 0x01C1
	artLineWidth      = 0x01CB
	artLineDashing    = 0x01CE
	artLineStartArrow = 0x01D0
	artLineEndArrow   = 0x01D1
	artLineStyle      = 0x01FF
	artWrapLeft       = 0x0384
	artWrapTop        = 0x0385
	artWrapRight      = 0x0386
	artWrapBottom     = 0x0387
	artPosH           = 0x038F
	artPosRelH        = 0x0390
	artPosV           = 0x0391
	artPosRelV        = 0x0392
	artGroupStyle     = 0x03BF
)

// artPictureFrame is the shape type (MSOSPT) of a picture's frame,
// which draws neither fill nor line by default.
const artPictureFrame = 75

// The FSP flags folio reads: a group, a deleted shape, its flips, and
// a drawing's background.
const (
	artGroup      = 0x0001
	artDeleted    = 0x0008
	artFlipH      = 0x0040
	artFlipV      = 0x0080
	artBackground = 0x0400
)

// artPresets are the DrawingML preset geometries of the Office Art shape
// types; a type not here is drawn as its box.
var artPresets = map[uint16]string{
	1: "rect", 2: "roundRect", 3: "ellipse", 4: "diamond", 5: "triangle", 6: "rtTriangle", 7: "parallelogram", 8: "trapezoid",
	9: "hexagon", 10: "octagon", 11: "plus", 12: "star5", 13: "rightArrow", 15: "homePlate", 16: "cube", 19: "arc", 20: "line",
	21: "plaque", 22: "can", 23: "donut", 32: "straightConnector1", 33: "bentConnector2", 34: "bentConnector3", 35: "bentConnector4",
	37: "curvedConnector2", 38: "curvedConnector3", 39: "curvedConnector4", 40: "curvedConnector5", 55: "chevron", 56: "pentagon",
	57: "noSmoking", 58: "star8", 59: "star16", 60: "star32", 61: "wedgeRectCallout", 62: "wedgeRoundRectCallout",
	63: "wedgeEllipseCallout", 65: "foldedCorner", 66: "leftArrow", 67: "downArrow", 68: "upArrow", 69: "leftRightArrow",
	70: "upDownArrow", 73: "lightningBolt", 74: "heart", 75: "rect", 92: "star24", 94: "notchedRightArrow", 95: "blockArc",
	109: "flowChartProcess", 110: "flowChartDecision", 111: "flowChartInputOutput", 112: "flowChartPredefinedProcess",
	114: "flowChartDocument", 116: "flowChartTerminator", 117: "flowChartPreparation", 118: "flowChartManualInput",
	119: "flowChartManualOperation", 120: "flowChartConnector", 121: "flowChartPunchedCard", 123: "flowChartSummingJunction",
	124: "flowChartOr", 127: "flowChartExtract", 128: "flowChartMerge", 132: "flowChartMagneticDisk", 135: "flowChartDelay",
	176: "flowChartAlternateProcess", 177: "flowChartOffpageConnector", 185: "bracketPair", 187: "star4", 202: "rect",
}

// artAdjusted are the presets whose first adjust value Office Art gives
// as DrawingML does, in 21600ths rather than 100000ths.
var artAdjusted = map[string]bool{"roundRect": true, "triangle": true}

// artDashes are the DrawingML dashes of the Office Art line dashings.
var artDashes = []string{"solid", "sysDash", "sysDot", "sysDashDot", "sysDashDotDot", "dot", "dash", "lgDash", "dashDot", "lgDashDot", "lgDashDotDot"}

// artArrows are the DrawingML line ends of the Office Art arrowheads.
var artArrows = []string{"none", "triangle", "stealth", "diamond", "oval", "arrow"}

// artProp is a shape property: its value, and the data of a complex one.
type artProp struct {
	value   uint32
	complex []byte
}

// artShape is an Office Art shape: its identifier, type and flags, its
// properties, its place in its group's coordinates (left, top, right,
// bottom), and for a group the coordinates it places its members in,
// and its members; and what its host application keeps with it: its
// client anchor's record and the place that anchor gives it on the page
// (client, left, top, right, bottom, when it has one), and the records
// of its client data and its text box.
type artShape struct {
	id            uint32
	kind          uint16
	flags         uint32
	props         map[uint16]artProp
	frame         [4]float64
	space         [4]float64
	members       []*artShape
	client        [4]float64
	anchored      bool
	anchor        []byte
	data, textBox []byte
}

// prop is the value of property id, and whether the shape sets it.
func (s *artShape) prop(id uint16) (uint32, bool) {
	p, ok := s.props[id]
	return p.value, ok
}

// value is the value of property id, def where the shape does not set it.
func (s *artShape) value(id uint16, def uint32) uint32 {
	if v, ok := s.prop(id); ok {
		return v
	}
	return def
}

// flag is a boolean of the property set id at bit, whose use bit (16
// above it) says whether the shape sets it, def where it does not.
func (s *artShape) flag(id uint16, bit uint, def bool) bool {
	v, ok := s.prop(id)
	if !ok || v&(1<<(bit+16)) == 0 {
		return def
	}
	return v&(1<<bit) != 0
}

// docAnchor is a floating drawing's anchor in the text (SPA, MS-DOC
// 2.9.253): its shape, its rectangle in twips from the areas bx and by
// name, how the text wraps round it, and whether it lies below the text.
type docAnchor struct {
	shape     uint32
	rect      [4]int
	bx, by    int
	wrap      int
	belowText bool
}

// artDrawing is a drawing of the document, the main text's or the
// headers': its anchors by their character position in their story,
// its shapes by identifier, and its text boxes' stories by the shapes
// they lie in.
type artDrawing struct {
	anchors map[int]docAnchor
	shapes  map[uint32]*artShape
	boxes   map[uint32][2]int
}

// docArt is the document's Office Art: its blip store's entries, the
// delay stream they may keep their blips in, and its drawings, the main
// text's and the headers'.
type docArt struct {
	store    [][]byte
	delay    []byte
	drawings [2]artDrawing
}

// artRecord is an Office Art record: its version and instance, its type
// and its data.
type artRecord struct {
	ver, inst, kind uint16
	body            []byte
}

// artRecords are the records b holds in turn, to the first cut short.
func artRecords(b []byte) []artRecord {
	le := binary.LittleEndian
	var out []artRecord
	for len(b) >= 8 {
		verInst, kind, size := le.Uint16(b), le.Uint16(b[2:]), uint64(le.Uint32(b[4:]))
		if size > uint64(len(b)-8) {
			break
		}
		out = append(out, artRecord{ver: verInst & 0xF, inst: verInst >> 4, kind: kind, body: b[8 : 8+size]})
		b = b[8+size:]
	}
	return out
}

// readArt reads the document's Office Art (OfficeArtContent, MS-DOC
// 2.11.1): its blip store, and each drawing's shapes, with the anchors
// the main text and the headers hold them by and the text boxes they
// show.
func (w *wordBin) readArt() {
	w.art.delay = w.wd
	content := w.info.span(w.table, fibDggInfo)
	records := artRecords(content)
	if len(records) == 0 || records[0].kind != escherDggContainer {
		return
	}
	w.art.store = readStore(records[0].body)
	rest := content[8+len(records[0].body):]
	for len(rest) > 9 {
		label := rest[0]
		drawing := artRecords(rest[1:])
		if len(drawing) == 0 {
			break
		}
		rest = rest[1+8+len(drawing[0].body):]
		if drawing[0].kind != escherDgContainer || label > 1 {
			continue
		}
		shapes := map[uint32]*artShape{}
		members, _ := readDrawing(drawing[0].body)
		for _, s := range members {
			shapes[s.id] = s
		}
		w.art.drawings[label].shapes = shapes
	}
	hdr := w.info.ccpText + w.info.ccpFtn
	boxes := hdr + w.info.ccpHdd + w.info.ccpAtn + w.info.ccpEdn
	w.art.drawings[0].anchors = readAnchors(w.info.span(w.table, fibPlcSpaMom))
	w.art.drawings[1].anchors = readAnchors(w.info.span(w.table, fibPlcSpaHdr))
	w.art.drawings[0].boxes = readBoxes(w.info.span(w.table, fibPlcftxbxTxt), boxes)
	w.art.drawings[1].boxes = readBoxes(w.info.span(w.table, fibPlcfHdrtxbxTxt), boxes+w.info.ccpTxbx)
}

// readStore reads the blip store of a drawing group's container
// (OfficeArtDggContainer): its entries in turn.
func readStore(dgg []byte) [][]byte {
	var out [][]byte
	for _, r := range artRecords(dgg) {
		if r.kind != escherBStore {
			continue
		}
		for _, e := range artRecords(r.body) {
			out = append(out, e.body)
		}
	}
	return out
}

// readDrawing reads a drawing's container (OfficeArtDgContainer): the
// shapes of its top group in turn, and its background shape, nil for
// none.
func readDrawing(dg []byte) ([]*artShape, *artShape) {
	var shapes []*artShape
	var background *artShape
	for _, r := range artRecords(dg) {
		switch r.kind {
		case escherSpgrContainer:
			shapes = append(shapes, readGroup(r.body, 0).members...)
		case escherSpContainer:
			if s := readShape(r.body); s.flags&artBackground != 0 {
				background = s
			}
		}
	}
	return shapes, background
}

// readAnchors reads a PlcfSpa: each anchor by its character position.
func readAnchors(b []byte) map[int]docAnchor {
	const spa = 26
	le := binary.LittleEndian
	cps := plc(b, spa)
	out := map[int]docAnchor{}
	for k := 0; k+1 < len(cps); k++ {
		at := 4*len(cps) + spa*k
		d := b[at : at+spa]
		flags := le.Uint16(d[20:])
		var rect [4]int
		for i := range rect {
			rect[i] = int(int32(le.Uint32(d[4+4*i:])))
		}
		out[cps[k]] = docAnchor{shape: le.Uint32(d), rect: rect, bx: int(flags>>1) & 3, by: int(flags>>3) & 3,
			wrap: int(flags>>5) & 0xF, belowText: flags&0x4000 != 0}
	}
	return out
}

// readBoxes reads a PlcftxbxTxt: the stretch of text each text box's
// shape (its FTXBXS's lid) shows, from start in the document's
// characters; a reusable entry shows none.
func readBoxes(b []byte, start int) map[uint32][2]int {
	const ftxbxs = 22
	le := binary.LittleEndian
	cps := plc(b, ftxbxs)
	out := map[uint32][2]int{}
	for k := 0; k+1 < len(cps); k++ {
		at := 4*len(cps) + ftxbxs*k
		d := b[at : at+ftxbxs]
		if le.Uint16(d[8:]) != 0 || cps[k+1] <= cps[k] {
			continue
		}
		out[le.Uint32(d[14:])] = [2]int{start + cps[k], start + cps[k+1]}
	}
	return out
}

// readGroup reads a group's container: the group's own shape from its
// first shape container, then its members, nested groups too.
func readGroup(b []byte, depth int) *artShape {
	g := &artShape{}
	if depth > ooxmlMaxDepth {
		return g
	}
	for i, r := range artRecords(b) {
		switch {
		case i == 0 && r.kind == escherSpContainer:
			g = readShape(r.body)
		case r.kind == escherSpContainer:
			if s := readShape(r.body); s.flags&artDeleted == 0 {
				g.members = append(g.members, s)
			}
		case r.kind == escherSpgrContainer:
			g.members = append(g.members, readGroup(r.body, depth+1))
		}
	}
	return g
}

// readShape reads a shape's container: its FSP, its properties, its
// group coordinates and its place in its group.
func readShape(b []byte) *artShape {
	le := binary.LittleEndian
	s := &artShape{props: map[uint16]artProp{}}
	rect := func(d []byte) [4]float64 {
		var out [4]float64
		for i := range out {
			out[i] = float64(int32(le.Uint32(d[4*i:])))
		}
		return out
	}
	for _, r := range artRecords(b) {
		switch r.kind {
		case escherFSP:
			if len(r.body) >= 8 {
				s.kind, s.id, s.flags = r.inst, le.Uint32(r.body), le.Uint32(r.body[4:])
			}
		case escherFSPGR:
			if len(r.body) >= 16 {
				s.space = rect(r.body)
			}
		case escherChildAnchor:
			if len(r.body) >= 16 {
				s.frame = rect(r.body)
			}
		case escherClientAnchor:
			s.anchor = r.body
			s.client, s.anchored = clientAnchor(r.body)
		case escherClientData:
			s.data = r.body
		case escherClientTextbox:
			s.textBox = r.body
		case escherFOPT, escherSecondaryFOPT, escherTertiaryFOPT:
			readProps(s.props, r.body, int(r.inst))
		}
	}
	return s
}

// clientAnchor is the place a client anchor of a rectangle (top, left,
// right, bottom) gives, in 16-bit or 32-bit coordinates, as left, top,
// right, bottom; false for an anchor of neither size (a Word document's,
// which places its shapes otherwise).
func clientAnchor(b []byte) ([4]float64, bool) {
	le := binary.LittleEndian
	var v [4]float64
	switch len(b) {
	case 8:
		for i := range v {
			v[i] = float64(int16(le.Uint16(b[2*i:])))
		}
	case 16:
		for i := range v {
			v[i] = float64(int32(le.Uint32(b[4*i:])))
		}
	default:
		return v, false
	}
	return [4]float64{v[1], v[0], v[2], v[3]}, true
}

// readProps reads n properties, their complex data after them in turn.
func readProps(props map[uint16]artProp, b []byte, n int) {
	le := binary.LittleEndian
	if 6*n > len(b) {
		return
	}
	data := b[6*n:]
	for i := range n {
		opid, op := le.Uint16(b[6*i:]), le.Uint32(b[6*i+2:])
		p := artProp{value: op}
		if opid&0x8000 != 0 {
			size := min(uint64(op), uint64(len(data)))
			p.complex, data = data[:size], data[size:]
		}
		props[opid&0x3FFF] = p
	}
}

// blip is the picture of the blip store's entry pib (from one): the blip
// the entry holds, else the one at its offset in the delay stream.
func (a *docArt) blip(pib uint32) (docPicture, bool) {
	if pib < 1 || uint64(pib) > uint64(len(a.store)) {
		return docPicture{}, false
	}
	e := a.store[pib-1]
	if p, ok := findBlip(e, 0, 0); ok {
		return p, true
	}
	if len(e) < 36 {
		return docPicture{}, false
	}
	size, at := uint64(binary.LittleEndian.Uint32(e[20:])), uint64(binary.LittleEndian.Uint32(e[28:]))
	if at+size > uint64(len(a.delay)) {
		return docPicture{}, false
	}
	return findBlip(a.delay[at:at+size], 0, 0)
}

// floats writes the floating drawings anchored at the shape characters
// of paragraph p, which go before it, and is the id its pinned drawings
// find it by, "" for a paragraph of none (or a header's or footer's,
// whose drawings are pinned to every page).
func (w *wordBin) floats(p paragraph) (markup, id string) {
	label, from := 0, 0
	if w.running {
		label, from = 1, w.info.ccpText+w.info.ccpFtn
	}
	d := &w.art.drawings[label]
	var b strings.Builder
	for i, r := range p.text.chars {
		if r != 0x08 || w.note != nil {
			continue
		}
		a, ok := d.anchors[p.text.cps[i]-from]
		s := d.shapes[a.shape]
		if !ok || s == nil {
			continue
		}
		f := w.floating(a, s)
		inner, text := w.painter(d).draw(s, f.w, f.h, 0)
		if inner == "" {
			continue
		}
		f.text = text
		if id == "" && !w.running {
			w.pinned++
			id = pinPrefix + strconv.Itoa(w.pinned)
		}
		out, pn := f.place(w.page, w.running, id, w.head(), func(style string) string { return drawingBox(inner, text, f.w, f.h, style) })
		b.WriteString(out)
		if pn != nil {
			w.pins = append(w.pins, *pn)
		}
	}
	return b.String(), id
}

// floating is where anchor a places shape s on the page being written:
// against the areas its shape's positions name (else its anchor's), at
// its anchor's offset or aligned as its shape says, the text wrapping
// round it at the distances its shape gives. A shape turned by 45 to
// 135 degrees, or 225 to 315, has its rectangle turned with it.
func (w *wordBin) floating(a docAnchor, s *artShape) floating {
	o := w.page
	x0, y0, fw, fh := unturned(s, float64(float64(a.rect[0])/twipsPerPixel), float64(float64(a.rect[1])/twipsPerPixel), float64(float64(a.rect[2]-a.rect[0])/twipsPerPixel), float64(float64(a.rect[3]-a.rect[1])/twipsPerPixel))
	f := floating{w: fw, h: fh, behind: a.belowText}
	ha := horizontalArea([]string{"margin", "page", "column", "character"}[min(s.value(artPosRelH, uint32(a.bx)), 3)], o)
	va := verticalArea([]string{"margin", "page", "paragraph", "line"}[min(s.value(artPosRelV, uint32(a.by)), 3)], o)
	f.x = ha.start + x0
	if al, ok := artAlignment(s.value(artPosH, 0)); ok {
		f.x = ha.aligned(al, f.w)
	}
	f.y, f.relative = va.start+y0, va.relative
	if al, ok := artAlignment(s.value(artPosV, 0)); ok && !va.relative {
		f.y = va.aligned(al, f.h)
	}
	switch a.wrap {
	case 1:
		f.wrap = wrapTopBottom
	case 3:
		f.wrap = wrapNone
	default:
		f.wrap = wrapAround
	}
	emuOf := func(id uint16, def uint32) float64 { return float64(float64(int32(s.value(id, def))) / emuPerPixel) }
	f.dist = [4]float64{emuOf(artWrapTop, 0), emuOf(artWrapRight, 114300), emuOf(artWrapBottom, 0), emuOf(artWrapLeft, 114300)}
	return f
}

// unturned is the box shape s is drawn in, turned about its centre, of
// the rectangle at x, y, w by h Office Art keeps it in: the rectangle
// itself, or for a shape turned by 45 to 135 degrees, or 225 to 315, the
// rectangle turned a quarter back.
func unturned(s *artShape, x, y, w, h float64) (float64, float64, float64, float64) {
	deg := math.Mod(math.Mod(rotation(s), 360)+360, 360)
	if deg >= 45 && deg < 135 || deg >= 225 && deg < 315 {
		return x + float64((w-h)/2), y + float64((h-w)/2), h, w
	}
	return x, y, w, h
}

// rotation is a shape's rotation, in degrees clockwise.
func rotation(s *artShape) float64 {
	return float64(float64(int32(s.value(artRotation, 0))) / 65536)
}

// artAlignment is the alignment of an Office Art position (posh, posv):
// left or top, centre, right or bottom, inside, outside; false for an
// absolute one.
func artAlignment(v uint32) (alignment, bool) {
	switch v {
	case 1, 4:
		return alignStart, true
	case 2:
		return alignCenter, true
	case 3, 5:
		return alignEnd, true
	}
	return alignStart, false
}

// artPainter draws a document's Office Art shapes: it keeps the
// pictures it draws by the names keep gives them, finds the blip store's
// pictures through blip, resolves scheme colours from scheme (as
// COLORREFs), and writes a shape's text box's paragraphs through text,
// false for a shape of none.
type artPainter struct {
	keep   func(docPicture) string
	blip   func(pib uint32) (docPicture, bool)
	scheme []uint32
	text   func(s *artShape) (string, bool)
}

// painter is the painter of a Word document's drawing d, its text boxes
// the stories d gives its shapes.
func (w *wordBin) painter(d *artDrawing) artPainter {
	return artPainter{keep: w.keep, blip: w.art.blip, text: func(s *artShape) (string, bool) {
		span, ok := d.boxes[s.id]
		if !ok {
			return "", false
		}
		return w.capture(func() { w.write(w.story(span[0], span[1])) }), true
	}}
}

// draw is what shape s draws in a box w by h: a group's members each
// where the group's coordinates place it, or its geometry filled and
// outlined, its picture, and its text box's paragraphs, inset and
// anchored as its properties say; and whether it holds a text box.
func (p artPainter) draw(s *artShape, wd, ht float64, depth int) (string, bool) {
	if depth > ooxmlMaxDepth || wd < 0 || ht < 0 || wd == 0 && ht == 0 || s.flag(artGroupStyle, 1, false) {
		return "", false
	}
	var b strings.Builder
	if s.flags&artGroup != 0 {
		sw, sh := s.space[2]-s.space[0], s.space[3]-s.space[1]
		if sw <= 0 || sh <= 0 {
			return "", false
		}
		text := false
		for _, m := range s.members {
			x, y, mw, mh := unturned(m, float64((m.frame[0]-s.space[0])*wd)/sw, float64((m.frame[1]-s.space[1])*ht)/sh,
				float64((m.frame[2]-m.frame[0])*wd)/sw, float64((m.frame[3]-m.frame[1])*ht)/sh)
			inner, own := p.draw(m, mw, mh, depth+1)
			if inner == "" {
				continue
			}
			text = text || own
			b.WriteString(`<span style="display:block;position:absolute;left:` + px(round2(x)) + "px;top:" + px(round2(y)) + "px;width:" +
				px(round2(mw)) + "px;height:" + px(round2(mh)) + `px">` + inner + `</span>`)
		}
		return b.String(), text
	}
	box := "position:absolute;left:0;top:0;width:" + px(round2(wd)) + "px;height:" + px(round2(ht)) + "px"
	if pic, ok := (ooxmlTheme{}).shapePicture(shapeProps(s, p.scheme), nil, wd, ht); ok {
		b.WriteString(`<img src="` + p.keep(docPicture{data: []byte(pic.svg), kind: "image/svg+xml", name: ".svg"}) + `" style="position:absolute;left:` +
			px(round2(pic.dx)) + "px;top:" + px(round2(pic.dy)) + "px;width:" + px(round2(pic.bw)) + "px;height:" + px(round2(pic.bh)) + `px"/>`)
	}
	pib, ok := s.prop(artPib)
	if !ok && s.value(artFillType, 0) == 3 {
		pib, ok = s.prop(artFillBlip)
	}
	if pic, found := p.blip(pib); ok && found {
		b.WriteString(`<img src="` + p.keep(pic) + `" style="` + box + `"/>`)
	}
	text, ok := p.text(s)
	if !ok {
		return b.String(), false
	}
	inset := func(id uint16, def uint32) func() string {
		return func() string { return strconv.FormatInt(int64(int32(s.value(id, def))), 10) }
	}
	props := map[string]func() string{"lIns": inset(artTextLeft, 91440), "tIns": inset(artTextTop, 45720),
		"rIns": inset(artTextRight, 91440), "bIns": inset(artTextBottom, 45720),
		"anchor": func() string { return [...]string{"t", "ctr", "b", "t", "ctr", "b"}[min(s.value(artAnchorText, 0), 5)] }}
	cell := textCell(func(name string) string {
		if p, ok := props[name]; ok {
			return p()
		}
		return ""
	}, wd, ht)
	b.WriteString(`<table class="text-box"><tr><td style="` + esc(strings.Join(cell, ";")) + `">` + text + `</td></tr></table>`)
	return b.String(), true
}

// keep keeps a picture the document shows, to be served by the name it
// is given, and is that name.
func (w *wordBin) keep(p docPicture) string {
	name := "media/image" + strconv.Itoa(len(w.media)+1) + p.name
	p.name = name
	w.media[name] = p
	return name
}

// node is an element of a DrawingML tree built from attributes (name,
// value pairs) and children.
func node(name string, attrs []string, kids ...*xnode) *xnode {
	n := &xnode{name: name, kids: kids}
	for i := 0; i+1 < len(attrs); i += 2 {
		n.attr = append(n.attr, xml.Attr{Name: xml.Name{Local: attrs[i]}, Value: attrs[i+1]})
	}
	return n
}

// shapeProps are a shape's properties as DrawingML shape properties
// (spPr): its turn and flips, its preset geometry or its freeform path,
// its fill (white by default) and its line (black, ¾ point, by
// default), each off as its booleans say, a colour of the colour scheme
// taken from scheme; a picture frame draws neither by default.
func shapeProps(s *artShape, scheme []uint32) *xnode {
	flags := []string{"rot", strconv.Itoa(int(math.Round(float64(rotation(s) * 60000))))}
	if s.flags&artFlipH != 0 {
		flags = append(flags, "flipH", "1")
	}
	if s.flags&artFlipV != 0 {
		flags = append(flags, "flipV", "1")
	}
	sp := node("spPr", nil, node("xfrm", flags))
	if geom := freeform(s); geom != nil {
		sp.kids = append(sp.kids, geom)
	} else {
		prst := artPresets[s.kind]
		geom := node("prstGeom", []string{"prst", prst})
		if v, ok := s.prop(artAdjust); ok && artAdjusted[prst] {
			geom.kids = append(geom.kids, node("avLst", nil, node("gd", []string{"name", "adj", "fmla", "val " + strconv.Itoa(int(int32(v))*100000/21600)})))
		}
		sp.kids = append(sp.kids, geom)
	}
	drawn := s.kind != artPictureFrame
	color := func(id uint16, def uint32, opacity uint16) *xnode {
		v := s.value(id, def)
		switch {
		case v>>24&0x08 != 0 && int(v&0xFF) < len(scheme):
			v = scheme[v&0xFF]
		case v>>24&0x19 != 0:
			v = def
		}
		col := node("srgbClr", []string{"val", strings.ToUpper(strconv.FormatUint(uint64(0x1000000|v&0xFF<<16|v&0xFF00|v>>16&0xFF), 16)[1:])})
		if a := s.value(opacity, 0x10000); a < 0x10000 {
			col.kids = append(col.kids, node("alpha", []string{"val", strconv.Itoa(int(uint64(a) * 100000 / 0x10000))}))
		}
		return node("solidFill", nil, col)
	}
	if s.flag(artFillStyle, 4, drawn) {
		sp.kids = append(sp.kids, color(artFillColor, 0xFFFFFF, artFillOpacity))
	} else {
		sp.kids = append(sp.kids, node("noFill", nil))
	}
	ln := node("ln", []string{"w", strconv.Itoa(int(s.value(artLineWidth, 9525)))}, node("noFill", nil))
	if s.flag(artLineStyle, 3, drawn) {
		ln.kids = []*xnode{color(artLineColor, 0, artLineOpacity), node("prstDash", []string{"val", artDashes[min(s.value(artLineDashing, 0), uint32(len(artDashes)-1))]}),
			node("headEnd", []string{"type", artArrows[min(s.value(artLineStartArrow, 0), uint32(len(artArrows)-1))]}),
			node("tailEnd", []string{"type", artArrows[min(s.value(artLineEndArrow, 0), uint32(len(artArrows)-1))]})}
	}
	sp.kids = append(sp.kids, ln)
	return sp
}

// freeform is a shape's freeform geometry as a DrawingML custom
// geometry: its vertices over its geometry's box (21600 square by
// default), joined as its segments say, or as one open line for none;
// nil for a shape of no vertices.
func freeform(s *artShape) *xnode {
	points := msoArray(s.props[artVertices].complex)
	if len(points) == 0 {
		return nil
	}
	left, top := float64(int32(s.value(artGeoLeft, 0))), float64(int32(s.value(artGeoTop, 0)))
	pw, ph := float64(int32(s.value(artGeoRight, 21600)))-left, float64(int32(s.value(artGeoBottom, 21600)))-top
	path := node("path", []string{"w", f2(pw), "h", f2(ph)})
	next := 0
	pt := func() *xnode {
		if next >= len(points) {
			return nil
		}
		p := points[next]
		next++
		return node("pt", []string{"x", f2(p[0] - left), "y", f2(p[1] - top)})
	}
	add := func(name string, n int) {
		var pts []*xnode
		for range n {
			if q := pt(); q != nil {
				pts = append(pts, q)
			}
		}
		if len(pts) == n {
			path.kids = append(path.kids, node(name, nil, pts...))
		}
	}
	segments := msoSegments(s.props[artSegments].complex)
	if len(segments) == 0 {
		add("moveTo", 1)
		for next < len(points) {
			add("lnTo", 1)
		}
	}
	for _, seg := range segments {
		kind, count := seg>>13, int(seg&0x1FFF)
		switch kind {
		case 0:
			for k := 0; k < max(count, 1) && next < len(points); k++ {
				add("lnTo", 1)
			}
		case 1:
			for k := 0; k < max(count, 1) && next < len(points); k++ {
				add("cubicBezTo", 3)
			}
		case 2:
			add("moveTo", 1)
		case 3:
			path.kids = append(path.kids, node("close", nil))
		case 5:
			switch seg >> 8 & 0x1F {
			case 0x0A:
				path.attr = append(path.attr, xml.Attr{Name: xml.Name{Local: "fill"}, Value: "none"})
			case 0x0B:
				path.attr = append(path.attr, xml.Attr{Name: xml.Name{Local: "stroke"}, Value: "0"})
			}
			next += int(seg & 0xFF)
		}
	}
	return node("custGeom", nil, node("pathLst", nil, path))
}

// msoArray reads the points of an IMsoArray of vertices: pairs of 16-bit
// coordinates, or of 32-bit ones.
func msoArray(b []byte) [][2]float64 {
	le := binary.LittleEndian
	if len(b) < 6 {
		return nil
	}
	n, size := int(le.Uint16(b)), int(le.Uint16(b[4:]))
	if size == 0xFFF0 {
		size = 4
	}
	if size != 4 && size != 8 {
		return nil
	}
	b = b[6:]
	n = min(n, len(b)/size)
	out := make([][2]float64, n)
	for i := range out {
		e := b[size*i:]
		if size == 4 {
			out[i] = [2]float64{float64(int16(le.Uint16(e))), float64(int16(le.Uint16(e[2:])))}
		} else {
			out[i] = [2]float64{float64(int32(le.Uint32(e))), float64(int32(le.Uint32(e[4:])))}
		}
	}
	return out
}

// msoSegments reads the segments of an IMsoArray of MSOPATHINFO.
func msoSegments(b []byte) []uint16 {
	le := binary.LittleEndian
	if len(b) < 6 || le.Uint16(b[4:]) != 2 {
		return nil
	}
	out := make([]uint16, min(int(le.Uint16(b)), (len(b)-6)/2))
	for i := range out {
		out[i] = le.Uint16(b[6+2*i:])
	}
	return out
}
