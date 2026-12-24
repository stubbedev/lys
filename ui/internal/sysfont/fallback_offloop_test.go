package sysfont

import (
	"bytes"
	"context"
	"sync/atomic"
	"testing"

	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/goregular"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/render/fonttest"
	"github.com/stubbedev/lys/lib/third_party/typesetting/fontscan"
	"github.com/stubbedev/lys/lib/waittest"
)

func TestAFallbackReadsNoFontWhereItShapes(t *testing.T) {
	primary, err := render.LoadFont(goregular.TTF)
	if err != nil {
		t.Fatal(err)
	}
	han, err := fonttest.Recoded(gomono.TTF, map[rune]rune{'你': 'M'})
	if err != nil {
		t.Fatal(err)
	}
	var opened atomic.Int32
	release := make(chan struct{})
	s := testStore(func(context.Context) (*fontscan.FontMap, error) {
		<-release
		fm := fontscan.NewFontMap(quietLogger{})
		if err := fm.AddFont(bytes.NewReader(han), "test:gomono", "Go Mono"); err != nil {
			return nil, err
		}
		opened.Add(1)
		return fm, nil
	})
	heard := resolvedListener(make(chan struct{}, 1))
	ch := s.fallback(primary, heard)
	first := ch.Shape("a你", 14)
	if n := opened.Load(); n != 0 {
		t.Errorf("shaping an uncovered rune resolved %d faces on its goroutine, want 0", n)
	}
	if first.Runs() != 1 {
		t.Errorf("before the store answered: %d runs, want the primary alone", first.Runs())
	}
	close(release)
	waittest.ForSlow(t, heard, "the chain's owner to hear the store's answer")
	if s := ch.Shape("a你", 14); s.Runs() != 2 {
		t.Errorf("after the store answered: %d runs, want 2", s.Runs())
	}
}

// resolvedListener hears a chain's answers on its channel.
type resolvedListener chan struct{}

func (resolvedListener) FaceMissed()      {}
func (l resolvedListener) FacesResolved() { l <- struct{}{} }

func TestAStoreWithNoFaceForAClusterAnswersNone(t *testing.T) {
	s := fixtureStore(t, fixture(t, "Cantarell-Regular.ttf"))
	for _, tc := range []struct {
		cluster string
		found   bool
	}{{"a", true}, {"e\u0301", true}, {"\u4f60", false}} {
		tf, err := s.fallbackFace(fallbackFamilies, tc.cluster, regAspect)
		if (err == nil) != tc.found || (tf != nil) != tc.found {
			t.Errorf("%+q: face found %v (%v), want %v", tc.cluster, tf != nil, err, tc.found)
		}
	}
}
