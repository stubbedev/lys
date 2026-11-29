package decode

// refBuf is a reference counted buffer that goes back to its pool when the
// last holder lets go of it: dav1d's Dav1dRef over a Dav1dMemPool buffer.
type refBuf[T any] struct {
	data []T
	refs int
	pool *bufPool[T]
}

func (b *refBuf[T]) ref() *refBuf[T] {
	if b != nil {
		b.refs++
	}
	return b
}

func (b *refBuf[T]) unref() {
	if b == nil {
		return
	}
	b.refs--
	if b.refs == 0 && len(b.data) == b.pool.n && len(b.pool.free) < 16 {
		b.pool.free = append(b.pool.free, b)
	}
}

// bufPool recycles refBufs of one length.
type bufPool[T any] struct {
	free []*refBuf[T]
	n    int
}

func (p *bufPool[T]) get(n int, zero bool) *refBuf[T] {
	if n != p.n {
		p.free = p.free[:0]
		p.n = n
	}
	if k := len(p.free); k > 0 {
		b := p.free[k-1]
		p.free = p.free[:k-1]
		b.refs = 1
		if zero {
			clear(b.data)
		}
		return b
	}
	return &refBuf[T]{data: make([]T, n), refs: 1, pool: p}
}
