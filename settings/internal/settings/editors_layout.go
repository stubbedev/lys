package settings

import (
	"fmt"
	"log"
	"reflect"
	"slices"
	"sync"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

const (
	zoneLeft = iota
	zoneCenter
	zoneRight
	zoneCount
)

var zoneKeys = [zoneCount]string{"settings-layout-zone-left", "settings-layout-zone-center", "settings-layout-zone-right"}

const (
	groupNameChars    = 6
	groupNameMaxChars = 10
)

const modulePickerListPx = 300

var layoutRow = func(r *rowSpec) {
	r.fullWidth = true
	r.editor = func(k *kit, s valuePlace, _ config.FieldMeta) control {
		return newLayoutEditor(k, layoutSlot(k.store, s))
	}
}

type layoutEditor struct {
	onBox
	k       *kit
	slot    slot[[]config.BarLayout]
	tabs    *widget.ToggleGroup
	names   []*widget.Label
	at      int
	monitor *layoutChoice
	extends *layoutChoice
	show    *widget.Switch
	hidden  *widget.Label
	columns [zoneCount]*widget.Box
	boxes   [zoneCount]*widget.ChipBox
	modules widgets.Kept[config.BarModule, *widget.Chip]
	chips   widgets.Kept[*config.BarGroup, *groupChip]
	header  *reflow
	preview *livePreview
	body    *reflow
	layouts []config.BarLayout
	zones   map[*widget.ChipBox]*zoneView
	groups  map[*widget.ChipBox]*config.BarGroup
	members map[*widget.Chip]*widget.ChipBox
}

type zoneRef struct{ card, zone int }

// zoneView is a zone's chip box's place in the layouts, its head, and
// the button there gathering the status modules it lists on their own,
// nil while it lists none to gather.
type zoneView struct {
	at     zoneRef
	head   *widget.Box
	gather *widget.Button
}

// listRef addresses a list of layout items across a rebuild: a zone's
// own items, or with group not zoneItems the members of the group at
// that index of the zone.
type listRef struct {
	zone  zoneRef
	group int
}

// zoneItems is the listRef group of a zone's own items.
const zoneItems = -1

// loneStatus reports whether item is a status module listed on its own,
// in no group.
func loneStatus(item config.BarItem) bool { return !item.IsGroup() && item.Module.IsStatus() }

// isStatusGroup reports whether item is a group named as the status
// group.
func isStatusGroup(item config.BarItem) bool {
	return item.IsGroup() && item.Group.Name == config.StatusGroupName
}

// gatherStatus is items with the status modules it lists on their own
// and the members of its status groups gathered, in their order, into
// one status group where the first of them stood.
func gatherStatus(items []config.BarItem) []config.BarItem {
	out := make([]config.BarItem, 0, len(items))
	var members []config.BarItem
	at := -1
	for _, item := range items {
		switch {
		case isStatusGroup(item):
			members = append(members, item.Group.Modules...)
		case loneStatus(item):
			members = append(members, item)
		default:
			out = append(out, item)
			continue
		}
		if at < 0 {
			at = len(out)
			out = append(out, config.BarItem{})
		}
	}
	if at >= 0 {
		out[at] = config.BarItem{Group: &config.BarGroup{Name: config.StatusGroupName, Modules: members}}
	}
	return out
}

// barLayoutTabs styles the tabs switching between the bar's layouts.
const barLayoutTabs = "bar-layout-tabs"

func newLayoutEditor(k *kit, s slot[[]config.BarLayout]) *layoutEditor {
	c := &layoutEditor{k: k, slot: s}
	c.root = rootBox{gapBox(widget.Column), owned{c}}
	c.root.AddClass("bar-layout-control")
	c.tabs = widget.NewToggleGroup()
	c.tabs.AddClass(barLayoutTabs)
	add := k.addButton("settings-layout-add", func() {
		c.layouts = append(c.layouts, config.BarLayout{Monitor: c.unusedMonitor(), Show: true})
		c.at = len(c.layouts) - 1
		c.commit()
		c.rebuild()
	})
	tabRow := gapBox(widget.Row)
	tabRow.AppendAligned(c.tabs, false, widget.AlignFill)
	tabRow.AppendAligned(add, false, widget.AlignCenter)
	c.header = newReflow(widget.Current().Spacing)
	c.header.AddClass("layout-card-header")
	c.preview = newLivePreview(k, "settings-bar-preview", []string{"bar", "modules", "thresholds"}, previewDrawing{
		draw: func(k *kit, cfg *config.Config, font render.Font) widget.Widget {
			return drawBarOnScreen(k, cfg, font, c.shownMonitor())
		},
		beside: func() any { return c.shownMonitor() },
	})
	c.body = newReflow(widget.Current().Spacing)
	c.body.AddClass("layout-card-body")
	c.body.setEven()
	c.zones = map[*widget.ChipBox]*zoneView{}
	c.groups = map[*widget.ChipBox]*config.BarGroup{}
	c.members = map[*widget.Chip]*widget.ChipBox{}
	c.fillHeader()
	c.fillBody()
	c.root.Append(tabRow, false)
	c.root.Append(c.header, false)
	c.root.Append(c.preview.widget(), false)
	c.root.Append(c.body, false)
	c.layouts = c.slot.shown()
	c.rebuild()
	return c
}

func (c *layoutEditor) shownMonitor() string {
	if c.at < len(c.layouts) {
		return c.layouts[c.at].Monitor
	}
	return everyMonitor
}

// layoutSlot is the bar's layouts, at at in s, each read a copy the caller
// owns.
func layoutSlot(s store, at valuePlace) slot[[]config.BarLayout] {
	return slot[[]config.BarLayout]{
		at: at,
		read: func() ([]config.BarLayout, bool, error) {
			return cloneLayouts(s.config(barLayoutPath).Bar.Layout), true, nil
		},
		write: func(layouts []config.BarLayout) error { return at.set(config.Encode(layouts)) },
	}
}

func cloneLayouts(layouts []config.BarLayout) []config.BarLayout {
	out := slices.Clone(layouts)
	for i := range out {
		out[i].Left = cloneItems(out[i].Left)
		out[i].Center = cloneItems(out[i].Center)
		out[i].Right = cloneItems(out[i].Right)
	}
	return out
}

func cloneItems(items []config.BarItem) []config.BarItem {
	out := slices.Clone(items)
	for i := range out {
		if g := out[i].Group; g != nil {
			out[i].Group = &config.BarGroup{Name: g.Name, Modules: slices.Clone(g.Modules)}
		}
	}
	return out
}

func (c *layoutEditor) commit() { c.slot.commit(c, c.layouts) }

func (c *layoutEditor) refresh() {
	if stored := c.slot.shown(); !reflect.DeepEqual(config.Encode(c.layouts), config.Encode(stored)) {
		c.adoptGroups(stored)
		c.layouts = stored
		c.rebuild()
	}
	c.preview.configChanged()
}

func (c *layoutEditor) zone(i, z int) *[]config.BarItem {
	return layoutZone(&c.layouts[i], z)
}

func layoutZone(l *config.BarLayout, z int) *[]config.BarItem {
	switch z {
	case zoneLeft:
		return &l.Left
	case zoneCenter:
		return &l.Center
	}
	return &l.Right
}

func (c *layoutEditor) rebuild() {
	c.at = min(c.at, max(len(c.layouts)-1, 0))
	c.tabs.OnChanged = nil
	if len(c.names) > len(c.layouts) {
		c.tabs.Clear()
		c.names = nil
	}
	for i, l := range c.layouts {
		if i == len(c.names) {
			c.names = append(c.names, c.k.label(""))
			c.tabs.Append(c.names[i])
		}
		c.names[i].SetText(monitorLabel(l.Monitor))
	}
	c.tabs.SetActive(c.at)
	c.tabs.OnChanged = c.showLayout
	c.showCard()
}

// adoptGroups has the groups of stored that the layouts held already, by
// their zone and name, be those held, so the chips of both stay.
func (c *layoutEditor) adoptGroups(stored []config.BarLayout) {
	for i := range min(len(c.layouts), len(stored)) {
		for z := range zoneCount {
			held := slices.Clone(*c.zone(i, z))
			items := *layoutZone(&stored[i], z)
			for j, item := range items {
				if !item.IsGroup() {
					continue
				}
				at := slices.IndexFunc(held, func(h config.BarItem) bool { return h.IsGroup() && h.Group.Name == item.Group.Name })
				if at < 0 {
					continue
				}
				held[at].Group.Modules = item.Group.Modules
				items[j] = held[at]
				held = slices.Delete(held, at, at+1)
			}
		}
	}
}

func (c *layoutEditor) showLayout(i int) {
	c.at = i
	c.showCard()
	c.preview.configChanged()
}

// showCard shows the layout chosen in the card, whose parts stay.
func (c *layoutEditor) showCard() {
	has := len(c.layouts) > 0
	c.header.SetVisible(has)
	c.body.SetVisible(has)
	if !has {
		return
	}
	c.showHeader()
	c.showBody()
}

// fillHeader heads the card: its display, the layout it starts
// from and whether it shows, each read by its label, then its removal;
// the start's choice takes the line's spare width, so Show and the
// removal end on the card's edge. A card too narrow for them side by
// side stacks them, each label over its control, as a form's row does.
func (c *layoutEditor) fillHeader() {
	t := locale.T()
	c.monitor = newLayoutChoice(c.k, func(v string) {
		c.layouts[c.at].Monitor = v
		c.commit()
		c.rebuild()
	})
	c.monitor.pick.AddClass("layout-monitor-input")
	c.monitor.pick.SetAccessibleName(t.Get("settings-layout-monitor-label"))
	c.extends = newLayoutChoice(c.k, func(v string) {
		c.layouts[c.at].Extends = nil
		if v != "" {
			c.layouts[c.at].Extends = &v
		}
		c.commit()
	})
	c.extends.pick.AddClass("layout-extends-input")
	c.extends.pick.SetAccessibleName(t.Get("settings-layout-extends-label"))
	c.show = widget.NewSwitch(false)
	c.show.AddClass("layout-show-toggle")
	c.show.SetAccessibleName(t.Get("settings-layout-show-label"))
	c.show.OnChanged = func(on bool) {
		c.layouts[c.at].Show = on
		c.commit()
		c.showCard()
	}
	remove := c.k.removeButton("settings-list-remove", func() { c.removeLayout(c.at) })
	label := func(key string) aligned { return c.k.label(t.Get(key), "layout-extends-label", css.DimLabel) }
	c.header.add(label("settings-layout-monitor-label"), false, widget.AlignCenter)
	c.header.add(c.monitor.pick, false, widget.AlignCenter)
	c.header.add(label("settings-layout-extends-label"), false, widget.AlignCenter)
	c.header.add(c.extends.pick, true, widget.AlignCenter)
	c.header.add(label("settings-layout-show-label"), false, widget.AlignCenter)
	c.header.add(c.show, false, widget.AlignCenter)
	c.header.add(remove, false, widget.AlignCenter)
}

func (c *layoutEditor) showHeader() {
	l := c.layouts[c.at]
	c.monitor.show(layoutMonitorChoices(c.k.lists[listMonitors], l.Monitor), l.Monitor)
	extends, _ := l.ExtendsName()
	c.extends.show(c.extendsChoices(c.at), extends)
	showOn(c.show, l.Show)
}

// fillBody builds what the card's body shows: a layout's zones, or that it
// is hidden.
func (c *layoutEditor) fillBody() {
	c.hidden = c.k.label(locale.T().Get("settings-layout-hidden"), "layout-hidden-label", css.DimLabel)
	c.hidden.SetAlignment(render.AlignCenter)
	for z := range zoneCount {
		c.boxes[z] = widget.NewChipBox()
		c.columns[z] = c.zoneColumn(z, c.boxes[z])
	}
}

func (c *layoutEditor) showBody() {
	if !c.layouts[c.at].Show {
		c.layBody(c.hidden)
		return
	}
	c.layBody(c.columns[zoneLeft], c.columns[zoneCenter], c.columns[zoneRight])
	clear(c.groups)
	clear(c.members)
	var chips [zoneCount][]*widget.Chip
	for z := range zoneCount {
		chips[z] = c.chipsOf(*c.zone(c.at, z))
	}
	c.modules.Settle()
	c.chips.Settle()
	for z, box := range c.boxes {
		layChips(box, chips[z])
		c.zones[box].at.card = c.at
		c.syncGather(box)
	}
}

// layBody makes parts the body's, unless they are.
func (c *layoutEditor) layBody(parts ...aligned) {
	if slices.EqualFunc(c.body.parts, parts, func(p reflowPart, w aligned) bool { return p.w == w }) {
		return
	}
	c.body.clear()
	for _, w := range parts {
		c.body.add(w, true, widget.AlignFill)
	}
}

func monitorLabel(name string) string {
	if name == everyMonitor {
		return locale.T().Get("settings-monitors-all")
	}
	return name
}

func layoutMonitorChoices(monitors lister, own string) []choice {
	out := []choice{{value: everyMonitor, label: monitorLabel(everyMonitor)}}
	for _, ch := range monitors() {
		if ch.value != "" && ch.value != everyMonitor {
			out = append(out, choice{value: ch.value, label: ch.value})
		}
	}
	if !slices.ContainsFunc(out, func(ch choice) bool { return ch.value == own }) {
		out = append(out, choice{value: own, label: locale.T().Get("settings-layout-monitor-away", i18n.Str("name", own))})
	}
	return out
}

func (c *layoutEditor) extendsChoices(i int) []choice {
	t := locale.T()
	out := []choice{{value: "", label: t.Get("settings-layout-extends-none")}}
	for j, l := range c.layouts {
		if j == i || l.Monitor == c.layouts[i].Monitor || slices.ContainsFunc(out, func(ch choice) bool { return ch.value == l.Monitor }) {
			continue
		}
		out = append(out, choice{value: l.Monitor, label: monitorLabel(l.Monitor)})
	}
	if name, ok := c.layouts[i].ExtendsName(); ok && !slices.ContainsFunc(out, func(ch choice) bool { return ch.value == name }) {
		out = append(out, choice{value: name, label: t.Get("settings-layout-extends-missing", i18n.Str("name", monitorLabel(name)))})
	}
	return out
}

func (c *layoutEditor) unusedMonitor() string {
	for _, ch := range layoutMonitorChoices(c.k.lists[listMonitors], everyMonitor)[1:] {
		if !slices.ContainsFunc(c.layouts, func(l config.BarLayout) bool { return l.Monitor == ch.value }) {
			return ch.value
		}
	}
	return everyMonitor
}

// layoutChoice is a dropdown of choices, which follow the displays and the
// layouts, set hearing a pick of another than the one shown.
type layoutChoice struct {
	pick    *choicePick
	choices []choice
	current string
}

func newLayoutChoice(k *kit, set func(value string)) *layoutChoice {
	d := &layoutChoice{pick: newDropdownPick(k, nil, -1)}
	d.pick.OnSelect = func(i int) {
		if v := d.choices[i].value; v != d.current {
			d.current = v
			set(v)
		}
	}
	return d
}

func (d *layoutChoice) show(choices []choice, current string) {
	labels := make([]string, len(choices))
	for i, ch := range choices {
		labels[i] = ch.label
	}
	at := slices.IndexFunc(choices, func(ch choice) bool { return ch.value == current })
	if at < 0 {
		log.Panicf("settings: the layout choice %q is not among %v", current, labels)
	}
	d.choices, d.current = choices, current
	d.pick.setLabels(labels, at)
}

// zoneColumn is the card's zone z over its chips.
func (c *layoutEditor) zoneColumn(z int, chips *widget.ChipBox) *widget.Box {
	t := locale.T()
	column := gapBox(widget.Column)
	column.AddClass("layout-zone")
	chips.OnMoved = func(src *widget.ChipBox, from, to int) { c.moved(src, from, chips, to) }
	chips.AddClass("layout-zone-items")
	var addModule *widget.Button
	addModule = c.k.addButton("settings-layout-add-module", func() {
		c.pickModule(addModule, func(m config.BarModule) {
			items := c.zone(c.at, z)
			*items = append(*items, config.BarItem{Module: m})
			c.commit()
			c.showCard()
		})
	})
	addGroup := c.k.iconButton(symbolic.Layers, "settings-layout-add-group", func() {
		items := c.zone(c.at, z)
		*items = append(*items, config.BarItem{Group: &config.BarGroup{Name: t.Get("settings-layout-default-group")}})
		c.commit()
		c.showCard()
	})
	head := gapBox(widget.Row)
	head.AppendAligned(c.k.label(t.Get(zoneKeys[z]), "layout-zone-label", css.CaptionHeading, css.DimLabel), true, widget.AlignCenter)
	head.AppendAligned(addModule, false, widget.AlignCenter)
	head.AppendAligned(addGroup, false, widget.AlignCenter)
	c.zones[chips] = &zoneView{at: zoneRef{zone: z}, head: head}
	column.Append(head, false)
	column.Append(chips, true)
	return column
}

// syncGather gives the zone's head the gather button while the zone
// lists a status module on its own and no other zone of its layout holds
// the status group, whose name, its CSS ID, is the layout's one. It
// stands after the zone's name, ahead of the add buttons, so they end on
// the zone's edge in every zone whether it shows or not.
func (c *layoutEditor) syncGather(box *widget.ChipBox) {
	v := c.zones[box]
	gathers := slices.ContainsFunc(*c.zone(v.at.card, v.at.zone), loneStatus)
	for z := range zoneCount {
		if z != v.at.zone && slices.ContainsFunc(*c.zone(v.at.card, z), isStatusGroup) {
			gathers = false
		}
	}
	switch {
	case gathers && v.gather == nil:
		v.gather = c.k.iconButton(symbolic.Activity, "settings-layout-group-status", func() {
			items := c.zone(v.at.card, v.at.zone)
			*items = gatherStatus(*items)
			c.commit()
			c.showCard()
		})
		v.head.InsertAligned(1, v.gather, false, widget.AlignCenter)
	case !gathers && v.gather != nil:
		v.head.Remove(v.gather)
		v.gather = nil
	}
}

// chipsOf are the chips of items, those shown before staying.
func (c *layoutEditor) chipsOf(items []config.BarItem) []*widget.Chip {
	out := make([]*widget.Chip, len(items))
	for i, item := range items {
		if !item.IsGroup() {
			out[i] = c.modules.Part(item.Module, func() *widget.Chip {
				chip := c.moduleChip(item.Module)
				chip.SetDismiss(chipRemoveName(locale.T()), func() { c.removeItem(chip) })
				return chip
			})
			continue
		}
		g := c.chips.Part(item.Group, func() *groupChip { return c.groupChip(item.Group) })
		c.groups[g.members], c.members[g.chip] = item.Group, g.members
		layChips(g.members, c.chipsOf(item.Group.Modules))
		out[i] = g.chip
	}
	return out
}

// groupChip is a group's chip and the box of its members in it.
type groupChip struct {
	chip    *widget.Chip
	members *widget.ChipBox
}

func (c *layoutEditor) groupChip(g *config.BarGroup) *groupChip {
	chip := widget.NewChip(c.k.face, g.Name)
	chip.AddClass(layoutGroupClass)
	members := widget.NewChipBox()
	members.AddClass("layout-group-members")
	members.OnMoved = func(src *widget.ChipBox, from, to int) { c.moved(src, from, members, to) }
	members.Accepts = func(ch *widget.Chip) bool {
		_, group := c.members[ch]
		return !group
	}
	ungroup := c.k.textButton(roleQuiet, locale.T().Get("settings-layout-ungroup"), func() { c.ungroup(g) })
	ungroup.AddClass("layout-ungroup")
	ungroup.SetHAlign(widget.AlignStart)
	chip.SetContent(c.groupTitle(chip, g))
	chip.AppendBelow(members)
	chip.AppendBelow(ungroup)
	chip.SetDismiss(chipRemoveName(locale.T()), func() { c.removeItem(chip) })
	return &groupChip{chip, members}
}

// layoutGroupClass styles a group's chip as a card holding its members,
// where a chip's pill shape would round a tall group into a circle.
const layoutGroupClass = "layout-group"

// groupTitle heads a group's chip: the entry naming g and the button
// adding a module to it.
func (c *layoutEditor) groupTitle(chip *widget.Chip, g *config.BarGroup) widget.Widget {
	name := c.k.entry()
	name.AddClass("group-name-entry")
	name.SetWidthChars(groupNameChars, groupNameMaxChars)
	name.SetText(g.Name)
	name.OnChanged = func(text string) {
		if g.Name != text {
			g.Name = text
			chip.SetText(text)
			c.commit()
		}
	}
	var add *widget.Button
	add = c.k.addButton("settings-layout-add-module", func() {
		c.pickModule(add, func(mod config.BarModule) { c.addGroupModule(g, mod) })
	})
	title := gapBox(widget.Row)
	title.AppendAligned(name, false, widget.AlignCenter)
	title.Append(widget.NewSpacer(0, 0), true)
	title.AppendAligned(add, false, widget.AlignCenter)
	return title
}

// groupAt is the zone of the shown card holding g and g's index in it.
func (c *layoutEditor) groupAt(g *config.BarGroup) (zoneRef, int) {
	for z := range zoneCount {
		at := zoneRef{c.at, z}
		if i := slices.IndexFunc(*c.zone(at.card, at.zone), func(item config.BarItem) bool { return item.Group == g }); i >= 0 {
			return at, i
		}
	}
	panic(fmt.Sprintf("settings: the layout group %q is in no zone", g.Name))
}

// place is the chip box holding chip and its index there.
func (c *layoutEditor) place(chip *widget.Chip) (*widget.ChipBox, int) {
	for box := range c.zones {
		if i := box.IndexOf(chip); i >= 0 {
			return box, i
		}
	}
	for box := range c.groups {
		if i := box.IndexOf(chip); i >= 0 {
			return box, i
		}
	}
	panic(fmt.Sprintf("settings: layout chip %q is in no chip box", chip.Text()))
}

// items is the list of layout items box shows.
func (c *layoutEditor) items(box *widget.ChipBox) *[]config.BarItem {
	if v, ok := c.zones[box]; ok {
		return c.zone(v.at.card, v.at.zone)
	}
	if g, ok := c.groups[box]; ok {
		return &g.Modules
	}
	panic("settings: a chip box no layout zone or group holds")
}

// refOf is the address of the list box shows.
func (c *layoutEditor) refOf(box *widget.ChipBox) listRef {
	if v, ok := c.zones[box]; ok {
		return listRef{zone: v.at, group: zoneItems}
	}
	at, i := c.groupAt(c.groups[box])
	return listRef{zone: at, group: i}
}

// resolve is the list ref addresses, while its layout and its group are
// still there.
func (c *layoutEditor) resolve(ref listRef) (*[]config.BarItem, bool) {
	if ref.zone.card >= len(c.layouts) {
		return nil, false
	}
	items := c.zone(ref.zone.card, ref.zone.zone)
	if ref.group == zoneItems {
		return items, true
	}
	if ref.group >= len(*items) || !(*items)[ref.group].IsGroup() {
		return nil, false
	}
	return &(*items)[ref.group].Group.Modules, true
}

// addGroupModule puts module mod at the end of group g.
func (c *layoutEditor) addGroupModule(g *config.BarGroup, mod config.BarModule) {
	g.Modules = append(g.Modules, config.BarItem{Module: mod})
	c.commit()
	c.showCard()
}

// ungroup dissolves group g into its members, which take its place, its
// Undo gathering them back into it.
func (c *layoutEditor) ungroup(g *config.BarGroup) {
	at, i := c.groupAt(g)
	items := c.zone(at.card, at.zone)
	members := slices.Clone(g.Modules)
	*items = slices.Replace(*items, i, i+1, members...)
	c.commit()
	c.showCard()
	c.k.offerUndo(g.Name, func() { c.regroup(at, i, g.Name, members) })
}

// regroup puts the group name of members back at i of the zone at, while
// the zone still lists those members there.
func (c *layoutEditor) regroup(at zoneRef, i int, name string, members []config.BarItem) {
	items, ok := c.resolve(listRef{zone: at, group: zoneItems})
	if !ok || i+len(members) > len(*items) || !slices.Equal((*items)[i:i+len(members)], members) {
		log.Printf("settings: undo ungrouping %q at %v %d: its members moved", name, at, i)
		return
	}
	*items = slices.Replace(*items, i, i+len(members), config.BarItem{Group: &config.BarGroup{Name: name, Modules: slices.Clone(members)}})
	c.commit()
	c.showCard()
}

// removeLayout takes layout i away, its Undo putting it back where it
// stood and showing it.
func (c *layoutEditor) removeLayout(i int) {
	l := c.layouts[i]
	c.layouts = slices.Delete(c.layouts, i, i+1)
	c.commit()
	c.rebuild()
	c.k.offerUndo(monitorLabel(l.Monitor), func() {
		c.layouts = insertAt(c.layouts, i, l)
		c.at = min(i, len(c.layouts)-1)
		c.commit()
		c.rebuild()
	})
}

// removeItem takes chip's item out of its zone or its group, its Undo
// putting it back at its place while that list is still there.
func (c *layoutEditor) removeItem(chip *widget.Chip) {
	box, i := c.place(chip)
	ref := c.refOf(box)
	items := c.items(box)
	gone := (*items)[i]
	*items = slices.Delete(*items, i, i+1)
	c.commit()
	c.showCard()
	c.k.offerUndo(chip.Text(), func() { c.restoreItem(ref, i, gone) })
}

// restoreItem puts item back at i of the list ref addresses.
func (c *layoutEditor) restoreItem(ref listRef, i int, item config.BarItem) {
	items, ok := c.resolve(ref)
	if !ok {
		log.Printf("settings: undo the bar item at %v: its layout or group is gone", ref)
		return
	}
	*items = insertAt(*items, i, item)
	c.commit()
	c.showCard()
}

// moved puts the item of the chip at from of src where the drop landed
// in dst, the chip boxes having moved the chip: within a zone or a
// group, between zones, out of a group or into one.
func (c *layoutEditor) moved(src *widget.ChipBox, from int, dst *widget.ChipBox, to int) {
	source := c.items(src)
	item := (*source)[from]
	*source = slices.Delete(*source, from, from+1)
	target := c.items(dst)
	*target = slices.Insert(*target, to, item)
	c.commit()
	for box := range c.zones {
		c.syncGather(box)
	}
}

func (c *layoutEditor) moduleNames() []string {
	names := make([]string, 0, len(config.BuiltinModules))
	for _, m := range config.BuiltinModules {
		names = append(names, string(m))
	}
	for _, m := range c.k.store.config(customModulesPath).Custom {
		names = append(names, string(config.CustomModule(m.Id)))
	}
	return names
}

func moduleKey(m config.BarModule) string {
	if _, ok := m.CustomID(); ok {
		return "settings-module-custom"
	}
	return "settings-module-" + string(m)
}

func moduleTitle(m config.BarModule) string {
	t := locale.T()
	if id, ok := m.CustomID(); ok {
		return t.Get(moduleKey(m), i18n.Str("id", id))
	}
	return t.Get(moduleKey(m))
}

func moduleDescription(m config.BarModule) string { return description(moduleKey(m)) }

func (c *layoutEditor) pickModule(anchor widget.Widget, pick func(config.BarModule)) *searchPicker {
	if c.k.pickers == nil {
		return nil
	}
	return openSearchPicker(c.k, anchor, c.moduleNames(), pickerSpec{
		class: "module-picker-popover", placeholder: "settings-layout-search", maxH: modulePickerListPx, searchEntry: true,
		row: func(k *kit, name string) widget.Widget {
			return moduleFace(k, config.BarModule(name))
		},
		text: func(name string) string {
			m := config.BarModule(name)
			return moduleTitle(m) + " " + name + " " + moduleDescription(m)
		},
	}, func(name string) {
		var m config.BarModule
		if m.UnmarshalConfig(name) == nil {
			pick(m)
		}
	})
}

const customModulesID = "custom"

var barItemPages = sync.OnceValue(func() []pageSpec { return modulePages(nil, parts{}) })

// moduleIcon is the icon of the bar item page setting m.
func moduleIcon(m config.BarModule) (string, bool) {
	for _, p := range barItemPages() {
		if p.barItem(m) {
			return p.icon, true
		}
	}
	return "", false
}

func moduleFace(k *kit, m config.BarModule) widget.Widget {
	row := gapBox(widget.Row)
	if icon, ok := moduleIcon(m); ok {
		row.AppendAligned(k.icon(icon), false, widget.AlignCenter)
	}
	text := widget.NewBox(widget.Column, 0, 0)
	text.Append(k.label(moduleTitle(m)), false)
	text.Append(k.label(moduleDescription(m), "module-description", css.Caption, css.DimLabel), false)
	row.AppendAligned(text, true, widget.AlignCenter)
	return row
}

func (c *layoutEditor) moduleChip(m config.BarModule) *widget.Chip {
	chip := widget.NewChip(c.k.face, moduleTitle(m))
	chip.SetTooltip(moduleDescription(m))
	if icon, ok := moduleIcon(m); ok {
		chip.SetLeading(c.k.icon(icon))
	}
	return chip
}
