package avif

import (
	"fmt"
	"slices"
)

// Bounds on what a file may declare, past which it is refused rather
// than allocated for: maxItems items in its meta box (a 256 x 256 grid,
// its alpha grid and their parents), maxDimension pixels a side and
// maxPixels pixels in a picture (libavif's limits, 2^28 being 16384 x
// 16384), maxSamples frames in a sequence.
const (
	maxItems     = 1 << 17
	maxDimension = 1 << 15
	maxPixels    = 1 << 28
	maxSamples   = 1 << 20
)

// The auxiliary types (auxC, auxi) that mark an alpha plane: MPEG's
// and the HEVC one libavif and libheif also accept.
const (
	alphaURN     = "urn:mpeg:mpegB:cicp:systems:auxiliary:alpha"
	alphaURNHEVC = "urn:mpeg:hevc:2015:auxid:1"
)

// noLayer is an lsel layer_id selecting no layer: decode them all.
const noLayer = 0xffff

type property interface{ boxType() string }

type ispe struct{ width, height uint32 }

type pixi struct{ depths []uint8 }

// av1C is the AV1 codec configuration record (AV1-ISOBMFF 2.3): its
// sequence fields and the configuration OBUs that follow them.
type av1C struct {
	profile, level, tier                  uint8
	highBitdepth, twelveBit, monochrome   bool
	subsamplingX, subsamplingY, samplePos uint8
	obus                                  []byte
}

func (c av1C) depth() int {
	switch {
	case c.twelveBit:
		return 12
	case c.highBitdepth:
		return 10
	}
	return 8
}

// layout is the chroma sampling the configuration says.
func (c av1C) layout() layout {
	switch {
	case c.monochrome:
		return layout400
	case c.subsamplingX == 1 && c.subsamplingY == 1:
		return layout420
	case c.subsamplingX == 1:
		return layout422
	}
	return layout444
}

// sameStream reports whether c and o describe streams of one format,
// as the tiles of a grid must (MIAF 7.3.11.4.1).
func (c av1C) sameStream(o av1C) bool {
	return c.profile == o.profile && c.level == o.level && c.tier == o.tier &&
		c.highBitdepth == o.highBitdepth && c.twelveBit == o.twelveBit && c.monochrome == o.monochrome &&
		c.subsamplingX == o.subsamplingX && c.subsamplingY == o.subsamplingY && c.samplePos == o.samplePos
}

// nclx is a colr box's coded colour: CICP code points (ITU-T H.273).
type nclx struct {
	primaries, transfer, matrix uint16
	fullRange                   bool
}

type iccProfile []byte

type irot uint8

type imir uint8

type clap struct {
	widthN, widthD, heightN, heightD, horizOffN, horizOffD, vertOffN, vertOffD uint32
}

type pasp struct{ h, v uint32 }

type auxType string

type lsel uint16

type a1op uint8

type a1lx [3]uint32

// opaque is a property this package does not interpret.
type opaque string

func (ispe) boxType() string       { return "ispe" }
func (pixi) boxType() string       { return "pixi" }
func (av1C) boxType() string       { return "av1C" }
func (nclx) boxType() string       { return "colr" }
func (iccProfile) boxType() string { return "colr" }
func (irot) boxType() string       { return "irot" }
func (imir) boxType() string       { return "imir" }
func (clap) boxType() string       { return "clap" }
func (pasp) boxType() string       { return "pasp" }
func (auxType) boxType() string    { return "auxC" }
func (lsel) boxType() string       { return "lsel" }
func (a1op) boxType() string       { return "a1op" }
func (a1lx) boxType() string       { return "a1lx" }
func (o opaque) boxType() string   { return string(o) }

// find is the first property of type T among props.
func find[T property](props []property) (T, bool) {
	for _, p := range props {
		if v, ok := p.(T); ok {
			return v, true
		}
	}
	var zero T
	return zero, false
}

// parseProperty parses one box of an ipco, or of a sample entry where
// track is set (and auxi stands for auxC).
func parseProperty(bx box, track bool) (property, error) {
	f := newFields(bx)
	var p property
	switch {
	case bx.typ == "ispe":
		f.fullVersion(0)
		p = ispe{f.u32("width"), f.u32("height")}
	case bx.typ == "auxC" && !track, bx.typ == "auxi" && track:
		f.fullVersion(0)
		p = auxType(f.cstring("aux_type"))
		return p, f.done(false)
	case bx.typ == "colr":
		return parseColr(f)
	case bx.typ == "av1C":
		return parseAV1C(f)
	case bx.typ == "pasp":
		p = pasp{f.u32("hSpacing"), f.u32("vSpacing")}
	case bx.typ == "clap":
		c := clap{}
		for _, v := range []*uint32{&c.widthN, &c.widthD, &c.heightN, &c.heightD, &c.horizOffN, &c.horizOffD, &c.vertOffN, &c.vertOffD} {
			*v = f.u32("aperture")
		}
		p = c
	case bx.typ == "irot":
		v := f.u8("angle")
		if f.err == nil && v&0xfc != 0 {
			return nil, malformed("irot has reserved bits %#x set", v&0xfc)
		}
		p = irot(v & 3)
	case bx.typ == "imir":
		v := f.u8("axis")
		if f.err == nil && v&0xfe != 0 {
			return nil, malformed("imir has reserved bits %#x set", v&0xfe)
		}
		p = imir(v & 1)
	case bx.typ == "pixi":
		return parsePixi(f)
	case bx.typ == "a1op":
		v := f.u8("op_index")
		if f.err == nil && v > 31 {
			return nil, malformed("a1op selects operating point %d of at most 32", v)
		}
		p = a1op(v)
	case bx.typ == "lsel":
		v := f.u16("layer_id")
		if f.err == nil && v != noLayer && v >= 4 {
			return nil, malformed("lsel selects layer %d of at most 4", v)
		}
		p = lsel(v)
	case bx.typ == "a1lx":
		large := f.u8("large_size")
		if f.err == nil && large&0xfe != 0 {
			return nil, malformed("a1lx has reserved bits %#x set", large&0xfe)
		}
		var l a1lx
		for i := range l {
			if large != 0 {
				l[i] = f.u32("layer_size")
			} else {
				l[i] = uint32(f.u16("layer_size"))
			}
		}
		p = l
	default:
		return opaque(bx.typ), nil
	}
	return p, f.done(false)
}

func parseColr(f *fields) (property, error) {
	kind := string(f.take(4, "colour_type"))
	switch kind {
	case "nclx":
		n := nclx{primaries: f.u16("colour_primaries"), transfer: f.u16("transfer_characteristics"), matrix: f.u16("matrix_coefficients")}
		flags := f.u8("full_range_flag")
		if f.err == nil && flags&0x7f != 0 {
			return nil, malformed("colr nclx has reserved bits %#x set", flags&0x7f)
		}
		n.fullRange = flags&0x80 != 0
		return n, f.done(false)
	case "rICC", "prof":
		if f.err == nil && len(f.b) == 0 {
			return nil, malformed("colr %s holds an empty ICC profile", kind)
		}
		return iccProfile(f.b), f.done(false)
	}
	return opaque("colr"), f.done(false)
}

func parseAV1C(f *fields) (property, error) {
	b := f.take(4, "configuration")
	if f.err != nil {
		return nil, f.err
	}
	if b[0] != 0x81 {
		return nil, malformed("av1C starts %#x, not marker 1 and version 1", b[0])
	}
	return av1C{
		profile:      b[1] >> 5,
		level:        b[1] & 0x1f,
		tier:         b[2] >> 7,
		highBitdepth: b[2]&0x40 != 0,
		twelveBit:    b[2]&0x20 != 0,
		monochrome:   b[2]&0x10 != 0,
		subsamplingX: b[2] >> 3 & 1,
		subsamplingY: b[2] >> 2 & 1,
		samplePos:    b[2] & 3,
		obus:         f.b,
	}, nil
}

func parsePixi(f *fields) (property, error) {
	f.fullVersion(0)
	n := int(f.u8("num_channels"))
	depths := f.take(n, "bits_per_channel")
	if f.err != nil {
		return nil, f.err
	}
	if n == 0 || n > 4 {
		return nil, unsupported("pixi of %d channels", n)
	}
	for i, d := range depths {
		if d == 0 || d > 16 || d != depths[0] {
			return nil, unsupported("pixi channel %d of %d bits beside %d", i, d, depths[0])
		}
	}
	return pixi{depths: slices.Clone(depths)}, nil
}

type extent struct{ off, n uint64 }

// item is an item of the meta box (HEIF 9.1): its type, where its data
// is, its properties and what it references.
type item struct {
	id       uint32
	typ      string
	extents  []extent
	idat     bool
	located  bool
	size     uint64
	props    []property
	ipmaSeen bool
	// essentialUnknown is an essential property this package does not
	// interpret; such an item is not shown (HEIF 10.2.1).
	essentialUnknown         bool
	auxFor, thumbFor, premBy uint32
	dimg                     []uint32
	dimgFrom                 uint32
}

// meta is a file's meta box: the primary item's ID, the items in the
// order the file first names them, the idat box's payload.
type meta struct {
	primary uint32
	items   []*item
	byID    map[uint32]*item
	idat    []byte
	hasIdat bool
	props   []property
}

func (m *meta) item(id uint32, box string) (*item, error) {
	if id == 0 {
		return nil, malformed("%s names item ID 0", box)
	}
	if it, ok := m.byID[id]; ok {
		return it, nil
	}
	if len(m.items) == maxItems {
		return nil, unsupported("more than %d items", maxItems)
	}
	it := &item{id: id}
	m.items = append(m.items, it)
	m.byID[id] = it
	return it, nil
}

// parseMeta parses the file-level meta box (HEIF 9.1, ISO/IEC 14496-12
// 8.11), whose first child must be a pict handler.
func parseMeta(bx box) (*meta, error) {
	m := &meta{byID: map[uint32]*item{}}
	f := newFields(bx)
	f.fullVersion(0)
	if err := f.done(false); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	first := true
	err := eachBox(f.b, bx.off+4, false, func(c box) error {
		if first {
			if c.typ != "hdlr" {
				return malformed("meta starts with %q, not hdlr", c.typ)
			}
			first = false
			handler, err := parseHandler(c)
			if err != nil {
				return err
			}
			if handler != "pict" {
				return malformed("meta handler %q is not pict", handler)
			}
			seen["hdlr"] = true
			return nil
		}
		switch c.typ {
		case "hdlr", "iloc", "pitm", "idat", "iprp", "iinf", "iref":
			if seen[c.typ] {
				return malformed("meta holds a second %s", c.typ)
			}
			seen[c.typ] = true
		}
		switch c.typ {
		case "iloc":
			return m.parseIloc(c)
		case "pitm":
			return m.parsePitm(c)
		case "idat":
			m.idat, m.hasIdat = c.body, true
		case "iprp":
			return m.parseIprp(c)
		case "iinf":
			return m.parseIinf(c)
		case "iref":
			return m.parseIref(c)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("meta: %w", err)
	}
	if first {
		return nil, malformed("meta holds no boxes")
	}
	return m, nil
}

// parseHandler is an hdlr box's handler_type.
func parseHandler(bx box) (string, error) {
	f := newFields(bx)
	f.fullVersion(0)
	if f.u32("pre_defined") != 0 && f.err == nil {
		return "", malformed("hdlr pre_defined is not 0")
	}
	handler := string(f.take(4, "handler_type"))
	f.take(12, "reserved")
	f.cstring("name")
	return handler, f.done(false)
}

func (m *meta) parsePitm(bx box) error {
	f := newFields(bx)
	v, _ := f.fullVersion(0, 1)
	if v == 0 {
		m.primary = uint32(f.u16("item_ID"))
	} else {
		m.primary = f.u32("item_ID")
	}
	if err := f.done(false); err != nil {
		return err
	}
	if m.primary == 0 {
		return malformed("pitm names item ID 0")
	}
	return nil
}

// parseIloc parses the item location box (ISO/IEC 14496-12 8.11.3):
// construction methods 0 (file offset) and 1 (idat offset).
func (m *meta) parseIloc(bx box) error {
	f := newFields(bx)
	v, _ := f.fullVersion(0, 1, 2)
	sizes := f.u16("sizes")
	offSize, lenSize, baseSize, idxSize := int(sizes>>12), int(sizes>>8&0xf), int(sizes>>4&0xf), int(sizes&0xf)
	if v == 0 {
		idxSize = 0
	}
	for _, s := range []int{offSize, lenSize, baseSize, idxSize} {
		if s != 0 && s != 4 && s != 8 {
			return malformed("iloc field size %d", s)
		}
	}
	var count uint32
	if v < 2 {
		count = uint32(f.u16("item_count"))
	} else {
		count = f.u32("item_count")
	}
	for range count {
		if f.err != nil {
			break
		}
		var id uint32
		if v < 2 {
			id = uint32(f.u16("item_ID"))
		} else {
			id = f.u32("item_ID")
		}
		method := uint16(0)
		if v > 0 {
			method = f.u16("construction_method")
			if f.err == nil && method>>4 != 0 {
				return malformed("iloc item %d has reserved bits set", id)
			}
		}
		f.u16("data_reference_index")
		base := f.uint(baseSize, "base_offset")
		n := f.u16("extent_count")
		if f.err != nil {
			break
		}
		if method > 1 {
			return unsupported("iloc construction method %d of item %d", method, id)
		}
		it, err := m.item(id, "iloc")
		if err != nil {
			return err
		}
		if it.located {
			return malformed("iloc locates item %d twice", id)
		}
		it.located, it.idat = true, method == 1
		it.extents = make([]extent, 0, min(int(n), len(f.b)/max(1, offSize+lenSize+idxSize)+1))
		for range n {
			f.uint(idxSize, "item_reference_index")
			off, length := f.uint(offSize, "extent_offset"), f.uint(lenSize, "extent_length")
			if f.err != nil {
				break
			}
			if off > ^uint64(0)-base {
				return malformed("iloc item %d: extent offset %d past base %d overflows", id, off, base)
			}
			if length > ^uint64(0)-it.size {
				return malformed("iloc item %d: extents overflow", id)
			}
			it.extents = append(it.extents, extent{off: base + off, n: length})
			it.size += length
		}
	}
	return f.done(false)
}

func (m *meta) parseIinf(bx box) error {
	f := newFields(bx)
	v, _ := f.fullVersion(0, 1)
	var n uint32
	if v == 0 {
		n = uint32(f.u16("entry_count"))
	} else {
		n = f.u32("entry_count")
	}
	if err := f.done(false); err != nil {
		return err
	}
	var seen uint32
	err := eachBox(f.b, bx.off+len(bx.body)-len(f.b), false, func(c box) error {
		if c.typ != "infe" {
			return malformed("iinf holds a %q box", c.typ)
		}
		seen++
		return m.parseInfe(c)
	})
	if err != nil {
		return err
	}
	if seen != n {
		return malformed("iinf counts %d entries and holds %d", n, seen)
	}
	return nil
}

func (m *meta) parseInfe(bx box) error {
	f := newFields(bx)
	v, _ := f.fullVersion(2, 3)
	var id uint32
	if v == 2 {
		id = uint32(f.u16("item_ID"))
	} else {
		id = f.u32("item_ID")
	}
	f.u16("item_protection_index")
	typ := string(f.take(4, "item_type"))
	f.cstring("item_name")
	if err := f.done(false); err != nil {
		return err
	}
	it, err := m.item(id, "infe")
	if err != nil {
		return err
	}
	it.typ = typ
	return nil
}

// parseIref parses the item references (ISO/IEC 14496-12 8.11.12) this
// package follows: dimg, auxl, thmb and prem.
func (m *meta) parseIref(bx box) error {
	f := newFields(bx)
	v, _ := f.fullVersion(0, 1)
	if err := f.done(false); err != nil {
		return err
	}
	readID := func(g *fields, what string) uint32 {
		if v == 0 {
			return uint32(g.u16(what))
		}
		return g.u32(what)
	}
	return eachBox(f.b, bx.off+4, false, func(c box) error {
		g := newFields(c)
		from := readID(g, "from_item_ID")
		n := g.u16("reference_count")
		if err := g.done(false); err != nil {
			return err
		}
		it, err := m.item(from, "iref")
		if err != nil {
			return err
		}
		if c.typ == "dimg" {
			if it.dimg != nil {
				return malformed("iref holds two dimg references from item %d", from)
			}
			it.dimg = make([]uint32, 0, min(int(n), len(g.b)/2))
		}
		for range n {
			to := readID(g, "to_item_ID")
			if g.err != nil {
				return g.err
			}
			target, err := m.item(to, "iref")
			if err != nil {
				return err
			}
			switch c.typ {
			case "dimg":
				if target.dimgFrom == from {
					return malformed("item %d is an input of item %d twice", to, from)
				}
				if target.dimgFrom != 0 {
					return unsupported("item %d is an input of items %d and %d", to, target.dimgFrom, from)
				}
				target.dimgFrom = from
				it.dimg = append(it.dimg, to)
			case "auxl":
				it.auxFor = to
			case "thmb":
				it.thumbFor = to
			case "prem":
				it.premBy = to
			}
		}
		return g.done(true)
	})
}

// parseIprp parses the item properties box (HEIF 9.3): its ipco and the
// ipma associations.
func (m *meta) parseIprp(bx box) error {
	var ipco bool
	versions := map[uint32]bool{}
	return eachBox(bx.body, bx.off, false, func(c box) error {
		switch {
		case !ipco:
			if c.typ != "ipco" {
				return malformed("iprp starts with %q, not ipco", c.typ)
			}
			ipco = true
			return eachBox(c.body, c.off, false, func(p box) error {
				prop, err := parseProperty(p, false)
				if err != nil {
					return fmt.Errorf("ipco property %d (%s): %w", len(m.props)+1, p.typ, err)
				}
				m.props = append(m.props, prop)
				return nil
			})
		case c.typ == "ipma":
			return m.parseIpma(c, versions)
		}
		return malformed("iprp holds a %q box", c.typ)
	})
}

// essential are the properties that must be marked essential, and
// nonEssential the one that must not be (AVIF 2.3.2, HEIF 6.5.11.1,
// MIAF 7.3.9).
var (
	essential    = []string{"a1op", "lsel", "clap", "irot", "imir"}
	nonEssential = []string{"a1lx"}
)

func (m *meta) parseIpma(bx box, versions map[uint32]bool) error {
	f := newFields(bx)
	v, flags := f.fullVersion(0, 1)
	if versions[uint32(v)<<24|flags] {
		return malformed("two ipma boxes of version %d and flags %d", v, flags)
	}
	versions[uint32(v)<<24|flags] = true
	n := f.u32("entry_count")
	prev := uint32(0)
	for range n {
		if f.err != nil {
			break
		}
		var id uint32
		if v == 0 {
			id = uint32(f.u16("item_ID"))
		} else {
			id = f.u32("item_ID")
		}
		if f.err == nil && id <= prev {
			return malformed("ipma item %d after %d", id, prev)
		}
		prev = id
		assoc := int(f.u8("association_count"))
		if f.err != nil {
			break
		}
		it, err := m.item(id, "ipma")
		if err != nil {
			return err
		}
		if it.ipmaSeen {
			return malformed("ipma associates item %d twice", id)
		}
		it.ipmaSeen = true
		for range assoc {
			var ess bool
			var idx int
			if flags&1 != 0 {
				a := f.u16("property_index")
				ess, idx = a&0x8000 != 0, int(a&0x7fff)
			} else {
				a := f.u8("property_index")
				ess, idx = a&0x80 != 0, int(a&0x7f)
			}
			if f.err != nil {
				break
			}
			if idx == 0 {
				if ess {
					return malformed("ipma item %d: property 0 marked essential", id)
				}
				continue
			}
			if idx > len(m.props) {
				return malformed("ipma item %d: property %d of %d", id, idx, len(m.props))
			}
			p := m.props[idx-1]
			_, unknown := p.(opaque)
			switch {
			case unknown && ess:
				it.essentialUnknown = true
			case !unknown && ess && slices.Contains(nonEssential, p.boxType()):
				return malformed("ipma item %d: %s marked essential", id, p.boxType())
			case !unknown && !ess && slices.Contains(essential, p.boxType()):
				return malformed("ipma item %d: %s not marked essential", id, p.boxType())
			}
			it.props = append(it.props, p)
		}
	}
	return f.done(true)
}

// data is the item's bytes, its extents in order, from the file or the
// idat box; nil when they run past their source.
func (m *meta) data(file []byte, it *item) ([]byte, error) {
	src, where := file, "the file"
	if it.idat {
		src, where = m.idat, "idat"
		if !m.hasIdat {
			return nil, malformed("item %d is in an idat the meta box lacks", it.id)
		}
	}
	for _, e := range it.extents {
		if end, ok := checkedSum(e.off, e.n); !ok || end > len(src) {
			return nil, malformed("item %d: extent of %d bytes at %d runs past the %d bytes of %s", it.id, e.n, e.off, len(src), where)
		}
	}
	if len(it.extents) == 1 {
		e := it.extents[0]
		return src[e.off : e.off+e.n : e.off+e.n], nil
	}
	out := make([]byte, 0, it.size)
	for _, e := range it.extents {
		out = append(out, src[e.off:e.off+e.n]...)
	}
	return out, nil
}

// isAlpha reports whether t is an alpha plane's auxiliary type.
func (t auxType) isAlpha() bool { return t == alphaURN || t == alphaURNHEVC }
