package widget

import (
	"slices"

	"github.com/stubbedev/lys/lib/intern"
)

// classSet is one interned class list, in the order the classes were
// added: every widget carrying the same list holds the same pointer, so
// adding a class some widget's list already grew by allocates nothing,
// and equal lists compare by pointer. Nil is the empty list. A set is
// shared, so nothing writes through it.
type classSet struct {
	names []string
}

// classEdge is one step between interned lists: from with name
// appended.
type classEdge struct {
	from *classSet
	name string
}

var classSets intern.Cache[classEdge, classSet]

// list returns the classes, nil for none.
func (s *classSet) list() []string {
	if s == nil {
		return nil
	}
	return s.names
}

// has reports whether the list carries name.
func (s *classSet) has(name string) bool { return slices.Contains(s.list(), name) }

// with returns the interned list of s followed by name, which s must
// not carry.
func (s *classSet) with(name string) *classSet {
	return classSets.Get(classEdge{from: s, name: name}, buildClassSet)
}

func buildClassSet(e classEdge) *classSet {
	names := make([]string, len(e.from.list())+1)
	copy(names, e.from.list())
	names[len(names)-1] = e.name
	return &classSet{names: names}
}

// classSetOf interns names, which must be distinct and non-empty.
func classSetOf(names []string) *classSet {
	var s *classSet
	for _, name := range names {
		s = s.with(name)
	}
	return s
}
