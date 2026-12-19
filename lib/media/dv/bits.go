package dv

const wordBytes = 4

func bitsAt(src []byte, pos, end, n int) uint32 {
	if pos >= end {
		return 0
	}
	i := pos >> 3
	var v uint32
	for k := range wordBytes {
		v <<= 8
		if i+k < len(src) {
			v |= uint32(src[i+k])
		}
	}
	v = v << uint(pos&7) >> uint(32-n)
	if left := end - pos; left < n {
		v &^= 1<<uint(n-left) - 1
	}
	return v
}

type tail struct {
	bits uint32
	n    int
}

type bitReader struct {
	src      []byte
	pos, end int
	head     tail
}

func (r *bitReader) avail() int { return r.head.n + r.end - r.pos }

func (r *bitReader) peek() uint32 {
	n := maxCodeBits - r.head.n
	return r.head.bits<<uint(n) | bitsAt(r.src, r.pos, r.end, n)
}

func (r *bitReader) read(n int) uint32 {
	v := r.peek() >> uint(maxCodeBits-n)
	r.skip(n)
	return v
}

func (r *bitReader) skip(n int) {
	if n <= r.head.n {
		r.head.n -= n
		r.head.bits &= 1<<uint(r.head.n) - 1
		return
	}
	r.pos += n - r.head.n
	r.head = tail{}
}

func (r *bitReader) rest() tail {
	n := r.avail()
	return tail{bits: r.peek() >> uint(maxCodeBits-n), n: n}
}

type bitBuffer struct {
	b []byte
	n int
}

func (w *bitBuffer) reset() {
	clear(w.b[:min((w.n+7)>>3+wordBytes, len(w.b))])
	w.n = 0
}

func (w *bitBuffer) append(src []byte, pos, end int) {
	for pos < end {
		k := min(maxCodeBits, end-pos)
		v := bitsAt(src, pos, end, k) << uint(32-k) >> uint(w.n&7)
		i := w.n >> 3
		for j := range wordBytes {
			w.b[i+j] |= byte(v >> uint(24-8*j)) //nolint:gosec // one byte of the word
		}
		w.n += k
		pos += k
	}
}

func (w *bitBuffer) reader() bitReader { return bitReader{src: w.b, end: w.n} }
