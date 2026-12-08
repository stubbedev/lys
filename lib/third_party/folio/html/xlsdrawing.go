package html

import (
	"encoding/binary"
	"strconv"
	"strings"
)

// xlsMediaDir is where the pictures of a binary workbook are served
// from, xlsDrawingID is the relationship a sheet names its drawing by,
// and xlsMaxPictures is the most one sheet's drawing places.
const (
	xlsMediaDir    = "xl/media/"
	xlsDrawingID   = "dg"
	xlsMaxPictures = 1 << 10
)

// The namespaces a sheet's drawing part is written in.
const (
	xdrNS = "http://schemas.openxmlformats.org/drawingml/2006/spreadsheetDrawing"
	dmlNS = "http://schemas.openxmlformats.org/drawingml/2006/main"
)

// xlsStream is the Office Art stream the records of a kind carry, their
// continuations joined: one drawing goes on across as many records as it
// takes.
func xlsStream(records []biffRecord, kind uint16) []byte {
	var stream []byte
	for _, r := range records {
		if r.kind != kind {
			continue
		}
		stream = append(stream, r.data...)
		for _, more := range r.more {
			stream = append(stream, more...)
		}
	}
	return stream
}

// readXLSStore reads the blips a workbook's drawing group keeps
// (OfficeArtDggContainer): each by the index from one a picture names it
// by.
func readXLSStore(records []biffRecord) [][]byte {
	group := artRecords(xlsStream(records, biffMSODrawingGroup))
	if len(group) == 0 || group[0].kind != escherDggContainer {
		return nil
	}
	return readStore(group[0].body)
}

// xlsPicture is a picture a sheet's drawing places: the index, from one,
// of its blip in the workbook's store, and where its anchor puts it.
type xlsPicture struct {
	pib    uint32
	anchor xlsAnchor
}

// readXLSDrawing reads the pictures a sheet's records place: the shapes
// of its Office Art drawing (its MSODRAWING records) that are picture
// frames holding a blip and anchored to the sheet.
func readXLSDrawing(records []biffRecord) []xlsPicture {
	drawn := artRecords(xlsStream(records, biffMSODrawing))
	if len(drawn) == 0 || drawn[0].kind != escherDgContainer {
		return nil
	}
	shapes, _ := readDrawing(drawn[0].body)
	var out []xlsPicture
	for _, s := range shapes {
		if len(out) >= xlsMaxPictures {
			break
		}
		pib := s.value(artPib, 0)
		anchor, ok := xlsAnchorOf(s.anchor)
		if !ok || pib == 0 || s.kind != artPictureFrame {
			continue
		}
		out = append(out, xlsPicture{pib: pib, anchor: anchor})
	}
	return out
}

// xlsAnchor is where a shape's client anchor puts it on its sheet (MS-XLS
// 2.5.13 FAnchor): the cell each corner lies in, from zero, and how far
// into it, in 1024ths of the column's width and 256ths of the row's
// height.
type xlsAnchor struct {
	colL, dxL, rowL, dyL, colR, dxR, rowR, dyR int
}

// xlsAnchorOf reads the client anchor a shape of a sheet's drawing
// carries; false for one of another size, or one that names a place off
// the sheet.
func xlsAnchorOf(b []byte) (xlsAnchor, bool) {
	if len(b) != 16 {
		return xlsAnchor{}, false
	}
	le := binary.LittleEndian
	var v [8]int
	for i := range v {
		v[i] = int(int16(le.Uint16(b[2*i:])))
	}
	a := xlsAnchor{colL: v[0], dxL: v[1], rowL: v[2], dyL: v[3], colR: v[4], dxR: v[5], rowR: v[6], dyR: v[7]}
	switch {
	case a.colL < 0 || a.rowL < 0 || a.colR < 0 || a.rowR < 0,
		a.colL >= biffMaxCols || a.colR >= biffMaxCols,
		a.rowL >= biffMaxRows || a.rowR >= biffMaxRows,
		a.dxL < 0 || a.dxR < 0 || a.dyL < 0 || a.dyR < 0:
		return xlsAnchor{}, false
	}
	return a, true
}

// xlsPlace is where an anchor puts a picture on its sheet's page: the
// cell of its first corner and how far into it, both in pixels, then the
// picture's place and size there.
type xlsPlace struct {
	xlsxBox
	col, row, ox, oy int
}

// place is where the anchor's picture lies on the page the sheet's cells
// are laid out on as g; false for a picture of no size.
func (a xlsAnchor) place(g xlsxGrid) (xlsPlace, bool) {
	corner := func(col, dx, row, dy int) (int, int) {
		return g.x(col) + dx*g.colWidth(col)/1024, g.y(row) + dy*g.rowPx(row+1)/256
	}
	p := xlsPlace{col: a.colL, row: a.rowL}
	x1, y1 := corner(a.colR, a.dxR, a.rowR, a.dyR)
	p.x, p.y = corner(a.colL, a.dxL, a.rowL, a.dyL)
	p.ox, p.oy = p.x-g.x(a.colL), p.y-g.y(a.rowL)
	p.w, p.h = x1-p.x, y1-p.y
	return p, p.w > 0 && p.h > 0 && p.w < 1<<15 && p.h < 1<<15
}

// xlsArt is the Office Art of a workbook being read: the blips its
// drawing group keeps, the media part each is served as, and the parts
// its sheets' drawings have been written into.
type xlsArt struct {
	store    [][]byte
	media    map[uint32]string
	parts    map[string][]byte
	drawings int
}

// mediaOf is the name, under xlsMediaDir, the picture the blip at pib
// of the store is served as, made once for the pictures that name it;
// false for one the workbook does not keep, or keeps nothing folio
// draws.
func (a *xlsArt) mediaOf(pib uint32) (string, bool) {
	if name, ok := a.media[pib]; ok {
		return name, true
	}
	if pib < 1 || uint64(pib) > uint64(len(a.store)) {
		return "", false
	}
	p, ok := xlsBlip(a.store[pib-1])
	if !ok {
		return "", false
	}
	name := "image" + strconv.Itoa(len(a.media)+1) + p.name
	a.parts[xlsMediaDir+name] = p.data
	a.media[pib] = name
	return name, true
}

// xlsBlip is the picture a blip store entry of a binary workbook holds:
// the blip it carries after its name (FBSE, MS-ODRAW 2.2.31).
func xlsBlip(entry []byte) (docPicture, bool) {
	if len(entry) < 36 {
		return docPicture{}, false
	}
	return findBlip(entry, 36+int(entry[33]), 0)
}

// sheet writes the drawing part of a sheet whose cells are laid out as
// the part part spells them, one picture per picture it places, served
// from the media the workbook keeps them in; it is the target the sheet
// names that drawing by, "" for a sheet of no picture folio draws.
func (a *xlsArt) sheet(pixs []xlsPicture, part string) string {
	root, err := parseXML([]byte(part))
	if err != nil {
		return ""
	}
	rows, lastCol := rowsOf(root)
	g := xlsxGridOf(layoutOf(root, lastCol+1), rows)
	var body, rels strings.Builder
	placed := 0
	for _, pix := range pixs {
		if placed >= xlsMaxPictures {
			break
		}
		p, ok := pix.anchor.place(g)
		if !ok {
			continue
		}
		media, found := a.mediaOf(pix.pib)
		if !found {
			continue
		}
		placed++
		id := "rId" + strconv.Itoa(placed)
		cx, cy := strconv.Itoa(p.w*emuPerPixel), strconv.Itoa(p.h*emuPerPixel)
		body.WriteString(`<xdr:oneCellAnchor><xdr:from><xdr:col>` + strconv.Itoa(p.col) +
			`</xdr:col><xdr:colOff>` + strconv.Itoa(p.ox*emuPerPixel) + `</xdr:colOff>` +
			`<xdr:row>` + strconv.Itoa(p.row) + `</xdr:row><xdr:rowOff>` + strconv.Itoa(p.oy*emuPerPixel) + `</xdr:rowOff></xdr:from>` +
			`<xdr:ext cx="` + cx + `" cy="` + cy + `"/><xdr:pic><xdr:nvPicPr><xdr:cNvPr id="` + strconv.Itoa(placed+1) +
			`" name="Picture ` + strconv.Itoa(placed) + `"/><xdr:cNvPicPr/></xdr:nvPicPr>` +
			`<xdr:blipFill><a:blip r:embed="` + id + `"/><a:stretch><a:fillRect/></a:stretch></xdr:blipFill>` +
			`<xdr:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="` + cx + `" cy="` + cy + `"/></a:xfrm>` +
			`<a:prstGeom prst="rect"><a:avLst/></a:prstGeom></xdr:spPr></xdr:pic><xdr:clientData/></xdr:oneCellAnchor>`)
		rels.WriteString(`<Relationship Id="` + id + `" Type="` + relNS + `/image" Target="` +
			xmlAttr("../media/"+media) + `"/>`)
	}
	if placed == 0 {
		return ""
	}
	a.drawings++
	name := "xl/drawings/drawing" + strconv.Itoa(a.drawings) + ".xml"
	a.parts[name] = []byte(`<?xml version="1.0" encoding="utf-8"?>` + "\n" +
		`<xdr:wsDr xmlns:xdr="` + xdrNS + `" xmlns:a="` + dmlNS + `" xmlns:r="` + relNS + `">` + body.String() + `</xdr:wsDr>`)
	a.parts["xl/drawings/_rels/drawing"+strconv.Itoa(a.drawings)+".xml.rels"] = []byte(relsOpen + rels.String() + "</Relationships>")
	return "../drawings/drawing" + strconv.Itoa(a.drawings) + ".xml"
}
