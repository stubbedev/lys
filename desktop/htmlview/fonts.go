package htmlview

import (
	"context"
	"fmt"
	"log"
	"sync"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/third_party/onerender"
	"github.com/stubbedev/lys/lib/third_party/typesetting/font"
	"github.com/stubbedev/lys/lib/third_party/typesetting/fontscan"
	"github.com/stubbedev/lys/ui/fontfiles"
)

// FontFiles hands out installed faces: those of a family, the face for a
// grapheme cluster no other font draws whole, and the family a CSS generic
// keyword resolves to on the system. fontfiles.Installed is the desktop's.
type FontFiles interface {
	Family(name string) ([]fontfiles.Face, error)
	Fallback(cluster string) (fontfiles.Face, bool, error)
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

var keywords = []struct{ keyword, generic string }{
	{sansSerif, sansSerif},
	{serif, serif},
	{monospace, monospace},
	{"system-ui", sansSerif},
	{"ui-sans-serif", sansSerif},
	{"ui-serif", serif},
	{"ui-monospace", monospace},
}

// Fonts keeps each face a document was set in for every document after it:
// the file is opened and parsed for the first one that needs the face, not
// for those that only name its family. Each page has a font set of its own
// over them, since a set a page adds faces to cannot be shared by pages in
// use at once.
type Fonts struct {
	files   FontFiles
	desktop func() Families
	log     *log.Logger

	mu        sync.Mutex
	faces     map[fontscan.Location]*onerender.SystemFace
	families  map[string][]*onerender.SystemFace
	fallbacks map[string]*onerender.SystemFace
	serif     string
}

// NewFonts reads fonts from files, resolving sans-serif and monospace to
// the families desktop names when each document is prepared, and logging
// to l the files it could not read. desktop is called on any goroutine.
func NewFonts(files FontFiles, desktop func() Families, l *log.Logger) *Fonts {
	return &Fonts{
		files: files, desktop: desktop, log: l,
		faces:     map[fontscan.Location]*onerender.SystemFace{},
		families:  map[string][]*onerender.SystemFace{},
		fallbacks: map[string]*onerender.SystemFace{},
	}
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
func (f *Fonts) Family(name string) []*onerender.SystemFace {
	f.mu.Lock()
	defer f.mu.Unlock()
	if faces, ok := f.families[name]; ok {
		return faces
	}
	installed, err := f.files.Family(name)
	if err != nil {
		f.log.Printf("htmlview: font family %q: %v", name, err)
	}
	faces := make([]*onerender.SystemFace, len(installed))
	for i, face := range installed {
		faces[i] = f.shared(face)
	}
	f.families[name] = faces
	return faces
}

// Fallback implements onerender.SystemFonts.
func (f *Fonts) Fallback(cluster string) *onerender.SystemFace {
	f.mu.Lock()
	defer f.mu.Unlock()
	if face, ok := f.fallbacks[cluster]; ok {
		return face
	}
	installed, ok, err := f.files.Fallback(cluster)
	if err != nil {
		f.log.Printf("htmlview: a font for %+q: %v", cluster, err)
	}
	var face *onerender.SystemFace
	if ok {
		face = f.shared(installed)
	}
	f.fallbacks[cluster] = face
	return face
}

// shared is the one SystemFace of an installed face, whichever family or
// cluster it was found by. Caller holds f.mu.
func (f *Fonts) shared(face fontfiles.Face) *onerender.SystemFace {
	loc := face.Location()
	if sf, ok := f.faces[loc]; ok {
		return sf
	}
	aspect := face.Aspect()
	style := onerender.FontStyleNormal
	if aspect.Style == font.StyleItalic {
		style = onerender.FontStyleItalic
	}
	sf := &onerender.SystemFace{
		Weight: float64(aspect.Weight), Style: style, Stretch: 100 * float64(aspect.Stretch),
		Index:  int(loc.Index),
		Open:   face.Data,
		Failed: func(err error) { f.log.Printf("htmlview: font %s: %v", loc.File, err) },
	}
	f.faces[loc] = sf
	return sf
}

// set is a page's own font set, with the generic keywords naming the
// families they resolve to and every family found through f.
func (f *Fonts) set() (*onerender.Fonts, error) {
	families, err := f.genericFamilies()
	if err != nil {
		return nil, err
	}
	set := onerender.NewFonts()
	for _, k := range keywords {
		set.SetGeneric(k.keyword, families[k.generic])
	}
	set.SetSystemFonts(f)
	return set, nil
}

// Warm lays out a document nobody sees with host's fonts, so the first one
// shown finds the faces of the generic families open and parsed. It belongs
// off the loop.
func Warm(ctx context.Context, host Host) error {
	d, err := Prepare(ctx, Source{HTML: []byte(`<p>a<b>a</b></p><pre>a</pre>`)}, host, Viewport{Width: 1, DPR: 1})
	if err != nil {
		return err
	}
	return d.Close()
}
