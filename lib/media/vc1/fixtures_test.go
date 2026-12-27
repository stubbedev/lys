package vc1

import (
	"bytes"
	"encoding/binary"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/media/internal/fourcc"
)

// fixturesEnv names a directory TestMakeFixtures writes the streams of
// testdata to.
const fixturesEnv = "LYS_VC1_MAKE_FIXTURES"

// bitWriter writes a bitstream, the highest bit of each field first.
type bitWriter struct {
	b []byte
	n int
}

func (w *bitWriter) put(v uint32, size int) {
	for i := size - 1; i >= 0; i-- {
		if w.n%8 == 0 {
			w.b = append(w.b, 0)
		}
		w.b[w.n/8] |= byte(v>>i&1) << (7 - w.n%8)
		w.n++
	}
}

func (w *bitWriter) code(c code) { w.put(c.bits, int(c.size)) }

// flags writes a string of zeros and ones, spaces apart for the reader.
func (w *bitWriter) flags(s string) {
	for _, c := range s {
		if c != ' ' {
			w.put(uint32(c-'0'), 1)
		}
	}
}

// startCode is a unit behind its start code, with a stop bit at bit n of
// its payload and emulation prevention.
func startCode(kind unitKind, payload []byte, n int) []byte {
	w := bitWriter{b: append(bytes.Clone(payload[:n/8]), 0), n: n}
	if n%8 != 0 {
		w.b[n/8] = payload[n/8] &^ (0xff >> (n % 8))
	} else {
		w.b = w.b[:n/8]
	}
	w.put(1, 1)
	out := append(bytes.Clone(startCodePrefix), byte(kind))
	zeros := 0
	for _, v := range w.b {
		if zeros >= 2 && v <= 3 {
			out = append(out, 3)
			zeros = 0
		}
		out = append(out, v)
		if zeros++; v != 0 {
			zeros = 0
		}
	}
	return out
}

// tools are what a fixture's sequence uses.
type tools struct {
	name          string
	width, height int
	// config is STRUCT_C, or for the Advanced profile the payloads of the
	// sequence and entry point headers.
	config   string
	entry    string
	pictures []picked
	// slices is how many each picture of the Advanced profile has.
	slices      int
	bottomFirst bool
}

// picked is what a picture's random header has to come out as.
type picked struct {
	coding frameCoding
	types  [2]pictureType
}

func progressive(types ...pictureType) []picked {
	var p []picked
	for _, t := range types {
		p = append(p, picked{types: [2]pictureType{t}})
	}
	return p
}

func interlacedFrames(types ...pictureType) []picked {
	p := progressive(types...)
	for i := range p {
		p[i].coding = codedFrameInterlaced
	}
	return p
}

func fields(types ...pictureType) []picked {
	var p []picked
	for i := 0; i < len(types); i += 2 {
		p = append(p, picked{coding: codedFieldInterlaced, types: [2]pictureType{types[i], types[i+1]}})
	}
	return p
}

// fixtures make streams of random syntax: every bit of a picture is drawn
// at random, and drawn again where a header does not come out as picked or
// a macroblock leaves what a conforming encoder makes.
type fixtures struct {
	rnd *rand.Rand
	d   *Decoder
	buf []byte
	// bottomFirst is which field of every frame comes first.
	bottomFirst bool
}

func (g *fixtures) randomize(from int) {
	for i := from; i < len(g.buf)*8; i++ {
		if i%8 == 0 {
			g.buf[i/8] = byte(g.rnd.Uint32())
			i += 7
			continue
		}
		g.buf[i/8] ^= byte(g.rnd.Uint32()&1) << (7 - i%8)
	}
}

// header draws a header read reads until it is one that fits.
func (g *fixtures) header(read func() error, fits func(h *header) bool) {
	p := &g.d.pic
	before := p.h.rnd
	for {
		g.randomize(0)
		p.r.Reset(g.buf)
		p.h.rnd = before
		h := &p.h
		if read() == nil && fits(h) {
			return
		}
	}
}

// moderate reports whether the quantizers of a picture keep random
// coefficients within the range of conforming ones.
func moderate(h *header) bool {
	return h.pquant >= 3 && h.pquant < 20 && (!h.varies || h.altQuant < 24)
}

// saved is what reading a macroblock changes besides it.
type saved struct {
	pos, coefs         int
	levelBits, runBits uint
}

// macroblocks draws those of the rows from y to end behind what g.buf has.
func (g *fixtures) macroblocks(y, end int) {
	p := &g.d.pic
	p.startSlice(y)
	for ; y < end; y++ {
		p.y = y
		for x := range p.mbw {
			s := saved{p.r.Pos(), len(p.coefs), p.levelBits, p.runBits}
			for {
				p.readMB(x)
				if p.err == nil && g.conforms(p.mb(x, y), s) {
					break
				}
				g.randomize(s.pos)
				p.r.Reset(g.buf)
				p.r.Seek(s.pos)
				p.err, p.coefs, p.levelBits, p.runBits = nil, p.coefs[:s.coefs], s.levelBits, s.runBits
			}
		}
	}
}

const (
	mostBitsPerMB = 500
	mostEnergy    = 1200
	mostMotion    = 160
)

func (g *fixtures) conforms(mb *macroblock, s saved) bool {
	p := &g.d.pic
	if p.r.Pos()-s.pos > mostBitsPerMB {
		return false
	}
	for from := s.coefs; from < len(p.coefs); from += blockCoefs {
		sum := 0
		for _, v := range p.coefs[from:][:blockCoefs] {
			sum += abs(int(v))
		}
		if sum > mostEnergy {
			return false
		}
	}
	for d := range mb.mv {
		for _, v := range mb.mv[d] {
			if abs(int(v.x)) > mostMotion || abs(int(v.y)) > mostMotion {
				return false
			}
		}
	}
	return true
}

// into reads the macroblocks of the picture whose header g.buf starts with
// and returns the picture's slices, the bits of each.
func (g *fixtures) into(f *frame, half field, slices int) []bitWriter {
	d := g.d
	p := &d.pic
	if err := d.refer(f, half); err != nil {
		panic(err)
	}
	p.begin(f, half)
	var out []bitWriter
	for i := range slices {
		y := p.mbh * i / slices
		if i > 0 {
			g.randomize(0)
			at := y
			if half.second {
				at += p.mbh
			}
			var w bitWriter
			w.put(uint32(at), sliceAddressBits)
			w.put(0, 1)
			w.put(uint32(g.buf[1]&0x3f), 6)
			copy(g.buf, w.b)
			p.r.Reset(g.buf)
			p.r.Skip(sliceAddressBits + 1)
		}
		g.macroblocks(y, p.mbh*(i+1)/slices)
		out = append(out, bitWriter{bytes.Clone(g.buf), p.r.Pos()})
	}
	return out
}

func units(first unitKind, slices []bitWriter) []byte {
	var out []byte
	for _, s := range slices {
		out = append(out, startCode(first, s.b, s.n)...)
		first = unitSlice
	}
	return out
}

func (g *fixtures) advanced(want picked, slices int) []byte {
	d := g.d
	p := &d.pic
	g.header(func() error { return p.h.readAdvanced(&p.r, p.t, &d.seq) }, func(h *header) bool {
		switch {
		case h.coding != want.coding:
			return false
		case h.coding == codedFieldInterlaced:
			return h.fieldTypes == want.types && h.bottomFirst == g.bottomFirst
		}
		return h.typ == want.types[0] && (h.typ == pictureSkipped || moderate(h))
	})
	if want.types[0] == pictureSkipped {
		return startCode(unitFrame, g.buf, p.r.Pos())
	}
	f := d.spare()
	if want.coding != codedFieldInterlaced {
		return units(unitFrame, g.into(f, field{}, slices))
	}
	var out []byte
	head := bitWriter{bytes.Clone(g.buf), p.r.Pos()}
	for i, half := range []field{{bottom: p.h.bottomFirst}, {second: true, bottom: !p.h.bottomFirst}} {
		start, kind := 0, unitField
		if i == 0 {
			start, kind = head.n, unitFrame
		}
		read := func() error {
			if i == 0 {
				keep := head.b[:start/8+1]
				last := byte(0xff >> (start % 8))
				tail := g.buf[start/8]
				copy(g.buf, keep)
				g.buf[start/8] = keep[start/8]&^last | tail&last
				p.r.Reset(g.buf)
				p.r.Seek(start)
			}
			return p.h.readField(&p.r, p.t, &d.seq, half)
		}
		g.header(read, moderate)
		out = append(out, units(kind, g.into(f, half, slices))...)
	}
	return out
}

func (g *fixtures) main(want picked) []byte {
	d := g.d
	p := &d.pic
	g.header(func() error { return p.h.readMain(&p.r, p.t, &d.seq) }, func(h *header) bool {
		return h.typ == want.types[0] && moderate(h)
	})
	s := g.into(d.spare(), field{}, 1)[0]
	last := s.b[:(s.n+7)/8]
	if s.n%8 != 0 {
		last[len(last)-1] &^= 0xff >> (s.n % 8)
	}
	return last
}

func headerBits(s string) []byte {
	var w bitWriter
	w.flags(s)
	return w.b
}

const rcvMark = 0xc5

func (g *fixtures) make(t *testing.T, f tools) []byte {
	t.Helper()
	var out []byte
	var err error
	advanced := f.entry != ""
	config := headerBits(f.config)
	if advanced {
		var s, e bitWriter
		s.flags(f.config)
		e.flags(f.entry)
		config = append(startCode(unitSequence, s.b, s.n), startCode(unitEntry, e.b, e.n)...)
		out = config
		g.d, err = NewDecoder(fourcc.WVC1, config, 0, 0)
	} else {
		g.d, err = NewDecoder(fourcc.WMV3, config, f.width, f.height)
		u32 := binary.LittleEndian.AppendUint32
		out = u32(out, rcvMark<<24|uint32(len(f.pictures)))
		out = append(u32(out, uint32(len(config))), config...)
		out = u32(u32(out, uint32(f.height)), uint32(f.width))
		out = append(u32(out, 12), make([]byte, 8)...)
		out = u32(out, 25)
	}
	if err != nil {
		t.Fatal(f.name, err)
	}
	for i, want := range f.pictures {
		var packet []byte
		if advanced {
			packet = g.advanced(want, f.slices)
		} else {
			packet = g.main(want)
			out = binary.LittleEndian.AppendUint32(out, uint32(len(packet)))
			out = binary.LittleEndian.AppendUint32(out, uint32(i*40))
		}
		out = append(out, packet...)
		if _, err := g.d.Decode(packet, 0); err != nil {
			t.Fatalf("%s: picture %d: %v", f.name, i, err)
		}
	}
	return out
}

func TestMakeFixtures(t *testing.T) {
	dir := os.Getenv(fixturesEnv)
	if dir == "" {
		t.Skip("no " + fixturesEnv)
	}
	i, p, b, bi := pictureI, pictureP, pictureB, pictureBI
	// The flags of a configuration are in the order of the standard:
	// STRUCT_C from PROFILE to Reserved6, the sequence header from PROFILE
	// to HRD_PARAM_FLAG, and the entry point header from BROKEN_LINK to
	// RANGE_MAPUV_FLAG.
	streams := []tools{
		{name: "simple", width: 112, height: 80, config: "0000 00000000 0 0 0 1 1 0 00 1 0 1 0 0 000 00 0 1", pictures: progressive(i, p, p, p, i, p)},
		{name: "main", width: 140, height: 106, config: "0100 00000000 1 0 0 1 0 1 01 1 0 1 0 0 011 00 0 1", pictures: progressive(i, p, b, bi, p, b, p, p, i, p, b)},
		{name: "main-nonuniform", width: 128, height: 96, config: "0100 00000000 1 0 0 1 0 1 01 1 0 0 0 0 001 10 0 1", pictures: progressive(i, p, b, p, p, b)},
		{name: "main-range", width: 128, height: 96, config: "0100 00000000 0 0 0 1 0 0 00 1 0 0 0 1 001 01 0 1", pictures: progressive(i, i, bi, i, bi)},
		{name: "advanced", config: "11 001 01 000 00000 0 000001010101 000001000100 0 0 0 0 1 0 0 0", entry: "1 1 0 0 1 0 1 01 1 1 01 0 0 0 0", pictures: progressive(i, p, b, bi, p, pictureSkipped, p, b, p, i, p, b), slices: 2},
		{name: "interlaced-frames", config: "11 001 01 000 00000 0 000001010101 000001000101 1 1 0 0 1 0 0 0", entry: "1 1 0 1 1 0 1 01 1 1 01 0 1 0 0", pictures: interlacedFrames(i, p, b, bi, p, p, b, b), slices: 2},
		{name: "interlaced-fields", config: "11 001 01 000 00000 0 000001010101 000001000101 1 1 0 0 1 0 0 0", entry: "1 1 0 1 1 0 1 01 1 1 01 0 1 0 0", pictures: fields(i, p, p, p, b, b, b, bi, p, p, p, i, bi, b), slices: 1},
		{name: "interlaced-mixed", config: "11 001 01 000 00000 0 000001010101 000001000101 1 1 0 0 1 0 0 0", entry: "1 1 0 1 1 0 1 01 1 1 01 0 0 0 0", pictures: slices.Concat(interlacedFrames(i, p), progressive(p, p, b), fields(p, p), interlacedFrames(p, b), progressive(p, b)), slices: 1, bottomFirst: true},
	}
	for k, f := range streams {
		g := &fixtures{rnd: rand.New(rand.NewPCG(421, uint64(k))), buf: make([]byte, 1<<16), bottomFirst: f.bottomFirst}
		name := f.name + ".rcv"
		if f.entry != "" {
			name = f.name + ".vc1"
		}
		if err := os.WriteFile(filepath.Join(dir, name), g.make(t, f), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}
