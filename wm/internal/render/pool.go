package render

import (
	"image"
	"slices"
)

const targetPoolBudget = 128 << 20

type pooledTarget[T any] struct {
	size  image.Point
	bytes int
	held  T
}

type TargetPool[T any] struct {
	free  []pooledTarget[T]
	bytes int
}

func (p *TargetPool[T]) Take(size image.Point) (T, bool) {
	for i, e := range slices.Backward(p.free) {
		if e.size == size {
			p.free = slices.Delete(p.free, i, i+1)
			p.bytes -= e.bytes
			return e.held, true
		}
	}
	var none T
	return none, false
}

func (p *TargetPool[T]) Put(size image.Point, bytesPerPixel int, held T, release func(T)) {
	bytes := size.X * size.Y * bytesPerPixel
	p.free = append(p.free, pooledTarget[T]{size: size, bytes: bytes, held: held})
	p.bytes += bytes
	n := 0
	for p.bytes > targetPoolBudget {
		p.bytes -= p.free[n].bytes
		release(p.free[n].held)
		n++
	}
	p.evict(n)
}

func (p *TargetPool[T]) Drain(release func(T)) {
	for _, e := range p.free {
		release(e.held)
	}
	p.evict(len(p.free))
	p.bytes = 0
}

func (p *TargetPool[T]) evict(n int) {
	clear(p.free[:n])
	p.free = slices.Delete(p.free, 0, n)
}
