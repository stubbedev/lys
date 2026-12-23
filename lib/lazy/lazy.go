// Package lazy holds package-level tables that are built when they are
// first read. The compiler lays such a variable out in the binary, so
// importing a package that has them runs nothing, which
// testbuild.RequireNoInit checks and a call of sync.OnceValue is not.
package lazy

import (
	"regexp"
	"sync"
)

// Value is what Make returns, made once, when Get is first called. Any
// goroutine may call Get.
type Value[T any] struct {
	Make func() T

	once sync.Once
	made T
}

// Get is the value.
func (v *Value[T]) Get() T {
	v.once.Do(func() { v.made = v.Make() })
	return v.made
}

// Regexp is a pattern compiled when it is first matched.
type Regexp struct {
	Pattern string

	once     sync.Once
	compiled *regexp.Regexp
}

// Get is the compiled pattern; one that does not compile panics.
func (r *Regexp) Get() *regexp.Regexp {
	r.once.Do(func() { r.compiled = regexp.MustCompile(r.Pattern) })
	return r.compiled
}
