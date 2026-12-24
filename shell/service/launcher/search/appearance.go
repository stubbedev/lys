package search

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/shell/service/launcher"
)

// AppearanceSettings is the config's appearance, theme and accent, as
// lys-settings writes them.
type AppearanceSettings interface {
	// Styling is the [styling] section as the config holds it now.
	Styling() config.StylingConfig
	// Themes are the theme presets to choose from: the built-ins and the
	// config directory's themes.
	Themes() []config.ThemeEntry
	// Write writes each path's value, in order, and returns once they are
	// saved or one was refused.
	Write(ctx context.Context, writes []config.Write) error
}

// appearanceModes are the appearances offered, each with its title and
// icon.
var appearanceModes = []struct {
	mode  config.Appearance
	title string
	icon  string
}{
	{config.AppearanceLight, "launcher-appearance-light", symbolic.Sun},
	{config.AppearanceDark, "launcher-appearance-dark", symbolic.Moon},
	{config.AppearanceAuto, "launcher-appearance-auto", symbolic.SunMoon},
}

// accentKeys are the palette colors offered as the accent, each a
// [styling.palette] key.
var accentKeys = []string{"blue", "green", "yellow", "red"}

// Appearance offers light, dark and automatic appearance and, while the
// lys-shell palette themes the desktop, its theme presets and accent
// colors, from two typed letters, the current ones marked.
type Appearance struct{ settings AppearanceSettings }

// NewAppearance offers settings; nil offers nothing.
func NewAppearance(settings AppearanceSettings) *Appearance { return &Appearance{settings: settings} }

// Spec implements Provider.
func (*Appearance) Spec() Spec { return Spec{Section: SectionCommands, MinQuery: 2} }

// The rows' data.
type (
	appearanceMode   struct{ mode config.Appearance }
	appearanceTheme  struct{ name string }
	appearanceAccent struct {
		key, hex string
	}
)

// Load implements Loader.
func (a *Appearance) Load(_ context.Context, publish func([]Entry)) {
	if a.settings == nil {
		return
	}
	st := a.settings.Styling()
	current := shelllocale.T("launcher-current")
	marked := func(e Entry, now bool) Entry {
		if now {
			e.Hint = current
		}
		return e
	}
	entries := make([]Entry, 0, len(appearanceModes))
	for _, m := range appearanceModes {
		key := "appearance:" + string(m.mode)
		entries = append(entries, marked(Entry{
			ID: key, Learn: key, Title: shelllocale.T(m.title), Icon: launcher.IconName(m.icon),
			Keywords: "appearance theme mode light dark color scheme", Data: appearanceMode{mode: m.mode},
		}, st.Appearance == m.mode))
	}
	if st.ColorExtractor.ThemeProvider != config.ThemeProviderLysShell {
		publish(entries)
		return
	}
	for _, th := range a.settings.Themes() {
		key := "theme:" + th.Name
		entries = append(entries, marked(Entry{
			ID: key, Learn: key, Title: shelllocale.T("launcher-theme", i18n.Str("theme", config.ThemeTitle(th.Name))), Icon: launcher.IconName(symbolic.Palette),
			Keywords: "theme palette colors preset", Data: appearanceTheme{name: th.Name},
		}, st.PaletteBaseTheme == th.Name))
	}
	hexes := config.PaletteHexes(st.Palette.Colors())
	primary := st.Palette.Primary.String()
	for _, k := range accentKeys {
		hex := hexes[slices.Index(config.PaletteKeys[:], k)]
		key := "accent:" + k
		entries = append(entries, marked(Entry{
			ID: key, Learn: key, Title: shelllocale.T("launcher-accent", i18n.Str("color", shelllocale.T("launcher-accent-"+k))), Subtitle: hex,
			Icon: launcher.IconName(symbolic.Palette), Keywords: "accent color highlight primary", Data: appearanceAccent{key: k, hex: hex},
		}, strings.EqualFold(primary, hex)))
	}
	publish(entries)
}

// The errors of a theme or accent gone since it was listed.
var (
	errThemeGone  = errors.New("the theme is no longer available")
	errAccentGone = errors.New("the lys-shell palette no longer themes the desktop")
)

// Actions implements Provider: write the choice, a theme only while it
// is still offered and an accent only while the lys-shell palette still
// themes the desktop.
func (a *Appearance) Actions(e Entry) []Action {
	if a.settings == nil {
		return nil
	}
	var writes func() ([]config.Write, Outcome)
	switch d := e.Data.(type) {
	case appearanceMode:
		writes = always(config.Write{Path: config.AppearancePath, Value: string(d.mode)})
	case appearanceTheme:
		writes = func() ([]config.Write, Outcome) {
			themes := a.settings.Themes()
			at := slices.IndexFunc(themes, func(th config.ThemeEntry) bool { return th.Name == d.name })
			if at < 0 {
				return nil, Failed{Summary: shelllocale.T("launcher-theme-gone", i18n.Str("theme", config.ThemeTitle(d.name))), Err: errThemeGone}
			}
			return config.ThemeWrites(themes[at]), nil
		}
	case appearanceAccent:
		writes = func() ([]config.Write, Outcome) {
			if a.settings.Styling().ColorExtractor.ThemeProvider != config.ThemeProviderLysShell {
				return nil, Failed{Summary: shelllocale.T("launcher-accent-gone"), Err: errAccentGone}
			}
			return []config.Write{{Path: config.PalettePath("primary"), Value: d.hex}}, nil
		}
	default:
		return nil
	}
	return []Action{{Title: shelllocale.T("launcher-action-apply"), Icon: symbolic.Palette, Run: func(ctx context.Context) Outcome {
		w, refused := writes()
		if refused != nil {
			return refused
		}
		if err := a.settings.Write(ctx, w); err != nil {
			return failed(e.Title, err)
		}
		return Close{}
	}}}
}

// always is writes that nothing refuses.
func always(w ...config.Write) func() ([]config.Write, Outcome) {
	return func() ([]config.Write, Outcome) { return w, nil }
}
