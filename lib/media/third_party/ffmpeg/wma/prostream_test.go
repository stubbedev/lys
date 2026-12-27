// SPDX-License-Identifier: LGPL-2.1-or-later

package wma

import (
	"encoding/binary"
	"math/rand/v2"

	"github.com/stubbedev/lys/lib/media/third_party/ffmpeg"
)

// proWriter writes random Pro streams that use every tool of the format.
type proWriter struct {
	proFormat
	rng *rand.Rand
	w   bitWriter

	scaleFactors, scaleFactorRuns codeBook
	quads, pairs, singles         codeBook
	spectral                      [len(proSpectralCodes)]codeBook
	density                       int
}

func proSound(rate, bits int, speakers uint32, channels, blockAlign int, flags uint16) ffmpeg.Sound {
	extra := make([]byte, proExtraSize)
	binary.LittleEndian.PutUint16(extra, uint16(bits))
	binary.LittleEndian.PutUint32(extra[2:], speakers)
	binary.LittleEndian.PutUint16(extra[14:], flags)
	return ffmpeg.Sound{SampleRate: rate, Channels: channels, ByteRate: 24000, BlockAlign: blockAlign, BitsPerSample: bits, Extra: extra}
}

func newProWriter(sound ffmpeg.Sound, seed uint64) *proWriter {
	f, err := parsePro(sound)
	if err != nil {
		panic(err)
	}
	e := &proWriter{
		proFormat: f, rng: rand.New(rand.NewPCG(seed, 2)),
		scaleFactors: bookOf(scaleFactorCodes), scaleFactorRuns: bookOf(scaleFactorRunCodes),
		quads: bookOf(quadCodes), pairs: bookOf(pairCodes), singles: bookOf(singleCodes),
	}
	for i, codes := range proSpectralCodes {
		e.spectral[i] = bookOf(codes)
	}
	return e
}

// proStream is a random stream of at least so many frames and a few blocks.
func proStream(name string, sound ffmpeg.Sound, frames int, seed uint64) stream {
	e := newProWriter(sound, seed)
	var written []bitWriter
	for bits := 0; len(written) < frames || bits < 4*8*sound.BlockAlign; bits += e.w.n {
		e.frame(4 * sound.BlockAlign)
		written = append(written, e.w)
	}
	return stream{name: name, version: Pro, format: sound, blocks: e.pack(written, sound.BlockAlign)}
}

// pack puts frames into blocks. A frame's last
// bit says whether another follows in the block.
func (e *proWriter) pack(frames []bitWriter, blockAlign int) [][]byte {
	var out [][]byte
	var b bitWriter
	header := 4 + 2 + int(e.sizeBits)
	open := func(left int) {
		b = bitWriter{}
		b.put(uint32(len(out)%16), 4)
		b.put(0, 2)
		b.put(uint32(left), int(e.sizeBits))
	}
	open(0)
	for i, f := range frames {
		last := i == len(frames)-1
		for at := 0; at < f.n; {
			room := 8*blockAlign - b.n
			take := min(room, f.n-at)
			b.append(f.b, at, at+take)
			at += take
			if at == f.n {
				// The frame's last bit is whether the block has bits after it.
				if more := 8*blockAlign-b.n > 0 && !last; more {
					b.b[(b.n-1)/8] |= 1 << (7 - (b.n-1)%8)
				}
			}
			if b.n == 8*blockAlign {
				out = append(out, b.b)
				open(f.n - at)
			}
		}
	}
	if b.n > header {
		out = append(out, append(b.b, make([]byte, blockAlign-len(b.b))...))
	}
	return out
}

// frame writes a frame of at most limit bits to w.
func (e *proWriter) frame(limit int) {
	for e.density = 5 + e.rng.IntN(60); ; e.density = e.density * 2 / 3 {
		e.w = bitWriter{}
		if e.lengthPrefix {
			e.w.put(0, int(e.sizeBits))
		}
		e.body()
		n := e.w.n
		if n <= limit && n < 1<<e.sizeBits {
			if e.lengthPrefix {
				length := bitWriter{}
				length.put(uint32(n), int(e.sizeBits))
				for i := range length.n {
					e.w.b[i/8] |= length.b[i/8] & (0x80 >> (i % 8))
				}
			}
			return
		}
		if e.density == 0 {
			panic("the smallest frame is over the limit")
		}
	}
}

func (e *proWriter) body() {
	w, rng := &e.w, e.rng
	tiles := e.tiles()
	if e.channelCount > 1 && w.flag(chance(rng, 10)) && w.flag(chance(rng, 50)) {
		for range e.channelCount * e.channelCount {
			w.put(uint32(rng.IntN(16)), 4)
		}
	}
	if e.dynamicRange {
		w.put(uint32(rng.IntN(256)), dynamicRangeBits)
	}
	if w.flag(chance(rng, 5)) {
		for range 2 {
			if w.flag(chance(rng, 50)) {
				w.put(uint32(rng.IntN(e.frameLength()/2)), e.frameBits+1)
			}
		}
	}
	at, next := make([]int, e.channelCount), make([]int, e.channelCount)
	sent := make([]bool, e.channelCount)
	for {
		first, shift := e.frameLength(), 0
		for i := range at {
			if at[i] < first {
				first, shift = at[i], tiles[i][next[i]]
			}
		}
		if first == e.frameLength() {
			break
		}
		var current []int
		for i := range at {
			if at[i] == first && tiles[i][next[i]] == shift {
				current = append(current, i)
			}
		}
		e.subframe(shift, current, next, sent)
		for _, i := range current {
			at[i] += e.sizes[shift].length
			next[i]++
		}
	}
	if e.lengthPrefix {
		w.put(0, 1)
	} else {
		w.put(1, 1+rng.IntN(3))
	}
	w.put(0, 1)
}

// tiles writes random subframes for each channel and returns their sizes.
func (e *proWriter) tiles() [][]int {
	w, rng, frame := &e.w, e.rng, e.frameLength()
	halvings := len(e.sizes) - 1
	tiles, filled := make([][]int, e.channelCount), make([]int, e.channelCount)
	shared := halvings == 0 || w.flag(chance(rng, 50))
	for {
		least, behind := frame, 0
		for _, n := range filled {
			least = min(least, n)
		}
		if least == frame {
			return tiles
		}
		for _, n := range filled {
			if n == least {
				behind++
			}
		}
		shortest := frame >> halvings
		var takes []int
		for i, n := range filled {
			if n != least {
				continue
			}
			take := shared || behind == 1 || least == frame-shortest
			// One channel at least has to take the size.
			if !take {
				take = w.flag(chance(rng, 60) || i == len(filled)-1 && len(takes) == 0)
			}
			if take {
				takes = append(takes, i)
			}
		}
		shift := halvings
		if least != frame-shortest {
			shift = 0
			if chance(rng, 20+e.density) {
				shift = rng.IntN(halvings + 1)
			}
			for least%(frame>>shift) != 0 {
				shift++
			}
			e.subframeSize(shift, halvings)
		}
		for _, i := range takes {
			tiles[i] = append(tiles[i], shift)
			filled[i] += frame >> shift
		}
	}
}

func (e *proWriter) subframeSize(shift, halvings int) {
	size := log2(halvings) + 1
	if halvings != 2 && halvings != 4 {
		e.w.put(uint32(shift), size)
		return
	}
	if e.w.flag(shift > 0) {
		e.w.put(uint32(shift-1), size-1)
	}
}

func (e *proWriter) subframe(shift int, current, next []int, sent []bool) {
	w, rng, size := &e.w, e.rng, &e.sizes[shift]
	if w.flag(chance(rng, 5)) {
		n := rng.IntN(4)
		w.put(uint32(n), 2)
		if n == 0 {
			w.put(3, 4)
			n = rng.IntN(8)
			w.put(uint32(n), 3)
			n++
		}
		w.put(uint32(rng.IntN(1<<n)), n)
	}
	w.put(0, 1)
	e.groups(size, len(current))
	coded := make([]bool, len(current))
	any := false
	for j, i := range current {
		// The first subframe of a frame sends the scale factors later ones
		// change.
		coded[j] = w.flag(next[i] == 0 || !sent[i] || chance(rng, 80))
		any = any || coded[j]
	}
	if !any {
		return
	}
	vectors := make([]int, len(current))
	stated := w.flag(chance(rng, 50))
	for j := range current {
		vectors[j] = size.length
		if stated {
			vectors[j] = 4 * rng.IntN(size.length*min(e.density, 32)/128+1)
			w.put(uint32(vectors[j]/4), log2((size.length+3)/4)+1)
		}
	}
	e.step(len(current))
	for _, i := range current {
		if next[i] == 0 || w.flag(!sent[i] || chance(rng, 40)) {
			e.scales(len(size.edges)-1, sent[i])
			sent[i] = true
		}
	}
	for j := range current {
		if coded[j] {
			e.coefficients(size.length, vectors[j], stated)
		}
	}
}

func (e *proWriter) groups(size *subframeSize, channels int) {
	if e.channelCount == 1 {
		return
	}
	w, rng := &e.w, e.rng
	w.put(0, 1)
	for left, groups := channels, 0; left > 0 && groups < channels; groups++ {
		n := left
		if left > 2 {
			n = 0
			for range left {
				if w.flag(chance(rng, 60)) {
					n++
				}
			}
		}
		mixed := false
		switch {
		case n == 2:
			if mixed = !w.flag(chance(rng, 30)); !mixed {
				w.put(0, 1)
			}
		case n > 2:
			if mixed = w.flag(chance(rng, 70)); mixed && w.flag(n > 6 || chance(rng, 50)) {
				for range n * (n - 1) / 2 {
					w.put(uint32(rng.IntN(64)), 6)
				}
				for range n {
					w.put(uint32(rng.IntN(2)), 1)
				}
			}
		}
		if mixed && !w.flag(chance(rng, 50)) {
			for range len(size.edges) - 1 {
				w.put(uint32(rng.IntN(2)), 1)
			}
		}
		left -= n
	}
}

// step writes a quantiser step that leaves the samples in range, and its
// changes for each channel.
func (e *proWriter) step(channels int) {
	w, rng := &e.w, e.rng
	if chance(rng, 90) {
		w.put(uint32(rng.IntN(40)-31)&63, 6)
	} else {
		w.put(uint32(32), 6)
		w.put(31, 5)
		w.put(uint32(rng.IntN(31)), 5)
	}
	if channels == 1 {
		return
	}
	size := rng.IntN(4)
	w.put(uint32(size), 3)
	for range channels {
		if w.flag(chance(rng, 30)) {
			w.put(uint32(rng.IntN(1<<size)), size)
		}
	}
}

func (e *proWriter) scales(bands int, change bool) {
	w, rng := &e.w, e.rng
	if !change {
		w.put(uint32(rng.IntN(4)), 2)
		for range bands {
			e.scaleFactors.put(w, scaleFactorBias-5+rng.IntN(11))
		}
		return
	}
	for b := 0; b < bands; b++ {
		if chance(rng, 20) {
			e.scaleFactorRuns.put(w, 1)
			return
		}
		skip := 0
		if chance(rng, 20) {
			skip = rng.IntN(min(bands-b, 1<<changeSkipBits))
			e.scaleFactorRuns.put(w, 0)
			w.put(uint32(rng.IntN(20)), changeBits)
			w.put(uint32(skip), changeSkipBits)
		} else {
			symbol := 2 + rng.IntN(len(scaleFactorRuns)-2)
			for int(scaleFactorRuns[symbol]) >= bands-b {
				symbol = 2 + rng.IntN(len(scaleFactorRuns)-2)
			}
			skip = int(scaleFactorRuns[symbol])
			e.scaleFactorRuns.put(w, symbol)
		}
		w.put(uint32(rng.IntN(2)), 1)
		b += skip
	}
}

func (e *proWriter) coefficients(length, vectors int, stated bool) {
	w, rng := &e.w, e.rng
	table := rng.IntN(len(e.spectral))
	w.put(uint32(table), 1)
	at, zeros, sparse := 0, 0, false
	for at+3 < vectors && (stated || !sparse) {
		v := e.vector()
		for _, level := range v {
			if level == 0 {
				zeros++
				sparse = sparse || zeros > length>>8
				continue
			}
			zeros = 0
			w.put(uint32(rng.IntN(2)), 1)
		}
		at += 4
	}
	book, runs, levels := e.spectral[table], proSpectralRuns[table], proSpectralLevels[table]
	for ; at < length; at++ {
		if chance(rng, 3) || e.density < 3 {
			book.put(w, 1)
			return
		}
		run := 0
		if chance(rng, 5) {
			if run = e.escape(book, length, length-at); run < 0 {
				book.put(w, 1)
				return
			}
		} else {
			symbol := 2 + rng.IntN(len(runs)-2)
			if run = int(runs[symbol]); at+run >= length || levels[symbol] > 8 && chance(rng, 80) {
				book.put(w, 1)
				return
			}
			book.put(w, symbol)
		}
		w.put(uint32(rng.IntN(2)), 1)
		at += run
	}
}

// escape writes an escaped coefficient of the length left, without its sign,
// and returns its run, or writes nothing when none fits and returns less than
// zero.
func (e *proWriter) escape(book codeBook, length, left int) int {
	w, rng := &e.w, e.rng
	kind := rng.IntN(3)
	run := []int{0, 1 + rng.IntN(4), 4 + rng.IntN(16)}[kind]
	if run >= left {
		return -1
	}
	book.put(w, 0)
	e.large()
	w.put(uint32([]int{0, 0b10, 0b110}[kind]), kind+1)
	switch kind {
	case 1:
		w.put(uint32(run-1), 2)
	case 2:
		w.put(uint32(run-4), log2(length-1)+1)
	}
	return run
}

// large writes a number of any of the sizes there are.
func (e *proWriter) large() {
	w, rng := &e.w, e.rng
	switch rng.IntN(12) {
	case 0:
		w.put(0b10, 2)
		w.put(uint32(rng.IntN(1<<10)), 16)
	case 1:
		w.put(0b110, 3)
		w.put(uint32(rng.IntN(1<<10)), 24)
	case 2:
		w.put(0b111, 3)
		w.put(uint32(rng.IntN(1<<10)), 31)
	default:
		w.put(0, 1)
		w.put(uint32(rng.IntN(1<<8)), 8)
	}
}

// vector writes the sizes of four coefficients and returns them.
func (e *proWriter) vector() [4]int {
	w, rng := &e.w, e.rng
	var v [4]int
	for i := range v {
		if chance(rng, e.density) {
			v[i] = 1 + rng.IntN(1+rng.IntN(3))
			if chance(rng, 5) {
				v[i] = rng.IntN(150)
			}
		}
	}
	symbol := v[0]<<12 | v[1]<<8 | v[2]<<4 | v[3]
	if max(v[0], v[1], v[2], v[3]) < 16 && e.quads.has(symbol+1) {
		e.quads.put(w, symbol+1)
		return v
	}
	e.quads.put(w, 0)
	for i := 0; i < 4; i += 2 {
		e.pair(v[i], v[i+1])
	}
	return v
}

func (e *proWriter) pair(a, b int) {
	if symbol := a<<4 | b; max(a, b) < 16 && e.pairs.has(symbol+1) {
		e.pairs.put(&e.w, symbol+1)
		return
	}
	e.pairs.put(&e.w, 0)
	for _, v := range [2]int{a, b} {
		top := len(singleCodes) - 1
		e.singles.put(&e.w, min(v, top))
		if v >= top {
			e.w.put(0, 1)
			e.w.put(uint32(v-top), 8)
		}
	}
}
