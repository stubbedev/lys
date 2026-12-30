package styling

import (
	"github.com/stubbedev/lys/desktop/colors"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
)

// highContrastDark is the dark counterpart of lys-ui's high-contrast
// theme: white on black, a yellow accent, and status colors that keep
// WCAG AA against every surface the tokens derive.
var highContrastDark = config.Palette{
	Bg: "#000000", Surface: "#000000", Elevated: "#000000",
	Fg: "#ffffff", FgMuted: "#ffffff", Primary: "#ffd60a",
	Red: "#ff8a80", Yellow: "#ffe066", Green: "#69f0ae", Blue: "#8ab4ff",
}

// HighContrastPalette is the shell's high-contrast palette: lys-ui's
// HighContrastTheme for light, its inverse for dark.
func HighContrastPalette(lightness tokens.Lightness) config.Palette {
	if lightness == tokens.Dark {
		return highContrastDark
	}
	t := widget.HighContrastTheme()
	hex := render.FormatHex
	return config.Palette{
		Bg: hex(t.Bg), Surface: hex(t.Surface), Elevated: hex(t.Surface),
		Fg: hex(t.Text), FgMuted: hex(t.TextMuted), Primary: hex(t.Accent),
		Red: "#b00020", Yellow: "#6b4e00", Green: "#00632c", Blue: hex(t.Accent),
	}
}

// ShellPalette is the palette the shell draws with, in hex and as render
// colors: the provider's (ResolvePalette over the active palette), or
// with high contrast on the high-contrast palette in the provider's
// lightness (or the forced appearance). A provider failure keeps the
// configured palette and an unparsable palette the compiled Default;
// either failure is returned for the caller to log, and the palette is
// always usable.
func ShellPalette(s config.StylingConfig) (config.Palette, *colors.Palette, error) {
	hex, resolveErr := ResolvePalette(s.ActivePalette(), s)
	if s.HighContrast {
		hex = HighContrastPalette(s.Appearance.Resolve(lightnessOf(hex.Bg)))
	}
	p, err := colors.PaletteFromHex(hex)
	if err != nil {
		return hex, colors.Default(), err
	}
	p.HighContrast = s.HighContrast
	return hex, p, resolveErr
}

// lightnessOf is Light for a background bright enough for dark text; an
// unparsable one counts as dark.
func lightnessOf(bg string) tokens.Lightness {
	c, ok := render.ParseHex(bg)
	if !ok {
		return tokens.Dark
	}
	luma := float64(0.2126*float64(c.R())) + float64(0.7152*float64(c.G())) + float64(0.0722*float64(c.B()))
	return tokens.LightIf(luma > 127.5)
}
