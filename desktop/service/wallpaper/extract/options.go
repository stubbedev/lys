package extract

import (
	"fmt"

	"github.com/stubbedev/lys/desktop/config"
)

// Tool is the external program that extracts a palette from an image.
// None disables extraction.
type Tool uint8

// Extraction tools. Wallust is the default.
const (
	Wallust Tool = iota
	Matugen
	Pywal
	None
	// Material is lys-shell's own Material You extraction, which reads
	// the decoded wallpaper instead of running a program.
	Material
)

// String is the tool's lowercase name.
func (t Tool) String() string {
	switch t {
	case Wallust:
		return string(config.ThemeProviderWallust)
	case Matugen:
		return string(config.ThemeProviderMatugen)
	case Pywal:
		return string(config.ThemeProviderPywal)
	case None:
		return "none"
	case Material:
		return "material"
	}
	return fmt.Sprintf("Tool(%d)", uint8(t))
}

// The tool parameters are the [styling] schema enums themselves, so the
// config and the tool invocations share one type.
type (
	// MatugenScheme is the matugen color scheme.
	MatugenScheme = config.MatugenScheme
	// WallustPalette is the wallust palette mode.
	WallustPalette = config.WallustPalette
	// WallustBackend is the wallust sampling backend.
	WallustBackend = config.WallustBackend
	// WallustColorspace is the wallust color space.
	WallustColorspace = config.WallustColorspace
)

// ToolFor is the extractor a theme provider needs
// (build_extractor_config): the static lys-shell provider extracts nothing.
func ToolFor(p config.ThemeProvider) Tool {
	switch p {
	case config.ThemeProviderMatugen:
		return Matugen
	case config.ThemeProviderPywal:
		return Pywal
	case config.ThemeProviderWallust:
		return Wallust
	case config.ThemeProviderWallpaper:
		return Material
	}
	return None
}

// FromConfig is the extraction config the [styling] keys describe.
func FromConfig(c config.ColorExtractorConfig) Config {
	return Config{
		Tool:                 ToolFor(c.ThemeProvider),
		MatugenScheme:        c.MatugenScheme,
		MatugenContrast:      float64(c.MatugenContrast),
		MatugenSourceColor:   c.MatugenSourceColor,
		MatugenLight:         c.MatugenLight,
		WallustPalette:       c.WallustPalette,
		WallustSaturation:    uint8(c.WallustSaturation),
		WallustCheckContrast: c.WallustCheckContrast,
		WallustBackend:       c.WallustBackend,
		WallustColorspace:    c.WallustColorspace,
		WallustApplyGlobally: c.WallustApplyGlobally,
		PywalSaturation:      float64(c.PywalSaturation),
		PywalContrast:        float64(c.PywalContrast),
		PywalLight:           c.PywalLight,
		PywalApplyGlobally:   c.PywalApplyGlobally,
	}
}
