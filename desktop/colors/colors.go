// Package colors is the colors the desktop draws with: a palette, and the
// tokens that are mixed from it.
package colors

import (
	"fmt"
	"math"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/render"
)

// Palette is the runtime color palette — the --palette-* custom
// properties. Themes replace it wholesale.
type Palette struct {
	Bg, Surface, Elevated render.Color
	Fg, FgMuted           render.Color
	Primary               render.Color
	Red, Yellow           render.Color
	Green, Blue           render.Color
	// HighContrast derives the tokens for high contrast: muted and subtle
	// text and every border are the text color itself.
	HighContrast bool
}

// Default is the built-in catppuccin-mocha palette, the set the shell
// falls back to when a palette cannot be resolved.
func Default() *Palette {
	hex, ok := config.PaletteByName("catppuccin-mocha")
	if !ok {
		panic("colors: no built-in catppuccin-mocha theme")
	}
	p, err := PaletteFromHex(hex)
	if err != nil {
		panic("colors: built-in catppuccin-mocha: " + err.Error())
	}
	return p
}

const (
	transparent render.Color = 0
	white       render.Color = 0xffffffff
	black       render.Color = 0xff000000
)

// Mix interpolates two premultiplied colors: color-mix(in srgb, a
// pct%, b). CSS interpolates premultiplied channels, which is exactly
// what interpolating render.Color's bytes does — straight-alpha edge
// cases (mixing with transparent) come out right by construction.
func Mix(a, b render.Color, pct int) render.Color {
	if pct < 0 {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}
	w := float64(pct) / 100
	var out uint32
	for shift := uint(0); shift <= 24; shift += 8 {
		ca := float64((uint32(a) >> shift) & 0xFF)
		cb := float64((uint32(b) >> shift) & 0xFF)
		out |= uint32(math.Round(float64(ca*w)+float64(cb*(1-w)))) << shift
	}
	return render.Color(out)
}

// Token resolves one design token against the palette: the color-mix
// table, one entry per token; a token without a mix is a palette color
// passed through. It is the only definition of the tokens.
func (p *Palette) Token(t config.CssToken) (render.Color, bool) {
	if p.HighContrast {
		switch t {
		case config.TokenFgMuted, config.TokenFgSubtle, config.TokenBorderSubtle, config.TokenBorderDefault, config.TokenBorderStrong:
			return p.Fg, true
		}
	}
	switch t {
	case config.TokenBgBase:
		return p.Bg, true
	case config.TokenBgSurface:
		return p.Surface, true
	case config.TokenBgSurfaceElevated:
		return Mix(p.Surface, p.Fg, 93), true
	case config.TokenBgElevated:
		return p.Elevated, true
	case config.TokenBgOverlay:
		return Mix(p.Elevated, p.Fg, 92), true
	case config.TokenBgHover:
		return Mix(p.Elevated, p.Fg, 88), true
	case config.TokenBgActive:
		return Mix(p.Elevated, p.Fg, 82), true
	case config.TokenBgSelected:
		return Mix(p.Primary, transparent, 15), true

	case config.TokenFgDefault:
		return p.Fg, true
	case config.TokenFgMuted:
		return p.FgMuted, true
	case config.TokenFgSubtle:
		return Mix(p.Fg, transparent, 50), true
	case config.TokenFgOnAccent:
		return p.Surface, true

	case config.TokenAccent:
		return p.Primary, true
	case config.TokenAccentSubtle:
		return Mix(p.Primary, transparent, 15), true
	case config.TokenAccentHover:
		return Mix(p.Primary, white, 80), true

	case config.TokenStatusError:
		return p.Red, true
	case config.TokenStatusWarning:
		return p.Yellow, true
	case config.TokenStatusSuccess:
		return p.Green, true
	case config.TokenStatusInfo:
		return p.Blue, true
	case config.TokenStatusErrorSubtle:
		return Mix(p.Red, transparent, 15), true
	case config.TokenStatusWarningSubtle:
		return Mix(p.Yellow, transparent, 15), true
	case config.TokenStatusSuccessSubtle:
		return Mix(p.Green, transparent, 15), true
	case config.TokenStatusInfoSubtle:
		return Mix(p.Blue, transparent, 15), true
	case config.TokenStatusErrorHover:
		return Mix(p.Red, black, 85), true

	case config.TokenRed:
		return p.Red, true
	case config.TokenYellow:
		return p.Yellow, true
	case config.TokenGreen:
		return p.Green, true
	case config.TokenBlue:
		return p.Blue, true

	case config.TokenBorderSubtle:
		return Mix(p.Fg, transparent, 12), true
	case config.TokenBorderDefault:
		return Mix(p.Elevated, p.Fg, 90), true
	case config.TokenBorderStrong:
		return Mix(p.Elevated, p.Fg, 82), true
	case config.TokenBorderAccent:
		return p.Primary, true
	case config.TokenBorderError:
		return p.Red, true
	}
	return 0, false
}

// Resolve resolves a config ColorValue against the palette: Auto
// defers to the accent,
// transparent is fully transparent, custom hex parses, tokens go
// through the token table. An invalid hex or unknown token is a load-
// time error by construction; the bool return covers the custom hex
// that only fails at resolve time.
func Resolve(cv config.ColorValue, p *Palette) (render.Color, bool) {
	switch cv.Kind {
	case config.ColorAuto:
		return p.Primary, true
	case config.ColorTransparent:
		return transparent, true
	case config.ColorCustom:
		return render.ParseHex(cv.Hex)
	case config.ColorToken:
		return p.Token(cv.Token)
	}
	return 0, false
}

// PaletteFromHex converts a resolved hex palette to the render-color
// Palette the Go painters consume. A provider can hand back any string,
// so an unparsable color is an error naming the slot.
func PaletteFromHex(p config.Palette) (*Palette, error) {
	out := &Palette{}
	for _, slot := range []struct {
		name string
		hex  string
		dst  *render.Color
	}{
		{"bg", p.Bg, &out.Bg},
		{"surface", p.Surface, &out.Surface},
		{"elevated", p.Elevated, &out.Elevated},
		{"fg", p.Fg, &out.Fg},
		{"fg-muted", p.FgMuted, &out.FgMuted},
		{"primary", p.Primary, &out.Primary},
		{"red", p.Red, &out.Red},
		{"yellow", p.Yellow, &out.Yellow},
		{"green", p.Green, &out.Green},
		{"blue", p.Blue, &out.Blue},
	} {
		if _, err := config.ParseHexColor(slot.hex); err != nil {
			return nil, fmt.Errorf("colors: palette %s: %w", slot.name, err)
		}
		c, _ := render.ParseHex(slot.hex) // validated above
		*slot.dst = c
	}
	return out, nil
}
