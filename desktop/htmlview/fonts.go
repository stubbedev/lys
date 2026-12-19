package htmlview

import (
	"fmt"
	"log"
	"sync"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/third_party/onerender"
	"github.com/stubbedev/lys/ui/fontfiles"
)

// FontFiles hands out installed font files: by family, the face for a
// character no other font has, and the family a CSS generic keyword
// resolves to on the system. fontfiles.Installed is the desktop's.
type FontFiles interface {
	Family(name string) ([][]byte, error)
	Fallback(r rune) ([]byte, error)
	Generic(keyword string) (string, error)
}

// Families are the desktop's own families, which the generic keywords
// a document names resolve to: what the desktop's text and code are set
// in.
type Families struct{ Sans, Mono string }

// DesktopFonts reads the installed fonts, resolving the generic
// families to those the desktop config general gives names, logging
// to l the files it could not read.
func DesktopFonts(general func() config.GeneralConfig, l *log.Logger) *Fonts {
	return NewFonts(fontfiles.Installed{}, func() Families { return FamiliesOf(general()) }, l)
}

// FamiliesOf is the families the desktop config names.
func FamiliesOf(g config.GeneralConfig) Families {
	return Families{Sans: g.FontSans, Mono: g.FontMono}
}

const (
	sansSerif = "sans-serif"
	serif     = "serif"
	monospace = "monospace"
)

var generics = []string{sansSerif, serif, monospace}

var keywords = []struct{ keyword, generic string }{
	{sansSerif, sansSerif},
	{serif, serif},
	{monospace, monospace},
	{"system-ui", sansSerif},
	{"ui-sans-serif", sansSerif},
	{"ui-serif", serif},
	{"ui-monospace", monospace},
}

// Fonts reads each font file a document asks for once and keeps it for
// every document after: onerender parses the bytes into a font set of
// each page's own, since a set a page adds faces to cannot be shared by
// pages in use at once.
type Fonts struct {
	files   FontFiles
	desktop func() Families
	log     *log.Logger

	mu        sync.Mutex
	families  map[string][][]byte
	fallbacks map[rune][]byte
	serif     string
}

// NewFonts reads fonts from files, resolving sans-serif and monospace to
// the families desktop names when each document is prepared, and logging
// to l the files it could not read. desktop is called on any goroutine.
func NewFonts(files FontFiles, desktop func() Families, l *log.Logger) *Fonts {
	return &Fonts{files: files, desktop: desktop, log: l, families: map[string][][]byte{}, fallbacks: map[rune][]byte{}}
}

// genericFamilies is the family each generic keyword resolves to: the
// desktop's sans and mono families, and the system's serif, which the
// desktop does not name.
func (f *Fonts) genericFamilies() (map[string]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.serif == "" {
		family, err := f.files.Generic(serif)
		if err != nil {
			return nil, fmt.Errorf("htmlview: the %s family: %w", serif, err)
		}
		f.serif = family
	}
	d := f.desktop()
	return map[string]string{sansSerif: d.Sans, serif: f.serif, monospace: d.Mono}, nil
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
