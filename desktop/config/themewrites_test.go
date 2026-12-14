package config

import (
	"slices"
	"testing"
)

func TestChoosingAThemeWritesItsNameAndEveryColor(t *testing.T) {
	th := ThemeEntry{Name: "dracula", Palette: palette("#282a36", "#343746", "#44475a", "#f8f8f2", "#6272a4", "#bd93f9", "#ff5555", "#f1fa8c", "#50fa7b", "#8be9fd")}
	want := []Write{
		{"styling.palette_base_theme", "dracula"},
		{"styling.palette.bg", "#282a36"},
		{"styling.palette.surface", "#343746"},
		{"styling.palette.elevated", "#44475a"},
		{"styling.palette.fg", "#f8f8f2"},
		{"styling.palette.fg-muted", "#6272a4"},
		{"styling.palette.primary", "#bd93f9"},
		{"styling.palette.red", "#ff5555"},
		{"styling.palette.yellow", "#f1fa8c"},
		{"styling.palette.green", "#50fa7b"},
		{"styling.palette.blue", "#8be9fd"},
	}
	if got := ThemeWrites(th); !slices.Equal(got, want) {
		t.Errorf("writes %v, want %v", got, want)
	}
}

func TestEveryThemeWritePathIsAKeyOfTheConfig(t *testing.T) {
	svc := Load(t.TempDir(), DiscardDiagnostics)
	t.Cleanup(svc.Close)
	themes := BuiltinThemes()
	dracula := themes[slices.IndexFunc(themes, func(th ThemeEntry) bool { return th.Name == "dracula" })]
	for _, w := range ThemeWrites(dracula) {
		if err := svc.SetByPath(w.Path, w.Value); err != nil {
			t.Errorf("%s: %v", w.Path, err)
		}
	}
	if got := svc.Config().Styling; got.PaletteBaseTheme != dracula.Name || got.Palette.Primary.String() != dracula.Palette.Primary {
		t.Errorf("styling after the writes: %s, primary %s", got.PaletteBaseTheme, got.Palette.Primary)
	}
	if err := svc.SetByPath(AppearancePath, string(AppearanceDark)); err != nil || svc.Config().Styling.Appearance != AppearanceDark {
		t.Errorf("appearance: %v, %v", err, svc.Config().Styling.Appearance)
	}
	if err := svc.SetByPath(PalettePath("nope"), "#000000"); err == nil {
		t.Error("a palette key the config has not took a write")
	}
}

func TestAThemeTitleReadsItsFileNameAsWords(t *testing.T) {
	for name, want := range map[string]string{"rose-pine-moon": "Rose Pine Moon", "gruvbox_dark": "Gruvbox Dark", "nord": "Nord", "": ""} {
		if got := ThemeTitle(name); got != want {
			t.Errorf("ThemeTitle(%q) = %q, want %q", name, got, want)
		}
	}
}
