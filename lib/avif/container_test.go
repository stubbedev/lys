package avif

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func fixture(t testing.TB, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func be16(v uint16) []byte { return binary.BigEndian.AppendUint16(nil, v) }
func be32(v uint32) []byte { return binary.BigEndian.AppendUint32(nil, v) }

func mkbox(typ string, parts ...[]byte) []byte {
	body := slices.Concat(parts...)
	return slices.Concat(be32(uint32(8+len(body))), []byte(typ), body)
}

func mkfull(typ string, version uint8, flags uint32, parts ...[]byte) []byte {
	return mkbox(typ, append([][]byte{be32(uint32(version)<<24 | flags)}, parts...)...)
}

// testItem is an item of a file heifFile builds: its type, its data
// (stored in idat when inIdat) and its properties, each an ipco box
// and whether it is essential.
type testItem struct {
	id     uint16
	typ    string
	data   []byte
	inIdat bool
	props  []testProp
}

type testProp struct {
	box       []byte
	essential bool
}

type testRef struct {
	typ  string
	from uint16
	to   []uint16
}

// heifFile builds an AVIF file of items: an iloc of version 1 that
// places each item's data in one extent of the mdat, or of idat, after
// the meta box.
func heifFile(primary uint16, items []testItem, refs []testRef) []byte {
	ftyp := mkbox("ftyp", []byte("avif"), be32(0), []byte("avifmif1miaf"))
	var infes, ipco, ipma [][]byte
	for _, it := range items {
		infes = append(infes, mkfull("infe", 2, 0, be16(it.id), be16(0), []byte(it.typ), []byte{0}))
		assoc := []byte{byte(len(it.props))}
		for _, p := range it.props {
			ipco = append(ipco, p.box)
			idx := byte(len(ipco))
			if p.essential {
				idx |= 0x80
			}
			assoc = append(assoc, idx)
		}
		ipma = append(ipma, be16(it.id), assoc)
	}
	var irefs [][]byte
	for _, r := range refs {
		var to [][]byte
		for _, id := range r.to {
			to = append(to, be16(id))
		}
		irefs = append(irefs, mkbox(r.typ, append([][]byte{be16(r.from), be16(uint16(len(r.to)))}, to...)...))
	}
	var idat []byte
	build := func(mdatStart uint32) []byte {
		var locs [][]byte
		off, idatOff := mdatStart+8, uint32(0)
		idat = nil
		for _, it := range items {
			method, at := uint16(0), off
			if it.inIdat {
				method, at = 1, idatOff
				idat = append(idat, it.data...)
				idatOff += uint32(len(it.data))
			} else {
				off += uint32(len(it.data))
			}
			locs = append(locs, be16(it.id), be16(method), be16(0), be16(1), be32(at), be32(uint32(len(it.data))))
		}
		children := [][]byte{
			mkfull("hdlr", 0, 0, be32(0), []byte("pict"), make([]byte, 12), []byte{0}),
			mkfull("pitm", 0, 0, be16(primary)),
			mkfull("iloc", 1, 0, []byte{0x44, 0x00}, be16(uint16(len(items)))),
		}
		children[2] = mkfull("iloc", 1, 0, append([][]byte{{0x44, 0x00}, be16(uint16(len(items)))}, locs...)...)
		children = append(children,
			mkfull("iinf", 0, 0, append([][]byte{be16(uint16(len(items)))}, infes...)...),
			mkfull("iref", 0, 0, irefs...),
			mkbox("iprp", mkbox("ipco", ipco...), mkfull("ipma", 0, 0, append([][]byte{be32(uint32(len(items)))}, ipma...)...)),
		)
		if idat != nil {
			children = append(children, mkbox("idat", idat))
		}
		return mkfull("meta", 0, 0, children...)
	}
	meta := build(0)
	meta = build(uint32(len(ftyp) + len(meta)))
	var mdat [][]byte
	for _, it := range items {
		if !it.inIdat {
			mdat = append(mdat, it.data)
		}
	}
	return slices.Concat(ftyp, meta, mkbox("mdat", mdat...))
}

var (
	av1C420  = mkbox("av1C", []byte{0x81, 0x00, 0x0c, 0x00})
	ispeProp = func(w, h uint32) testProp { return testProp{box: mkfull("ispe", 0, 0, be32(w), be32(h))} }
	av1CProp = testProp{box: av1C420, essential: true}
)

// The fixtures libavif wrote resolve to what they hold: every layout
// and depth as one tile, a 2 x 2 grid, alpha straight and
// premultiplied, a clean aperture turned and mirrored, a progressive
// image of two extents shown whole, and a sequence of three timed
// frames with alpha played three times.
func TestFixturesResolve(t *testing.T) {
	for _, c := range []struct {
		name                string
		w, h, depth, layers int
		alpha, prem         bool
	}{
		{"yuv420-8-bt601.avif", 37, 23, 8, 1, false, false},
		{"yuv422-10-bt2020-limited.avif", 37, 23, 10, 1, false, false},
		{"yuv444-12-bt709.avif", 37, 23, 12, 1, false, false},
		{"yuv400-10-limited.avif", 37, 23, 10, 1, false, false},
		{"grid.avif", 128, 128, 8, 4, false, false},
		{"alpha-420.avif", 37, 23, 8, 1, true, false},
		{"alpha-premultiplied.avif", 37, 23, 8, 1, true, true},
		{"progressive.avif", 128, 128, 8, 1, false, false},
	} {
		f, err := parseFile(fixture(t, c.name))
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		p, err := f.primaryPicture()
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if p.color.width != c.w || p.color.height != c.h || p.color.cfg.depth() != c.depth || len(p.color.tiles) != c.layers ||
			(p.alpha != nil) != c.alpha || p.premultiplied != c.prem {
			t.Errorf("%s resolves to %dx%d at %d bits in %d tiles, alpha %v premultiplied %v", c.name,
				p.color.width, p.color.height, p.color.cfg.depth(), len(p.color.tiles), p.alpha != nil, p.premultiplied)
		}
		if !p.colour.hasNCLX {
			t.Errorf("%s has no nclx", c.name)
		}
	}

	f, err := parseFile(fixture(t, "grid.avif"))
	if err != nil {
		t.Fatal(err)
	}
	g, _ := f.primaryPicture()
	if g.color.rows != 2 || g.color.cols != 2 || g.color.tiles[3].width != 64 {
		t.Errorf("the grid is %dx%d of %d-wide tiles", g.color.cols, g.color.rows, g.color.tiles[3].width)
	}

	f, err = parseFile(fixture(t, "progressive.avif"))
	if err != nil {
		t.Fatal(err)
	}
	pr, _ := f.primaryPicture()
	if tile := pr.color.tiles[0]; len(tile.data) != 0xdc+0x7ce || tile.layers.layer != noLayer {
		t.Errorf("the progressive item decodes %d bytes at layer %d", len(tile.data), tile.layers.layer)
	}

	f, err = parseFile(fixture(t, "transformed.avif"))
	if err != nil {
		t.Fatal(err)
	}
	tr, _ := f.primaryPicture()
	if c := tr.show.crop; c == nil || *c != (cropRect{3, 2, 30, 18}) || tr.show.turns != 1 || !tr.show.mirror || tr.show.mirrorX {
		t.Errorf("transformed.avif shows as %+v crop %v", tr.show, tr.show.crop)
	}
	if info, err := Probe(fixture(t, "transformed.avif")); err != nil || info.Width != 18 || info.Height != 30 {
		t.Errorf("transformed.avif probes as %+v: %v", info, err)
	}

	f, err = parseFile(fixture(t, "animated.avif"))
	if err != nil {
		t.Fatal(err)
	}
	if !f.fromTracks() {
		t.Error("an avis file shows its primary item")
	}
	s, err := f.sequence()
	if err != nil {
		t.Fatal(err)
	}
	durations := []time.Duration{s.durationOf(0), s.durationOf(1), s.durationOf(2)}
	if len(s.color) != 3 || len(s.alpha) != 3 || !s.color[0].sync || s.loops() != 3 ||
		!slices.Equal(durations, []time.Duration{100 * time.Millisecond, 300 * time.Millisecond, 200 * time.Millisecond}) {
		t.Errorf("the sequence has %d frames, %d alpha, loops %d, durations %v", len(s.color), len(s.alpha), s.loops(), durations)
	}
	if info, err := Probe(fixture(t, "grid.avif")); err != nil || info.Streams != 4 || info.Frames != 1 {
		t.Errorf("grid.avif probes as %+v: %v", info, err)
	}
	if info, err := Probe(fixture(t, "alpha-420.avif")); err != nil || info.Streams != 2 {
		t.Errorf("alpha-420.avif probes as %+v: %v", info, err)
	}
	if info, err := Probe(fixture(t, "animated.avif")); err != nil || info.Frames != 3 || info.Streams != 2 || !info.Alpha || info.Width != 32 {
		t.Errorf("animated.avif probes as %+v: %v", info, err)
	}
}

// Every prefix of every fixture short of its whole fails with an error
// wrapping ErrMalformed or ErrUnsupported, and none panics.
func TestTruncatedFilesFail(t *testing.T) {
	for _, name := range []string{"animated.avif", "grid.avif", "alpha-premultiplied.avif", "transformed.avif", "progressive.avif"} {
		data := fixture(t, name)
		for n := range data {
			_, err := Probe(data[:n])
			if err == nil {
				t.Fatalf("%s cut to %d bytes probes", name, n)
			}
			if !errors.Is(err, ErrMalformed) && !errors.Is(err, ErrUnsupported) {
				t.Fatalf("%s cut to %d bytes: %v", name, n, err)
			}
		}
	}
}

// Items stored as libavif does not write them resolve: in idat through
// iloc construction method 1, as thumbnails, with an ICC profile, a
// selected layer and an operating point.
func TestBuiltContainersResolve(t *testing.T) {
	obu := []byte{0x12, 0x00, 0x0a, 0x0b}
	icc := []byte("not really an ICC profile")
	lx := mkbox("a1lx", []byte{0}, be16(4), be16(4), be16(0))
	data := heifFile(1, []testItem{
		{id: 1, typ: "av01", data: slices.Concat(obu, obu, obu), props: []testProp{
			ispeProp(64, 64), av1CProp,
			{box: mkbox("colr", []byte("prof"), icc)},
			{box: mkbox("a1op", []byte{3}), essential: true},
			{box: mkbox("lsel", be16(1)), essential: true},
			{box: lx},
		}},
		{id: 2, typ: "av01", data: obu, inIdat: true, props: []testProp{ispeProp(16, 16), av1CProp}},
		{id: 3, typ: "av01", data: obu, props: []testProp{ispeProp(8, 8), av1CProp}},
	}, []testRef{{"thmb", 2, []uint16{1}}, {"thmb", 3, []uint16{1}}})
	f, err := parseFile(data)
	if err != nil {
		t.Fatal(err)
	}
	p, err := f.primaryPicture()
	if err != nil {
		t.Fatal(err)
	}
	tile := p.color.tiles[0]
	if !bytes.Equal(p.colour.icc, icc) || tile.layers != (layerChoice{operatingPoint: 3, layer: 1}) || len(tile.data) != 8 {
		t.Errorf("the primary item has ICC %q, layers %+v, %d bytes", p.colour.icc, tile.layers, len(tile.data))
	}
	thumb, ok, err := f.thumbnailPicture()
	if err != nil || !ok || thumb.color.width != 8 || !bytes.Equal(thumb.color.tiles[0].data, obu) {
		t.Errorf("the thumbnail is %+v, %v: %v", thumb.color, ok, err)
	}
	f.meta.byID[3].thumbFor = 0
	thumb, ok, err = f.thumbnailPicture()
	if err != nil || !ok || thumb.color.width != 16 || !bytes.Equal(thumb.color.tiles[0].data, obu) {
		t.Errorf("the idat thumbnail is %+v, %v: %v", thumb.color, ok, err)
	}
	if info, err := Probe(data); err != nil || !bytes.Equal(info.ICC, icc) {
		t.Errorf("Probe gives ICC %q: %v", info.ICC, err)
	}
}

// What breaks the specifications is refused, each with the error its
// fault is: a box past its parent, a non-AVIF brand, an essential
// property not marked so, a property index out of range, a grid that
// does not cover its canvas, a clean aperture outside the picture, an
// item past the file, and a picture past the size bound; an unknown
// essential property on the primary item is unsupported.
func TestBrokenContainersAreRefused(t *testing.T) {
	obu := []byte{0x12, 0x00}
	good := func() []testItem {
		return []testItem{{id: 1, typ: "av01", data: obu, props: []testProp{ispeProp(64, 64), av1CProp}}}
	}
	cases := map[string]struct {
		data []byte
		want error
	}{}
	add := func(name string, want error, data []byte) {
		cases[name] = struct {
			data []byte
			want error
		}{data, want}
	}

	b := heifFile(1, good(), nil)
	binary.BigEndian.PutUint32(b[len(b)-len(obu)-8:], 100)
	add("a box past the file", ErrMalformed, b)
	b = heifFile(1, good(), nil)
	copy(b[8:12], "heic")
	copy(b[16:20], "heic")
	add("brand heic", ErrUnsupported, b)

	items := good()
	items[0].props = append(items[0].props, testProp{box: mkbox("irot", []byte{1})})
	add("irot not essential", ErrMalformed, heifFile(1, items, nil))

	items = good()
	items[0].props = append(items[0].props, testProp{box: mkbox("a1lx", []byte{0}, be16(1), be16(0), be16(0)), essential: true})
	add("a1lx essential", ErrMalformed, heifFile(1, items, nil))

	items = good()
	items[0].props = append(items[0].props, testProp{box: mkbox("clap", be32(80), be32(1), be32(64), be32(1), be32(0), be32(1), be32(0), be32(1)), essential: true})
	add("clap past the picture", ErrMalformed, heifFile(1, items, nil))

	items = good()
	items[0].props = append(items[0].props, testProp{box: mkbox("clap", be32(31), be32(2), be32(64), be32(1), be32(0), be32(1), be32(0), be32(1)), essential: true})
	add("clap of half a pixel", ErrMalformed, heifFile(1, items, nil))

	items = good()
	items[0].props = append(items[0].props, testProp{box: mkbox("zzzz"), essential: true})
	add("an unknown essential property", ErrUnsupported, heifFile(1, items, nil))

	items = good()
	items[0].props[0] = ispeProp(40000, 8)
	add("a picture 40000 wide", ErrUnsupported, heifFile(1, items, nil))

	items = good()
	items[0].props[0] = ispeProp(20000, 20000)
	add("a picture of 400 megapixels", ErrUnsupported, heifFile(1, items, nil))

	items = good()
	items[0].props = items[0].props[:1]
	add("no av1C", ErrMalformed, heifFile(1, items, nil))

	items = good()
	items[0].props = append(items[0].props, testProp{box: mkfull("pixi", 0, 0, []byte{3, 10, 10, 10})})
	add("pixi unlike av1C", ErrMalformed, heifFile(1, items, nil))

	grid := []byte{0, 0, 1, 1, 0, 200, 0, 128}
	tile := func(id uint16) testItem {
		return testItem{id: id, typ: "av01", data: obu, props: []testProp{ispeProp(64, 64), av1CProp}}
	}
	gridItems := []testItem{{id: 1, typ: "grid", data: grid, inIdat: true, props: []testProp{ispeProp(200, 128)}}, tile(2), tile(3), tile(4), tile(5)}
	add("tiles short of the grid", ErrMalformed, heifFile(1, gridItems, []testRef{{"dimg", 1, []uint16{2, 3, 4, 5}}}))
	add("too few tiles", ErrMalformed, heifFile(1, gridItems, []testRef{{"dimg", 1, []uint16{2, 3, 4}}}))

	b = heifFile(1, good(), nil)
	b = b[:len(b)-1]
	binary.BigEndian.PutUint32(b[len(b)-len(obu)-7:], uint32(8+len(obu)-1))
	add("an item past the file", ErrMalformed, b)

	add("no primary item", ErrMalformed, heifFile(7, good(), nil))

	for name, c := range cases {
		_, err := Probe(c.data)
		if !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", name, err, c.want)
		}
	}

	if _, err := Probe(heifFile(1, gridItems[:1], nil)); err == nil {
		t.Error("a grid without tiles probes")
	}
	ok := heifFile(1, []testItem{{id: 1, typ: "grid", data: []byte{0, 0, 1, 1, 0, 128, 0, 128}, inIdat: true, props: []testProp{ispeProp(128, 128)}}, tile(2), tile(3), tile(4), tile(5)},
		[]testRef{{"dimg", 1, []uint16{2, 3, 4, 5}}})
	if info, err := Probe(ok); err != nil || info.Width != 128 {
		t.Errorf("a 2 x 2 grid in idat probes as %+v: %v", info, err)
	}
}
