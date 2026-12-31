package settings

import (
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
)

const (
	mouseW = 72
	mouseH = 112
)

var mouseButtons = []string{"left-click", "middle-click", "right-click", "scroll-up", "scroll-down"}

var barItemColors = []string{"color", "icon-color", "label-color", "icon-bg-color", "button-bg-color", "border-color"}

var barItemToggles = []string{"icon-show", labelModeKey, "label-show", "label-max-length", "border-show", "tooltip"}

func hasKey(path string) bool {
	_, _, ok := config.LeafPath(path)
	return ok
}

// barItemKeys is how a bar item names the keys its Bar Item section
// edits: which of them it has, and each one's label key.
type barItemKeys struct {
	has   func(key string) bool
	label func(key string) string
}

// labelModeKey is a status module's label mode; under another module
// the label key is the label's own text, which its page edits.
const labelModeKey = "label"

// moduleKeys are the keys of a built-in module, under its config
// section: its label key only as a label mode.
func moduleKeys(section string) barItemKeys {
	return barItemKeys{
		has: func(key string) bool {
			if key == labelModeKey {
				meta, ok := config.Field(section + "." + key)
				return ok && meta.Type == config.MetaOf[config.LabelMode]().Type
			}
			return hasKey(section + "." + key)
		},
		label: func(key string) string {
			l, _ := config.I18nKey(section + "." + key)
			return l
		},
	}
}

// barItemPart is one control of a Bar Item section over the keys it
// edits, named relative to the item: a toggle edits one key under its
// own label and editor, the colour strip and the mouse actions several.
type barItemPart struct {
	label string
	keys  []string
	build func(k *kit, slots []valuePlace) control
}

// barItemSectionParts are a Bar Item section's controls over the keys the item
// has: its toggles, its colours, and its mouse actions offering choices.
// Several colours share a strip of captioned pickers; a lone colour is a
// row of its own, its picker on the control edge as every colour row's.
func barItemSectionParts(keys barItemKeys, choices func(host) []actionChoice) []barItemPart {
	var parts []barItemPart
	for _, key := range barItemToggles {
		if keys.has(key) {
			parts = append(parts, barItemPart{keys: []string{key}})
		}
	}
	var colors, labels []string
	for _, key := range barItemColors {
		if keys.has(key) {
			colors = append(colors, key)
			labels = append(labels, keys.label(key))
		}
	}
	switch len(colors) {
	case 0:
	case 1:
		parts = append(parts, barItemPart{keys: colors})
	default:
		parts = append(parts, barItemPart{label: "settings-bar-item-colors", keys: colors, build: func(k *kit, slots []valuePlace) control {
			return newColorStrip(k, slots, labels)
		}})
	}
	if keys.has(mouseButtons[0]) {
		parts = append(parts, barItemPart{label: "settings-bar-item-mouse", keys: mouseButtons, build: func(k *kit, slots []valuePlace) control {
			return newMouseActions(k, slots, choices(k.host))
		}})
	}
	return parts
}

// row is the part as a row of the page of the module whose config
// section is section.
func (p barItemPart) row(section string) rowSpec {
	paths := make([]string, len(p.keys))
	for i, key := range p.keys {
		paths[i] = section + "." + key
	}
	if p.build == nil {
		return field(paths[0])
	}
	return field(paths[0], withKey(p.label), func(r *rowSpec) {
		r.fullWidth = true
		r.also = paths[1:]
		r.composed = func(k *kit, be backend, _ config.FieldMeta) control { return p.build(k, placesAt(be, paths)) }
	})
}

// cardField is the part as a field of a custom module's card.
func (p barItemPart) cardField(f itemForm[config.CustomModuleDefinition]) cardField {
	if p.build == nil {
		return f.field(p.keys[0])
	}
	return filled(f.group(p.label, p.keys, p.build))
}

// barItemSection is a built-in module's Bar Item section: its toggles,
// colours and mouse actions, for the keys it has.
func barItemSection(module config.BarModule) sectionSpec {
	section := module.Path()
	parts := barItemSectionParts(moduleKeys(section), func(h host) []actionChoice {
		return append(actionChoices(module), hostActionChoices(h, module)...)
	})
	rows := make([]rowSpec, len(parts))
	for i, p := range parts {
		rows[i] = p.row(section)
	}
	return sectionSpec{title: "settings-section-bar-item", rows: rows}
}

// newColorStrip is a bar item's colours, a picker each, as a strip of
// the pickers under the headings the keys of labels title.
func newColorStrip(k *kit, slots []valuePlace, labels []string) *colorStrip {
	c := &colorStrip{editors: make([]*swatchPicker, len(slots))}
	c.root = rootFlow{newStrip(k, labels, 1, func(i, _ int) widget.Widget {
		c.editors[i] = newColorValueEditor(k, slotOf[string](slots[i]))
		return c.editors[i].widget()
	}), owned{c}}
	return c
}

type colorStrip struct {
	onFlow
	editors []*swatchPicker
}

func (c *colorStrip) refresh() {
	for _, e := range c.editors {
		e.refresh()
	}
}

type mouseActions struct {
	onBox
	k        *kit
	slots    []valuePlace
	choices  []actionChoice
	mouse    *mouseDrawing
	title    *widget.Label
	editor   *widget.Box
	action   *actionEditor
	selected int
}

func newMouseActions(k *kit, slots []valuePlace, choices []actionChoice) *mouseActions {
	m := &mouseActions{k: k, slots: slots, choices: choices}
	m.root = rootBox{gapBox(widget.Row), owned{m}}
	m.root.AddClass("mouse-actions")
	m.mouse = newMouseDrawing(m)
	m.title = k.label("")
	m.editor = gapBox(widget.Column)
	side := gapBox(widget.Column)
	side.Append(m.title, false)
	side.Append(m.editor, false)
	m.root.AppendAligned(m.mouse, false, widget.AlignStart)
	m.root.AppendAligned(side, true, widget.AlignStart)
	m.choose(0)
	return m
}

func (m *mouseActions) choose(i int) {
	m.selected = i
	m.title.SetText(locale.T().Get("settings-mouse-" + mouseButtons[i]))
	m.editor.Clear()
	m.action = newActionEditor(m.k, slotOf[string](m.slots[i]), m.choices)
	m.action.root.SetHAlign(widget.AlignFill)
	m.editor.Append(m.action.widget(), false)
	m.mouse.Invalidate()
}

func (m *mouseActions) refresh() { m.action.refresh() }

type mouseDrawing struct {
	widget.Base
	m       *mouseActions
	handles []*spot[int]
}

func newMouseDrawing(m *mouseActions) *mouseDrawing {
	d := &mouseDrawing{Base: widget.NewBase(), m: m}
	for i, b := range mouseButtons {
		h := newSpot(i, m.choose)
		h.SetAccessibleName(locale.T().Get("settings-mouse-" + b))
		d.handles = append(d.handles, h)
	}
	for _, h := range d.handles {
		widget.SetParents(d, h)
	}
	return d
}

func (d *mouseDrawing) parts() []render.Rect {
	b := d.Bounds()
	half := b.W / 2
	btnH := b.H * 2 / 5
	wheel := render.Rect{X: b.X + half - b.W/10, Y: b.Y + btnH/5, W: b.W / 5, H: btnH * 3 / 5}
	return []render.Rect{
		{X: b.X, Y: b.Y, W: half, H: btnH},
		{X: wheel.X, Y: wheel.Y + wheel.H/3, W: wheel.W, H: wheel.H / 3},
		{X: b.X + half, Y: b.Y, W: b.W - half, H: btnH},
		{X: wheel.X, Y: wheel.Y, W: wheel.W, H: wheel.H / 3},
		{X: wheel.X, Y: wheel.Y + wheel.H*2/3, W: wheel.W, H: wheel.H - wheel.H*2/3},
	}
}

func (d *mouseDrawing) Children() []widget.Widget { return d.AppendChildren(nil) }

func (d *mouseDrawing) AppendChildren(buf []widget.Widget) []widget.Widget {
	return appendWidgets(buf, d.handles)
}

func (d *mouseDrawing) Measure(axis widget.Axis, _ int) widget.Sizes {
	if axis == widget.Row {
		return widget.FixedSizes(mouseW)
	}
	return widget.FixedSizes(mouseH)
}

func (d *mouseDrawing) Arrange(r render.Rect) {
	d.ArrangeSelf(r)
	for i, p := range d.parts() {
		widget.ArrangeOwn(d.handles[i], p)
	}
}

func (d *mouseDrawing) Paint(cv *render.Canvas) {
	th := widget.Current()
	b := d.Bounds()
	cv.RoundedRect(b, b.W/2, th.CardColor())
	parts := d.parts()
	if s := d.m.selected; s == 0 || s == 2 {
		d.paintButton(cv, parts[s], th.Accent)
	}
	cv.FillRect(render.Rect{X: b.X + b.W/2, Y: b.Y, W: 1, H: parts[0].H}, th.Border)
	cv.FillRect(render.Rect{X: b.X, Y: b.Y + parts[0].H, W: b.W, H: 1}, th.Border)
	cv.RoundedBorder(b, render.UniformCorners(b.W/2), render.UniformInsets(mouseOutline), th.Border)
	wheel := render.Rect{X: parts[3].X, Y: parts[3].Y, W: parts[3].W, H: parts[4].Y + parts[4].H - parts[3].Y}
	cv.RoundedRect(mouseInset(wheel, -mouseGap), wheel.W/2+mouseGap, th.CardColor())
	for _, i := range []int{3, 1, 4} {
		fill := th.MutedColor()
		if i == d.m.selected {
			fill = th.Accent
		}
		cv.RoundedRect(parts[i], parts[i].W/2, fill)
	}
	cv.RoundedBorder(wheel, render.UniformCorners(wheel.W/2), render.UniformInsets(1), th.Border)
	for i, p := range parts {
		if widget.FocusVisible(d.handles[i]) {
			cv.RoundedBorder(p, render.UniformCorners(tileRadius), render.UniformInsets(focusRing), th.Text)
		}
	}
}

// mouseGap is the room the wheel leaves to a highlighted button around
// it.
const mouseGap = 4

// mouseOutline is the width of the body's outline.
const mouseOutline = 2

func mouseInset(r render.Rect, by int) render.Rect {
	return render.Rect{X: r.X + by, Y: r.Y + by, W: r.W - 2*by, H: r.H - 2*by}
}

// paintButton fills button p in fill up to the body's outline, its outer
// edge following the body's curve, and up to the dividers drawn over it.
func (d *mouseDrawing) paintButton(cv *render.Canvas, p render.Rect, fill render.Color) {
	b := d.Bounds()
	region := cv.MapRect(p).Intersect(cv.Rect())
	if region.Empty() {
		return
	}
	layer := cv.ScratchLayer(region)
	defer layer.Release()
	layer.Canvas().FillRect(p, fill)
	body := &render.Path{}
	inner := mouseInset(b, mouseOutline)
	render.RoundedRectPath(body, inner, render.UniformCorners(inner.W/2))
	layer.ApplyPathMask(body, region)
	cv.DrawLayer(layer, region, render.BlendNormal)
}

func (d *mouseDrawing) HitTest(p widget.Point) widget.Widget { return d.HitLeaf(d, p) }

func (d *mouseDrawing) PressAt(p widget.Point) {
	parts := d.parts()
	for _, i := range []int{3, 1, 4, 0, 2} {
		if parts[i].Contains(p.X, p.Y) {
			d.m.choose(i)
			return
		}
	}
}

func (d *mouseDrawing) FocusMoved(_, _ widget.Widget) { d.Invalidate() }
