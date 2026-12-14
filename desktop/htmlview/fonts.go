package htmlview

import (
	"fmt"
	"log"
	"sync"

	"recursiveai.org/go/onerender"
)

// FontFiles hands out installed font files: by family, the face for a
// character no other font has, and the family each CSS generic keyword
// resolves to. fontfiles.Installed is the desktop's.
type FontFiles interface {
	Family(name string) ([][]byte, error)
	Fallback(r rune) ([]byte, error)
	Generic(keyword string) (string, error)
}

var generics = []string{"sans-serif", "serif", "monospace"}

var keywords = []struct{ keyword, generic string }{
	{"sans-serif", "sans-serif"},
	{"serif", "serif"},
	{"monospace", "monospace"},
	{"system-ui", "sans-serif"},
	{"ui-sans-serif", "sans-serif"},
	{"ui-serif", "serif"},
	{"ui-monospace", "monospace"},
}

// Fonts reads each font file a document asks for once and keeps it for
// every document after: onerender parses the bytes into a font set of
// each page's own, since a set a page adds faces to cannot be shared by
// pages in use at once.
type Fonts struct {
	files FontFiles
	log   *log.Logger

	mu        sync.Mutex
	families  map[string][][]byte
	fallbacks map[rune][]byte
	generic   map[string]string
}

// NewFonts reads fonts from files, logging to l the files it could not.
func NewFonts(files FontFiles, l *log.Logger) *Fonts {
	return &Fonts{files: files, log: l, families: map[string][][]byte{}, fallbacks: map[rune][]byte{}}
}

func (f *Fonts) genericFamilies() (map[string]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.generic != nil {
		return f.generic, nil
	}
	out := make(map[string]string, len(generics))
	for _, g := range generics {
		family, err := f.files.Generic(g)
		if err != nil {
			return nil, fmt.Errorf("htmlview: the %s family: %w", g, err)
		}
		out[g] = family
	}
	f.generic = out
	return out, nil
}

// Family implements onerender.SystemFonts.
func (f *Fonts) Family(name string) [][]byte {
	f.mu.Lock()
	defer f.mu.Unlock()
	if files, ok := f.families[name]; ok {
		return files
	}
	files, err := f.files.Family(name)
	if err != nil {
		f.log.Printf("htmlview: font family %q: %v", name, err)
	}
	f.families[name] = files
	return files
}

// Fallback implements onerender.SystemFonts.
func (f *Fonts) Fallback(r rune) []byte {
	f.mu.Lock()
	defer f.mu.Unlock()
	if file, ok := f.fallbacks[r]; ok {
		return file
	}
	file, err := f.files.Fallback(r)
	if err != nil {
		f.log.Printf("htmlview: a font for %U: %v", r, err)
	}
	f.fallbacks[r] = file
	return file
}

// set is a page's own font set: the generic families' faces registered
// and named for their keywords, every other family read through f.
func (f *Fonts) set() (*onerender.Fonts, error) {
	families, err := f.genericFamilies()
	if err != nil {
		return nil, err
	}
	set := onerender.NewFonts()
	added := map[string]bool{}
	for _, g := range generics {
		family := families[g]
		if added[family] {
			continue
		}
		for _, file := range f.Family(family) {
			if _, err := set.Add(file); err != nil {
				return nil, fmt.Errorf("htmlview: the %s family %q: %w", g, family, err)
			}
		}
		added[family] = true
	}
	for _, k := range keywords {
		set.SetGeneric(k.keyword, families[k.generic])
	}
	set.SetSystemFonts(f)
	return set, nil
}
