package main

import (
	"fmt"
	"strings"
)

// Every icon is a disc of one colour with a glyph of the other.
const (
	discColor  = "#ffb454"
	glyphColor = "#1f2136"
)

// icon is a part of the desktop: the family's disc with its glyph.
type icon struct {
	// part is what follows the desktop's name in the icon's, or nothing for
	// the icon of the desktop itself.
	part  string
	glyph string
	// app is the path of the copy its package installs, for a part that is
	// an app with a window.
	app string
}

// svg draws the icon. A glyph names its paints: {fill} and {line} are the
// glyph's colour, {cut} and {cutline} the disc's, {round} and {cutround} round
// the corners of a filled shape. It holds plain shapes only, without clips or
// gradients, so every SVG renderer draws it alike, and no stroke or gap thinner
// than 16 units, a pixel of the smallest size icons show at.
func (i icon) svg() string {
	const line = `fill="none" stroke-width="24" stroke-linecap="round" stroke-linejoin="round" stroke=`
	glyph := strings.NewReplacer(
		"{fill}", `fill="`+glyphColor+`"`,
		"{line}", line+`"`+glyphColor+`"`,
		"{cut}", `fill="`+discColor+`"`,
		"{cutline}", line+`"`+discColor+`"`,
		"{round}", `stroke="`+glyphColor+`" stroke-width="10" stroke-linejoin="round"`,
		"{cutround}", `stroke="`+discColor+`" stroke-width="10" stroke-linejoin="round"`,
	).Replace(strings.Trim(i.glyph, "\n"))
	return fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="256" height="256" viewBox="0 0 256 256">
  <circle cx="128" cy="128" r="120" fill="%s"/>
%s
</svg>
`, discColor, glyph)
}

func (i icon) name() string {
	if i.part == "" {
		return "lys"
	}
	return "lys-" + i.part
}

// paths are the files that hold the icon, below the repository's root.
func (i icon) paths() []string {
	paths := []string{"docs/public/" + i.name() + ".svg"}
	if i.app != "" {
		paths = append(paths, i.app)
	}
	return paths
}

var icons = []icon{
	{glyph: `
  <path d="M 80 156 A 48 48 0 0 1 176 156 Z" {fill}/>
  <path d="M 128 84 V 64" {line}/>
  <path d="M 74 104 L 62 92" {line}/>
  <path d="M 182 104 L 194 92" {line}/>
  <path d="M 62 186 H 194" {line}/>`},
	{part: "shell", glyph: `
  <rect x="48" y="52" width="160" height="116" rx="18" {fill}/>
  <rect x="64" y="68" width="128" height="22" rx="11" {cut}/>
  <rect x="88" y="184" width="80" height="22" rx="11" {fill}/>`},
	{part: "wm", glyph: `
  <rect x="60" y="64" width="60" height="128" rx="14" {fill}/>
  <rect x="136" y="64" width="60" height="56" rx="14" {fill}/>
  <rect x="136" y="136" width="60" height="56" rx="14" {fill}/>`},
	{part: "contacts", app: "contacts/resources/lys-contacts-client.svg", glyph: `
  <rect x="56" y="52" width="124" height="152" rx="18" {fill}/>
  <rect x="168" y="68" width="36" height="26" rx="8" {fill}/>
  <rect x="168" y="110" width="36" height="26" rx="8" {fill}/>
  <rect x="168" y="152" width="36" height="26" rx="8" {fill}/>
  <circle cx="118" cy="98" r="22" {cut}/>
  <path d="M 78 172 A 40 36 0 0 1 158 172 Z" {cut}/>`},
	{part: "ctl", glyph: `
  <path d="M 76 84 L 120 128 L 76 172" {line}/>
  <path d="M 148 172 H 184" {line}/>`},
	{part: "login", glyph: `
  <circle cx="128" cy="92" r="38" {fill}/>
  <path d="M 60 196 A 68 50 0 0 1 196 196 Z" {fill}/>`},
	{part: "settings", app: "settings/resources/lys-settings.svg", glyph: `
  <path d="M 64 96 H 192" {line}/>
  <circle cx="160" cy="96" r="30" {fill}/>
  <path d="M 64 164 H 192" {line}/>
  <circle cx="96" cy="164" r="30" {fill}/>`},
	{part: "viewer", app: "viewer/resources/lys-viewer.svg", glyph: `
  <rect x="48" y="62" width="160" height="132" rx="18" {fill}/>
  <circle cx="168" cy="100" r="16" {cut}/>
  <path d="M 72 170 L 112 108 L 152 170 Z" {cut} {cutround}/>`},
	{part: "files", app: "files/resources/lys-files.svg", glyph: `
  <path d="M 56 80 A 16 16 0 0 1 72 64 H 112 L 136 92 H 184 A 16 16 0 0 1 200 108 V 172 A 16 16 0 0 1 184 188 H 72 A 16 16 0 0 1 56 172 Z" {fill}/>`},
	{part: "mail", app: "mail/resources/lys-mail-client.svg", glyph: `
  <path d="M 64 72 H 192 A 16 16 0 0 1 206 82 L 128 134 L 50 82 A 16 16 0 0 1 64 72 Z" {fill}/>
  <path d="M 48 104 L 128 156 L 208 104 V 172 A 16 16 0 0 1 192 188 H 64 A 16 16 0 0 1 48 172 Z" {fill}/>`},
	{part: "calendar", app: "calendar/resources/lys-calendar-client.svg", glyph: `
  <path d="M 92 52 V 84" {line}/>
  <path d="M 164 52 V 84" {line}/>
  <rect x="56" y="70" width="144" height="128" rx="18" {fill}/>
  <rect x="76" y="106" width="104" height="18" rx="6" {cut}/>
  <rect x="132" y="142" width="36" height="36" rx="8" {cut}/>`},
	{part: "notes", app: "notes/resources/lys-notes-client.svg", glyph: `
  <path d="M 84 52 H 148 L 188 92 V 188 A 16 16 0 0 1 172 204 H 84 A 16 16 0 0 1 68 188 V 68 A 16 16 0 0 1 84 52 Z" {fill}/>
  <rect x="92" y="100" width="72" height="16" rx="6" {cut}/>
  <rect x="92" y="132" width="72" height="16" rx="6" {cut}/>
  <rect x="92" y="164" width="44" height="16" rx="6" {cut}/>`},
	{part: "agents", app: "agents/resources/lys-agents.svg", glyph: `
  <path d="M 72 60 H 184 A 24 24 0 0 1 208 84 V 148 A 24 24 0 0 1 184 172 H 124 L 84 206 V 172 H 72 A 24 24 0 0 1 48 148 V 84 A 24 24 0 0 1 72 60 Z" {fill}/>
  <path d="M 92 92 L 116 116 L 92 140" {cutline}/>
  <path d="M 136 140 H 164" {cutline}/>`},
	{part: "polkit", glyph: `
  <path d="M 128 54 L 192 78 V 126 C 192 162 166 190 128 206 C 90 190 64 162 64 126 V 78 Z" {fill}/>
  <path d="M 98 128 L 120 150 L 160 108" {cutline}/>`},
	{part: "power", glyph: `
  <rect x="100" y="42" width="56" height="28" rx="10" {fill}/>
  <rect x="76" y="58" width="104" height="152" rx="20" {fill}/>
  <path d="M 138 84 L 100 140 H 126 L 118 184 L 156 126 H 130 Z" {cut} {cutround}/>`},
	{part: "secrets", glyph: `
  <circle cx="94" cy="162" r="32" {line}/>
  <path d="M 118 138 L 186 70" {line}/>
  <path d="M 158 98 L 186 126" {line}/>`},
	{part: "splash", glyph: `
  <rect x="44" y="46" width="168" height="124" rx="18" {fill}/>
  <path d="M 94 150 A 34 34 0 0 1 162 150 Z" {cut}/>
  <rect x="119" y="64" width="18" height="36" rx="9" {cut}/>
  <rect x="119" y="64" width="18" height="36" rx="9" transform="rotate(-58 128 150)" {cut}/>
  <rect x="119" y="64" width="18" height="36" rx="9" transform="rotate(58 128 150)" {cut}/>
  <rect x="88" y="186" width="80" height="22" rx="11" {fill}/>`},
	{part: "mcp", glyph: `
  <path d="M 128 48 C 136 100 156 120 208 128 C 156 136 136 156 128 208 C 120 156 100 136 48 128 C 100 120 120 100 128 48 Z" {fill} {round}/>`},
	{part: "lib", glyph: `
  <rect x="60" y="62" width="34" height="132" rx="9" {fill}/>
  <rect x="110" y="62" width="34" height="132" rx="9" {fill}/>
  <rect x="160" y="64" width="34" height="132" rx="9" transform="rotate(-14 177 130)" {fill}/>`},
	{part: "ui", glyph: `
  <rect x="48" y="84" width="160" height="88" rx="44" {fill}/>
  <circle cx="164" cy="128" r="26" {cut}/>`},
	{part: "desktop", glyph: `
  <rect x="52" y="60" width="152" height="96" rx="16" {fill}/>
  <rect x="88" y="172" width="80" height="26" rx="13" {fill}/>`},
}
