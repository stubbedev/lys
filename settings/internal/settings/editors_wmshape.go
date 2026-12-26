package settings

import (
	"fmt"
	"log"
	"math"
	"slices"
	"strings"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/settings/internal/wmconfig"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// lys-wm keys that take one of two forms: gaps.outer, one number or one
// per side, and a border, one colour or a gradient.

// sideKeys label gaps.outer's sides in the order lys-wm lists them.
var sideKeys = [4]string{"wm-side-top", "wm-side-right", "wm-side-bottom", "wm-side-left"}

// sidesForm is what a sides key stores: four numbers always, or one
// number while every side is the same.
type sidesForm int

const (
	fourSides sidesForm = iota
	oneOrFourSides
)

// sides are the pixels of each side, one says they were given as a single
// number.
type sides struct {
	px  [4]float64
	one bool
}

func decodeSides(v any) (sides, error) {
	if n, ok := numeric(v); ok {
		return sides{px: [4]float64{n, n, n, n}, one: true}, nil
	}
	list, err := decodeList[float64](v)
	if err != nil {
		return sides{}, err
	}
	var s sides
	if len(list) != len(s.px) {
		return sides{}, fmt.Errorf("%d sides, not %d", len(list), len(s.px))
	}
	copy(s.px[:], list)
	return s, nil
}

func (s sides) value() any {
	if s.one {
		return int64(math.Round(s.px[0]))
	}
	out := make([]any, len(s.px))
	for i, px := range s.px {
		out[i] = int64(math.Round(px))
	}
	return out
}

type sidesEditor struct {
	onBox
	slot    slot[sides]
	spins   [4]*widget.SpinButton
	all     *widget.SpinButton
	allIn   *widget.InputGroup
	same    *widget.Switch
	diagram *widget.Box
	form    sidesForm
	syncing bool
}

func newSidesEditor(k *kit, at valuePlace, form sidesForm) *sidesEditor {
	t := locale.T()
	c := &sidesEditor{slot: codedSlot(at, decodeSides, sides.value), form: form}
	c.root = rootBox{gapBox(widget.Column), owned{c}}
	c.root.AddClass("sides-editor")
	spin := func(name string) *widget.SpinButton {
		sb := k.spinButton(wholeSpin(0, math.MaxInt32))
		sb.SetOptional(t.Get("settings-inherited"))
		sb.SetTooltip(name)
		sb.SetAccessibleName(name)
		sb.OnCleared = func() { c.slot.clear(c) }
		k.joinSpin(sb)
		return sb
	}
	for i := range c.spins {
		c.spins[i] = spin(t.Get(sideKeys[i]))
		c.spins[i].OnValueChanged = c.writeSides
	}
	c.all = spin(t.Get("wm-side-all"))
	c.all.OnValueChanged = c.writeAll
	c.same = widget.NewSwitch(true)
	c.same.SetAccessibleName(t.Get("wm-side-same"))
	c.same.OnChanged = c.chooseSame
	head := gapBox(widget.Row)
	head.Append(k.label(t.Get("wm-side-same"), css.Caption), true)
	head.AppendAligned(c.same, false, widget.AlignCenter)
	c.allIn = k.inUnit(c.all, unitPixels)
	head.AppendAligned(c.allIn, false, widget.AlignCenter)
	head.SetVisible(form == oneOrFourSides)
	c.diagram = c.sideDiagram(k)
	c.root.Append(head, false)
	c.root.Append(c.diagram, false)
	c.refresh()
	return c
}

// stacked takes the row's width under its text (controlFit): the cross
// of a spin per side is wider than a card's control column.
func (c *sidesEditor) stacked() {}

func (c *sidesEditor) sideDiagram(k *kit) *widget.Box {
	window := widget.NewBox(widget.Column, 0, widget.Current().Padding)
	window.AddClass(css.Card, "sides-editor-window")
	window.AppendAligned(k.label(locale.T().Get("wm-side-window"), css.Caption, css.DimLabel), true, widget.AlignCenter)
	middle := gapBox(widget.Row)
	middle.AppendAligned(k.inUnit(c.spins[3], unitPixels), false, widget.AlignCenter)
	middle.Append(window, true)
	middle.AppendAligned(k.inUnit(c.spins[1], unitPixels), false, widget.AlignCenter)
	d := gapBox(widget.Column)
	d.AppendAligned(k.inUnit(c.spins[0], unitPixels), false, widget.AlignCenter)
	d.Append(middle, false)
	d.AppendAligned(k.inUnit(c.spins[2], unitPixels), false, widget.AlignCenter)
	return d
}

func (c *sidesEditor) chooseSame(on bool) {
	if c.syncing {
		return
	}
	if on {
		c.writeAll(c.spins[0].Value())
		return
	}
	c.writeSides(c.all.Value())
}

func (c *sidesEditor) writeAll(v float64) {
	for _, s := range c.spins {
		s.SetValue(v)
	}
	if c.form == oneOrFourSides {
		c.slot.commit(c, sides{px: [4]float64{v, v, v, v}, one: true})
		return
	}
	c.writeSides(v)
}

func (c *sidesEditor) writeSides(v float64) {
	var next sides
	for i, s := range c.spins {
		if s.Empty() {
			s.SetValue(v)
		}
		next.px[i] = s.Value()
	}
	c.slot.commit(c, next)
}

func (c *sidesEditor) refresh() {
	held, set := c.slot.held()
	c.same.SetEnabled(set)
	if !set {
		for _, s := range c.spins {
			s.Clear()
		}
		c.all.Clear()
		c.show(c.form == oneOrFourSides)
		return
	}
	for i, s := range c.spins {
		s.SetValue(held.px[i])
	}
	c.all.SetValue(held.px[0])
	c.show(c.form == oneOrFourSides && held.one)
}

func (c *sidesEditor) show(same bool) {
	c.syncing = true
	c.same.SetOn(same)
	c.syncing = false
	c.diagram.SetVisible(!same)
	c.allIn.SetVisible(same)
}

// maxBorderAngle bounds a gradient's angle: a full turn.
const maxBorderAngle = 360

// border is a border's colours, and the angle of the gradient several
// make.
type border struct {
	colors []string
	angle  float64
}

func decodeBorder(v any) (border, error) {
	if color, ok := v.(string); ok {
		return border{colors: []string{color}}, nil
	}
	m, err := decodeAs[map[string]any](v)
	if err != nil {
		return border{}, err
	}
	colors, err := readAs[[]string](m["colors"])
	if err != nil {
		return border{}, fmt.Errorf("colors: %w", err)
	}
	angle, err := readAs[float64](m["angle"])
	if err != nil {
		return border{}, fmt.Errorf("angle: %w", err)
	}
	return border{colors: colors, angle: angle}, nil
}

// value is one colour at no angle as the colour itself, and more as a
// gradient.
func (b border) value() any {
	if len(b.colors) == 1 && b.angle == 0 {
		return b.colors[0]
	}
	return map[string]any{"colors": plainOf(b.colors), "angle": int64(math.Round(b.angle))}
}

// borderSlot is the border at at, no colour leaving it unset.
func borderSlot(at valuePlace) slot[border] {
	s := codedSlot(at, decodeBorder, border.value)
	s.write = func(b border) error {
		if len(b.colors) == 0 {
			return at.unset()
		}
		return at.set(b.value())
	}
	return s
}

// borderPart is a part of the border s holds, set with the rest of it as
// it stands.
func borderPart[T any](s slot[border], part func(*border) *T) slot[T] {
	return slot[T]{
		read: func() (T, bool, error) {
			b, set, err := s.lookup()
			return *part(&b), set, err
		},
		write: func(v T) error {
			b, err := s.get()
			if err != nil {
				return err
			}
			*part(&b) = v
			return s.set(b)
		},
		drop: s.unset,
		say:  s.unread,
	}
}

// borderEditor is a border's colours, one or a gradient's, and the
// gradient's angle, lys-wm's own while the key is unset; removing every
// colour leaves the key to lys-wm again.
type borderEditor struct {
	onBox
	colors *listEditor[string]
	angle  *slider
	angled *widget.Box
	slot   slot[border]
}

func newBorderEditor(k *kit, s slot[border], colors wmconfig.Field) *borderEditor {
	c := &borderEditor{slot: s}
	c.root = rootBox{gapBox(widget.Column), owned{c}}
	c.colors = newListEditor(k, borderPart(s, func(b *border) *[]string { return &b.colors }), listSpec[string]{
		addKey: "wm-border-add-color", rowClass: "string-list-row", reorder: true,
		pick: func(anchor widget.Widget, choose func(string)) { c.pickColour(k, anchor, choose) },
		full: func(listed []string) bool { return len(listed) >= colors.MaxItems },
		item: func(k *kit, color string, changed func() error) listItem[string] {
			item := &colorItem{value: color}
			item.swatchPicker = newWMColorEditor(k, stringSlot(&item.value, changed))
			item.root.claim(item)
			return item
		},
	})
	c.angle = newSlider(k, borderPart(s, func(b *border) *float64 { return &b.angle }), sliderSpec{lo: 0, hi: maxBorderAngle, precision: wholeNumbers, format: unitDegrees.format(0)})
	c.angled = gapBox(widget.Row)
	c.angled.AppendAligned(k.label(locale.T().Get("wm-border-angle"), css.DimLabel), false, widget.AlignCenter)
	c.angled.Append(c.angle.widget(), true)
	c.root.Append(c.colors.widget(), false)
	c.root.Append(c.angled, false)
	c.refresh()
	return c
}

// pickColour opens the colour picker beside anchor at the border's last
// colour, its colours offered as the custom row; a pick chooses the new
// colour and closes it.
func (c *borderEditor) pickColour(k *kit, anchor widget.Widget, choose func(string)) {
	if k.pickers == nil {
		return
	}
	var shown []render.Color
	for _, v := range c.slot.shown().colors {
		if col, ok := wmColorRGB(k, v); ok {
			shown = append(shown, col)
		}
	}
	current := render.Color(0)
	if len(shown) > 0 {
		current = shown[len(shown)-1]
	}
	p := widget.NewSwatchPicker(widget.TextFace{Font: k.face, Px: k.textPx()}, widget.DefaultSwatches(), current)
	p.SetCustom(shown)
	var closePicker func()
	p.OnEdited = func(col render.Color) { choose(styling.HexRGBA(col)) }
	p.OnPicked = func(col render.Color) {
		choose(styling.HexRGBA(col))
		closePicker()
	}
	closePicker = k.pickers.popover(anchor, p, p)
}

// colorItem is a gradient's colour.
type colorItem struct {
	*swatchPicker
	value string
}

func (i *colorItem) itemValue() string { return i.value }

func (c *borderEditor) refresh() {
	c.angled.SetVisible(len(c.slot.shown().colors) > 1)
	c.colors.refresh()
	c.angle.refresh()
}

// outerGaps is the gaps.outer row.
func outerGaps() rowSpec {
	return wmField("gaps.outer", func(r *rowSpec) {
		r.fullWidth = true
		r.editor = func(k *kit, s valuePlace, _ config.FieldMeta) control { return newSidesEditor(k, s, oneOrFourSides) }
	})
}

// offsetAxes label an [x, y] offset's parts in the order lys-wm lists them.
var offsetAxes = [2]string{"wm-shadow-offset-x", "wm-shadow-offset-y"}

// offsetEditor is an [x, y] offset in pixels: each axis a slider over
// lo to hi beside a number taking any whole pixel count.
type offsetEditor struct {
	onBox
	axes [2]*softRange
}

func newOffsetEditor(k *kit, s slot[offset], lo, hi float64) *offsetEditor {
	t := locale.T()
	c := &offsetEditor{}
	c.root = rootBox{gapBox(widget.Column), owned{c}}
	c.root.AddClass("offset-editor")
	grid := k.formGrid()
	whole := config.FieldMeta{Min: math.MinInt32, Max: math.MaxInt32}
	for i, key := range offsetAxes {
		axis := newSoftRange(k, offsetAxisSlot(s, i), whole, softSpan{lo: lo, hi: hi, step: 1, unit: unitPixels})
		axis.root.SetAccessibleName(t.Get(key))
		axis.number.root.SetAccessibleName(t.Get(key))
		c.root.Append(grid.row(grid.label(t.Get(key)), axis.widget(), true), false)
		c.axes[i] = axis
	}
	return c
}

// fit keeps an offset at its own width (controlFit): it is two
// labelled sliders in a form grid of their own, their tracks lined up
// with each other, not one field of the card's control column.
func (c *offsetEditor) fit() widget.ItemControlFit { return widget.ItemControlNatural }

func (c *offsetEditor) refresh() {
	for _, a := range c.axes {
		a.refresh()
	}
}

// offset is an [x, y] offset in whole pixels.
type offset [2]int64

func decodeOffset(v any) (offset, error) {
	list, err := decodeList[int64](v)
	if err != nil {
		return offset{}, err
	}
	var o offset
	if len(list) != len(o) {
		return offset{}, fmt.Errorf("%d numbers, not [x, y]", len(list))
	}
	copy(o[:], list)
	return o, nil
}

func (o offset) value() any { return plainList(o[:]) }

// offsetAxisSlot is axis i of the offset s holds, writing the pair with the
// other axis as it stands.
func offsetAxisSlot(s slot[offset], i int) slot[float64] {
	return slot[float64]{
		read: func() (float64, bool, error) {
			o, set, err := s.lookup()
			return float64(o[i]), set, err
		},
		write: func(v float64) error {
			o, err := s.get()
			if err != nil {
				return err
			}
			o[i] = int64(math.Round(v))
			return s.set(o)
		},
		drop: s.unset,
		say:  s.unread,
	}
}

// wmOffset is the row of an [x, y] pixel offset, its sliders over lo to hi.
func wmOffset(path string, lo, hi float64) rowSpec {
	return wmField(path, func(r *rowSpec) {
		r.editor = func(k *kit, s valuePlace, _ config.FieldMeta) control {
			return newOffsetEditor(k, codedSlot(s, decodeOffset, offset.value), lo, hi)
		}
	})
}

// wmBorder is a border colour row.
func wmBorder(path string) rowSpec {
	return wmField(path, func(r *rowSpec) {
		r.fullWidth = true
		r.editor = func(k *kit, s valuePlace, _ config.FieldMeta) control { return wmBorderEditor(k, s, wmPath(path)) }
	})
}

// wmBorderEditor is the border editor of the key at path, its gradient
// taking as many colours as lys-wm's schema allows.
func wmBorderEditor(k *kit, s valuePlace, path []string) control {
	colors, ok := k.wm.schema.Field(append(slices.Clone(path), "colors"))
	if !ok {
		log.Panicf("settings: lys-wm's %s takes no colours", strings.Join(path, "."))
	}
	return newBorderEditor(k, borderSlot(s), colors)
}

// wmDisplayEditor is a display's name, picked from the connected ones or
// typed, empty for lys-wm's own choice.
func wmDisplayEditor(k *kit, s valuePlace, _ []string) control {
	return newChoiceEditor(k, slotOf[string](s), choiceSpec{list: k.lists[listMonitors], unset: unsetDefault})
}

// wmPathText is a file's path lys-wm reads, empty for none, saying so
// while empty.
func wmPathText(k *kit, s valuePlace, _ []string) control {
	c := newText(k, slotOf[string](s), true)
	c.root.SetPlaceholder(locale.T().Get("settings-file-path-placeholder"))
	return c
}

// wmItemEditors are the editors, by schema path, of the item keys whose
// form the schema's types alone do not settle.
var wmItemEditors = map[string]func(k *kit, s valuePlace, path []string) control{
	"outputs.[].reserved":      func(k *kit, s valuePlace, _ []string) control { return newSidesEditor(k, s, fourSides) },
	"workspaces.[].gaps.outer": func(k *kit, s valuePlace, _ []string) control { return newSidesEditor(k, s, oneOrFourSides) },
	"workspaces.[].output":     wmDisplayEditor,
	"outputs.[].mirror":        wmDisplayEditor,
	"outputs.[].icc":           wmPathText,
	"outputs.[].shader":        wmPathText,
	"scratchpads.[].size":      newPercentSizeEditor,
	"rules.[].border.active":   wmBorderEditor,
	"rules.[].border.inactive": wmBorderEditor,
}

// wmOwnPalette is the palette without the built-in names it holds
// unchanged, so writing it back never pins lys-wm's own colours.
func wmOwnPalette(s slot[map[string]any], builtIn map[string]any) slot[map[string]any] {
	own := mapped(s, func(all map[string]any) (map[string]any, error) {
		out := map[string]any{}
		for name, v := range all {
			if builtIn[name] != v {
				out[name] = v
			}
		}
		return out, nil
	}, func(own map[string]any) (map[string]any, error) { return own, nil })
	own.write = func(palette map[string]any) error {
		if len(palette) == 0 {
			return s.unset()
		}
		return s.set(palette)
	}
	return own
}
