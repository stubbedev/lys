package settings

import (
	"fmt"
	"os"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
)

type readFamily struct {
	path, family string
	err          error
}

// resolvedFont is the file of a family lys-wm can read, or failed,
// the summary of why not, over err.
type resolvedFont struct {
	path   string
	failed string
	err    error
}

type wmFontEditor struct {
	onBox
	k       *kit
	slot    slot[string]
	picker  *fontEditor
	browse  *widget.Button
	file    *widget.Label
	problem *inlineState
	read    string
	family  string
}

func newWMFontEditor(k *kit, s slot[string]) *wmFontEditor {
	c := &wmFontEditor{k: k, slot: s}
	c.root = rootBox{gapBox(widget.Column), owned{c}}
	c.picker = newFontEditor(k, heldSlot(func() string { return c.family }, c.pick), false)
	c.picker.whenUnset(locale.T().Get("wm-tabs-font-built-in"))
	head := gapBox(widget.Row)
	head.AppendAligned(c.picker.widget(), true, widget.AlignStart)
	c.browse = k.browseButton(func(path string) { c.slot.commit(c, path) })
	head.AppendAligned(c.browse, false, widget.AlignStart)
	c.file = k.note("", "font-file")
	c.problem = k.inlineState()
	c.root.Append(head, false)
	c.root.Append(c.file, false)
	c.root.Append(c.problem.widget(), false)
	c.refresh()
	return c
}

func (c *wmFontEditor) stacked() {}

func (c *wmFontEditor) refresh() {
	path := c.slot.shown()
	c.file.SetText(path)
	c.file.SetVisible(path != "")
	if path != c.read {
		c.read, c.family = path, ""
		c.problem.Clear()
		if path != "" {
			async(c.k, func() readFamily {
				family, err := c.k.fileFamily(path)
				return readFamily{path, family, err}
			}, c.showFamily)
		}
	}
	c.picker.refresh()
}

func (c *wmFontEditor) showFamily(r readFamily) {
	if r.path != c.read {
		return
	}
	c.family = r.family
	c.problem.Result(locale.T().Get("wm-tabs-font-file-unreadable"), r.err)
	c.picker.refresh()
}

func (c *wmFontEditor) pick(family string) error {
	async(c.k, func() resolvedFont { return c.k.wmFontFile(family) }, func(r resolvedFont) {
		c.problem.Result(r.failed, r.err)
		if r.err == nil {
			c.slot.commit(c, r.path)
		}
	})
	return nil
}

func (k *kit) wmFontFile(family string) resolvedFont {
	t := locale.T()
	path, err := k.fontFile(family)
	if err != nil {
		return resolvedFont{failed: t.Get("wm-tabs-font-unresolved", i18n.Str("family", family)), err: err}
	}
	if _, err := k.fileFamily(path); err != nil {
		return resolvedFont{failed: t.Get("wm-tabs-font-unreadable", i18n.Str("family", family)), err: err}
	}
	return resolvedFont{path: path}
}

func readFontFamily(path string) (string, error) {
	data, err := os.ReadFile(path) //nolint:gosec // the font file the config names, read to show its family
	if err != nil {
		return "", fmt.Errorf("settings: read the font %s: %w", path, err)
	}
	face, err := render.LoadFont(data)
	if err != nil {
		return "", fmt.Errorf("settings: read the font %s: %w", path, err)
	}
	return face.Family(), nil
}
