package fontfiles

import (
	"errors"
	"fmt"
	"sync"

	"github.com/stubbedev/lys/lib/assetfile"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/third_party/typesetting/font"
	"github.com/stubbedev/lys/lib/third_party/typesetting/fontscan"
	"github.com/stubbedev/lys/ui/internal/sysfont"
	"github.com/stubbedev/lys/ui/internal/uifont"
)

// UnsharedFonts builds the UI and generic faces for a helper process that shares nothing with the shell.
func UnsharedFonts() ([]*render.Typeface, error) {
	geist, err := EmbeddedSans()
	if err != nil {
		return nil, err
	}
	mono, err := EmbeddedMono()
	if err != nil {
		return nil, err
	}
	out := []*render.Typeface{geist, geist.Weighted(700), mono}
	seen := map[string]bool{
		font.NormalizeFamily(uifont.Family):     true,
		font.NormalizeFamily(uifont.MonoFamily): true,
	}
	for _, generic := range []struct {
		name    string
		resolve func() (*render.Typeface, error)
	}{
		{fontscan.SansSerif, sysfont.Sans},
		{fontscan.Serif, sysfont.Serif},
		{fontscan.Monospace, sysfont.Monospace},
	} {
		shared, err := generic.resolve()
		if err != nil {
			return nil, fmt.Errorf("app: resolve the %s face: %w", generic.name, err)
		}
		family := shared.Describe().Family
		key := font.NormalizeFamily(family)
		if seen[key] {
			continue
		}
		seen[key] = true
		loc, err := sysfont.RegularFace(family)
		if err != nil {
			return nil, fmt.Errorf("app: locate %s, the %s face: %w", family, generic.name, err)
		}
		tf, err := unsharedFonts.installed(loc)
		if err != nil {
			return nil, fmt.Errorf("app: load %s, the %s face: %w", family, generic.name, err)
		}
		out = append(out, tf.Weighted(int(font.WeightNormal)))
	}
	return out, nil
}

// EmbeddedSans is the face of the UI that is embedded, in every weight.
func EmbeddedSans() (*render.Typeface, error) {
	return unsharedFonts.embedded(uifont.Family, uifont.Sans)
}

// EmbeddedMono is the fixed-width face that is embedded.
func EmbeddedMono() (*render.Typeface, error) {
	return unsharedFonts.embedded(uifont.MonoFamily, uifont.Mono)
}

var unsharedFonts = fontFiles{parsed: map[fontscan.Location]*font.Font{}}

type fontFiles struct {
	mu     sync.Mutex
	parsed map[fontscan.Location]*font.Font
}

func (f *fontFiles) embedded(family string, data []byte) (*render.Typeface, error) {
	return f.typeface(fontscan.Location{File: "embedded:" + family}, func() ([]byte, func() error, error) {
		return data, func() error { return nil }, nil
	})
}

func (f *fontFiles) installed(loc fontscan.Location) (*render.Typeface, error) {
	return f.typeface(loc, func() ([]byte, func() error, error) {
		m, err := assetfile.Map(loc.File, sysfont.FileLimit)
		if err != nil {
			return nil, nil, err
		}
		return m.Bytes(), m.Close, nil
	})
}

func (f *fontFiles) typeface(loc fontscan.Location, load func() (data []byte, release func() error, err error)) (*render.Typeface, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	ft, ok := f.parsed[loc]
	if !ok {
		data, release, err := load()
		if err != nil {
			return nil, err
		}
		if ft, err = render.ParseFont(data, int(loc.Index)); err != nil {
			return nil, errors.Join(fmt.Errorf("app: %s: %w", loc.File, err), release())
		}
		f.parsed[loc] = ft
	}
	return render.NewTypeface(font.NewFace(ft))
}
