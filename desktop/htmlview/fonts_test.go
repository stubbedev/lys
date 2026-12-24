package htmlview

import (
	"context"
	"log"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/htmlview/htmlviewtest"
	"github.com/stubbedev/lys/lib/logtest"
	"github.com/stubbedev/lys/ui/fontfiles"
)

// askedFiles hands out Geist for every family and notes which families
// and generic keywords it was asked for.
type askedFiles struct {
	mu       sync.Mutex
	families []string
	generics []string
}

func (a *askedFiles) Family(name string) ([]fontfiles.Face, error) {
	a.mu.Lock()
	a.families = append(a.families, name)
	a.mu.Unlock()
	return htmlviewtest.Geist{}.Family(htmlviewtest.Family)
}

func (a *askedFiles) Fallback(string) (fontfiles.Face, bool, error) {
	return fontfiles.Face{}, false, nil
}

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
		if !slices.Contains(files.families, strings.ToLower(want)) {
			t.Errorf("the fonts read %q, not the desktop's %q", files.families, want)
		}
	}
	if !slices.Equal(files.generics, []string{serif}) {
		t.Errorf("the system was asked for the generics %q, want only serif, which the desktop does not name", files.generics)
	}
	desktop = Families{Sans: "Changed Sans", Mono: "Changed Mono"}
	prep()
	for _, want := range []string{"Changed Sans", "Changed Mono"} {
		if !slices.Contains(files.families, strings.ToLower(want)) {
			t.Errorf("after the config changed the fonts read %q, not %q", files.families, want)
		}
	}
	if len(files.generics) != 1 {
		t.Errorf("the system's serif was looked up %d times, want once", len(files.generics))
	}
}

// opened counts the faces that are opened from here on.
func opened(f *Fonts, families ...string) *int {
	n := new(int)
	for _, name := range families {
		for _, sf := range f.Family(name) {
			open := sf.Open
			sf.Open = func() ([]byte, error) {
				*n++
				return open()
			}
		}
	}
	return n
}

func TestADocumentAfterTheWarmUpOpensNoFont(t *testing.T) {
	const page = `<p>text <b>bold</b></p><pre>code</pre>`
	for _, warm := range []bool{true, false} {
		host := testHost(t)
		if warm {
			if err := Warm(t.Context(), host); err != nil {
				t.Fatal(err)
			}
		}
		n := opened(host.Fonts, strings.ToLower(htmlviewtest.Family))
		d, err := Prepare(t.Context(), Source{HTML: []byte(page), Look: darkTheme}, host, Viewport{Width: 200, DPR: 1})
		if err != nil {
			t.Fatal(err)
		}
		if err := d.Close(); err != nil {
			t.Error(err)
		}
		if (*n == 0) != warm {
			t.Errorf("warmed %v, the document opened %d font files", warm, *n)
		}
	}
}

func TestTheFacesOfAFamilyAreSharedByEveryNameAndCluster(t *testing.T) {
	fonts := testHost(t).Fonts
	byName := fonts.Family(strings.ToLower(htmlviewtest.Family))
	if len(byName) != 1 {
		t.Fatalf("%d faces of the test family, want 1", len(byName))
	}
	if again := fonts.Family(htmlviewtest.Family); len(again) != 1 || again[0] != byName[0] {
		t.Error("the family under another spelling has faces of its own")
	}
	installed, err := htmlviewtest.Geist{}.Family(htmlviewtest.Family)
	if err != nil {
		t.Fatal(err)
	}
	fonts.files = found{installed[0]}
	for _, cluster := range []string{"ж", "я\u0306"} {
		if got := fonts.Fallback(cluster); got != byName[0] {
			t.Errorf("the face found for %s is not the one the family has", cluster)
		}
	}
}

// found hands out one face for every cluster.
type found struct{ face fontfiles.Face }

func (found) Family(string) ([]fontfiles.Face, error)         { return nil, nil }
func (f found) Fallback(string) (fontfiles.Face, bool, error) { return f.face, true, nil }
func (found) Generic(string) (string, error)                  { return "", nil }
