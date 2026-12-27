// SPDX-License-Identifier: LGPL-2.1-or-later

package msmpeg4

import (
	"bytes"
	"encoding/binary"
	"math/rand/v2"
	"os"
	"path/filepath"
	"testing"

	"github.com/stubbedev/lys/lib/media/internal/msmpeg4head"
)

// fixturesEnv names a directory TestMakeFixtures writes the streams of
// testdata to that ffmpeg has no encoder for.
const fixturesEnv = "LYS_MSMPEG4_MAKE_FIXTURES"

// The pictures of a fixture.
const (
	fixtureI  = 'I'
	fixtureP  = 'P'
	fixtureX8 = 'J'
)

type fixture struct {
	name, tag     string
	config        string
	width, height int
	pictures      string
	// fits is what a picture's random header has to come out as besides its
	// type.
	fits func(h *header) bool
}

func anyHeader(*header) bool { return true }

// generator makes streams of random syntax: every bit of a picture is drawn
// at random, and drawn again where a header does not come out as wanted or
// a macroblock is invalid.
type generator struct {
	rnd *rand.Rand
	d   *Decoder
	buf []byte
}

// randomize draws the bits from one on that a macroblock can have.
func (g *generator) randomize(from int) {
	const most = 1 << 11
	i := from / 8
	keep := ^byte(0xff >> (from % 8))
	g.buf[i] = g.buf[i]&keep | byte(g.rnd.Uint32())&^keep
	for i++; i < from/8+most; i++ {
		g.buf[i] = byte(g.rnd.Uint32())
	}
}

func (g *generator) header(f *fixture, typ rune) {
	p := g.d.pic
	for before := p.h; ; p.h = before {
		g.randomize(0)
		if p.codec == msmpeg4head.MSMPEG4v1 {
			copy(g.buf, msmpeg4head.StartCode)
		}
		p.r.Reset(g.buf)
		p.skipped = false
		if p.dialect.readHeader(p) != nil || p.skipped || !f.fits(&p.h) {
			continue
		}
		switch h := &p.h; typ {
		case fixtureP:
			if !h.intra {
				return
			}
		default:
			if h.intra && h.wmv2.x8 == (typ == fixtureX8) {
				return
			}
		}
	}
}

// until draws what read reads until that is valid. What of the picture an
// invalid try changed, as a filter does beside a block, is put back.
func (g *generator) until(read func() error) {
	const mostBits = 3000
	p := g.d.pic
	var samples [3][]byte
	for i := range samples {
		samples[i] = bytes.Clone(p.frame.planes[i].pix)
	}
	for before := *p; ; {
		g.randomize(before.r.Pos())
		p.r.Reset(g.buf)
		p.r.Seek(before.r.Pos())
		if read() == nil && p.r.Pos()-before.r.Pos() < mostBits {
			return
		}
		*p = before
		for i := range samples {
			copy(p.frame.planes[i].pix, samples[i])
		}
	}
}

func (g *generator) picture(f *fixture, typ rune) []byte {
	p := g.d.pic
	g.header(f, typ)
	p.frame, p.ref = &g.d.frames[0], g.d.last
	if g.d.last == p.frame {
		p.frame = &g.d.frames[1]
	}
	p.frame.layout(p)
	if typ == fixtureX8 {
		x8 := &p.x8
		x8.begin(&p.r, p.h.quant, p.h.wmv2.config.filters)
		for y := range 2 * p.mbh {
			for x := range 2 * p.mbw {
				x8.x, x8.y = x, y
				g.until(func() error { return x8.readBlocks(p.frame) })
			}
		}
	} else {
		p.begin()
		for y := range p.mbh {
			p.startRow(y)
			for x := range p.mbw {
				g.until(func() error { return p.dialect.readMB(p, x, y) })
			}
			p.endRow()
		}
	}
	end := p.r.Pos()
	if typ == fixtureI && p.codec == msmpeg4head.MSMPEG4v3 {
		const trailer = 17
		end += trailer
	}
	last := bytes.Clone(g.buf[:(end+7)/8])
	if end%8 != 0 {
		last[len(last)-1] &^= 0xff >> (end % 8)
	}
	return last
}

func (g *generator) stream(t *testing.T, f *fixture) []byte {
	t.Helper()
	var err error
	if g.d, err = NewDecoder(f.tag, []byte(f.config), f.width, f.height); err != nil {
		t.Fatal(f.name, err)
	}
	g.d.pic.allocate()
	var packets [][]byte
	for i, typ := range f.pictures {
		before := g.d.pic.h
		b := g.picture(f, typ)
		g.d.pic.h = before
		if pics, err := g.d.Decode(b, 0); err != nil || len(pics) != 1 {
			t.Fatalf("%s: picture %d: %d pictures, %v", f.name, i, len(pics), err)
		}
		packets = append(packets, b)
	}
	return avi(f, packets)
}

func chunk(id string, parts ...[]byte) []byte {
	data := bytes.Join(parts, nil)
	b := append(binary.LittleEndian.AppendUint32([]byte(id), uint32(len(data))), data...)
	if len(data)%2 != 0 {
		b = append(b, 0)
	}
	return b
}

func words(v ...int) []byte {
	var b []byte
	for _, v := range v {
		b = binary.LittleEndian.AppendUint32(b, uint32(v))
	}
	return b
}

// avi is an AVI file of packets at 25 a second.
func avi(f *fixture, packets [][]byte) []byte {
	const (
		interval  = 40000
		rate      = 25
		depth     = 1 | 24<<16
		infoSize  = 40
		biggest   = 1 << 16
		unquality = -1
	)
	n := len(packets)
	head := chunk("avih", words(interval, 0, 0, 0, n, 0, 1, biggest, f.width, f.height, 0, 0, 0, 0))
	streamHead := chunk("strh", []byte("vids"+f.tag), words(0, 0, 0, 1, rate, 0, n, biggest, unquality, 0, 0, f.width|f.height<<16))
	format := chunk("strf", words(infoSize+len(f.config), f.width, f.height, depth), []byte(f.tag), words(0, 0, 0, 0, 0), []byte(f.config))
	movie := [][]byte{[]byte("movi")}
	for _, b := range packets {
		movie = append(movie, chunk("00dc", b))
	}
	list := chunk("LIST", []byte("strl"), streamHead, format)
	return chunk("RIFF", []byte("AVI "), chunk("LIST", []byte("hdrl"), head, list), chunk("LIST", movie...))
}

// wmv2Bytes is a configuration of version 8, of a frame rate, a bit rate,
// its six flags and how many slices a picture has.
func wmv2Bytes(c wmv2Config, slices int) string {
	const kilobits = 400
	v := 25<<27 | kilobits<<16 | slices<<7
	for i, set := range [...]bool{c.mspel, c.filters, c.transforms, c.x8, c.choosesMotion, c.tablesPerMB} {
		if set {
			v |= 1 << (15 - i)
		}
	}
	return string(binary.BigEndian.AppendUint32(nil, uint32(v)))
}

func fixtureStreams() []fixture {
	return []fixture{
		{name: "v1", tag: "MPG4", width: 64, height: 50, pictures: "IPPPIPPPPIPP", fits: anyHeader},
		{name: "v2", tag: "MP42", width: 47, height: 64, pictures: "IPPIPPPPIPPP", fits: anyHeader},
		{name: "v3", tag: "DIV3", width: 64, height: 63, pictures: "IPPPIPPIPPPPPIPPIPP", fits: anyHeader},
		{name: "wmv1-tables", tag: "WMV1", width: 64, height: 64, pictures: "IPPIPPPPIPPP", fits: func(h *header) bool { return h.tablesPerMB }},
		{name: "wmv1-blends", tag: "WMV1", width: 62, height: 64, pictures: "IPPIPPPPIPPP", fits: func(h *header) bool { return h.bitRate <= blendRate }},
		{name: "wmv2-plain", tag: "WMV2", config: wmv2Bytes(wmv2Config{choosesMotion: true}, 1), width: 64, height: 48, pictures: "IPPPIPPPPIPP", fits: anyHeader},
		{name: "wmv2-mspel", tag: "WMV2", config: wmv2Bytes(wmv2Config{mspel: true, choosesMotion: true, tablesPerMB: true}, 2), width: 58, height: 70, pictures: "IPPPPIPPPPPPIPP", fits: anyHeader},
		{name: "wmv2-transforms", tag: "WMV2", config: wmv2Bytes(wmv2Config{transforms: true, filters: true, tablesPerMB: true}, 1), width: 64, height: 64, pictures: "IPPPPPIPPPPPPIP", fits: anyHeader},
		{name: "wmv2-x8", tag: "WMV2", config: wmv2Bytes(wmv2Config{x8: true, mspel: true, transforms: true}, 1), width: 80, height: 48, pictures: "JPJJIPJPPJJIPJP", fits: anyHeader},
		{name: "wmv2-x8-filtered", tag: "WMV2", config: wmv2Bytes(wmv2Config{x8: true, filters: true, transforms: true, mspel: true, choosesMotion: true}, 3), width: 54, height: 56, pictures: "JJPJPJIPJPJPJIP", fits: anyHeader},
	}
}

func TestMakeFixtures(t *testing.T) {
	dir := os.Getenv(fixturesEnv)
	if dir == "" {
		t.Skip("no " + fixturesEnv)
	}
	for k, f := range fixtureStreams() {
		g := &generator{rnd: rand.New(rand.NewPCG(8, uint64(k))), buf: make([]byte, 1<<20)}
		if err := os.WriteFile(filepath.Join(dir, f.name+".avi"), g.stream(t, &f), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}
