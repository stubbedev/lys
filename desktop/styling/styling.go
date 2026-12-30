// Package styling resolves lys-shell's design tokens to concrete colors.
// The palette is the
// runtime source of truth and every token is a color-mix derivation
// from it, defined once in colors.Palette.Token: TokensCSS hands the
// stylesheet the same colors lys-ui's theme and the painters use.
package styling

import (
	"math"
	"strconv"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/ui/widget"
)

// RemBase is the rem the stylesheet's base values multiply.
const RemBase = tokens.RemPx

// WidthStyle is the inline style that makes a widget exactly px wide,
// its border included: lys-ui's explicit width for content that fills
// whatever width it is offered (an Item, a progress bar), on a surface
// that would otherwise offer it the whole output.
func WidthStyle(px int) string {
	return "width: " + strconv.Itoa(px) + "px; box-sizing: border-box;"
}

// ToolkitRadiusPx is lys-ui's default corner radius, what the default
// rounding level resolves to.
func ToolkitRadiusPx() int { return widget.DarkTheme().Radius }

// RoundingRadiusPx resolves a rounding level to corner pixels: tokens'
// radius scale at RemBase times the scale, with full pinned at
// tokens.RadiusFullPx unscaled.
func RoundingRadiusPx(level config.RoundingLevel, scale float64) int {
	switch level {
	case config.RoundingFull:
		return tokens.RadiusFullPx
	case config.RoundingDefault:
		return int(math.Round(float64(ToolkitRadiusPx()) * scale))
	case config.RoundingSm:
		return int(math.Round(tokens.RadiusSM.Px(RemBase, scale)))
	case config.RoundingMd:
		return int(math.Round(tokens.RadiusMD.Px(RemBase, scale)))
	case config.RoundingLg:
		return int(math.Round(tokens.RadiusLG.Px(RemBase, scale)))
	default: // none, and anything invalid: sharp corners
		return 0
	}
}
