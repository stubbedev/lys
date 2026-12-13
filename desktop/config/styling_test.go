package config

import (
	"reflect"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/render"

	"github.com/stubbedev/lys/desktop/tokens"
)

func TestLoadFileAppliesStylingSection(t *testing.T) {
	path := writeConfig(t, `
styling:
  scale: 1.5
  rounding: lg
  appearance: dark
  palette_base_theme: nord
  theme-provider: matugen
  matugen-contrast: 3
  palette:
    bg: "#000000"
    fg-muted: "#abc"
    blue: "#11223344"
`)
	cfg, err := LoadFile(path)
	if err != nil {
		t.Fatalf("LoadFile: %v", err)
	}
	want := DefaultsStyling()
	want.Scale, want.Rounding, want.Appearance, want.PaletteBaseTheme = 1.5, RoundingLg, AppearanceDark, "nord"
	want.ColorExtractor.ThemeProvider = ThemeProviderMatugen
	want.ColorExtractor.MatugenContrast = 1 // clamped, with a warning
	want.Palette.Bg, want.Palette.FgMuted, want.Palette.Blue = mustHex("#000000"), mustHex("#abc"), mustHex("#11223344")
	if !reflect.DeepEqual(cfg.Styling, want) {
		t.Errorf("styling =\n%+v\nwant\n%+v", cfg.Styling, want)
	}
}

// Each bad styling value is a diagnostic for its own key; that key
// keeps its default.
func TestStylingBadValuesAreFieldDiagnostics(t *testing.T) {
	for _, tc := range []struct{ body, path string }{
		{"styling:\n  rounding: xl", "styling.rounding"},
		{"styling:\n  appearance: sepia", "styling.appearance"},
		{"styling:\n  scale: big", "styling.scale"},
		{"styling:\n  theme-provider: base16", "styling.theme-provider"},
		{"styling:\n  palette:\n    bg: \"141420\"", "styling.palette.bg"},
		{"styling:\n  palette:\n    primary: \"#12345\"", "styling.palette.primary"},
		{"styling:\n  palette:\n    red: red", "styling.palette.red"},
	} {
		cfg, err := LoadFile(writeConfig(t, tc.body+"\n"))
		if err == nil || !strings.Contains(err.Error(), tc.path) {
			t.Errorf("%q: diagnostics %v, want one for %s", tc.body, err, tc.path)
			continue
		}
		if !reflect.DeepEqual(cfg.Styling, DefaultsStyling()) {
			t.Errorf("%q: the bad key did not keep its default: %+v", tc.body, cfg.Styling)
		}
	}
}

func TestAppearanceForcesItsLightnessAndAutoKeepsTheProvidersOwn(t *testing.T) {
	for _, tc := range []struct {
		a              Appearance
		forced         tokens.Lightness
		ok             bool
		ownDark, ownLt tokens.Lightness
	}{
		{AppearanceAuto, tokens.Dark, false, tokens.Dark, tokens.Light},
		{AppearanceLight, tokens.Light, true, tokens.Light, tokens.Light},
		{AppearanceDark, tokens.Dark, true, tokens.Dark, tokens.Dark},
	} {
		if l, ok := tc.a.Forced(); l != tc.forced || ok != tc.ok {
			t.Errorf("%s: Forced = (%v, %v), want (%v, %v)", tc.a, l, ok, tc.forced, tc.ok)
		}
		if got := tc.a.Resolve(tokens.Dark); got != tc.ownDark {
			t.Errorf("%s: Resolve(tokens.Dark) = %v, want %v", tc.a, got, tc.ownDark)
		}
		if got := tc.a.Resolve(tokens.Light); got != tc.ownLt {
			t.Errorf("%s: Resolve(tokens.Light) = %v, want %v", tc.a, got, tc.ownLt)
		}
	}
	if tokens.LightIf(true) != tokens.Light || tokens.LightIf(false) != tokens.Dark {
		t.Error("tokens.LightIf does not read a light flag as its lightness")
	}
}

func TestActivePaletteSwapsToTheForcedVariant(t *testing.T) {
	mocha, _ := PaletteByName("catppuccin-mocha")
	latte, _ := PaletteByName("catppuccin-latte")
	configured := DefaultsStyling()
	configured.Palette.Bg = mustHex("#010203")
	base := configured.ActivePalette()
	if base.Bg != "#010203" {
		t.Fatalf("auto palette bg = %q, want the configured color", base.Bg)
	}
	for _, tc := range []struct {
		name       string
		appearance Appearance
		baseTheme  string
		want       Palette
	}{
		{"light forces the light sibling", AppearanceLight, "catppuccin-mocha", latte},
		{"light maps a dark sub-variant", AppearanceLight, "catppuccin-frappe", latte},
		{"dark forces the dark sibling", AppearanceDark, "catppuccin-latte", mocha},
		{"auto keeps the configured colors", AppearanceAuto, "catppuccin-mocha", base},
		{"already light keeps the configured colors", AppearanceLight, "catppuccin-latte", base},
		{"already dark keeps the configured colors", AppearanceDark, "catppuccin-frappe", base},
		{"a theme without a pair keeps them", AppearanceLight, "dracula", base},
		{"an unknown theme keeps them", AppearanceDark, "my-theme", base},
		{"no base theme keeps them", AppearanceLight, "", base},
	} {
		s := configured
		s.Appearance, s.PaletteBaseTheme = tc.appearance, tc.baseTheme
		if got := s.ActivePalette(); got != tc.want {
			t.Errorf("%s: palette = %+v, want %+v", tc.name, got, tc.want)
		}
		if s.PaletteBaseTheme != tc.baseTheme {
			t.Errorf("%s: ActivePalette changed the base theme", tc.name)
		}
	}
}

// Every icon weight the config takes is the renderer's weight of the
// same name, and the shell draws regular icons unless told otherwise.
func TestEveryIconWeightIsTheRenderersWeightOfItsName(t *testing.T) {
	for w, want := range map[IconWeight]render.StrokeWeight{IconWeightRegular: render.StrokeRegular, IconWeightBold: render.StrokeBold} {
		if got := w.StrokeWeight(); got != want || got.String() != string(w) {
			t.Errorf("%q draws at %v, want %v", w, got, want)
		}
	}
	if got := Defaults().Styling.IconWeight; got != IconWeightRegular {
		t.Errorf("the default icon weight is %q, want regular", got)
	}
}
