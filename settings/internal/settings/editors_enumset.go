package settings

import (
	"log"
	"slices"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/ui/widget"
)

// enumList edits a list of an enum's variants as an ordered set: a row
// per variant with its switch and its moves, the list holding the
// switched-on variants in the rows' order, so none is listed twice.
var enumList = func(r *rowSpec) {
	r.fullWidth = true
	r.editor = func(k *kit, s valuePlace, meta config.FieldMeta) control {
		if meta.Elem == nil {
			log.Panicf("settings: %s is no list of an enum", r.path)
		}
		return newEnumSet(k, slotOf[[]string](s), *meta.Elem)
	}
}

// enumChips edits a list of an enum's variants whose order means
// nothing: a chip per variant, the list holding the chosen ones in the
// enum's order. The last least chosen chips cannot be let go.
type enumChips struct {
	onChips
	slot     slot[[]string]
	variants []string
	least    int
}

func newEnumChips(k *kit, s slot[[]string], elem config.FieldMeta, least int) *enumChips {
	c := &enumChips{slot: s, variants: elem.Variants, least: least}
	c.root = rootChips{newChipGroup(k, widget.ChooseMany, enumLabels(elem)), owned{c}}
	c.root.AddClass("enum-chips")
	c.root.OnChanged = func(int, bool) { c.commit() }
	c.refresh()
	return c
}

func (c *enumChips) commit() {
	checked := c.root.Checked()
	out := make([]string, len(checked))
	for i, at := range checked {
		out[i] = c.variants[at]
	}
	if err := c.slot.set(out); err != nil {
		c.refresh()
		return
	}
	c.fit(len(out))
}

func (c *enumChips) refresh() {
	listed := c.slot.shown()
	markChips(c.root.ChoiceChips, func(i int) bool { return slices.Contains(listed, c.variants[i]) })
	c.fit(len(c.root.Checked()))
}

func (c *enumChips) fit(chosen int) {
	for i := range c.root.Len() {
		chip := c.root.Chip(i)
		chip.SetEnabled(!chip.Checked() || chosen > c.least)
	}
}

// enumSet is enumList's editor: a line per variant, read by its label,
// its moves after it and its switch last, ending on the control edge as
// every switch of a list does.
type enumSet struct {
	onBox
	k        *kit
	slot     slot[[]string]
	labels   map[string]string
	order    []string
	rows     *widgets.KeptRows[string, string]
	switches map[string]*widget.Switch
	arrows   map[string][2]*widget.Button
}

func newEnumSet(k *kit, s slot[[]string], elem config.FieldMeta) *enumSet {
	c := &enumSet{k: k, slot: s, labels: map[string]string{}, switches: map[string]*widget.Switch{}, arrows: map[string][2]*widget.Button{}}
	c.rows = widgets.WholeRows(c.row)
	c.root = rootBox{widget.NewBox(widget.Column, 0, 0), owned{c}}
	c.root.AddClass("enum-set")
	for i, label := range enumLabels(elem) {
		c.labels[elem.Variants[i]] = label
	}
	c.order = setOrder(elem.Variants, s.shown())
	c.rebuild()
	return c
}

// setOrder is the listed variants in their order, then the others in
// the enum's.
func setOrder(variants, listed []string) []string {
	out := slices.Clone(listed)
	for _, v := range variants {
		if !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	return out
}

func (c *enumSet) chosen() []string {
	listed := c.slot.shown()
	out := make([]string, 0, len(c.order))
	for _, v := range c.order {
		if slices.Contains(listed, v) {
			out = append(out, v)
		}
	}
	return out
}

// rebuild lays the rows out in their order, each switched as the list says.
func (c *enumSet) rebuild() {
	listed := c.slot.shown()
	c.root.SetChildren(c.rows.Of(c.order)...)
	for i, v := range c.order {
		showOn(c.switches[v], slices.Contains(listed, v))
		c.arrows[v][0].SetEnabled(i > 0)
		c.arrows[v][1].SetEnabled(i < len(c.order)-1)
	}
}

func (c *enumSet) row(v string) widget.Widget {
	sw := widget.NewSwitch(false)
	sw.SetAccessibleName(c.labels[v])
	sw.OnChanged = func(bool) { c.commit() }
	row := gapBox(widget.Row)
	row.AddClass("enum-set-row")
	label := c.k.label(c.labels[v])
	label.SetWrap(true)
	row.AppendAligned(label, true, widget.AlignCenter)
	up, down := c.k.moveButtons(func(by int) { c.move(v, by) })
	row.AppendAligned(up, false, widget.AlignCenter)
	row.AppendAligned(down, false, widget.AlignCenter)
	row.AppendAligned(sw, false, widget.AlignCenter)
	c.switches[v], c.arrows[v] = sw, [2]*widget.Button{up, down}
	return c.k.commandBox(row)
}

func (c *enumSet) commit() {
	out := make([]string, 0, len(c.order))
	for _, v := range c.order {
		if c.switches[v].On() {
			out = append(out, v)
		}
	}
	c.slot.commit(c, out)
}

func (c *enumSet) move(v string, delta int) {
	i := slices.Index(c.order, v)
	j := i + delta
	if j < 0 || j >= len(c.order) {
		return
	}
	c.order[i], c.order[j] = c.order[j], c.order[i]
	c.rebuild()
	c.commit()
}

// refresh follows an outside change: the rows reorder and switch to the
// stored list when it is not what they hold.
func (c *enumSet) refresh() {
	listed := c.slot.shown()
	if slices.Equal(listed, c.chosen()) && c.switchesMatch(listed) {
		return
	}
	c.order = setOrder(c.order, listed)
	c.rebuild()
}

func (c *enumSet) switchesMatch(listed []string) bool {
	for _, v := range c.order {
		if c.switches[v].On() != slices.Contains(listed, v) {
			return false
		}
	}
	return true
}
