package main

import (
	"encoding/xml"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/render"
)

func TestTheRepositoryHoldsTheIcons(t *testing.T) {
	if err := each("../..", verify); err != nil {
		t.Fatal(err)
	}
}

func TestVerifyNamesAnIconThatDiffers(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lys.svg")
	if err := write(path, "<svg/>"); err != nil {
		t.Fatal(err)
	}
	if err := verify(path, "<svg></svg>"); err == nil || !strings.Contains(err.Error(), path) {
		t.Errorf("got %v, want an error that names %s", err, path)
	}
	if err := verify(filepath.Join(t.TempDir(), "gone.svg"), ""); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("got %v for an icon that is not there, want %v", err, os.ErrNotExist)
	}
}

func TestIconsAreCompleteDrawings(t *testing.T) {
	for _, i := range icons {
		svg := i.svg()
		if strings.ContainsAny(svg, "{}") {
			t.Errorf("%s holds a paint it does not name", i.name())
		}
		for dec := xml.NewDecoder(strings.NewReader(svg)); ; {
			if _, err := dec.Token(); errors.Is(err, io.EOF) {
				break
			} else if err != nil {
				t.Errorf("%s: %v", i.name(), err)
				break
			}
		}
		if _, err := render.LoadSVG([]byte(svg), 48, 48); err != nil {
			t.Errorf("%s does not draw: %v", i.name(), err)
		}
	}
}

// apart is how far the drawings of two icons are from each other at a size, from
// 0 for the same to 1 for black against white everywhere.
func apart(t *testing.T, a, b icon, size int) float64 {
	t.Helper()
	drawn := func(i icon) []byte {
		img, err := render.LoadSVG([]byte(i.svg()), size, size)
		if err != nil {
			t.Fatal(err)
		}
		return img.Image().Pix
	}
	x, y := drawn(a), drawn(b)
	sum := 0
	for i := range x {
		sum += max(int(x[i])-int(y[i]), int(y[i])-int(x[i]))
	}
	return float64(sum) / float64(255*len(x))
}

func TestIconsAreToldApartWhereTheyAreSmallest(t *testing.T) {
	const smallest, least = 16, 0.025
	for i, a := range icons {
		for _, b := range icons[i+1:] {
			if got := apart(t, a, b, smallest); got < least {
				t.Errorf("%s and %s are %.3f apart at %d pixels, want at least %.3f", a.name(), b.name(), got, smallest, least)
			}
		}
	}
}
