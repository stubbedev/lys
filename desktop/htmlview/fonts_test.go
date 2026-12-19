package htmlview

import (
	"context"
	"log"
	"slices"
	"sync"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/htmlview/htmlviewtest"
	"github.com/stubbedev/lys/lib/logtest"
)

// askedFiles hands out Geist for every family and notes which families
// and generic keywords it was asked for.
type askedFiles struct {
	mu       sync.Mutex
	families []string
	generics []string
}

func (a *askedFiles) Family(name string) ([][]byte, error) {
	a.mu.Lock()
	a.families = append(a.families, name)
	a.mu.Unlock()
	return htmlviewtest.Geist{}.Family(htmlviewtest.Family)
}

func (a *askedFiles) Fallback(rune) ([]byte, error) { return nil, nil }

func (a *askedFiles) Generic(keyword string) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.generics = append(a.generics, keyword)
	return "System Serif", nil
}

func TestTheGenericFamiliesAreTheDesktopsAndFollowItsConfig(t *testing.T) {
	files := &askedFiles{}
	desktop := FamiliesOf(config.DefaultsGeneral())
	fonts := NewFonts(files, func() Families { return desktop }, log.New(&logtest.Log{}, "", 0))
	prep := func() {
		t.Helper()
		if _, err := Prepare(context.Background(), Source{HTML: []byte(`<p>x</p><pre>x</pre>`), Look: darkTheme}, Host{Fonts: fonts, Memory: testHost(t).Memory}, Viewport{Width: 200, DPR: 1}); err != nil {
			t.Fatal(err)
		}
	}
	prep()
	for _, want := range []string{config.DefaultsGeneral().FontSans, "JetBrains Mono", "System Serif"} {
		if !slices.Contains(files.families, want) {
			t.Errorf("the fonts read %q, not the desktop's %q", files.families, want)
		}
	}
	if !slices.Equal(files.generics, []string{serif}) {
		t.Errorf("the system was asked for the generics %q, want only serif, which the desktop does not name", files.generics)
	}
	desktop = Families{Sans: "Changed Sans", Mono: "Changed Mono"}
	prep()
	for _, want := range []string{"Changed Sans", "Changed Mono"} {
		if !slices.Contains(files.families, want) {
			t.Errorf("after the config changed the fonts read %q, not %q", files.families, want)
		}
	}
	if len(files.generics) != 1 {
		t.Errorf("the system's serif was looked up %d times, want once", len(files.generics))
	}
}
