package config

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// The [styling] paths a choice of appearance, theme or accent writes.
const (
	AppearancePath       = "styling.appearance"
	PaletteBaseThemePath = "styling.palette_base_theme"
)

// PaletteKeys are the [styling.palette] keys a theme sets, in the
// palette's order.
var PaletteKeys = [...]string{"bg", "surface", "elevated", "fg", "fg-muted", "primary", "red", "yellow", "green", "blue"}

// PalettePath is the path of the [styling.palette] key key.
func PalettePath(key string) string { return "styling.palette." + key }

// PaletteHexes are p's colors in PaletteKeys' order.
func PaletteHexes(p Palette) [len(PaletteKeys)]string {
	return [...]string{p.Bg, p.Surface, p.Elevated, p.Fg, p.FgMuted, p.Primary, p.Red, p.Yellow, p.Green, p.Blue}
}

// Write is one value a choice writes at a config path.
type Write struct {
	Path  string
	Value any
}

// ThemeWrites are what choosing th as the theme preset writes: its name
// as the palette's base theme, then each of its colors.
func ThemeWrites(th ThemeEntry) []Write {
	hexes := PaletteHexes(th.Palette)
	out := make([]Write, 0, 1+len(hexes))
	out = append(out, Write{Path: PaletteBaseThemePath, Value: th.Name})
	for i, hex := range hexes {
		out = append(out, Write{Path: PalettePath(PaletteKeys[i]), Value: hex})
	}
	return out
}

// ThemeTitle reads a theme's file name as words: "rose-pine-moon" is
// "Rose Pine Moon".
func ThemeTitle(name string) string {
	words := strings.FieldsFunc(name, func(r rune) bool { return r == '-' || r == '_' })
	for i, w := range words {
		r, size := utf8.DecodeRuneInString(w)
		words[i] = string(unicode.ToUpper(r)) + w[size:]
	}
	return strings.Join(words, " ")
}
