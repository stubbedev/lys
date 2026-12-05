package settings

import (
	"fmt"
	"log"
	"reflect"
	"slices"
	"sync"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/shell/barview"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"

	"github.com/stubbedev/lys/settings/internal/locale"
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
	r.editor = func(k *kit, s slot, _ config.FieldMeta) control { return newLayoutEditor(k, s) }
}

type layoutEditor struct {
	*widget.Box
	k       *kit
	slot    slot
	tabs    *widget.ToggleGroup
	at      int
	header  *widget.Box
	preview *livePreview
	body    *reflow
	layouts []config.BarLayout
	zones   map[*widget.ChipBox]zoneRef
	spans   map[*widget.ChipBox][]zoneSpan
}

type zoneRef struct{ card, zone int }

// zoneSpan is the config items one chip of a zone stands for: one item,
// or the run of adjacent status modules the bar forms into one status
// group. status marks the latter, whose members the config holds as
// separate items, and name is the ID the bar gives the group.
type zoneSpan struct {
	from, count int
	status      bool
	name        string
}

// layoutChip is one chip of a zone: the item shown, whether its group is
// the status group the bar forms of a run of status modules, and how many
// config items it stands for.
type layoutChip struct {
	item   config.BarItem
	status bool
	count  int
}

// name is the ID the bar gives the chip's group, "" for a module.
func (lc layoutChip) name() string {
	if lc.item.IsGroup() {
		return lc.item.Group.Name
	}
	return ""
}

// layoutChips is what a zone shows: its items as the bar lays them out,
// each run of adjacent status modules collapsed into the one status group
// the bar forms of it (barview.StatusGroupItems), so a status module the
// section sets apart stays a chip of its own.
func layoutChips(items []config.BarItem) []layoutChip {
	named := make(map[*config.BarGroup]bool, len(items))
	for _, item := range items {
		if item.IsGroup() {
			named[item.Group] = true
		}
	}
	shown := barview.StatusGroupItems(items)
	out := make([]layoutChip, 0, len(shown))
	for _, item := range shown {
		chip := layoutChip{item: item, count: 1}
		if item.IsGroup() && !named[item.Group] {
			chip.status = true
			chip.count = len(item.Group.Modules)
		}
		out = append(out, chip)
	}
	return out
}

// barLayoutTabs styles the tabs switching between the bar's layouts.
const barLayoutTabs = "bar-layout-tabs"

func newLayoutEditor(k *kit, s slot) *layoutEditor {
	c := &layoutEditor{Box: gapBox(widget.Column), k: k, slot: s}
	c.AddClass("bar-layout-control")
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
	c.header = gapBox(widget.Row)
	c.header.AddClass("layout-card-header")
	c.preview = newLivePreview(k, "settings-bar-preview", func(k *kit, cfg *config.Config, font render.Font) widget.Widget {
		return drawBarOnScreen(k, cfg, font, c.shownMonitor())
	})
	c.body = newReflow(widget.Current().Spacing)
	c.body.AddClass("layout-card-body")
	c.body.setEven()
	c.Append(tabRow, false)
	c.Append(c.header, false)
	c.Append(c.preview, false)
	c.Append(c.body, false)
	c.layouts = c.stored()
	c.rebuild()
	return c
}

func (c *layoutEditor) shownMonitor() string {
	if c.at < len(c.layouts) {
		return c.layouts[c.at].Monitor
	}
	return everyMonitor
}

func (c *layoutEditor) stored() []config.BarLayout {
	out := slices.Clone(c.k.store.svc.Config().Bar.Layout)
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

func (c *layoutEditor) commit() { _ = c.slot.set(config.Encode(c.layouts)) }

func (c *layoutEditor) refresh() {
	if !reflect.DeepEqual(config.Encode(c.layouts), config.Plain(c.slot.get())) {
		c.layouts = c.stored()
		c.rebuild()
	}
	c.preview.configChanged()
}

func (c *layoutEditor) zone(i, z int) *[]config.BarItem {
	l := &c.layouts[i]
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
	c.tabs.Clear()
	for _, l := range c.layouts {
		c.tabs.Append(c.k.label(monitorLabel(l.Monitor)))
	}
	c.tabs.SetActive(c.at)
	c.tabs.OnChanged = c.show
	c.showCard()
}

func (c *layoutEditor) show(i int) {
	c.at = i
	c.showCard()
	c.preview.configChanged()
}

func (c *layoutEditor) showCard() {
	c.header.Clear()
	c.body.clear()
	c.zones = map[*widget.ChipBox]zoneRef{}
	c.spans = map[*widget.ChipBox][]zoneSpan{}
	if len(c.layouts) == 0 {
		return
	}
	c.fillHeader(c.at)
	c.fillBody(c.at)
}

func (c *layoutEditor) fillHeader(i int) {
	t := locale.T()
	l := &c.layouts[i]
	monitor := c.choiceDropdown(layoutMonitorChoices(l.Monitor), l.Monitor, func(v string) {
		c.layouts[i].Monitor = v
		c.commit()
		c.rebuild()
	})
	monitor.AddClass("layout-monitor-input")
	monitor.SetAccessibleName(t.Get("settings-layout-monitor-label"))
	extendsValue := ""
	if name, ok := l.ExtendsName(); ok {
		extendsValue = name
	}
	extends := c.choiceDropdown(c.extendsChoices(i), extendsValue, func(v string) {
		c.layouts[i].Extends = nil
		if v != "" {
			c.layouts[i].Extends = &v
		}
		c.commit()
	})
	extends.AddClass("layout-extends-input")
	extends.SetAccessibleName(t.Get("settings-layout-extends-label"))
	show := widget.NewSwitch(l.Show)
	show.AddClass("layout-show-toggle")
	show.OnChanged = func(on bool) {
		if c.layouts[i].Show != on {
			c.layouts[i].Show = on
			c.commit()
			c.showCard()
		}
	}
	remove := c.k.removeButton("settings-list-remove", func() { c.removeLayout(i) })
	c.header.AppendAligned(c.k.label(t.Get("settings-layout-monitor-label"), "layout-extends-label", css.DimLabel), false, widget.AlignCenter)
	c.header.AppendAligned(monitor, false, widget.AlignCenter)
	c.header.AppendAligned(c.k.label(t.Get("settings-layout-extends-label"), "layout-extends-label", css.DimLabel), false, widget.AlignCenter)
	c.header.AppendAligned(extends, false, widget.AlignCenter)
	c.header.Append(widget.NewSpacer(0, 0), true)
	c.header.AppendAligned(show, false, widget.AlignCenter)
	c.header.AppendAligned(remove, false, widget.AlignCenter)
}

func (c *layoutEditor) fillBody(i int) {
	if !c.layouts[i].Show {
		hidden := c.k.label(locale.T().Get("settings-layout-hidden"), "layout-hidden-label", css.DimLabel)
		hidden.SetAlignment(render.AlignCenter)
		c.body.add(hidden, true, widget.AlignFill)
		return
	}
	for z := range zoneCount {
		c.body.add(c.zoneColumn(zoneRef{i, z}), true, widget.AlignFill)
	}
}

func monitorLabel(name string) string {
	if name == everyMonitor {
		return locale.T().Get("settings-monitors-all")
	}
	return name
}

func layoutMonitorChoices(own string) []choice {
	out := []choice{{value: everyMonitor, label: monitorLabel(everyMonitor)}}
	for _, ch := range systemLists["Monitor"]() {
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
	for _, ch := range layoutMonitorChoices(everyMonitor)[1:] {
		if !slices.ContainsFunc(c.layouts, func(l config.BarLayout) bool { return l.Monitor == ch.value }) {
			return ch.value
		}
	}
	return everyMonitor
}

// choiceDropdown is a dropdown of choices, which follow the displays and
// the layouts, current selected, set hearing a pick of another.
func (c *layoutEditor) choiceDropdown(choices []choice, current string, set func(value string)) *choicePick {
	labels := make([]string, len(choices))
	for i, ch := range choices {
		labels[i] = ch.label
	}
	at := slices.IndexFunc(choices, func(ch choice) bool { return ch.value == current })
	if at < 0 {
		log.Panicf("settings: the layout choice %q is not among %v", current, labels)
	}
	d := newDropdownPick(c.k, labels, at)
	d.OnSelect = func(i int) {
		if choices[i].value != current {
			current = choices[i].value
			set(current)
		}
	}
	return d
}

func (c *layoutEditor) zoneColumn(at zoneRef) *widget.Box {
	t := locale.T()
	column := gapBox(widget.Column)
	column.AddClass("layout-zone")
	chips := widget.NewChipBox()
	c.zones[chips] = at
	shown := layoutChips(*c.zone(at.card, at.zone))
	c.spans[chips] = make([]zoneSpan, len(shown))
	from := 0
	for i, lc := range shown {
		c.spans[chips][i] = zoneSpan{from: from, count: lc.count, status: lc.status, name: lc.name()}
		from += lc.count
		chips.Append(c.chip(lc))
	}
	chips.OnMoved = func(src *widget.ChipBox, from, to int) { c.moved(src, from, chips, to) }
	chips.AddClass("layout-zone-items")
	var addModule *widget.Button
	addModule = c.k.addButton("settings-layout-add-module", func() {
		c.pickModule(addModule, func(m config.BarModule) {
			items := c.zone(at.card, at.zone)
			*items = append(*items, config.BarItem{Module: m})
			c.commit()
			c.showCard()
		})
	})
	addGroup := c.k.iconButton("ld-layers-symbolic", "settings-layout-add-group", func() {
		items := c.zone(at.card, at.zone)
		*items = append(*items, config.BarItem{Group: &config.BarGroup{Name: t.Get("settings-layout-default-group")}})
		c.commit()
		c.showCard()
	})
	head := gapBox(widget.Row)
	head.AppendAligned(c.k.label(t.Get(zoneKeys[at.zone]), "layout-zone-label", css.CaptionHeading, css.DimLabel), true, widget.AlignCenter)
	head.AppendAligned(addModule, false, widget.AlignCenter)
	head.AppendAligned(addGroup, false, widget.AlignCenter)
	column.Append(head, false)
	column.Append(chips, true)
	return column
}

func (c *layoutEditor) chip(lc layoutChip) *widget.Chip {
	item := lc.item
	if item.Group == nil {
		chip := c.moduleChip(item.Module)
		chip.SetDismiss(chipRemoveName(locale.T()), func() { c.removeItem(chip) })
		return chip
	}
	chip := widget.NewChip(c.k.face, item.Group.Name)
	chip.AddClass(layoutGroupClass)
	gap := widget.Current().Spacing
	members := widget.NewWrapBox(gap, gap, widget.JustifyStart)
	members.SetMaxChildrenPerLine(len(item.Group.Modules) + 1)
	appendCentred := func(w aligned) {
		w.SetVAlign(widget.AlignCenter)
		members.Append(w)
	}
	for m, mod := range item.Group.Modules {
		sub := c.moduleChip(mod.Module)
		sub.SetDismiss(chipRemoveName(locale.T()), func() { c.removeGroupModule(chip, m) })
		appendCentred(sub)
	}
	var add *widget.Button
	add = c.k.addButton("settings-layout-add-module", func() {
		c.pickModule(add, func(mod config.BarModule) { c.addGroupModule(chip, mod) })
	})
	appendCentred(add)
	content := widget.NewBox(widget.Column, gap/2, 0)
	content.AppendAligned(c.groupTitle(chip, lc), false, widget.AlignStart)
	content.Append(members, false)
	chip.SetContent(content)
	chip.SetDismiss(chipRemoveName(locale.T()), func() { c.removeItem(chip) })
	return chip
}

// layoutGroupClass styles a group's chip as a card holding its members,
// where a chip's pill shape would round a tall group into a circle.
const layoutGroupClass = "layout-group"

// groupTitle heads a group's chip: the name entry of a group the layout
// names, the caption of the status group the bar forms of a run of
// status modules, which has no name to edit.
func (c *layoutEditor) groupTitle(chip *widget.Chip, lc layoutChip) widget.Widget {
	if lc.status {
		return c.k.label(locale.T().Get("settings-layout-status-group"), "layout-group-title", css.CaptionHeading, css.DimLabel)
	}
	name := c.k.entry()
	name.AddClass("group-name-entry")
	name.SetWidthChars(groupNameChars, groupNameMaxChars)
	name.SetText(lc.item.Group.Name)
	name.OnChanged = func(text string) {
		if g := c.group(chip); g.Name != text {
			g.Name = text
			chip.SetText(text)
			c.commit()
		}
	}
	return name
}

// locate is the chip's zone and the config items it stands for.
func (c *layoutEditor) locate(chip *widget.Chip) (zoneRef, zoneSpan) {
	for box, at := range c.zones {
		if i := box.IndexOf(chip); i >= 0 {
			return at, c.spans[box][i]
		}
	}
	panic(fmt.Sprintf("settings: layout chip %q is in no zone", chip.Text()))
}

func (c *layoutEditor) group(chip *widget.Chip) *config.BarGroup {
	at, span := c.locate(chip)
	return (*c.zone(at.card, at.zone))[span.from].Group
}

// addGroupModule puts module mod at the end of chip's group: in the
// group's own modules, or after the run of status modules it is the
// status group of, where a status module joins the run and any other
// module follows it as an item of its own.
func (c *layoutEditor) addGroupModule(chip *widget.Chip, mod config.BarModule) {
	at, span := c.locate(chip)
	items := c.zone(at.card, at.zone)
	if span.status {
		*items = slices.Insert(*items, span.from+span.count, config.BarItem{Module: mod})
	} else {
		g := (*items)[span.from].Group
		g.Modules = append(g.Modules, config.BarItem{Module: mod})
	}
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

func (c *layoutEditor) removeItem(chip *widget.Chip) {
	at, span := c.locate(chip)
	items := c.zone(at.card, at.zone)
	gone := slices.Clone((*items)[span.from : span.from+span.count])
	*items = slices.Delete(*items, span.from, span.from+span.count)
	c.commit()
	c.showCard()
	c.k.offerUndo(chip.Text(), func() { c.restoreItem(at, span.from, gone...) })
}

// restoreItem puts items back at i of the zone at, while its layout is
// still there.
func (c *layoutEditor) restoreItem(at zoneRef, i int, items ...config.BarItem) {
	if at.card >= len(c.layouts) {
		log.Printf("settings: undo the bar item at %v: layout %d is gone", at, at.card)
		return
	}
	zone := c.zone(at.card, at.zone)
	*zone = slices.Insert(*zone, i, items...)
	c.commit()
	c.showCard()
}

// removeGroupModule takes module m out of chip's group, its Undo putting
// it back while the group is still there.
func (c *layoutEditor) removeGroupModule(chip *widget.Chip, m int) {
	at, span := c.locate(chip)
	if span.status {
		items := c.zone(at.card, at.zone)
		mod := (*items)[span.from+m]
		*items = slices.Delete(*items, span.from+m, span.from+m+1)
		c.commit()
		c.showCard()
		c.k.offerUndo(moduleTitle(mod.Module), func() { c.restoreItem(at, span.from+m, mod) })
		return
	}
	g := c.group(chip)
	mod := g.Modules[m]
	g.Modules = slices.Delete(g.Modules, m, m+1)
	c.commit()
	c.showCard()
	c.k.offerUndo(moduleTitle(mod.Module), func() {
		var g *config.BarGroup
		if at.card < len(c.layouts) {
			if items := *c.zone(at.card, at.zone); span.from < len(items) {
				g = items[span.from].Group
			}
		}
		if g == nil {
			log.Printf("settings: undo the module %s of the group at %v %d: the group is gone", mod.Module, at, span.from)
			return
		}
		g.Modules = insertAt(g.Modules, m, mod)
		c.commit()
		c.showCard()
	})
}

// moved puts the config items of the chip at from of src where the drop
// landed in dst: a chip's whole run moves as one, and the config keeps
// writing the status modules as the separate items it holds.
func (c *layoutEditor) moved(src *widget.ChipBox, from int, dst *widget.ChipBox, to int) {
	srcAt, ok := c.zones[src]
	if !ok {
		panic("settings: a chip moved in from a box no layout zone holds")
	}
	dstAt := c.zones[dst]
	srcSpan := c.spans[src][from]
	at, chips := 0, 0
	for i, span := range c.spans[dst] {
		if src == dst && i == from {
			continue
		}
		if chips == to {
			break
		}
		at += span.count
		chips++
	}
	c.spans[src] = slices.Delete(c.spans[src], from, from+1)
	c.spans[dst] = slices.Insert(c.spans[dst], to, srcSpan)
	items := c.zone(srcAt.card, srcAt.zone)
	moved := slices.Clone((*items)[srcSpan.from : srcSpan.from+srcSpan.count])
	*items = slices.Delete(*items, srcSpan.from, srcSpan.from+srcSpan.count)
	target := c.zone(dstAt.card, dstAt.zone)
	*target = slices.Insert(*target, at, moved...)
	renumberSpans(c.spans[src])
	renumberSpans(c.spans[dst])
	c.commit()
	if !c.showsWhatItHolds(src, srcAt) || src != dst && !c.showsWhatItHolds(dst, dstAt) {
		c.showCard()
	}
}

// showsWhatItHolds reports whether box's chips are still the layout's,
// the runs of status modules it forms and the IDs it gives them.
func (c *layoutEditor) showsWhatItHolds(box *widget.ChipBox, at zoneRef) bool {
	shown := layoutChips(*c.zone(at.card, at.zone))
	spans := c.spans[box]
	if len(shown) != len(spans) {
		return false
	}
	for i, lc := range shown {
		if lc.count != spans[i].count || lc.status != spans[i].status || lc.name() != spans[i].name {
			return false
		}
	}
	return true
}

// renumberSpans puts each span's first item back at the offset the items
// before it end at.
func renumberSpans(spans []zoneSpan) {
	from := 0
	for i := range spans {
		spans[i].from = from
		from += spans[i].count
	}
}

func (c *layoutEditor) moduleNames() []string {
	names := make([]string, 0, len(config.BuiltinModules))
	for _, m := range config.BuiltinModules {
		names = append(names, string(m))
	}
	for _, m := range c.k.store.svc.Config().Custom {
		names = append(names, "custom-"+m.Id)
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

var barItemPages = sync.OnceValue(func() []pageSpec { return modulePages(nil) })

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
