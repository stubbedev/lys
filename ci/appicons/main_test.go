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
