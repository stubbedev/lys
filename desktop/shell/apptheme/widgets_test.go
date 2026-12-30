package apptheme

import (
	"testing"

	"github.com/stubbedev/lys/desktop/colors"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/styling/material"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// lys-ui's theme takes the palette's colors and the shell's derived
// roles, so its widgets and named colors match the stylesheet.
func TestWidgetThemeIsThePalette(t *testing.T) {
	cfg := config.Defaults()
	p := colors.Default()
	th := WidgetTheme(p, cfg)
	token := func(tok config.CssToken) widget.Color {
		c, _ := p.Token(tok)
		return c
	}
	for name, got := range map[string][2]widget.Color{
		"Bg":             {th.Bg, p.Bg},
		"Surface":        {th.Surface, p.Surface},
		"SurfaceHover":   {th.SurfaceHover, token(config.TokenBgHover)},
		"SurfacePressed": {th.SurfacePressed, token(config.TokenBgActive)},
		"Secondary":      {th.Secondary, token(config.TokenBgOverlay)},
		"Text":           {th.Text, p.Fg},
		"TextMuted":      {th.TextMuted, p.FgMuted},
		"Accent":         {th.Accent, p.Primary},
		"OnAccent":       {th.OnAccent, token(config.TokenFgOnAccent)},
		"Border":         {th.Border, token(config.TokenBorderDefault)},
		"Card":           {th.Card, p.Elevated},
		"Popover":        {th.Popover, p.Elevated},
		"Muted":          {th.Muted, token(config.TokenBgSurfaceElevated)},
		"Destructive":    {th.Destructive, p.Red},
		"Warning":        {th.Warning, p.Yellow},
		"Success":        {th.Success, p.Green},
	} {
		if got[0] != got[1] {
			t.Errorf("%s = %#08x, want the palette's %#08x", name, uint32(got[0]), uint32(got[1]))
		}
	}
	if want := widget.DarkTheme().Radius; th.Radius != want {
		t.Errorf("Radius = %d with the default rounding and scale, want lys-ui's %d", th.Radius, want)
	}
	cfg.Styling.Rounding = config.RoundingLg
	cfg.Styling.Scale = 2
	if got, want := WidgetTheme(p, cfg).Radius, styling.RoundingRadiusPx(config.RoundingLg, 2); got != want || got == widget.DarkTheme().Radius {
		t.Errorf("Radius = %d with rounding lg at scale 2, want the override %d", got, want)
	}
	if !th.Animations {
		t.Error("animations off with the config's on")
	}
}

// The theme is at styling.scale, the one place lys-ui's lengths take
// it: at scale 1 every layout length is lys-ui's own, at scale 2 twice
// it.
func TestWidgetThemeIsAtTheStylingScale(t *testing.T) {
	p := colors.Default()
	cfg := config.Defaults()
	base := widget.DarkTheme()
	for _, scale := range []config.ScaleFactor{1, 2} {
		cfg.Styling.Scale = scale
		th := WidgetTheme(p, cfg)
		k := int(scale)
		if th.ScaleFactor() != float64(scale) {
			t.Errorf("scale %v: the theme is at %v", scale, th.ScaleFactor())
		}
		if th.Spacing != k*base.Spacing || th.Padding != k*base.Padding || th.ShadowBlur != k*base.ShadowBlur || th.TextSize != float64(k)*base.TextSize {
			t.Errorf("scale %v: spacing %d, padding %d, blur %d, text %v; want %d times lys-ui's %d, %d, %d, %v", scale, th.Spacing, th.Padding, th.ShadowBlur, th.TextSize, k, base.Spacing, base.Padding, base.ShadowBlur, base.TextSize)
		}
		if th.Radius != styling.RoundingRadiusPx(cfg.Styling.Rounding, float64(scale)) {
			t.Errorf("scale %v: radius %d scaled again, want the rounding's %d", scale, th.Radius, styling.RoundingRadiusPx(cfg.Styling.Rounding, float64(scale)))
		}
	}
	cfg.Animations.Enabled = false
	if WidgetTheme(p, cfg).Animations {
		t.Error("animations on with the config's off")
	}
}

// The fields the palette does not set follow the background's
// polarity: a light palette takes lys-ui's light chart and shadow
// colors, a dark one the dark.
func TestWidgetThemeBaseFollowsTheBackground(t *testing.T) {
	cfg := config.Defaults()
	dark := colors.Default()
	if got := WidgetTheme(dark, cfg).ShadowColor; got != widget.DarkTheme().ShadowColor {
		t.Errorf("dark palette shadow %#08x, want the dark theme's", uint32(got))
	}
	light := *dark
	light.Bg = render.RGB(0xf5, 0xf5, 0xf5)
	if got := WidgetTheme(&light, cfg).ShadowColor; got != widget.LightTheme().ShadowColor {
		t.Errorf("light palette shadow %#08x, want the light theme's", uint32(got))
	}
}

// Building and reloading the theme install lys-ui's from the resolved
// palette: a config with another palette retints lys-ui's widgets too.
func TestThemeInstallsTheWidgetTheme(t *testing.T) {
	t.Cleanup(func() { widget.SetTheme(nil) })
	cfg := config.Defaults()
	th := New(cfg)
	if widget.Current().Bg != th.RenderPalette().Bg || widget.Current().Accent != th.RenderPalette().Primary {
		t.Fatal("building the theme left lys-ui's on another palette")
	}
	next := config.Defaults()
	red, err := config.ParseHexColor("#ff0000")
	if err != nil {
		t.Fatal(err)
	}
	next.Styling.Palette.Primary = red
	th.SetConfig(next)
	if widget.Current().Accent != render.RGB(0xff, 0, 0) {
		t.Errorf("a new palette left lys-ui's accent at %#08x", uint32(widget.Current().Accent))
	}
}

// The shell sheet leaves lys-ui's button variants their fills: a
// suggested or destructive action paints the palette's primary or
// error, a secondary one the control fill that sets it off the panel
// surface, over the plain buttons' transparent rest.
func TestShellSheetKeepsTheButtonVariantFills(t *testing.T) {
	t.Cleanup(func() { widget.SetTheme(nil) })
	theme := New(config.Defaults())
	p := theme.RenderPalette()
	errColor, ok := p.Token(config.TokenStatusError)
	if !ok {
		t.Fatal("the palette has no status-error")
	}
	overlay, ok := p.Token(config.TokenBgOverlay)
	if !ok || overlay == p.Surface {
		t.Fatal("the palette's control fill is missing or the panel surface")
	}
	button := func(class string) *widget.Button {
		b := widget.NewButton(widget.NewSpacer(40, 40), 0, 0)
		b.AddClass(class)
		return b
	}
	plain, suggested, destructive, secondary := button("plain"), button(css.SuggestedAction), button(css.DestructiveAction), button(css.Secondary)
	root := widget.NewBox(widget.Column, 0, 0)
	for _, b := range []*widget.Button{plain, suggested, destructive, secondary} {
		root.Append(b, false)
	}
	theme.Attach(root)
	const w, h = 200, 300
	widget.SizeWithin(root, widget.Size{W: w, H: h})
	root.Arrange(render.Rect{W: w, H: h})
	data := make([]byte, render.Stride(w)*h)
	root.Paint(render.NewScaled(data, render.Stride(w), w, h, render.DeviceScale{Num: 1, Denom: 1}))
	center := func(b *widget.Button) (widget.Color, byte) {
		r := b.Bounds()
		i := (r.Y+r.H/2)*render.Stride(w) + (r.X+r.W/2)*4
		return render.RGB(data[i+2], data[i+1], data[i]), data[i+3]
	}
	if _, alpha := center(plain); alpha != 0 {
		t.Errorf("a plain button paints alpha %d at rest, want transparent", alpha)
	}
	if got, _ := center(suggested); got != p.Primary {
		t.Errorf("a suggested action paints %#08x, want the primary %#08x", uint32(got), uint32(p.Primary))
	}
	if got, alpha := center(destructive); !nearPremultiplied(got, alpha, errColor, destructiveAlpha) {
		t.Errorf("a destructive action paints %#08x at alpha %d, want status-error %#08x at lys-ui's dark %d", uint32(got), alpha, uint32(errColor), destructiveAlpha)
	}
	if got, _ := center(secondary); got != overlay {
		t.Errorf("a secondary button paints %#08x, want the control fill %#08x", uint32(got), uint32(overlay))
	}
}

// destructiveAlpha is lys-ui's dark-theme destructive fill, 60% of the
// destructive color.
const destructiveAlpha = 153

// nearPremultiplied reports whether a pixel painted over transparency
// (premultiplied rgb, alpha) is c at alpha a, within rounding.
func nearPremultiplied(rgb widget.Color, alpha byte, c widget.Color, a byte) bool {
	near := func(x, y int) bool { return x-y <= 1 && y-x <= 1 }
	scale := func(v uint8) int { return (int(v)*int(a) + 127) / 255 }
	return near(int(alpha), int(a)) &&
		near(int(rgb.R()), scale(c.R())) && near(int(rgb.G()), scale(c.G())) && near(int(rgb.B()), scale(c.B()))
}

// The box of a check shows on every built-in theme, checked or not.
func TestChecksStandOutInEveryTheme(t *testing.T) {
	t.Cleanup(func() { widget.SetTheme(nil) })
	cfg := config.Defaults()
	argb := func(c widget.Color) material.ARGB { return material.RGB(c.R(), c.G(), c.B()) }
	for _, theme := range config.BuiltinThemes() {
		p, err := colors.PaletteFromHex(theme.Palette)
		if err != nil {
			t.Fatal(err)
		}
		widget.SetTheme(WidgetTheme(p, cfg))
		elevated, _ := p.Token(config.TokenBgSurfaceElevated)
		for _, on := range []bool{false, true} {
			const side = 40
			c := widget.NewCheckButton(on)
			widget.SizeWithin(c, widget.Size{W: side, H: side})
			c.Arrange(render.Rect{W: side, H: side})
			data := make([]byte, render.Stride(side)*side)
			c.Paint(render.New(data, render.Stride(side), side, side))
			var outline widget.Color
			for x := range side {
				if at := render.ColorFromBytes(data[side/2*render.Stride(side)+x*4:]); at.A() == 0xFF {
					outline = at
					break
				}
			}
			for _, ground := range []widget.Color{p.Bg, p.Surface, p.Elevated, elevated} {
				if got := material.ContrastRatio(argb(outline), argb(ground)); got < 3 {
					t.Errorf("%s, checked %v: the box stands out from %s at %.2f", theme.Name, on, render.FormatHex(ground), got)
				}
			}
		}
	}
}

// Code and a tool's output stand in columns under the shell sheet, whose
// windows are in a proportional face.
func TestShellSheetSetsCodeInTheMonoFace(t *testing.T) {
	widget.SetFaceResolver(FontResolver)
	t.Cleanup(func() {
		widget.SetTheme(nil)
		widget.SetFaceResolver(nil)
	})
	theme := New(config.Defaults())
	sans, ok := FontResolver("sans-serif", 0)
	if !ok {
		t.Fatal("no face to set text in")
	}
	code := widget.NewCodeLines(widget.TextFace{Font: sans, Px: 14}, widget.NewCodeText("iiiiiiiiii\nWWWWWWWWWW", nil))
	root := widget.NewBox(widget.Column, 0, 0)
	root.Append(code, false)
	theme.Attach(root)
	widget.SizeWithin(root, widget.Size{W: 400, H: 300})
	root.Arrange(render.Rect{W: 400, H: 300})
	at := code.Bounds()
	narrow := code.RuneAt(widget.Point{X: at.X + 40, Y: at.Y + 1})
	wide := code.RuneAt(widget.Point{X: at.X + 40, Y: at.Y + at.H - 1}) - len("iiiiiiiiii\n")
	if narrow != wide || narrow == 0 {
		t.Errorf("40px into the lines stand %d narrow letters and %d wide ones, want as many", narrow, wide)
	}
}

// The fill of a chosen row is all that tells it apart in the usual look; high
// contrast rings it too, in every list.
func TestAChosenRowIsRingedInHighContrastAlone(t *testing.T) {
	t.Cleanup(func() {
		widget.SetTheme(nil)
		widget.SetMediaContrast(false)
	})
	const w, h = 200, 60
	for _, contrast := range []bool{false, true} {
		for _, look := range []config.Appearance{config.AppearanceDark, config.AppearanceLight} {
			cfg := config.Defaults()
			cfg.Styling.HighContrast, cfg.Styling.Appearance = contrast, look
			theme := New(cfg)
			list := widget.NewListBox()
			list.Append(widget.NewSpacer(w, h/2))
			list.Append(widget.NewSpacer(w, h/2))
			list.Select(0)
			root := widget.NewBox(widget.Column, 0, 0)
			root.Append(list, false)
			theme.Attach(root)
			widget.ArrangeOwn(root, render.Rect{W: w, H: h})
			data := make([]byte, render.Stride(w)*h)
			root.Paint(render.New(data, render.Stride(w), w, h))
			ringed := func(row int) bool {
				b := list.RowAt(row).Bounds()
				at := func(x int) widget.Color {
					return render.ColorFromBytes(data[(b.Y+b.H/2)*render.Stride(w)+x*4:])
				}
				edge, inside := at(b.X+1), at(b.X+b.W/2)
				argb := func(c widget.Color) material.ARGB { return material.RGB(c.R(), c.G(), c.B()) }
				return material.ContrastRatio(argb(edge), argb(inside)) >= 3
			}
			if chosen, other := ringed(0), ringed(1); chosen != contrast || other {
				t.Errorf("high contrast %t, %v: the chosen row is ringed %t, another %t", contrast, look, chosen, other)
			}
		}
	}
}
