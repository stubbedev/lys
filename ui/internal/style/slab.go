package style

import "reflect"

// slabFirstBytes and slabMaxBytes bound a slab's chunks: the first
// holds about a kilobyte of values, each next one twice the last, up to
// 64 KiB, so a one-declaration inline style pays for no stylesheet's
// chunk and a stylesheet for few chunks.
const (
	slabFirstBytes = 1 << 10
	slabMaxBytes   = 64 << 10
)

// slab hands out the values and slices a parsed sheet outlives its parse
// with from shared chunks: one allocation per chunk instead of one per
// value. Every slice is capacity clipped, so no value grows over the
// next. The zero slab is ready to use.
type slab[T any] struct {
	chunk []T
	next  int
}

// room makes room for n more values in the current chunk.
func (s *slab[T]) room(n int) {
	if cap(s.chunk)-len(s.chunk) >= n {
		return
	}
	size := max(1, int(reflect.TypeFor[T]().Size()))
	s.next = min(max(2*s.next, slabFirstBytes/size, 1), max(slabMaxBytes/size, 1))
	s.chunk = make([]T, 0, max(s.next, n))
}

// clone copies src into the slab; an empty src is nil.
func (s *slab[T]) clone(src []T) []T {
	if len(src) == 0 {
		return nil
	}
	s.room(len(src))
	at := len(s.chunk)
	s.chunk = append(s.chunk, src...)
	return s.chunk[at:len(s.chunk):len(s.chunk)]
}

// new returns a zero value in the slab.
func (s *slab[T]) new() *T {
	s.room(1)
	s.chunk = s.chunk[:len(s.chunk)+1]
	return &s.chunk[len(s.chunk)-1]
}

// stack builds the lists a recursive parse nests, a selector's
// compounds while an :is() argument parses its own, on one scratch
// stack: a list starts at its mark, the lists nested in it push and
// drop above that, and take moves the finished list into the slab.
type stack[T any] struct {
	scratch []T
	kept    slab[T]
}

// mark is where the next list starts.
func (s *stack[T]) mark() int { return len(s.scratch) }

// push appends v to the list on top.
func (s *stack[T]) push(v T) { s.scratch = append(s.scratch, v) }

// top is the list from mark on, valid until the next push or drop.
func (s *stack[T]) top(mark int) []T { return s.scratch[mark:] }

// take moves the list from mark on into the slab.
func (s *stack[T]) take(mark int) []T {
	out := s.kept.clone(s.scratch[mark:])
	s.drop(mark)
	return out
}

// drop discards the list from mark on: what a failed parse pushed, or
// nothing once take ran.
func (s *stack[T]) drop(mark int) {
	clear(s.scratch[mark:])
	s.scratch = s.scratch[:mark]
}

// arena holds one parse's slabs and stacks, shared by the rule parser
// and every selector parser under it.
type arena struct {
	tokens    slab[token]
	blocks    slab[Block]
	subs      slab[varParses]
	values    slab[Values]
	decls     stack[decl]
	selectors stack[selector]
	compounds stack[compound]
	combs     stack[byte]
	classes   stack[string]
}
