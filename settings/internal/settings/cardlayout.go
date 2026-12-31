package settings

import (
	"fmt"
	"log"
	"maps"
	"slices"
	"strings"

	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// applyFilter shows the cards with a value containing every word of the
// filter, all of them while it is empty, which reads no card's text.
func (c *cardList) applyFilter() {
	if c.filter == nil {
		return
	}
	if c.ownFilter {
		c.filter.SetVisible(len(c.cards) > 0)
	}
	filter := newWordFilter(c.filter.Text())
	search := c.spec.search
	if search == nil {
		search = func(item map[string]any) string { return itemText(item) }
	}
	for i, cd := range c.cards {
		cd.shown = len(filter) == 0 || filter.matches(search(c.local[i]))
		c.showCard(cd)
	}
	c.showGroups()
}

// showCard shows card cd as the filter asks, whether the layout built it
// or builds it later.
func (c *cardList) showCard(cd *card) {
	cd.place.SetVisible(cd.shown)
	if cd.root != nil {
		cd.root.SetVisible(cd.shown)
	}
}

// anyShown reports whether a card of the list is shown.
func (c *cardList) anyShown() bool {
	return slices.ContainsFunc(c.cards, func(cd *card) bool { return cd.shown })
}

// showGroups shows the headings of the groups with a card shown.
func (c *cardList) showGroups() {
	for rank, g := range c.groups {
		g.root.SetVisible(slices.ContainsFunc(c.cards, func(cd *card) bool { return cd.group == rank && cd.shown }))
	}
}

// place puts card i's place in its group, among the group's cards in
// list order; without groups, in list order.
func (c *cardList) place(i int) {
	cd := c.cards[i]
	if c.spec.group == nil {
		c.list.InsertAt(i, cd.place, false)
		return
	}
	key := c.spec.group(c.local[i])
	cd.group = key.rank
	g, ok := c.groups[key.rank]
	if !ok {
		g = &cardGroup{root: gapBox(widget.Column), list: gapBox(widget.Column)}
		g.root.AddClass("card-group")
		g.list.SetLazy(true)
		g.title = c.k.label(key.label, "card-group-title", css.Heading)
		g.title.SetHAlign(widget.AlignStart)
		g.root.Append(g.title, false)
		g.root.Append(g.list, false)
		if c.groups == nil {
			c.groups = map[int]*cardGroup{}
		}
		c.groups[key.rank] = g
		at := 0
		for rank := range c.groups {
			if rank < key.rank {
				at++
			}
		}
		c.list.InsertAt(at, g.root, false)
	}
	at := 0
	for j := range i {
		if c.cards[j].group == key.rank {
			at++
		}
	}
	g.list.InsertAt(at, cd.place, false)
}

// regroup moves card i to the group its item now falls in, keeping the
// card and its open fields.
func (c *cardList) regroup(i int) {
	if c.spec.group == nil || i >= len(c.cards) {
		return
	}
	cd := c.cards[i]
	if c.spec.group(c.local[i]).rank == cd.group {
		return
	}
	c.unplace(cd)
	c.place(i)
	c.showGroups()
}

// unplace takes cd's place out of its group, and an emptied group with it.
func (c *cardList) unplace(cd *card) {
	if c.spec.group == nil {
		c.list.Remove(cd.place)
		return
	}
	g := c.groups[cd.group]
	g.list.Remove(cd.place)
	if len(g.list.Children()) == 0 {
		c.list.Remove(g.root)
		delete(c.groups, cd.group)
	}
}

// itemText is every value of an item, nested ones included, in key order.
func itemText(v any) string {
	switch v := v.(type) {
	case map[string]any:
		parts := make([]string, 0, len(v))
		for _, key := range slices.Sorted(maps.Keys(v)) {
			parts = append(parts, itemText(v[key]))
		}
		return strings.Join(parts, " ")
	case []any:
		parts := make([]string, 0, len(v))
		for _, it := range v {
			parts = append(parts, itemText(it))
		}
		return strings.Join(parts, " ")
	case nil:
		return ""
	}
	return fmt.Sprint(v)
}

// addCard is card or card_titled with the fields in its body, every
// field label of the card, the identity's too, sized alike so the
// controls line up. The card stands in the list as a place a layout
// builds when its reach meets it, so a long list builds the cards its
// view shows first.
func (c *cardList) addCard(i int) *card {
	cd := &card{shown: true}
	if c.spec.group != nil {
		cd.group = c.spec.group(c.local[i]).rank
	}
	c.cards = slices.Insert(c.cards, i, cd)
	c.number(i)
	cd.place = widget.NewDeferred(func() widget.Widget {
		defer c.k.buildingOn(c.spins)()
		defer buildingPage(c.k, c.page)()
		defer c.k.store.log.enter(c.reads)()
		root := c.buildCard(cd)
		c.markCard(cd, cd.at)
		return root
	})
	c.place(i)
	return cd
}

// dropCard takes card i away.
func (c *cardList) dropCard(i int) {
	cd := c.cards[i]
	c.unplace(cd)
	cd.at = -1
	c.cards = slices.Delete(c.cards, i, i+1)
	c.number(i)
}

// number tells the cards from first on where they stand.
func (c *cardList) number(first int) {
	for i, cd := range c.cards[first:] {
		cd.at = first + i
	}
}

// markCard is card i, built now, marked as the list around it asks: the
// filter shown, a duplicate key, a clash and a reset.
func (c *cardList) markCard(cd *card, i int) {
	c.retitle(i)
	c.showCard(cd)
	c.markUnique(i, cd)
	c.markClash(i, cd)
	c.markReset(i, cd)
}

// buildCard builds cd, its fields over its item's slots.
func (c *cardList) buildCard(cd *card) *widget.Box {
	field := func(key string) valuePlace { return cardPlace{cards: c, card: cd, key: key} }
	t := locale.T()
	look := c.spec.look()
	grid := c.k.formGrid()
	formLabel := func(key string) widget.Widget { return grid.label(t.Get(key), look.label) }
	header := gapBox(widget.Row)
	header.AddClass(look.header)
	if id := c.spec.identity; id != nil {
		cd.identity = id.editor(c.k, field(id.key))
		header.Append(grid.row(formLabel(id.label), cd.identity.widget(), true), true)
	} else {
		if c.spec.icon != nil {
			cd.icon = widget.NewThemeIcon(c.spec.icon(c.local[cd.at]), c.k.px(appIconPx))
			header.AppendAligned(cd.icon, false, widget.AlignCenter)
		}
		cd.title = c.k.label("", look.title, itemTitle)
		cd.title.SetEllipsize(widget.EllipsizeEnd)
		header.AppendAligned(cd.title, true, widget.AlignCenter)
	}
	if c.spec.reset != nil {
		cd.reset = c.k.resetButton(c.spec.resetKey, func() { c.resetItem(cd.at) })
		header.AppendAligned(cd.reset.button, false, widget.AlignCenter)
	}
	if c.spec.aside != nil {
		cd.aside = c.spec.aside(c.k)
		header.AppendAligned(cd.aside.widget(), false, widget.AlignCenter)
	}
	if tg := c.spec.toggle; tg != nil {
		cd.toggle = widget.NewSwitch(true)
		cd.toggle.SetAccessibleName(t.Get(tg.nameKey))
		cd.toggle.SetTooltip(t.Get(tg.nameKey))
		cd.toggle.OnChanged = func(on bool) {
			if cd.syncing {
				return
			}
			write := func() error { return field(tg.key).set(false) }
			if on {
				write = field(tg.key).unset
			}
			if err := write(); err != nil {
				log.Printf("settings: switch item %d: %v", cd.at, err)
			}
		}
		header.AppendAligned(cd.toggle, false, widget.AlignCenter)
	}
	remove := c.k.removeButton("settings-list-remove", func() { c.removeItem(cd.at) })
	body := gapBox(widget.Column)
	body.AddClass(look.body)
	fill := func() {
		for _, f := range c.spec.fields {
			ctl := f.build(c.k, field)
			row := grid.field(f, ctl, look.label)
			row.AddClass(look.row)
			body.Append(row, false)
			cd.controls = append(cd.controls, ctl)
		}
	}
	if !c.spec.collapsed {
		header.AppendAligned(remove, false, widget.AlignCenter)
		fill()
		cd.root, _ = c.k.sectionCard(header, body, look.card)
		return cd.root
	}
	var disclose *disclosure
	cd.root, disclose = c.k.foldedCard(header, body, look.card, fill)
	cd.disclose = disclose
	header.AppendAligned(remove, false, widget.AlignCenter)
	disclose.setOpen(cd.opens)
	return cd.root
}

// sectionCard is a list's card: lys-ui's card, header over body split
// by sep, each inset a padding from the card's edges and two from its
// sides.
func (k *kit) sectionCard(header, body *widget.Box, class string) (root *widget.Box, sep *widget.Separator) {
	band := cardInsets()
	header.SetPadding(band)
	body.SetPadding(band)
	root = widget.NewBox(widget.Column, 0, 0)
	root.AddClass(css.Card, class)
	sep = widget.NewSeparator(widget.Horizontal)
	root.Append(k.commandBox(header), false)
	root.Append(sep, false)
	root.Append(body, false)
	return root, sep
}

// foldedCard is a sectionCard showing header alone until its disclosure,
// the chevron button it appends to header, opens it: the separator and
// body show only while open, fill building body before it first shows,
// so a long list builds only the cards opened.
func (k *kit) foldedCard(header, body *widget.Box, class string, fill func()) (*widget.Box, *disclosure) {
	root, sep := k.sectionCard(header, body, class)
	filled := false
	d := k.chevronDisclosure(false, func(open bool) {
		if open && !filled {
			filled = true
			fill()
		}
		sep.SetVisible(open)
		body.SetVisible(open)
	})
	d.button.AddClass("card-disclose")
	header.AppendAligned(d.button, false, widget.AlignCenter)
	return root, d
}

// retitleAll retitles every card: what names them changed, not what they
// hold.
func (c *cardList) retitleAll() {
	for i := range c.cards {
		c.retitle(i)
	}
}

// retitle retitles card i: what names it changed, not what it holds. A
// card the layout has yet to build takes what names it when it is.
func (c *cardList) retitle(i int) {
	if i >= len(c.cards) || c.cards[i].root == nil {
		return
	}
	if c.cards[i].title != nil && c.spec.title != nil {
		c.cards[i].title.SetText(c.spec.title(c.local[i], i+1))
	}
	if c.cards[i].icon != nil {
		c.cards[i].icon.SetThemeName(c.spec.icon(c.local[i]))
	}
	if c.cards[i].aside != nil {
		c.cards[i].aside.show(c.local[i])
	}
	if cd := c.cards[i]; cd.toggle != nil {
		on := c.spec.toggle.on(c.local[i])
		cd.syncing = true
		cd.toggle.SetOn(on)
		cd.syncing = false
		if cd.title == nil {
			return
		}
		if on {
			cd.title.RemoveClass(css.DimLabel)
		} else {
			cd.title.AddClass(css.DimLabel)
		}
	}
}
