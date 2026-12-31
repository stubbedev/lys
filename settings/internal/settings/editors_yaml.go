package settings

import (
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/highlight"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// yamlEditor is the field as a YAML document under key, edited in a highlighted code view and applied as a whole; a
// document that does not parse, or a value the config refuses, marks
// the view instead of writing.
type yamlEditor struct {
	onBox
	k       *kit
	slot    slot[any]
	key     string
	scroll  *widget.Scroll
	area    *widget.TextArea
	badge   *widget.Badge
	palette config.PaletteConfig
	// shown is the document the stored value last rendered as: a
	// refresh replaces the text only when the value moved.
	shown string
}

func newYAMLEditor(k *kit, s slot[any], key string) *yamlEditor {
	c := &yamlEditor{k: k, slot: s, key: key}
	c.root = rootBox{widget.NewBox(widget.Column, 0, 0), owned{c}}
	c.badge = k.badge(locale.T().Get("settings-source-unsaved"), "warning")
	c.badge.SetVisible(false)
	c.area = widget.NewTextArea(widget.TextFace{Font: k.mono, Px: k.textPx()}, 0)
	c.area.SetLineNumbers(true)
	c.area.SetIndent(2)
	c.area.SetAutoIndent(true)
	c.area.SetVariants(k.monoVariants)
	c.area.OnChanged = func() { c.badge.SetVisible(true) }
	c.scroll = widget.NewScroll(c.area)
	c.scroll.VerticalOnly, c.scroll.FillX, c.scroll.ShowBars = true, true, true
	c.scroll.AddClass("yaml-editor")
	apply := k.primaryButton(locale.T().Get("settings-apply"), c.apply)
	c.root.Append(c.scroll, true)
	c.root.AppendAligned(apply, false, widget.AlignEnd)
	c.recolor(c.storedPalette())
	c.refresh()
	return c
}

func (c *yamlEditor) storedPalette() config.PaletteConfig {
	return c.k.store.config("styling.palette").Styling.Palette
}

func (c *yamlEditor) recolor(p config.PaletteConfig) {
	c.palette = p
	c.area.SetHighlighter(highlight.YAML{}, paletteScheme(p))
}

func (c *yamlEditor) dirtyBadge() *widget.Badge { return c.badge }

// document renders the stored value under the key.
func (c *yamlEditor) document() string {
	text, err := config.YAMLDocument(map[string]any{c.key: c.slot.shown()})
	if err != nil {
		c.slot.unread(err)
	}
	return text
}

// refresh (on_refresh) shows the stored value when it moved, and
// recolors from the palette.
func (c *yamlEditor) refresh() {
	if p := c.storedPalette(); p != c.palette {
		c.recolor(p)
	}
	doc := c.document()
	if doc == c.shown {
		return
	}
	c.shown = doc
	c.area.SetText(doc)
	c.badge.SetVisible(false)
}

// apply (on_save) parses the document and writes the key's value.
func (c *yamlEditor) apply() {
	doc, err := config.ParseYAML(c.area.Text())
	v, ok := doc[c.key]
	if err != nil || !ok || c.slot.set(v) != nil {
		c.scroll.AddClass(css.Error)
		return
	}
	c.scroll.RemoveClass(css.Error)
	c.badge.SetVisible(false)
}

// paletteScheme is build_scheme_xml: the code view's styles from the
// palette.
func paletteScheme(p config.PaletteConfig) widget.TextScheme {
	col := func(h config.HexColor) render.Color {
		r, g, b, a := h.RGBA()
		return render.RGBA(r, g, b, a)
	}
	bg, surface, fg, muted := col(p.Bg), col(p.Surface), col(p.Fg), col(p.FgMuted)
	primary, red, green, yellow, blue := col(p.Primary), col(p.Red), col(p.Green), col(p.Yellow), col(p.Blue)
	return widget.TextScheme{
		"text":             {Color: fg},
		"cursor":           {Color: primary},
		"selection":        {Color: fg, Background: surface},
		"line-numbers":     {Color: muted, Background: bg},
		"def:keyword":      {Color: blue, Bold: true},
		"def:string":       {Color: green},
		"def:number":       {Color: primary},
		"def:boolean":      {Color: primary},
		"def:comment":      {Color: muted, Italic: true},
		"def:type":         {Color: yellow},
		"def:constant":     {Color: primary},
		"def:identifier":   {Color: fg},
		"def:special-char": {Color: red},
		"def:heading":      {Color: blue, Bold: true},
	}
}
