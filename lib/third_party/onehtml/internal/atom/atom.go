// Package atom interns the element and attribute names the parser compares
// against, so that hot paths compare integers rather than strings.
package atom

//go:generate go run gen/main.go

// Atom identifies an interned name. The zero Atom is no name.
type Atom uint32

// The names are looked up in an open-addressing table keyed by an FNV-1a hash
// of the bytes: no allocation, no string conversion, and a miss usually costs
// one probe. The table is twice the next power of two above Count, so probe
// sequences stay short.
const tableSize = 1024

var table = func() (t [tableSize]Atom) {
	for i := 1; i < Count; i++ {
		h := hashString(names[i]) & (tableSize - 1)
		for t[h] != 0 {
			h = (h + 1) & (tableSize - 1)
		}
		t[h] = Atom(i)
	}
	return
}()

func hashString(s string) uint32 {
	h := uint32(2166136261)
	for i := 0; i < len(s); i++ {
		h = (h ^ uint32(s[i])) * 16777619
	}
	return h
}

func hashBytes(s []byte) uint32 {
	h := uint32(2166136261)
	for _, c := range s {
		h = (h ^ uint32(c)) * 16777619
	}
	return h
}

// Lookup returns the static atom for name, or zero if it has none. Matching
// is exact: callers fold ASCII case first where the standard asks for it.
func Lookup(name []byte) Atom {
	for h := hashBytes(name) & (tableSize - 1); ; h = (h + 1) & (tableSize - 1) {
		a := table[h]
		if a == 0 {
			return 0
		}
		if names[a] == string(name) {
			return a
		}
	}
}

// LookupString is Lookup for a string.
func LookupString(name string) Atom {
	for h := hashString(name) & (tableSize - 1); ; h = (h + 1) & (tableSize - 1) {
		a := table[h]
		if a == 0 {
			return 0
		}
		if names[a] == name {
			return a
		}
	}
}

// String returns the name of a static atom, and "" for any other value.
func (a Atom) String() string {
	if a < Count {
		return names[a]
	}
	return ""
}
