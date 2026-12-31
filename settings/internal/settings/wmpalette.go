package settings

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

func wmPaletteRow() rowSpec {
	return wmField(palettePath, func(r *rowSpec) {
		r.fullWidth = true
		r.editor = func(k *kit, s valuePlace, _ config.FieldMeta) control {
			return newPaletteGrid(k, slotOf[map[string]any](s))
		}
	})
}

const palettePath = "palette"

type paletteGrid struct {
	onBox
	k       *kit
	own     slot[map[string]any]
	builtIn map[string]any
	grid    *widget.FlowBox
	tiles   []*paletteTile
	kept    widgets.Kept[string, *paletteTile]
	name    *widget.Entry
	problem *inlineState
}

func newPaletteGrid(k *kit, s slot[map[string]any]) *paletteGrid {
	t := locale.T()
	builtIn := builtInAs[map[string]any](k.wm, palettePath)
	p := &paletteGrid{k: k, own: wmOwnPalette(s, builtIn), builtIn: builtIn}
	p.root = rootBox{gapBox(widget.Column), owned{p}}
	p.root.AddClass("wm-palette")
	p.grid = widget.NewWrapBox(choiceCardGap, choiceCardGap, widget.JustifyEqual)
	p.name = k.entry()
	p.name.SetPlaceholder(t.Get("wm-palette-new-name"))
	p.name.SetAccessibleName(t.Get("wm-palette-new-name"))
	p.name.OnActivate = func(string) { p.add() }
	add := k.listAddButton("wm-palette-add", p.add)
	line := gapBox(widget.Row)
	line.Append(p.name, true)
	line.AppendAligned(add, false, widget.AlignCenter)
	p.problem = k.inlineState()
	p.root.Append(p.grid, false)
	p.root.Append(line, false)
	p.root.Append(p.problem.widget(), false)
	p.refresh()
	return p
}

func (p *paletteGrid) names() []string {
	all := maps.Clone(p.builtIn)
	if all == nil {
		all = map[string]any{}
	}
	maps.Copy(all, p.own.shown())
	return slices.Sorted(maps.Keys(all))
}

func (p *paletteGrid) colorSlot(name string) slot[string] {
	return slot[string]{
		read: func() (string, bool, error) {
			own, err := p.own.get()
			color := own[name]
			if color == nil {
				color = p.builtIn[name]
			}
			if color == nil || err != nil {
				return "", false, err
			}
			hex, err := decodeAs[string](color)
			return hex, err == nil, err
		},
		write: func(color string) error {
			return p.edit(func(own map[string]any) { own[name] = color })
		},
		drop: func() error { return p.edit(func(own map[string]any) { delete(own, name) }) },
		say:  func(err error) { p.own.unread(fmt.Errorf("%s: %w", name, err)) },
	}
}

// edit writes what change makes of the palette's own colours.
func (p *paletteGrid) edit(change func(own map[string]any)) error {
	own, err := p.own.get()
	if err != nil {
		return err
	}
	if own == nil {
		own = map[string]any{}
	}
	change(own)
	if err := p.own.set(own); err != nil {
		return err
	}
	p.refresh()
	return nil
}

func (p *paletteGrid) reset(name string) {
	p.problem.Result(locale.T().Get("wm-palette-reset-failed", i18n.Str("name", name)), p.colorSlot(name).unset())
}

func (p *paletteGrid) refresh() {
	own, names := p.own.shown(), p.names()
	p.tiles = make([]*paletteTile, len(names))
	for i, name := range names {
		tile := p.kept.Part(name, func() *paletteTile { return p.tile(name) })
		_, overridden := own[name]
		tile.reset.show(overridden)
		tile.color.refresh()
		p.tiles[i] = tile
	}
	p.kept.Settle()
	setFlow(p.grid, appendWidgets(nil, p.tiles))
}

func (p *paletteGrid) tile(name string) *paletteTile {
	color := colorButton(p.k, p.colorSlot(name))
	reset := p.k.resetButton("wm-palette-reset", func() { p.reset(name) })
	caption := p.k.label(wmColorLabel(name), css.Caption)
	caption.SetEllipsize(widget.EllipsizeEnd)
	caption.SetTooltip(name)
	swatch := gapBox(widget.Row)
	swatch.AppendAligned(color.widget(), true, widget.AlignCenter)
	swatch.AppendAligned(reset.button, false, widget.AlignCenter)
	tile := &paletteTile{Box: captionTile(caption, p.k.commandBox(swatch)), name: name, color: color, reset: reset}
	tile.AddClass("wm-palette-tile")
	return tile
}

// paletteTile is one color of the palette: its name over its button and
// reset, as wide as a choice card whatever the name, so the tiles stand
// in columns.
type paletteTile struct {
	*widget.Box
	name  string
	color control
	reset resetButton
}

func (t *paletteTile) Measure(axis widget.Axis, forSize int) widget.Sizes {
	if axis == widget.Row {
		return widget.FixedSizes(choiceCardW)
	}
	return t.Box.Measure(axis, forSize)
}

func (p *paletteGrid) add() {
	t := locale.T()
	name := strings.TrimSpace(p.name.Text())
	switch {
	case name == "":
		return
	case slices.Contains(p.names(), name):
		p.problem.Error(t.Get("wm-palette-taken", i18n.Str("name", name)), nil, nil)
		return
	}
	err := p.colorSlot(name).set("#000000")
	p.problem.Result(t.Get("wm-palette-add-failed", i18n.Str("name", name)), err)
	if err == nil {
		p.name.SetText("")
	}
}
