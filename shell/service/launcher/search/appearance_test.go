package search

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
)

// fakeAppearance is the config's [styling] and its themes, recording the
// writes.
type fakeAppearance struct {
	mu      sync.Mutex
	styling config.StylingConfig
	themes  []config.ThemeEntry
	refuse  error
	writes  [][]config.Write
}

func (f *fakeAppearance) Styling() config.StylingConfig {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.styling
}

func (f *fakeAppearance) Themes() []config.ThemeEntry {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.themes)
}

func (f *fakeAppearance) Write(_ context.Context, w []config.Write) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.refuse != nil {
		return f.refuse
	}
	f.writes = append(f.writes, w)
	return nil
}

func newFakeAppearance() *fakeAppearance {
	themes := config.BuiltinThemes()[:2]
	st := config.DefaultsStyling()
	st.PaletteBaseTheme = themes[0].Name
	return &fakeAppearance{styling: st, themes: themes}
}

func TestAppearanceRowsMarkWhatIsChosen(t *testing.T) {
	f := newFakeAppearance()
	rows := loaded(t, NewAppearance(f))
	current := shelllocale.T("launcher-current")
	if r := entryTitled(t, rows, shelllocale.T("launcher-appearance-auto")); r.Hint != current {
		t.Errorf("auto %+v, want it marked", r)
	}
	if r := entryTitled(t, rows, shelllocale.T("launcher-appearance-dark")); r.Hint != "" {
		t.Errorf("dark %+v, want it unmarked", r)
	}
	first := shelllocale.T("launcher-theme", i18n.Str("theme", config.ThemeTitle(f.themes[0].Name)))
	if r := entryTitled(t, rows, first); r.Hint != current {
		t.Errorf("theme %+v, want it marked", r)
	}
	accents := 0
	for _, r := range rows {
		if _, ok := r.Data.(appearanceAccent); ok {
			accents++
		}
	}
	if accents != len(accentKeys) {
		t.Errorf("%d accents, want %d", accents, len(accentKeys))
	}
}

func TestChoosingWritesAsSettingsWrites(t *testing.T) {
	f := newFakeAppearance()
	a := NewAppearance(f)
	rows := loaded(t, a)
	closes(t, a.Actions(entryTitled(t, rows, shelllocale.T("launcher-appearance-dark")))[0].Run(context.Background()))
	second := f.themes[1]
	closes(t, a.Actions(entryTitled(t, rows, shelllocale.T("launcher-theme", i18n.Str("theme", config.ThemeTitle(second.Name)))))[0].Run(context.Background()))
	blue := shelllocale.T("launcher-accent", i18n.Str("color", shelllocale.T("launcher-accent-blue")))
	closes(t, a.Actions(entryTitled(t, rows, blue))[0].Run(context.Background()))
	want := [][]config.Write{
		{{Path: config.AppearancePath, Value: string(config.AppearanceDark)}},
		config.ThemeWrites(second),
		{{Path: config.PalettePath("primary"), Value: f.styling.Palette.Blue.String()}},
	}
	if !slices.EqualFunc(f.writes, want, slices.Equal) {
		t.Errorf("writes %v, want %v", f.writes, want)
	}
}

func TestThemesAndAccentsOnlyWhileTheLysShellPaletteThemes(t *testing.T) {
	f := newFakeAppearance()
	f.styling.ColorExtractor.ThemeProvider = config.ThemeProviderMatugen
	rows := loaded(t, NewAppearance(f))
	if len(rows) != len(appearanceModes) {
		t.Errorf("rows %+v, want the appearances alone", rows)
	}
}

func TestAThemeOrAccentGoneSinceItWasListedSaysSo(t *testing.T) {
	f := newFakeAppearance()
	a := NewAppearance(f)
	rows := loaded(t, a)
	second := f.themes[1]
	theme := entryTitled(t, rows, shelllocale.T("launcher-theme", i18n.Str("theme", config.ThemeTitle(second.Name))))
	accent := entryTitled(t, rows, shelllocale.T("launcher-accent", i18n.Str("color", shelllocale.T("launcher-accent-red"))))
	f.themes = f.themes[:1]
	f.styling.ColorExtractor.ThemeProvider = config.ThemeProviderPywal
	if out, ok := a.Actions(theme)[0].Run(context.Background()).(Failed); !ok || !errors.Is(out.Err, errThemeGone) ||
		out.Summary != shelllocale.T("launcher-theme-gone", i18n.Str("theme", config.ThemeTitle(second.Name))) {
		t.Errorf("a theme gone: %+v", out)
	}
	if out, ok := a.Actions(accent)[0].Run(context.Background()).(Failed); !ok || !errors.Is(out.Err, errAccentGone) || out.Summary != shelllocale.T("launcher-accent-gone") {
		t.Errorf("an accent gone: %+v", out)
	}
	if len(f.writes) != 0 {
		t.Errorf("wrote %v", f.writes)
	}
}

func TestARefusedWriteSaysSoAndStays(t *testing.T) {
	f := newFakeAppearance()
	f.refuse = errors.New("the config is read-only")
	a := NewAppearance(f)
	row := entryTitled(t, loaded(t, a), shelllocale.T("launcher-appearance-light"))
	if out, ok := a.Actions(row)[0].Run(context.Background()).(Failed); !ok || !errors.Is(out.Err, f.refuse) {
		t.Errorf("outcome %+v", out)
	}
}

func TestNoConfigOffersNoAppearance(t *testing.T) {
	a := NewAppearance(nil)
	if rows := loaded(t, a); rows != nil || a.Actions(Entry{Data: appearanceMode{mode: config.AppearanceDark}}) != nil {
		t.Errorf("rows %+v", rows)
	}
}
