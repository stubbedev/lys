package jxl

import "sync"

// table is a slice of constants the first get builds, for every
// goroutine that needs it.
type table[T any] struct {
	once  sync.Once
	elems []T
}

func (t *table[T]) get(build func() []T) []T {
	t.once.Do(func() { t.elems = build() })

	return t.elems
}

var kernelsOnce, encoderOnce sync.Once

// setupKernels picks the CPU's kernels and fills the constants they and
// the transforms read. Every decode of pixels and every encode calls it
// before anything else.
func setupKernels() {
	kernelsOnce.Do(func() {
		dctInit()
		dspInit()
	})
}

// setupEncoder is setupKernels and the tables only an encode reads.
func setupEncoder() {
	setupKernels()
	encoderOnce.Do(func() {
		srgb8Init()
		log2Init()
	})
}
