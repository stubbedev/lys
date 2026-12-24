package search

import (
	"context"
	"image"
	"image/color"
	"image/draw"
	"strconv"

	"github.com/stubbedev/lys/desktop/colorformat"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/shell/service/launcher"
)

// colorForm is a form a typed color is shown in, and its name.
type colorForm struct {
	format config.ColorFormat
	name   string
}

// colorForms are the forms a typed color is shown in, but the one typed.
var colorForms = []colorForm{
	{config.ColorFormatHex, "Hex"}, {config.ColorFormatRGB, "RGB"}, {config.ColorFormatHSL, "HSL"}, {config.ColorFormatOKLCH, "OKLCH"},
}

// swatchSide is the swatch's edge in pixels; the pane scales it.
const swatchSide = 96

// The WCAG 2.x contrast thresholds (SC 1.4.3 and 1.4.6): AAA for text,
// AA for text, and AA for large text.
const (
	contrastAAA     = 7
	contrastAA      = 4.5
	contrastAALarge = 3
)

// iconColor leads every color row.
var iconColor launcher.Icon = launcher.IconName(symbolic.Palette)

// ThemeBackground is the theme's background color, false when there is
// none to read.
type ThemeBackground func() (colorformat.RGB, bool)

// Colors answers a typed color, `#ff8800`, `rgb(255, 136, 0)` or
// `oklch(70% 0.18 50)`, with it in the other forms, its swatch in the
// pane, and its contrast against the theme's background. Text that
// starts as no color costs a few comparisons.
type Colors struct{ background ThemeBackground }

// NewColors reads the theme's background from background; nil shows no
// contrast.
func NewColors(background ThemeBackground) *Colors { return &Colors{background: background} }

// Spec implements Provider.
func (*Colors) Spec() Spec { return Spec{Section: SectionAnswer} }

// Answer implements Answerer.
func (c *Colors) Answer(query string) []Entry {
	parsed, ok := colorformat.Parse(query)
	if !ok {
		return nil
	}
	preview := c.preview(parsed)
	out := make([]Entry, 0, len(colorForms)-1)
	for _, f := range colorForms {
		if f.format == parsed.Form {
			continue
		}
		e := textAnswer("color:"+string(f.format), f.name, iconColor, parsed.Color.Format(f.format))
		e.Preview = preview
		out = append(out, e)
	}
	return out
}

// preview is the pane of a color: its swatch, whether sRGB holds it,
// and its contrast on the theme's background.
func (c *Colors) preview(p colorformat.Parsed) launcher.Preview {
	swatch := p.Color
	facts := []launcher.PreviewFact{{Label: shelllocale.T("launcher-color-hex"), Value: swatch.Hex()}}
	if !p.InGamut {
		facts = append(facts, launcher.PreviewFact{Label: shelllocale.T("launcher-color-gamut"), Value: shelllocale.T("launcher-color-clipped")})
	}
	if c.background != nil {
		if bg, ok := c.background(); ok {
			facts = append(facts, launcher.PreviewFact{Label: shelllocale.T("launcher-color-contrast"), Value: contrastText(swatch.Contrast(bg))})
		}
	}
	return launcher.Preview{
		Facts: facts,
		Image: func(context.Context) (image.Image, error) {
			img := image.NewRGBA(image.Rect(0, 0, swatchSide, swatchSide))
			draw.Draw(img, img.Bounds(), image.NewUniform(color.RGBA{R: swatch.R, G: swatch.G, B: swatch.B, A: 0xff}), image.Point{}, draw.Src)
			return img, nil
		},
	}
}

// contrastText is a contrast ratio and the WCAG level it meets.
func contrastText(ratio float64) string {
	level := "launcher-color-contrast-fails"
	switch {
	case ratio >= contrastAAA:
		level = "launcher-color-contrast-aaa"
	case ratio >= contrastAA:
		level = "launcher-color-contrast-aa"
	case ratio >= contrastAALarge:
		level = "launcher-color-contrast-aa-large"
	}
	return shelllocale.T(level, i18n.Str("ratio", strconv.FormatFloat(ratio, 'f', 2, 64)))
}

// Actions implements Provider.
func (*Colors) Actions(e Entry) []Action { return textActions(e) }
