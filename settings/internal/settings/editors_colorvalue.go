package settings

import (
	"maps"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/stubbedev/lys/desktop/colors"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/wmipc/wmschema"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
)

// swatchName is a row of a colour dropdown: a colour a config names,
// with the value it stores, the label and group it is listed under and,
// with swatch, the colour leading it; or, with header, a group's header
// reading label.
type swatchName struct {
	value, label, group string
	color               render.Color
	swatch, header      bool
}

// colorNames are the colours a config names: its keywords, listed ahead
// of the custom colour, then its named colours, grouped.
type colorNames func() (keywords, named []swatchName)

// swatchPicker is a colour of a config that names its own colours: a
// dropdown of the config's keywords, the custom colour and its named
// colours under their groups' headers, each led by a swatch of its colour
// and Custom… by the stored custom colour's, and the colour button that
// edits a custom colour, shown while one is stored. A row or a form takes
// the button as the line's own action, ahead of the dropdown, so the
// dropdown ends on the control edge and never moves as the button comes
// and goes; held where no line takes it (a strip, a table cell) the
// button follows the dropdown on its right. A stored name the config
// does not list is listed with the keywords as it is.
type swatchPicker struct {
	onBox
	k      *kit
	slot   slot[string]
	names  colorNames
	drop   *widget.Dropdown
	swatch *colorEditor
	// swatches are the dropdown's rows' own.
	swatches *dropdownIcons[render.Color]
	// shown are the rows the dropdown was built with, ids each row's
	// value, "" for a header.
	shown   []swatchName
	ids     []string
	syncing bool
	// unsettable lists colorUnset for a colour the config leaves unset
	// without a default.
	unsettable bool
	// handed marks the button taken by the picker's line (rowActions).
	handed bool
}

// Values that are not names: the custom colour's row and the unset
// colour's row.
const (
	colorCustom = "#custom"
	colorUnset  = "#unset"
)

func newSwatchPicker(k *kit, s slot[string], names colorNames, unsettable bool) *swatchPicker {
	c := &swatchPicker{k: k, slot: s, names: names, unsettable: unsettable, swatches: newDropdownIcons(swatchIcon)}
	c.root = rootBox{gapBox(widget.Row), owned{c}}
	c.drop = widget.NewDropdownRows(widget.TextFace{Font: k.face, Px: k.textPx()}, nil, -1)
	c.drop.OnSelect = c.picked
	c.swatch = colorButton(k, s)
	c.root.AppendAligned(c.drop, false, widget.AlignCenter)
	c.root.AppendAligned(c.swatch.widget(), false, widget.AlignCenter)
	c.refresh()
	return c
}

// rowActions hands the line holding the picker its colour button, out of
// the picker's own box: the line sets it ahead of the dropdown.
func (c *swatchPicker) rowActions() []widget.Widget {
	c.root.Remove(c.swatch.widget())
	c.handed = true
	return []widget.Widget{c.swatch.widget()}
}

// valueWidth is the width the picker reads its colour in: the dropdown
// as wide as the chosen name, and the colour button while it shows
// beside it.
func (c *swatchPicker) valueWidth() int {
	w := c.drop.SelectionWidth()
	if !c.handed && c.swatch.root.Visible() {
		w += c.root.Spacing() + widget.MeasureAsChild(c.swatch.widget(), widget.Row, widget.Unknown).Nat
	}
	return w
}

// newColorValueEditor is ColorValueControl: the swatch picker over
// lys-shell's keywords and palette tokens.
func newColorValueEditor(k *kit, s slot[string]) *swatchPicker {
	return newSwatchPicker(k, s, func() ([]swatchName, []swatchName) { return shellColorNames(k.palette()) }, false)
}

// newWMColorEditor is a lys-wm colour with a default: the swatch picker
// over lys-wm's palette names.
func newWMColorEditor(k *kit, s slot[string]) *swatchPicker { return wmColorEditor(k, s, false) }

// wmColorEditor is a lys-wm colour, listing None ahead of the custom
// colour when unsettable: a colour without a default, which lys-wm
// leaves out while it is unset (a blur's tint).
func wmColorEditor(k *kit, s slot[string], unsettable bool) *swatchPicker {
	return newSwatchPicker(k, s, func() ([]swatchName, []swatchName) { return nil, wmColorNames(k) }, unsettable)
}

// shellColorNames are lys-shell's colour keywords, auto and transparent,
// and its palette tokens under their groups, each in p's colour.
func shellColorNames(p colors.Palette) (keywords, named []swatchName) {
	t := locale.T()
	keywords = []swatchName{
		{value: config.ColorAutoName, label: t.Get("settings-color-auto")},
		{value: config.ColorTransparentName, label: t.Get("settings-color-transparent"), swatch: true},
	}
	for _, tok := range config.CssTokens() {
		meta := cssTokenMeta[tok]
		col, ok := p.Token(tok)
		if !ok {
			panic("settings: config token " + string(tok) + " has no color")
		}
		named = append(named, swatchName{value: string(tok), label: meta.label, group: meta.group, color: col, swatch: true})
	}
	return keywords, named
}

// wmColorNames are lys-wm's palette names, each in its colour and read
// as a name (wmColorLabel): the desktop accent, then lys-wm's built-in
// names, then the palette's own, each group in name order under its
// header, as lys-shell's colours are.
func wmColorNames(k *kit) []swatchName {
	t := locale.T()
	palette := wmPalette(k)
	builtIn := builtInAs[map[string]any](k.wm, palettePath)
	groups := []struct {
		key   string
		holds func(name string) bool
	}{
		{"settings-wm-color-group-desktop", func(name string) bool { return name == wmschema.AccentColor }},
		{"settings-wm-color-group-built-in", func(name string) bool { _, ok := builtIn[name]; return ok && name != wmschema.AccentColor }},
		{"settings-wm-color-group-own", func(name string) bool { _, ok := builtIn[name]; return !ok && name != wmschema.AccentColor }},
	}
	names := slices.Sorted(maps.Keys(palette))
	out := make([]swatchName, 0, len(names))
	for _, g := range groups {
		group := t.Get(g.key)
		for _, name := range names {
			if g.holds(name) {
				out = append(out, swatchName{value: name, label: wmColorLabel(name), group: group, color: palette[name], swatch: true})
			}
		}
	}
	return out
}

// wmColorLabel is a palette name as a colour's name reads: its first
// letter upper case and a number it ends in set apart ("overlay0" reads
// "Overlay 0").
func wmColorLabel(name string) string {
	stem := strings.TrimRightFunc(name, unicode.IsDigit)
	if stem == "" {
		return name
	}
	first, size := utf8.DecodeRuneInString(stem)
	label := string(unicode.ToUpper(first)) + stem[size:]
	if digits := name[len(stem):]; digits != "" {
		label += " " + digits
	}
	return label
}

// rows are the dropdown's rows for the names and the stored value: the
// keywords, None for an unsettable colour, the stored value when nothing
// lists it, custom, then the named colours, a header ahead of each group.
func (c *swatchPicker) rows(stored string) []swatchName {
	keywords, named := c.names()
	out := slices.Clone(keywords)
	if c.unsettable {
		out = append(out, swatchName{value: colorUnset, label: locale.T().Get("settings-color-none")})
	}
	if stored != "" && !strings.HasPrefix(stored, "#") && !slices.ContainsFunc(slices.Concat(keywords, named), func(n swatchName) bool { return n.value == stored }) {
		out = append(out, swatchName{value: stored, label: stored})
	}
	custom := swatchName{value: colorCustom, label: locale.T().Get("settings-color-custom")}
	if col, ok := render.ParseHex(stored); ok {
		custom.color, custom.swatch = col, true
	}
	out = append(out, custom)
	group := ""
	for _, n := range named {
		if n.group != group {
			group = n.group
			out = append(out, swatchName{label: group, header: true})
		}
		out = append(out, n)
	}
	return out
}

// dropdownRows are the dropdown's rows for names, every colour led by
// its swatch; a row without a colour (Auto, None, Custom… with none
// stored) leads with nothing, so the dropdown's face shows a swatch only
// for a colour.
func (c *swatchPicker) dropdownRows(names []swatchName) []widget.DropdownRow {
	rows := make([]widget.DropdownRow, len(names))
	for i, n := range names {
		rows[i] = widget.DropdownRow{Label: n.label, Header: n.header}
		if n.swatch {
			rows[i].Leading = c.swatches.of(n.color)
		}
	}
	return rows
}

func swatchIcon(color render.Color) widget.DropdownIcon {
	return widget.NewDropdownIcon("swatch", func() widget.Widget { return widget.NewColorSwatch(color) })
}

// picked writes the chosen row: a name or keyword as it is, custom as
// white, with the color button shown for it, None as no value.
func (c *swatchPicker) picked(i int) {
	if c.syncing || i < 0 || i >= len(c.ids) || c.shown[i].header {
		return
	}
	v := c.ids[i]
	if v == colorUnset {
		c.swatch.root.SetVisible(false)
		c.slot.clear(c)
		return
	}
	if v == colorCustom {
		// A hex value already shows as custom, so choosing it starts a
		// new one at white (select_custom).
		v = "#ffffff"
	}
	c.swatch.root.SetVisible(v[0] == '#')
	c.slot.commit(c, v)
}

// refresh selects the stored value's row, the rows rebuilt when the
// names or their colours changed.
func (c *swatchPicker) refresh() {
	v := c.slot.shown()
	id := v
	switch {
	case v == "" && c.unsettable:
		id = colorUnset
	case strings.HasPrefix(v, "#"):
		id = colorCustom
	}
	c.syncing = true
	defer func() { c.syncing = false }()
	if rows := c.rows(v); !slices.Equal(rows, c.shown) {
		c.shown = rows
		c.ids = make([]string, len(rows))
		for i, r := range rows {
			c.ids[i] = r.value
		}
		c.drop.SetRows(c.dropdownRows(rows), max(slices.Index(c.ids, id), 0))
	} else {
		c.drop.SetSelected(max(slices.Index(c.ids, id), 0))
	}
	c.swatch.root.SetVisible(id == colorCustom)
	if id == colorCustom {
		c.swatch.refresh()
	}
}

// cssTokenMeta is each token's label and group in the dropdown.
var cssTokenMeta = map[config.CssToken]struct{ label, group string }{
	config.TokenBgBase: {"Base", "Backgrounds"}, config.TokenBgSurface: {"Surface", "Backgrounds"},
	config.TokenBgSurfaceElevated: {"Surface Elevated", "Backgrounds"}, config.TokenBgElevated: {"Elevated", "Backgrounds"},
	config.TokenBgOverlay: {"Overlay", "Backgrounds"}, config.TokenBgHover: {"Hover", "Backgrounds"},
	config.TokenBgActive: {"Active", "Backgrounds"}, config.TokenBgSelected: {"Selected", "Backgrounds"},
	config.TokenFgDefault: {"Default", "Foregrounds"}, config.TokenFgMuted: {"Muted", "Foregrounds"},
	config.TokenFgSubtle: {"Subtle", "Foregrounds"}, config.TokenFgOnAccent: {"On Accent", "Foregrounds"},
	config.TokenAccent: {"Accent", "Accent"}, config.TokenAccentSubtle: {"Accent Subtle", "Accent"},
	config.TokenAccentHover: {"Accent Hover", "Accent"},
	config.TokenStatusError: {"Error", "Status"}, config.TokenStatusWarning: {"Warning", "Status"},
	config.TokenStatusSuccess: {"Success", "Status"}, config.TokenStatusInfo: {"Info", "Status"},
	config.TokenStatusErrorSubtle: {"Error Subtle", "Status"}, config.TokenStatusWarningSubtle: {"Warning Subtle", "Status"},
	config.TokenStatusSuccessSubtle: {"Success Subtle", "Status"}, config.TokenStatusInfoSubtle: {"Info Subtle", "Status"},
	config.TokenStatusErrorHover: {"Error Hover", "Status"},
	config.TokenRed:              {"Red", "Semantic"}, config.TokenYellow: {"Yellow", "Semantic"},
	config.TokenGreen: {"Green", "Semantic"}, config.TokenBlue: {"Blue", "Semantic"},
	config.TokenBorderSubtle: {"Subtle", "Borders"}, config.TokenBorderDefault: {"Default", "Borders"},
	config.TokenBorderStrong: {"Strong", "Borders"}, config.TokenBorderAccent: {"Accent", "Borders"},
	config.TokenBorderError: {"Error", "Borders"},
}
