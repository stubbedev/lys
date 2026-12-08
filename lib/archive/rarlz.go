package archive

import (
	"bufio"
	"fmt"
	"io"
)

// What RAR 2.9 and RAR 5 decode alike: canonical Huffman codes read
// most significant bit first, and a window an LZ77 decoder writes, its
// output written once the filters over its ranges have run.
const (
	rarMaxCodeBits = 15
	rarQuickBits   = 10
	rarMaxFilters  = 8192
	rarChunk       = 256 << 10
)

// rarHuff is a canonical Huffman code: the symbols in code order, how
// many codes each length has and the first code of each, and a table
// of the codes rarQuickBits long or shorter.
type rarHuff struct {
	count [rarMaxCodeBits + 1]uint32
	first [rarMaxCodeBits + 1]uint32
	offs  [rarMaxCodeBits + 1]uint32
	syms  []uint16
	quick [1 << rarQuickBits]uint32
}

func (h *rarHuff) build(lengths []byte) error {
	h.count = [rarMaxCodeBits + 1]uint32{}
	for _, l := range lengths {
		h.count[l&0xf]++
	}
	h.count[0] = 0
	code, left := uint32(0), 1
	var offs uint32
	for l := 1; l <= rarMaxCodeBits; l++ {
		code = (code + h.count[l-1]) << 1
		h.first[l], h.offs[l] = code, offs
		offs += h.count[l]
		left = left<<1 - int(h.count[l])
		if left < 0 {
			return fmt.Errorf("%w: an over-subscribed RAR code", ErrCorrupt)
		}
	}
	h.syms = make([]uint16, offs)
	next := h.offs
	for s, l := range lengths {
		if l&0xf != 0 {
			h.syms[next[l&0xf]] = uint16(s)
			next[l&0xf]++
		}
	}
	h.quick = [1 << rarQuickBits]uint32{}
	for l := 1; l <= rarQuickBits; l++ {
		for i := range h.count[l] {
			c := (h.first[l] + i) << (rarQuickBits - l)
			v := (uint32(h.syms[h.offs[l]+i])+1)<<4 | uint32(l)
			for k := range uint32(1) << (rarQuickBits - l) {
				h.quick[c+k] = v
			}
		}
	}
	return nil
}

// decode reads one symbol.
func (h *rarHuff) decode(b *rarBits) (uint16, error) {
	v := b.peek(rarMaxCodeBits)
	if q := h.quick[v>>(rarMaxCodeBits-rarQuickBits)]; q != 0 {
		b.skip(uint(q & 0xf))
		return uint16(q>>4) - 1, nil //nolint:gosec // a symbol
	}
	for l := rarQuickBits + 1; l <= rarMaxCodeBits; l++ {
		code := v >> (rarMaxCodeBits - l)
		if code >= h.first[l] && code-h.first[l] < h.count[l] {
			b.skip(uint(l))
			return h.syms[h.offs[l]+code-h.first[l]], nil
		}
	}
	return 0, fmt.Errorf("%w: a RAR code past its table", ErrCorrupt)
}

// rarBits reads bits most significant first, zeros past the end of
// the input, counting how many were taken and how many bytes it read.
type rarBits struct {
	in   io.ByteReader
	buf  uint64
	n    uint
	pos  uint64
	read int
	end  bool
	over uint
}

func (b *rarBits) fill() {
	for b.n <= 56 {
		c, err := b.in.ReadByte()
		if err != nil {
			b.end = true
			b.over += 8
			c = 0
		} else {
			b.read++
		}
		b.buf |= uint64(c) << (56 - b.n)
		b.n += 8
	}
}

// peek is the next n bits, at most 32.
func (b *rarBits) peek(n uint) uint32 {
	if b.n < n {
		b.fill()
	}
	return uint32(b.buf >> (64 - n)) //nolint:gosec // n is at most 32
}

func (b *rarBits) skip(n uint) {
	if b.n < n {
		b.fill()
	}
	b.buf <<= n
	b.n -= n
	b.pos += uint64(n)
}

func (b *rarBits) take(n uint) uint32 {
	if n == 0 {
		return 0
	}
	v := b.peek(n)
	b.skip(n)
	return v
}

// overrun reports whether more bits were taken than the input held.
func (b *rarBits) overrun() bool { return b.end && b.over > b.n }

// remaining reports how many bytes of the input are read and not yet
// taken, reading the input a buffer's worth on when it can.
func (b *rarBits) remaining() int {
	if b.n <= 56 {
		b.fill()
	}
	return b.read - int((b.pos+7)/8) //nolint:gosec // what was read bounds it
}

func newRarBits(r io.Reader) rarBits {
	br, ok := r.(io.ByteReader)
	if !ok {
		br = bufio.NewReader(r)
	}
	return rarBits{in: br}
}

// lzFilter is a filter to run over the output's range from start,
// length bytes long, counted from the stream's start, apply filtering
// the range given its offset in its file.
type lzFilter struct {
	start  uint64
	length uint32
	apply  func(data []byte, offset uint32) []byte
}

// lzWindow is an LZ77 decoder's window of the dictionary's size and
// room past it for what is decoded but not yet written: pos bytes
// decoded since the stream started, written of them written, the file
// being decoded from fileFrom to fileEnd, and the filters waiting for
// their ranges.
type lzWindow struct {
	win      []byte
	dict     uint64
	pos      uint64
	written  uint64
	fileFrom uint64
	fileEnd  uint64
	filters  []lzFilter
	filtered []byte
	out      []byte
	finished bool
	err      error
}

func newLZWindow(dict, slack uint64) lzWindow {
	return lzWindow{dict: dict, win: make([]byte, dict+slack)}
}

// startFile starts a file of size bytes, its filters reset.
func (w *lzWindow) startFile(size uint64) {
	w.fileFrom, w.fileEnd = w.pos, w.pos+size
	w.written = w.pos
	w.filters = w.filters[:0]
	w.finished, w.out, w.err = false, nil, nil
}

// read reads what symbol, decoding a symbol at a time, makes of the
// file.
func (w *lzWindow) read(p []byte, symbol func() error) (int, error) {
	for len(w.out) == 0 {
		if w.err != nil {
			return 0, w.err
		}
		if w.written == w.fileEnd {
			return 0, io.EOF
		}
		w.err = w.step(symbol)
	}
	n := copy(p, w.out)
	w.out = w.out[n:]
	return n, nil
}

// step decodes a chunk, and the whole range of a filter starting in
// it, then makes ready what can be written.
func (w *lzWindow) step(symbol func() error) error {
	target := w.written + rarChunk
	if len(w.filters) > 0 && w.filters[0].start < target {
		target = max(target, w.filters[0].start+uint64(w.filters[0].length))
	}
	for !w.finished && w.pos < target && w.pos < w.fileEnd {
		if err := symbol(); err != nil {
			return err
		}
	}
	if w.pos > w.fileEnd {
		return fmt.Errorf("%w: RAR data past the file's end", ErrCorrupt)
	}
	w.ready()
	if len(w.out) == 0 && (w.finished || w.pos == w.fileEnd) {
		if w.written < w.fileEnd {
			return fmt.Errorf("%w: RAR data ending after %d of %d bytes", ErrCorrupt, w.written-w.fileFrom, w.fileEnd-w.fileFrom)
		}
		return io.EOF
	}
	return nil
}

// ready puts in out what can be written: up to the first filter's
// range, or that range filtered once it is decoded whole, by every
// filter over just that range in turn.
func (w *lzWindow) ready() {
	limit := w.pos
	if len(w.filters) > 0 {
		f := w.filters[0]
		if w.written == f.start && w.pos >= f.start+uint64(f.length) {
			w.filtered = w.window(f.start, uint64(f.length), w.filtered[:0])
			offset := uint32(f.start - w.fileFrom) //nolint:gosec // positions wrap at 32 bits as the filters' do
			out := f.apply(w.filtered, offset)
			w.filters = w.filters[1:]
			for len(w.filters) > 0 && w.filters[0].start == f.start && w.filters[0].length == f.length {
				out = w.filters[0].apply(out, offset)
				w.filters = w.filters[1:]
			}
			w.out = out
			w.written += uint64(f.length)
			return
		}
		limit = min(limit, f.start)
	}
	if limit <= w.written {
		return
	}
	w.out = w.window(w.written, limit-w.written, w.out[:0])
	w.written = limit
}

// addFilter keeps f for its range, after those waiting.
func (w *lzWindow) addFilter(f lzFilter) error {
	switch {
	case len(w.filters) >= rarMaxFilters:
		return fmt.Errorf("%w: more than %d RAR filters waiting", ErrCorrupt, rarMaxFilters)
	case f.start < w.written:
		return fmt.Errorf("%w: a RAR filter over what was written", ErrCorrupt)
	case len(w.filters) > 0:
		last := w.filters[len(w.filters)-1]
		same := f.start == last.start && f.length == last.length
		if !same && f.start < last.start+uint64(last.length) {
			return fmt.Errorf("%w: RAR filters overlapping", ErrCorrupt)
		}
	}
	w.filters = append(w.filters, f)
	return nil
}

// window appends to dst the n bytes decoded from the stream position
// at.
func (w *lzWindow) window(at, n uint64, dst []byte) []byte {
	size := uint64(len(w.win))
	for n > 0 {
		i := at % size
		k := min(n, size-i)
		dst = append(dst, w.win[i:i+k]...)
		at, n = at+k, n-k
	}
	return dst
}

func (w *lzWindow) put(c byte) {
	w.win[w.pos%uint64(len(w.win))] = c
	w.pos++
}

// copy repeats length bytes from dist back.
func (w *lzWindow) copy(length uint32, dist uint64) error {
	if dist > w.pos || dist > w.dict || dist == 0 {
		return fmt.Errorf("%w: a RAR match %d back after %d bytes", ErrCorrupt, dist, w.pos)
	}
	size := uint64(len(w.win))
	for range length {
		w.win[w.pos%size] = w.win[(w.pos-dist)%size]
		w.pos++
	}
	return nil
}
