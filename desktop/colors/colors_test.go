package colors

import (
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/render"
)

func TestMixInterpolatesPremultipliedChannels(t *testing.T) {
	black := render.RGB(0, 0, 0)
	white := render.RGB(0xff, 0xff, 0xff)
	if got := Mix(black, white, 50); got != render.RGB(0x80, 0x80, 0x80) {
		t.Errorf("Mix(black, white, 50) = %#08x, want mid gray", got)
	}
	if got := Mix(black, white, 0); got != white {
		t.Errorf("Mix(black, white, 0) = %#08x, want white", got)
	}
	if got := Mix(black, white, 100); got != black {
		t.Errorf("Mix(black, white, 100) = %#08x, want black", got)
	}
	// Mixing with transparent scales the premultiplied channels, which
	// is what makes color-mix(..., transparent) the opacity idiom.
	if got := Mix(white, transparent, 50); got>>24 != 0x80 {
		t.Errorf("Mix(white, transparent, 50) alpha = %#02x, want half", got>>24)
	}
	// Out-of-range percentages clamp instead of smearing.
	if got := Mix(black, white, 150); got != black {
		t.Errorf("Mix at 150 = %#08x, want clamped to black", got)
	}
}

func TestTokenTableFormulas(t *testing.T) {
	p := Default()
	for _, tc := range []struct {
		token config.CssToken
		want  render.Color
	}{
		// Pass-through tokens.
		{config.TokenBgBase, p.Bg},
		{config.TokenBgSurface, p.Surface},
		{config.TokenBgElevated, p.Elevated},
		{config.TokenFgDefault, p.Fg},
		{config.TokenFgMuted, p.FgMuted},
		{config.TokenAccent, p.Primary},
		// color-mix tokens, one per percentage the table mixes at.
		{config.TokenBgSurfaceElevated, Mix(p.Surface, p.Fg, 93)},
		{config.TokenBgOverlay, Mix(p.Elevated, p.Fg, 92)},
		{config.TokenBgHover, Mix(p.Elevated, p.Fg, 88)},
		{config.TokenBgActive, Mix(p.Elevated, p.Fg, 82)},
		{config.TokenBgSelected, Mix(p.Primary, transparent, 15)},
		{config.TokenFgSubtle, Mix(p.Fg, transparent, 50)},
		{config.TokenAccentHover, Mix(p.Primary, white, 80)},
		{config.TokenStatusErrorHover, Mix(p.Red, black, 85)},
		{config.TokenBorderSubtle, Mix(p.Fg, transparent, 12)},
		{config.TokenBorderDefault, Mix(p.Elevated, p.Fg, 90)},
		{config.TokenBorderStrong, Mix(p.Elevated, p.Fg, 82)},
	} {
		got, ok := p.Token(tc.token)
		if !ok {
			t.Errorf("Token(%q): not in the table", tc.token)
			continue
		}
		if got != tc.want {
			t.Errorf("Token(%q) = %#08x, want %#08x", tc.token, got, tc.want)
		}
	}
}

func TestTokenTableCoversEveryConfigToken(t *testing.T) {
	for _, token := range []config.CssToken{
		config.TokenBgBase, config.TokenBgSurface, config.TokenBgSurfaceElevated,
		config.TokenBgElevated, config.TokenBgOverlay, config.TokenBgHover,
		config.TokenBgActive, config.TokenBgSelected,
		config.TokenFgDefault, config.TokenFgMuted, config.TokenFgSubtle, config.TokenFgOnAccent,
		config.TokenAccent, config.TokenAccentSubtle, config.TokenAccentHover,
		config.TokenStatusError, config.TokenStatusWarning, config.TokenStatusSuccess,
		config.TokenStatusInfo, config.TokenStatusErrorSubtle, config.TokenStatusWarningSubtle,
		config.TokenStatusSuccessSubtle, config.TokenStatusInfoSubtle, config.TokenStatusErrorHover,
		config.TokenRed, config.TokenYellow, config.TokenGreen, config.TokenBlue,
		config.TokenBorderSubtle, config.TokenBorderDefault, config.TokenBorderStrong,
		config.TokenBorderAccent, config.TokenBorderError,
	} {
		if _, ok := Default().Token(token); !ok {
			t.Errorf("config token %q has no styling resolution", token)
		}
	}
}

func TestResolveVariants(t *testing.T) {
	p := Default()
	accent, _ := p.Token(config.TokenAccent)

	if got, ok := Resolve(config.ColorValue{Kind: config.ColorAuto}, p); !ok || got != accent {
		t.Errorf("Auto = %#08x, want the accent", got)
	}
	if got, ok := Resolve(config.ColorValue{Kind: config.ColorTransparent}, p); !ok || got != 0 {
		t.Errorf("Transparent = %#08x, want fully transparent", got)
	}
	got, ok := Resolve(config.ColorValue{Kind: config.ColorCustom, Hex: "#414868"}, p)
	if !ok {
		t.Fatal("Custom hex: not resolvable")
	}
	if got>>24 != 255 {
		t.Errorf("opaque hex kept alpha = %#02x, want 255", got>>24)
	}
	if got>>16&0xFF != 0x41 || got>>8&0xFF != 0x48 || got&0xFF != 0x68 {
		t.Errorf("Custom #414868 = %#08x, want the 414868 channels", got)
	}
	if _, ok := Resolve(config.ColorValue{Kind: config.ColorCustom, Hex: "#nothex"}, p); ok {
		t.Error("malformed hex: want unresolvable, got a color")
	}
	if _, ok := Resolve(config.ColorValue{Kind: config.ColorToken, Token: "not-a-token"}, p); ok {
		t.Error("unknown token: want unresolvable, got a color")
	}
}
