package htmlview

import (
	"context"
	"log"
	"maps"
	"slices"
	"strings"
	"sync"
	"testing"

	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/goregular"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/htmlview/htmlviewtest"
	"github.com/stubbedev/lys/lib/logtest"
	"github.com/stubbedev/lys/lib/render/fonttest"
	"github.com/stubbedev/lys/lib/third_party/onerender"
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

func (a *askedFiles) Class(string) (string, bool) { return "", false }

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
func (found) Class(string) (string, bool)                     { return "", false }
func (found) Generic(string) (string, error)                  { return "", nil }

// kinds is a system with one face for each of its families, in lower case, and
// lys's own knowledge of the others.
type kinds struct {
	fontfiles.Installed
	faces map[string]fontfiles.Face
}

func (k kinds) Family(name string) ([]fontfiles.Face, error) {
	if face, ok := k.faces[strings.ToLower(name)]; ok {
		return []fontfiles.Face{face}, nil
	}
	return nil, nil
}

// askedKinds is a kinds that notes the families it was asked for.
type askedKinds struct {
	kinds
	mu       sync.Mutex
	families []string
}

func (a *askedKinds) Family(name string) ([]fontfiles.Face, error) {
	a.mu.Lock()
	a.families = append(a.families, name)
	a.mu.Unlock()
	return a.kinds.Family(name)
}

func (k kinds) Fallback(string) (fontfiles.Face, bool, error) { return fontfiles.Face{}, false, nil }

func (k kinds) Generic(keyword string) (string, error) {
	return map[string]string{serif: "Quicksand", monospace: "Go Mono"}[keyword], nil
}

func TestTextOfAFamilyNotInstalledIsDrawnInTheDesktopsOfItsKind(t *testing.T) {
	const sans, serifs, mono, installed = "cantarell", "quicksand", "go mono", "installed"
	faces := map[string]fontfiles.Face{
		sans:      htmlviewtest.Face(t, fontFixture(t, "render", "testdata", "Cantarell-Regular.ttf")),
		serifs:    htmlviewtest.Face(t, fontFixture(t, "render", "testdata", "Quicksand-VF.ttf")),
		mono:      htmlviewtest.Face(t, gomono.TTF),
		installed: htmlviewtest.Face(t, goregular.TTF),
	}
	for _, tc := range []struct {
		list, want string
		also       string
	}{
		{list: "Helvetica", want: sans},
		{list: "'Helvetica Neue'", want: sans},
		{list: "Arial", want: sans},
		{list: "-apple-system", want: sans},
		{list: "BlinkMacSystemFont", want: sans},
		{list: "'Segoe UI'", want: sans},
		{list: "Roboto", want: sans},
		{list: "Calibri", want: sans},
		{list: "Aptos", want: sans},
		{list: "'No Such Family'", want: sans},
		{list: "Cambria", want: serifs},
		{list: "Georgia", want: serifs},
		{list: "'No Such Family',Georgia", want: serifs},
		{list: "Menlo", want: mono},
		{list: "Consolas", want: mono},
		{list: "Menlo,sans-serif", want: sans},
		{list: "monospace", want: mono},
		{list: "Helvetica,Georgia,Installed", want: installed},
		{list: "-apple-system,Installed", want: sans},
		{list: "'Segoe UI'", want: "segoe ui", also: "segoe ui"},
		{list: "Helvetica", want: "helvetica", also: "helvetica"},
	} {
		files := kinds{faces: maps.Clone(faces)}
		if tc.also != "" {
			files.faces[tc.also] = faces[installed]
		}
		host := testHost(t)
		host.Fonts = NewFonts(files, func() Families { return Families{Sans: "Cantarell", Mono: "Not Installed Mono"} }, log.New(&logtest.Log{}, "", 0))
		d, err := Prepare(context.Background(), Source{HTML: []byte(`<p style="font-family:` + tc.list + `">text`), Look: lightTheme}, host, Viewport{Width: 200, DPR: 1})
		if err != nil {
			t.Fatal(err)
		}
		if got := runFamilies(t, d); !slices.Equal(got, []string{tc.want}) {
			t.Errorf("%s with %q installed is drawn in %q, want %s", tc.list, tc.also, got, tc.want)
		}
	}
}

func TestCursiveAndFantasyAreDrawnInAFontOfTheirKindWhereThereIsOne(t *testing.T) {
	const sans, serifs, mono = "cantarell", "quicksand", "go mono"
	decorative := htmlviewtest.Face(t, goregular.TTF)
	for _, tc := range []struct{ list, installed, want string }{
		{list: "cursive", installed: cursive, want: cursive},
		{list: "fantasy", installed: fantasy, want: fantasy},
		{list: "'No Such Family',Cursive", installed: cursive, want: cursive},
		{list: "cursive", installed: fantasy, want: sans},
		{list: "fantasy", want: sans},
		{list: "cursive,serif", want: serifs},
		{list: "serif,cursive", installed: cursive, want: serifs},
	} {
		asked := &askedKinds{faces: map[string]fontfiles.Face{
			sans:   htmlviewtest.Face(t, fontFixture(t, "render", "testdata", "Cantarell-Regular.ttf")),
			serifs: htmlviewtest.Face(t, fontFixture(t, "render", "testdata", "Quicksand-VF.ttf")),
			mono:   htmlviewtest.Face(t, gomono.TTF),
		}}
		if tc.installed != "" {
			asked.faces[tc.installed] = decorative
		}
		host := testHost(t)
		host.Fonts = NewFonts(asked, func() Families { return Families{Sans: "Cantarell", Mono: "Go Mono"} }, log.New(&logtest.Log{}, "", 0))
		d, err := Prepare(t.Context(), Source{HTML: []byte(`<p style="font-family:` + tc.list + `">text`), Look: lightTheme}, host, Viewport{Width: 200, DPR: 1})
		if err != nil {
			t.Fatal(err)
		}
		if got := runFamilies(t, d); !slices.Equal(got, []string{tc.want}) {
			t.Errorf("%s with %q installed is drawn in %q, want %s", tc.list, tc.installed, got, tc.want)
		}
		for _, kind := range []string{cursive, fantasy} {
			if slices.Contains(asked.families, kind) && !strings.Contains(strings.ToLower(tc.list), kind) {
				t.Errorf("a page set in %s had the font of %s read", tc.list, kind)
			}
		}
	}
}

func recodedFixture(t *testing.T, name string, glyphs map[rune]rune) fontfiles.Face {
	t.Helper()
	data, err := fonttest.Recoded(fontFixture(t, "render", "testdata", name), glyphs)
	if err != nil {
		t.Fatal(err)
	}
	return htmlviewtest.Face(t, data)
}

func runFamilies(t *testing.T, d *Document) []string {
	t.Helper()
	if _, err := d.Tile(0); err != nil {
		t.Fatal(err)
	}
	var out []string
	for i := range d.list.Len() {
		if d.list.Item(i).Kind == onerender.ItemGlyphRun {
			out = append(out, strings.ToLower(d.list.RunOf(i).Face.Family))
		}
	}
	return out
}

func TestAFontDrawnInPlaceOfTheDesktopsOwnIsItsSans(t *testing.T) {
	files := kinds{faces: map[string]fontfiles.Face{
		"not installed": htmlviewtest.Face(t, goregular.TTF),
		"quicksand":     htmlviewtest.Face(t, fontFixture(t, "render", "testdata", "Quicksand-VF.ttf")),
		"go mono":       htmlviewtest.Face(t, gomono.TTF),
	}}
	host := testHost(t)
	host.Fonts = NewFonts(files, func() Families { return Families{Sans: "Not Installed", Mono: "Go Mono"} }, log.New(&logtest.Log{}, "", 0))
	d, err := Prepare(context.Background(), Source{HTML: []byte(`<p>text`), Look: lightTheme}, host, Viewport{Width: 200, DPR: 1})
	if err != nil {
		t.Fatal(err)
	}
	if got := runFamilies(t, d); !slices.Equal(got, []string{"not installed"}) {
		t.Errorf("text in a family another stands in for is drawn in %q, want the other", got)
	}
}

func TestALetterTheNamedFontLacksIsDrawnInTheDesktopsSans(t *testing.T) {
	const greek = "\u03b1"
	files := kinds{faces: map[string]fontfiles.Face{
		"cantarell": recodedFixture(t, "Cantarell-Regular.ttf", map[rune]rune{'\u03b1': 'a'}),
		"quicksand": recodedFixture(t, "Quicksand-VF.ttf", map[rune]rune{'\u03b1': 'a'}),
		"go mono":   htmlviewtest.Face(t, gomono.TTF),
		"named":     recodedFixture(t, "Cantarell-Regular.ttf", map[rune]rune{'b': 'b', 'c': 'c'}),
	}}
	host := testHost(t)
	host.Fonts = NewFonts(files, func() Families { return Families{Sans: "Quicksand", Mono: "Go Mono"} }, log.New(&logtest.Log{}, "", 0))
	d, err := Prepare(context.Background(), Source{HTML: []byte(`<p style="font-family:named">b` + greek + `c`), Look: lightTheme}, host, Viewport{Width: 200, DPR: 1})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := runFamilies(t, d), []string{"named", "quicksand", "named"}; !slices.Equal(got, want) {
		t.Errorf("the word is drawn in %q, want %q", got, want)
	}
}
