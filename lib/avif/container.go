package avif

import (
	"encoding/binary"
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/stubbedev/lys/lib/intconv"
)

// file is a parsed AVIF file: its brands, its meta box and its tracks,
// each indexing data.
type file struct {
	data       []byte
	major      string
	compatible []string
	meta       *meta
	tracks     []*track
}

// Is reports whether head, a file's first bytes, starts with the ftyp
// box of an AVIF file: one whose brands include avif or avis.
func Is(head []byte) bool {
	if len(head) < 16 || string(head[4:8]) != "ftyp" {
		return false
	}
	size := int(binary.BigEndian.Uint32(head))
	if size < 16 || size%4 != 0 {
		return false
	}
	brands := head[8:min(size, len(head))]
	for i := 0; i+4 <= len(brands); i += 4 {
		if i == 4 {
			continue
		}
		if b := string(brands[i : i+4]); b == "avif" || b == "avis" {
			return true
		}
	}
	return false
}

func (f *file) hasBrand(b string) bool { return f.major == b || slices.Contains(f.compatible, b) }

// parseFile parses data's top-level boxes: an ftyp naming avif or avis
// first, then a meta box, a moov box or both.
func parseFile(data []byte) (*file, error) {
	f := &file{data: data}
	var ftyp, metaSeen, moovSeen bool
	err := eachBox(data, 0, true, func(bx box) error {
		if !ftyp {
			if bx.typ != "ftyp" {
				return malformed("the file starts with a %q box, not ftyp", bx.typ)
			}
			ftyp = true
			return f.parseFtyp(bx)
		}
		switch bx.typ {
		case "ftyp":
			return malformed("a second ftyp at offset %d", bx.off)
		case "meta":
			if metaSeen {
				return malformed("a second meta at offset %d", bx.off)
			}
			metaSeen = true
			m, err := parseMeta(bx)
			f.meta = m
			return err
		case "moov":
			if moovSeen {
				return malformed("a second moov at offset %d", bx.off)
			}
			moovSeen = true
			t, err := parseMoov(data, bx)
			f.tracks = t
			return err
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("avif: %w", err)
	}
	if !ftyp {
		return nil, fmt.Errorf("avif: %w", malformed("no ftyp box"))
	}
	if f.hasBrand("avif") && f.meta == nil {
		return nil, fmt.Errorf("avif: %w", malformed("brand avif without a meta box"))
	}
	if f.hasBrand("avis") && f.tracks == nil {
		return nil, fmt.Errorf("avif: %w", malformed("brand avis without a moov box"))
	}
	return f, nil
}

func (f *file) parseFtyp(bx box) error {
	if len(bx.body) < 8 || len(bx.body)%4 != 0 {
		return malformed("ftyp of %d bytes", len(bx.body))
	}
	f.major = string(bx.body[:4])
	for i := 8; i < len(bx.body); i += 4 {
		f.compatible = append(f.compatible, string(bx.body[i:i+4]))
	}
	if !f.hasBrand("avif") && !f.hasBrand("avis") {
		return unsupported("brands %q %q name neither avif nor avis", f.major, f.compatible)
	}
	return nil
}

// fromTracks reports whether the file shows its image sequence rather
// than its primary item, as libavif chooses: by the major brand, then
// by whether it has tracks.
func (f *file) fromTracks() bool {
	switch f.major {
	case "avis":
		return true
	case "avif":
		return false
	}
	return len(f.tracks) > 0
}

// layerChoice is how a coded image decodes: the operating point a1op
// picks and the spatial layer lsel picks (decoding all layers), or
// noLayer.
type layerChoice struct {
	operatingPoint int
	layer          int
}

// coded is one AV1 image item's data and how it decodes.
type coded struct {
	id            uint32
	data          []byte
	width, height int
	layers        layerChoice
}

// source is a coded image as an image: one item, or a grid of items
// (rows x cols, row-major, cropped to width x height).
type source struct {
	id            uint32
	cfg           av1C
	width, height int
	tiles         []coded
	rows, cols    int
}

// colour is how a picture says its colour is coded: a colr nclx, and
// an ICC profile, either absent.
type colour struct {
	nclx    *nclx
	hasNCLX bool
	icc     []byte
}

// transform is the transformative properties of a picture, applied
// after decoding in MIAF's order: crop to clap, turn irot quarter turns
// anti-clockwise, mirror about imir's axis.
type transform struct {
	crop    *cropRect
	turns   int
	mirror  bool
	mirrorX bool
}

// picture is everything one shown image decodes from, and how it
// shows.
type picture struct {
	color         source
	alpha         *source
	premultiplied bool
	colour        colour
	show          transform
}

// grid is an ImageGrid derivation (HEIF 6.6.2.3).
type grid struct {
	rows, cols    int
	width, height int
}

func checkSize(what string, w, h int) error {
	if w == 0 || h == 0 {
		return malformed("%s of %dx%d pixels", what, w, h)
	}
	if w > maxDimension || h > maxDimension || w*h > maxPixels {
		return unsupported("%s of %dx%d pixels, past %d a side or %d in all", what, w, h, maxDimension, maxPixels)
	}
	return nil
}

// shown reports whether an item can be shown: it has data, no
// essential property this package does not know, and is an AV1 image
// or a grid.
func (it *item) shown() bool {
	return it.size > 0 && !it.essentialUnknown && (it.typ == "av01" || it.typ == "grid")
}

// primaryPicture is what the primary item shows.
func (f *file) primaryPicture() (picture, error) {
	m := f.meta
	if m == nil {
		return picture{}, malformed("no meta box")
	}
	if m.primary == 0 {
		return picture{}, malformed("no primary item")
	}
	it, ok := m.byID[m.primary]
	switch {
	case ok && it.essentialUnknown:
		return picture{}, unsupported("primary item %d has an essential property this package does not know", m.primary)
	case !ok || !it.shown() || it.thumbFor != 0:
		return picture{}, malformed("primary item %d is not an AV1 image or grid with data", m.primary)
	}
	return f.itemPicture(it)
}

// thumbnailPicture is what the smallest thumbnail of the primary item
// shows, false when it has none.
func (f *file) thumbnailPicture() (picture, bool, error) {
	m := f.meta
	if m == nil || m.primary == 0 {
		return picture{}, false, nil
	}
	var best *item
	var bestPixels uint64
	for _, it := range m.items {
		if it.thumbFor != m.primary || it.size == 0 || it.essentialUnknown || (it.typ != "av01" && it.typ != "grid") {
			continue
		}
		e, ok := find[ispe](it.props)
		if !ok {
			continue
		}
		if px := uint64(e.width) * uint64(e.height); best == nil || px < bestPixels {
			best, bestPixels = it, px
		}
	}
	if best == nil {
		return picture{}, false, nil
	}
	p, err := f.itemPicture(best)
	return p, err == nil, err
}

// itemPicture resolves the colour item it, its alpha item and their
// properties.
func (f *file) itemPicture(it *item) (picture, error) {
	color, err := f.itemSource(it)
	if err != nil {
		return picture{}, err
	}
	p := picture{color: color}
	if p.colour, err = colourOf(it.props); err != nil {
		return picture{}, fmt.Errorf("item %d: %w", it.id, err)
	}
	if p.show, err = transformOf(it.props, color.width, color.height); err != nil {
		return picture{}, fmt.Errorf("item %d: %w", it.id, err)
	}
	alpha, premultiplied, err := f.alphaSource(it, color)
	if err != nil {
		return picture{}, err
	}
	p.alpha, p.premultiplied = alpha, premultiplied
	return p, nil
}

// alphaSource is the alpha plane of the colour item it, as libavif
// finds it: an alpha auxiliary item of it, or for a grid one of each
// of its tiles, laid out as the grid is; nil when it has none.
func (f *file) alphaSource(it *item, color source) (*source, bool, error) {
	m := f.meta
	for _, a := range m.items {
		if !a.shown() || a.thumbFor != 0 || !isAlphaFor(a, it.id) {
			continue
		}
		s, err := f.itemSource(a)
		if err != nil {
			return nil, false, fmt.Errorf("alpha: %w", err)
		}
		if err := checkAlphaTransforms(a, it); err != nil {
			return nil, false, err
		}
		if s.width == 0 {
			s.width, s.height = color.width, color.height
		}
		return &s, it.premBy == a.id, nil
	}
	if it.typ != "grid" {
		return nil, false, nil
	}
	tiles := make([]coded, 0, len(color.tiles))
	var cfg av1C
	for i, t := range color.tiles {
		var alpha *item
		for _, a := range m.items {
			if a.shown() && a.thumbFor == 0 && isAlphaFor(a, t.id) {
				if alpha != nil || a.dimgFrom != 0 {
					return nil, false, malformed("grid %d: tile %d has two alpha items or one used elsewhere", it.id, t.id)
				}
				alpha = a
			}
		}
		if alpha == nil {
			return nil, false, nil
		}
		s, err := f.itemSource(alpha)
		if err != nil {
			return nil, false, fmt.Errorf("alpha of tile %d: %w", t.id, err)
		}
		if s.rows != 0 {
			return nil, false, malformed("grid %d: the alpha of tile %d is a grid", it.id, t.id)
		}
		if i == 0 {
			cfg = s.cfg
		} else if !s.cfg.sameStream(cfg) {
			return nil, false, malformed("grid %d: the alpha of tile %d is coded unlike the others", it.id, t.id)
		}
		tiles = append(tiles, s.tiles[0])
	}
	s := &source{id: it.id, cfg: cfg, width: color.width, height: color.height, tiles: tiles, rows: color.rows, cols: color.cols}
	return s, false, nil
}

func isAlphaFor(a *item, id uint32) bool {
	if a.auxFor != id {
		return false
	}
	t, ok := find[auxType](a.props)
	return ok && t.isAlpha()
}

// checkAlphaTransforms refuses an alpha item whose transformative
// properties differ from its colour item's, as libavif does; one
// without any takes the colour item's.
func checkAlphaTransforms(a, c *item) error {
	ac, aClap := find[clap](a.props)
	ar, aRot := find[irot](a.props)
	am, aMir := find[imir](a.props)
	if !aClap && !aRot && !aMir {
		return nil
	}
	cc, cClap := find[clap](c.props)
	cr, cRot := find[irot](c.props)
	cm, cMir := find[imir](c.props)
	if aClap != cClap || ac != cc || aRot != cRot || ar != cr || aMir != cMir || am != cm {
		return unsupported("alpha item %d is transformed unlike its colour item %d", a.id, c.id)
	}
	return nil
}

// itemSource resolves an av01 item or a grid of them.
func (f *file) itemSource(it *item) (source, error) {
	e, ok := find[ispe](it.props)
	if !ok {
		if _, alpha := find[auxType](it.props); !alpha {
			return source{}, malformed("item %d has no ispe", it.id)
		}
	} else if err := checkSize(fmt.Sprintf("item %d", it.id), int(e.width), int(e.height)); err != nil {
		return source{}, err
	}
	if it.typ == "grid" {
		return f.gridSource(it)
	}
	c, cfg, err := f.codedItem(it)
	if err != nil {
		return source{}, err
	}
	return source{id: it.id, cfg: cfg, width: c.width, height: c.height, tiles: []coded{c}}, nil
}

// codedItem is an av01 item's data, sized by its ispe (zero for an
// alpha item without one, which takes its colour item's), and its
// codec configuration.
func (f *file) codedItem(it *item) (coded, av1C, error) {
	cfg, ok := find[av1C](it.props)
	if !ok {
		return coded{}, av1C{}, malformed("item %d has no av1C", it.id)
	}
	if p, ok := find[pixi](it.props); ok {
		for _, d := range p.depths {
			if int(d) != cfg.depth() {
				return coded{}, av1C{}, malformed("item %d: pixi says %d bits, av1C %d", it.id, d, cfg.depth())
			}
		}
	}
	data, err := f.meta.data(f.data, it)
	if err != nil {
		return coded{}, av1C{}, err
	}
	c := coded{id: it.id, layers: layerChoice{layer: noLayer}}
	if e, ok := find[ispe](it.props); ok {
		c.width, c.height = int(e.width), int(e.height)
	}
	if op, ok := find[a1op](it.props); ok {
		c.layers.operatingPoint = int(op)
	}
	c.data, c.layers.layer, err = selectLayer(it, data)
	return c, cfg, err
}

// selectLayer is the part of an item's data the layer lsel selects
// needs, by the layer sizes a1lx gives (all of it without them), and
// that layer; all the data and noLayer without lsel, or with an lsel
// selecting no layer (a progressive image, shown whole).
func selectLayer(it *item, data []byte) ([]byte, int, error) {
	var sizes []uint64
	if lx, ok := find[a1lx](it.props); ok {
		left := uint64(len(data))
		for _, s := range lx {
			if s == 0 {
				break
			}
			if uint64(s) >= left {
				return nil, 0, malformed("item %d: a1lx layer of %d bytes in the %d left", it.id, s, left)
			}
			sizes = append(sizes, uint64(s))
			left -= uint64(s)
		}
		sizes = append(sizes, left)
	}
	sel, ok := find[lsel](it.props)
	if !ok || sel == noLayer {
		return data, noLayer, nil
	}
	if sizes == nil {
		return data, int(sel), nil
	}
	if int(sel) >= len(sizes) {
		return nil, 0, malformed("item %d: lsel selects layer %d of the %d a1lx gives", it.id, sel, len(sizes))
	}
	n := uint64(0)
	for _, s := range sizes[:sel+1] {
		n += s
	}
	return data[:n:n], int(sel), nil
}

// gridSource resolves a grid item: its ImageGrid and its tiles, which
// must be av01 items of one coding that cover the grid as MIAF
// 7.3.11.4 requires.
func (f *file) gridSource(it *item) (source, error) {
	desc, err := f.meta.data(f.data, it)
	if err != nil {
		return source{}, err
	}
	g, err := parseGrid(desc)
	if err != nil {
		return source{}, fmt.Errorf("grid %d: %w", it.id, err)
	}
	if len(it.dimg) != g.rows*g.cols {
		return source{}, malformed("grid %d of %dx%d tiles names %d", it.id, g.cols, g.rows, len(it.dimg))
	}
	s := source{id: it.id, width: g.width, height: g.height, rows: g.rows, cols: g.cols, tiles: make([]coded, len(it.dimg))}
	for i, id := range it.dimg {
		t, ok := f.meta.byID[id]
		if !ok || t.typ != "av01" {
			return source{}, malformed("grid %d: tile %d is not an av01 item", it.id, id)
		}
		if t.essentialUnknown {
			return source{}, unsupported("grid %d: tile %d has an essential property this package does not know", it.id, id)
		}
		c, cfg, err := f.codedItem(t)
		if err != nil {
			return source{}, fmt.Errorf("grid %d: %w", it.id, err)
		}
		if c.width == 0 {
			return source{}, malformed("grid %d: tile %d has no ispe", it.id, id)
		}
		if i == 0 {
			s.cfg = cfg
		} else if !cfg.sameStream(s.cfg) || c.width != s.tiles[0].width || c.height != s.tiles[0].height {
			return source{}, malformed("grid %d: tile %d is coded or sized unlike tile %d", it.id, id, it.dimg[0])
		}
		s.tiles[i] = c
	}
	if p, ok := find[pixi](it.props); ok {
		for _, d := range p.depths {
			if int(d) != s.cfg.depth() {
				return source{}, malformed("grid %d: pixi says %d bits, its tiles %d", it.id, d, s.cfg.depth())
			}
		}
	}
	return s, checkGridCover(it.id, g, s.tiles[0].width, s.tiles[0].height, s.cfg)
}

func parseGrid(b []byte) (grid, error) {
	f := &fields{b: b, box: "ImageGrid"}
	if v := f.u8("version"); f.err == nil && v != 0 {
		return grid{}, unsupported("ImageGrid version %d", v)
	}
	flags := f.u8("flags")
	g := grid{rows: int(f.u8("rows_minus_one")) + 1, cols: int(f.u8("columns_minus_one")) + 1}
	if flags&1 != 0 {
		g.width, g.height = int(f.u32("output_width")), int(f.u32("output_height"))
	} else {
		g.width, g.height = int(f.u16("output_width")), int(f.u16("output_height"))
	}
	if err := f.done(true); err != nil {
		return grid{}, err
	}
	return g, checkSize("the grid", g.width, g.height)
}

func checkGridCover(id uint32, g grid, tw, th int, cfg av1C) error {
	if tw*g.cols < g.width || th*g.rows < g.height {
		return malformed("grid %d: %d x %d tiles of %dx%d do not cover %dx%d", id, g.cols, g.rows, tw, th, g.width, g.height)
	}
	if tw*(g.cols-1) >= g.width || th*(g.rows-1) >= g.height {
		return malformed("grid %d: its last tiles of %dx%d lie past %dx%d", id, tw, th, g.width, g.height)
	}
	if tw < 64 || th < 64 {
		return malformed("grid %d: tiles of %dx%d, under 64 a side", id, tw, th)
	}
	if !cfg.monochrome && (cfg.subsamplingX == 1 && (g.width%2 != 0 || tw%2 != 0) || cfg.subsamplingY == 1 && (g.height%2 != 0 || th%2 != 0)) {
		return malformed("grid %d: odd sizes %dx%d of tiles %dx%d with subsampled chroma", id, g.width, g.height, tw, th)
	}
	return nil
}

// colourOf is the colr boxes among props: at most one nclx and one ICC
// profile.
func colourOf(props []property) (colour, error) {
	var c colour
	for _, p := range props {
		switch v := p.(type) {
		case nclx:
			if c.hasNCLX {
				return colour{}, malformed("two colr nclx boxes")
			}
			c.nclx, c.hasNCLX = &v, true
		case iccProfile:
			if c.icc != nil {
				return colour{}, malformed("two colr ICC profiles")
			}
			c.icc = v
		}
	}
	return c, nil
}

// cropRect is a clean aperture as a rectangle of the decoded picture.
type cropRect struct{ x, y, width, height int }

func transformOf(props []property, width, height int) (transform, error) {
	var t transform
	if c, ok := find[clap](props); ok {
		r, err := c.rect(width, height)
		if err != nil {
			return transform{}, err
		}
		t.crop = &r
	}
	if r, ok := find[irot](props); ok {
		t.turns = int(r)
	}
	if m, ok := find[imir](props); ok {
		t.mirror, t.mirrorX = true, m == 1
	}
	return t, nil
}

// rect is the clean aperture's rectangle in a w x h picture, as libavif
// computes it (ISO/IEC 14496-12 12.1.4, MIAF 7.3.6.7): integral, inside
// the picture, centred at its centre moved by the offsets.
func (c clap) rect(w, h int) (cropRect, error) {
	s := func(v uint32) int64 { return int64(intconv.Int32Bits(v)) }
	wN, wD, hN, hD := s(c.widthN), s(c.widthD), s(c.heightN), s(c.heightD)
	xN, xD, yN, yD := s(c.horizOffN), s(c.horizOffD), s(c.vertOffN), s(c.vertOffD)
	if wD <= 0 || hD <= 0 || xD <= 0 || yD <= 0 {
		return cropRect{}, malformed("clap has a denominator not above 0")
	}
	if wN < 0 || hN < 0 {
		return cropRect{}, malformed("clap has a negative size")
	}
	if wN%wD != 0 || hN%hD != 0 {
		return cropRect{}, malformed("clap size %d/%d x %d/%d is not whole", wN, wD, hN, hD)
	}
	cw, ch := wN/wD, hN/hD
	x, okX := cropOrigin(int64(w), xN, xD, cw)
	y, okY := cropOrigin(int64(h), yN, yD, ch)
	if !okX || !okY {
		return cropRect{}, malformed("clap origin is not a whole pixel inside the picture")
	}
	if cw == 0 || ch == 0 || x+cw > int64(w) || y+ch > int64(h) {
		return cropRect{}, malformed("clap %dx%d at %d,%d is outside the %dx%d picture", cw, ch, x, y, w, h)
	}
	return cropRect{x: int(x), y: int(y), width: int(cw), height: int(ch)}, nil
}

// cropOrigin is where an aperture of size n centred offN/offD from the
// centre of a dim-pixel span starts: dim/2 + off - n/2, which must be a
// whole pixel and not negative. The centre is libavif's dim/2, not
// ISO/IEC 14496-12's (dim-1)/2.
func cropOrigin(dim, offN, offD, n int64) (int64, bool) {
	num := dim*offD + 2*offN - n*offD
	den := 2 * offD
	if num < 0 || num%den != 0 {
		return 0, false
	}
	return num / den, true
}

// sequence is an image sequence's colour track, its alpha track and
// how they show.
type sequence struct {
	width, height int
	cfg           av1C
	alphaCfg      av1C
	color, alpha  []sample
	timescale     uint32
	// repetitions is libavif's repetition count: how often the
	// sequence plays after its first time, -1 for ever.
	repetitions   int
	premultiplied bool
	colour        colour
	show          transform
}

// sequence finds the image sequence as libavif does: the first AV1
// track with samples that is no auxiliary of another, and the first
// track that is its alpha auxiliary.
func (f *file) sequence() (sequence, error) {
	var color, alpha *track
	for _, t := range f.tracks {
		if t.id != 0 && t.entry != "" && len(t.samples) > 0 && t.auxFor == 0 {
			color = t
			break
		}
	}
	if color == nil {
		return sequence{}, malformed("no AV1 colour track")
	}
	for _, t := range f.tracks {
		if t.id == 0 || t.entry == "" || len(t.samples) == 0 || t.auxFor != color.id {
			continue
		}
		if a, ok := find[auxType](t.entryProps); ok && !a.isAlpha() {
			continue
		}
		alpha = t
		break
	}
	if err := checkSize(fmt.Sprintf("track %d", color.id), int(color.width), int(color.height)); err != nil {
		return sequence{}, err
	}
	if color.timescale == 0 {
		return sequence{}, malformed("track %d has timescale 0", color.id)
	}
	cfg, ok := find[av1C](color.entryProps)
	if !ok {
		return sequence{}, malformed("track %d has no av1C", color.id)
	}
	s := sequence{width: int(color.width), height: int(color.height), cfg: cfg, color: color.samples, timescale: color.timescale}
	var err error
	if s.repetitions, err = color.repetitions(); err != nil {
		return sequence{}, fmt.Errorf("track %d: %w", color.id, err)
	}
	if s.colour, err = colourOf(color.entryProps); err != nil {
		return sequence{}, fmt.Errorf("track %d: %w", color.id, err)
	}
	if s.show, err = transformOf(color.entryProps, s.width, s.height); err != nil {
		return sequence{}, fmt.Errorf("track %d: %w", color.id, err)
	}
	if alpha != nil {
		if s.alphaCfg, ok = find[av1C](alpha.entryProps); !ok {
			return sequence{}, malformed("alpha track %d has no av1C", alpha.id)
		}
		if len(alpha.samples) != len(color.samples) {
			return sequence{}, unsupported("alpha track %d has %d samples, colour track %d %d", alpha.id, len(alpha.samples), color.id, len(color.samples))
		}
		s.alpha, s.premultiplied = alpha.samples, color.premBy == alpha.id
	}
	return s, nil
}

// repetitions is libavif's repetition count of a track: 0 without
// repeating edits, -1 (for ever) when they repeat for an indefinite
// time, and otherwise how many more times than once the edit fits the
// track's duration; -2, unknown, without an edit list.
func (t *track) repetitions() (int, error) {
	switch {
	case !t.edits:
		return repetitionsUnknown, nil
	case !t.repeating:
		return 0, nil
	case t.indefinite:
		return repetitionsForever, nil
	case t.duration == 0:
		return 0, malformed("repeating edits over a duration of 0")
	}
	n := t.duration / t.segment
	if t.duration%t.segment != 0 {
		n++
	}
	if n-1 > math.MaxInt32 {
		return repetitionsForever, nil
	}
	return int(n - 1), nil
}

const (
	repetitionsForever = -1
	repetitionsUnknown = -2
)

// loops is how many times a sequence plays, 0 for ever: an unknown
// repetition count plays for ever, as an animation without a count
// does in a browser.
func (s sequence) loops() int {
	if s.repetitions < 0 {
		return 0
	}
	return s.repetitions + 1
}

// durationOf is a sample's display time.
func (s sequence) durationOf(i int) time.Duration {
	return time.Duration(intconv.Clamp[int64](uint64(s.color[i].duration) * uint64(time.Second) / uint64(s.timescale)))
}
