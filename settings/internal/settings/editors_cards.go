package settings

import (
	"cmp"
	"fmt"
	"log"
	"maps"
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"

	"github.com/stubbedev/lys/settings/internal/locale"
)

// The card lists (card_form, threshold_list, the preset and override
// lists): one card per list item, its fields the ordinary editors over
// slots into the item, a remove button in the card's header and the
// list's end below.

// cardField is one field of a card: the item key, its label key, and
// the editor over the field's slot; or, for a control over several
// keys of the item, item over the item's field slots. fill gives the
// control the row's spare width instead of the label.
type cardField struct {
	key, label string
	editor     func(k *kit, s slot) control
	item       func(k *kit, field func(key string) slot) control
	keys       []string
	fill       bool
}

// build is the field's control over the item whose key slots field gives.
func (f cardField) build(k *kit, field func(key string) slot) control {
	if f.item != nil {
		return f.item(k, field)
	}
	return f.editor(k, field(f.key))
}

func (s cardSpec) editedKeys() []string {
	var out []string
	if s.identity != nil {
		out = append(out, s.identity.key)
	}
	for _, f := range s.fields {
		if f.item != nil {
			out = append(out, f.keys...)
			continue
		}
		out = append(out, f.key)
	}
	return out
}

// cardClasses are a card list's classes: the editor's, the list's, and
// each card's, its header's, its title's, its body's, its field rows'
// and their labels'.
type cardClasses struct {
	editor, list, card, header, title, body, row, label string
}

// cardFormClasses are a card list's classes unless its spec names others.
var cardFormClasses = cardClasses{
	editor: "card-form-editor", list: "card-form-list", card: "card-form-card", header: "card-form-header",
	title: "card-form-title", body: "card-form-body", row: "card-form-row", label: "card-form-label",
}

// classes are the card list's classes.
func (s cardSpec) look() cardClasses {
	if s.classed != nil {
		return *s.classed
	}
	return cardFormClasses
}

// cardSpec shapes a card list: the card's header (a title for the
// item, or an identity field beside its label), its body fields, the
// new item, what of the cards is stored (keep filters, clean tidies
// each written item), the key duplicates of which are an error, and
// the container classes.
type cardSpec struct {
	title func(item map[string]any, number int) string
	// icon, when set, is the theme icon leading each card's title.
	icon     func(item map[string]any) string
	identity *cardField
	fields   []cardField
	blank    func() map[string]any
	keep     func(item map[string]any) bool
	clean    func(item map[string]any) map[string]any
	unique   string
	clashKey string
	// clashOthers, when set, are the values outside the list a card's
	// clashKey value clashes with too, each named by what holds it.
	clashOthers func() []clashOwner
	// reset, when set, is the item card i goes back to, and whether it has
	// one: a reset button in its header, ahead of the aside so showing it
	// never moves what the aside shows, puts it back.
	reset    func(items []map[string]any, i int) (map[string]any, bool)
	resetKey string
	// aside, when set, sits in each card's header beside the title and
	// follows the item as the title does.
	aside func(k *kit) cardAside
	// toggle, when set, is a switch in each card's header over an on/off
	// key of the item.
	toggle *cardToggle
	// searchable heads the cards with a filter over the items' values, or
	// over search's text of each item when set; filterKey is its
	// placeholder (settings-list-filter).
	searchable bool
	search     func(item map[string]any) string
	filterKey  string
	// filter, when set, is a search entry outside the list that narrows
	// its cards in place of its own; its owner applies it.
	filter *widget.SearchEntry
	// group, when set, files each card under a heading: the groups in the
	// order of their rank, each card within its group in list order.
	group func(item map[string]any) cardGroupKey
	// collapsed shows each card as its header alone until it is opened,
	// building its fields then: a long list stays a list of titles.
	collapsed bool
	// check, when set, is asked about every write before it is made: it
	// returns, on the loop, the work that says off it why the target would
	// refuse the items. A refused write is held as a draft, shown with the
	// reason and written once the cards make one the target takes.
	check func(items []any) func() error
	// addKey labels the add button (settings-list-add).
	addKey  string
	pick    *cardPick
	classes []string
	// classed, when set, are the list's classes in place of
	// cardFormClasses.
	classed *cardClasses
}

// cardList holds its cards as the source of truth (local), writing the
// kept, cleaned items; an outside change replaces them.
type cardList struct {
	*widget.Box
	k *kit
	// page is the page the cards are built on, whose work off the loop a
	// card built after it belongs to.
	page *settingsPage
	// spins are the spin widths of the page the list was built on, which
	// a card built later joins too.
	spins *spinWidths
	slot  slot
	spec  cardSpec
	list  *widget.Box
	local []map[string]any
	cards []*card
	// filter narrows the cards shown to those matching it; nil when the
	// list is not searchable.
	filter    *widget.SearchEntry
	ownFilter bool
	// draft says why the cards are not written while the target would
	// refuse them; drafted is the stored value they were drafted over and
	// checks counts the checks asked, so only the latest answer applies.
	draft    *inlineState
	end      listEnd
	drafted  any
	drafting bool
	checks   int
	partners []int
	groups   map[int]*cardGroup
	picking  *inlineState
}

// cardGroupKey is the group a card is filed under: rank orders the
// groups, label heads one.
type cardGroupKey struct {
	rank  int
	label string
}

type cardGroup struct {
	root, list *widget.Box
	title      *widget.Label
}

// cardToggle is an item's on/off key that is on while absent: its switch
// writes false to turn the item off and removes the key to turn it back
// on, so an item that is on reads as one never switched. nameKey names
// the switch.
type cardToggle struct {
	key, nameKey string
}

func (tg cardToggle) on(item map[string]any) bool { return item[tg.key] != false }

// cardAside is a card header's part beside its title, shown for the item.
type cardAside interface {
	widget.Widget
	show(item map[string]any)
}

type card struct {
	// place is where the card stands in its list until a layout builds
	// it; root is what it was built as, nil before.
	place   *widget.Deferred
	root    *widget.Box
	icon    *widget.Icon
	title   *widget.Label
	aside   cardAside
	toggle  *widget.Switch
	syncing bool
	group   int
	// shown says the filter shows the card, which the place takes up
	// when it is built.
	shown    bool
	identity control
	controls []control
	clash    *widget.Box
	clashMsg *widget.Label
	clashFix *widget.Button
	reset    resetButton
	// disclose opens a collapsed list's card, nil on a card always open.
	disclose *disclosure
}

// clashOwner is a value held outside a card list, and what holds it.
type clashOwner struct{ value, owner string }

func newCardList(k *kit, s slot, spec cardSpec) *cardList {
	c := &cardList{Box: gapBox(widget.Column), k: k, page: k.page, spins: k.spins, slot: s, spec: spec}
	c.AddClass(append([]string{spec.look().editor}, spec.classes...)...)
	switch {
	case spec.filter != nil:
		c.filter = spec.filter
	case spec.searchable:
		c.ownFilter = true
		c.filter = widget.NewSearchEntry(k.face, k.textPx(), locale.T().Get(cmp.Or(spec.filterKey, "settings-list-filter")))
		c.filter.SetDelay(0)
		c.filter.OnSearchChanged = func(string) { c.applyFilter() }
		c.Append(c.filter, false)
	}
	c.list = gapBox(widget.Column)
	c.list.AddClass(spec.look().list)
	c.list.SetLazy(true)
	c.Append(c.list, false)
	c.draft = k.inlineState()
	addKey := cmp.Or(spec.addKey, "settings-list-add")
	add := func() { c.appendItem(spec.blank()) }
	if spec.pick == nil {
		c.end = k.listEnd(c.Box, "", addKey, add)
	} else {
		c.end = k.listEnd(c.Box, "", addKey, add, c.pickButton(*spec.pick))
		c.picking = k.inlineState()
		c.Append(c.picking, false)
	}
	c.Append(c.draft, false)
	c.local = c.stored()
	c.rebuild()
	return c
}

type cardPick struct {
	key, waiting string
	item         func() (map[string]any, error)
	refusal      func(error) string
}

type picked struct {
	item map[string]any
	err  error
}

func (c *cardList) appendItem(item map[string]any) {
	c.local = append(c.local, item)
	c.rebuild()
	c.commit()
}

func (c *cardList) pickButton(pick cardPick) *widget.Button {
	t := locale.T()
	var b *widget.Button
	b = c.k.textButton(rolePicker, t.Get(pick.key), func() {
		b.SetEnabled(false)
		c.picking.Loading(t.Get(pick.waiting))
		async(c.k, func() picked {
			item, err := pick.item()
			return picked{item, err}
		}, func(p picked) {
			b.SetEnabled(true)
			if p.err != nil {
				c.picking.Error(pick.refusal(p.err), p.err, nil)
				return
			}
			c.picking.Clear()
			c.appendItem(p.item)
		})
	})
	return b
}

// stored are the slot's items, plain.
func (c *cardList) stored() []map[string]any {
	v, _ := c.slot.get().([]any)
	out := make([]map[string]any, 0, len(v))
	for _, it := range v {
		m, _ := it.(map[string]any)
		out = append(out, maps.Clone(m))
	}
	return out
}

// written is what the cards store: the kept items, cleaned.
func (c *cardList) written() []any {
	out := make([]any, 0, len(c.local))
	for _, m := range c.local {
		if c.spec.keep != nil && !c.spec.keep(m) {
			continue
		}
		if c.spec.clean != nil {
			m = c.spec.clean(maps.Clone(m))
		}
		out = append(out, m)
	}
	return out
}

func (c *cardList) commit() {
	c.validate()
	items := c.written()
	if c.spec.check == nil {
		c.write(items)
		return
	}
	c.checks++
	asked := c.checks
	async(c.k, c.spec.check(items), func(err error) {
		if asked != c.checks {
			return
		}
		if err != nil {
			c.hold(err)
			return
		}
		c.write(items)
	})
}

func (c *cardList) write(items []any) {
	if err := c.slot.set(items); err != nil {
		c.hold(err)
		return
	}
	c.drafting = false
	c.draft.Clear()
}

// discardDraft drops the draft and any answer still on its way, so the
// next refresh shows what is stored.
func (c *cardList) discardDraft() {
	c.checks++
	c.drafting = false
	c.draft.Clear()
	if c.spec.keep != nil && slices.ContainsFunc(c.local, func(m map[string]any) bool { return !c.spec.keep(m) }) {
		c.local = slices.DeleteFunc(c.local, func(m map[string]any) bool { return !c.spec.keep(m) })
		c.rebuild()
	}
}

// hold keeps the cards as a draft over what is stored, saying why the
// target refuses them.
func (c *cardList) hold(err error) {
	c.drafting, c.drafted = true, c.slot.get()
	c.draft.Error(locale.T().Get("settings-list-draft"), err, nil)
}

// fieldSlot is the slot of one key of card i: unset removes the key.
func (c *cardList) fieldSlot(i int, key string) slot {
	write := func(v any, remove bool) {
		if i >= len(c.local) {
			return
		}
		if c.local[i] == nil {
			c.local[i] = map[string]any{}
		}
		if remove {
			delete(c.local[i], key)
		} else {
			c.local[i][key] = v
		}
		c.commit()
		c.retitle(i)
		c.regroup(i)
	}
	return slot{
		get: func() any {
			if i < len(c.local) {
				return c.local[i][key]
			}
			return nil
		},
		set:   func(v any) error { write(v, false); return nil },
		unset: func() { write(nil, true) },
	}
}

func (c *cardList) rebuild() {
	c.list.Clear()
	c.cards = nil
	c.groups = nil
	for i := range c.local {
		c.appendCard(i)
	}
	c.end.show(len(c.local))
	c.validate()
	c.applyFilter()
}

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
	search := itemText
	if c.spec.search != nil {
		search = func(v any) string { m, _ := v.(map[string]any); return c.spec.search(m) }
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
// list order; without groups, at the list's end.
func (c *cardList) place(i int) {
	cd := c.cards[i]
	if c.spec.group == nil {
		c.list.Append(cd.place, false)
		return
	}
	key := c.spec.group(c.local[i])
	cd.group = key.rank
	g, ok := c.groups[key.rank]
	if !ok {
		g = &cardGroup{root: gapBox(widget.Column), list: gapBox(widget.Column)}
		g.root.AddClass("card-group")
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
	if g, ok := c.groups[cd.group]; ok {
		g.list.Remove(cd.place)
		if len(g.list.Children()) == 0 {
			c.list.Remove(g.root)
			delete(c.groups, cd.group)
		}
	}
	c.place(i)
	c.showGroups()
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

// appendCard is card or card_titled with the fields in its body, every
// field label of the card, the identity's too, sized alike so the
// controls line up. The card stands in the list as a place a layout
// builds when its reach meets it, so a long list builds the cards its
// view shows first.
func (c *cardList) appendCard(i int) {
	cd := &card{shown: true}
	if c.spec.group != nil {
		cd.group = c.spec.group(c.local[i]).rank
	}
	c.cards = append(c.cards, cd)
	cd.place = widget.NewDeferred(func() widget.Widget {
		defer c.k.buildingOn(c.spins)()
		defer buildingPage(c.k, c.page)()
		root := c.buildCard(cd, i)
		c.markCard(cd, i)
		return root
	})
	c.place(i)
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

// buildCard builds card i as cd, its fields over the item's slots.
func (c *cardList) buildCard(cd *card, i int) *widget.Box {
	t := locale.T()
	look := c.spec.look()
	grid := c.k.formGrid()
	formLabel := func(key string) widget.Widget { return grid.label(t.Get(key), look.label) }
	header := gapBox(widget.Row)
	header.AddClass(look.header)
	if id := c.spec.identity; id != nil {
		cd.identity = id.editor(c.k, c.fieldSlot(i, id.key))
		header.Append(grid.row(formLabel(id.label), cd.identity, id.fill), true)
	} else {
		if c.spec.icon != nil {
			cd.icon = widget.NewThemeIcon(c.spec.icon(c.local[i]), appIconPx)
			header.AppendAligned(cd.icon, false, widget.AlignCenter)
		}
		cd.title = c.k.label("", look.title, itemTitle)
		cd.title.SetEllipsize(widget.EllipsizeEnd)
		header.AppendAligned(cd.title, true, widget.AlignCenter)
	}
	if c.spec.reset != nil {
		cd.reset = c.k.resetButton(c.spec.resetKey, func() { c.resetItem(i) })
		header.AppendAligned(cd.reset.Button, false, widget.AlignCenter)
	}
	if c.spec.aside != nil {
		cd.aside = c.spec.aside(c.k)
		header.AppendAligned(cd.aside, false, widget.AlignCenter)
	}
	if tg := c.spec.toggle; tg != nil {
		cd.toggle = widget.NewSwitch(true)
		cd.toggle.SetAccessibleName(t.Get(tg.nameKey))
		cd.toggle.SetTooltip(t.Get(tg.nameKey))
		cd.toggle.OnChanged = func(on bool) {
			if cd.syncing {
				return
			}
			s := c.fieldSlot(i, tg.key)
			if on {
				s.unset()
			} else if err := s.set(false); err != nil {
				log.Printf("settings: switch off item %d: %v", i, err)
			}
		}
		header.AppendAligned(cd.toggle, false, widget.AlignCenter)
	}
	remove := c.k.removeButton("settings-list-remove", func() { c.removeItem(i) })
	body := gapBox(widget.Column)
	body.AddClass(look.body)
	fill := func() {
		for _, f := range c.spec.fields {
			ctl := f.build(c.k, func(key string) slot { return c.fieldSlot(i, key) })
			row := grid.row(formLabel(f.label), ctl, f.fill)
			row.AddClass(look.row)
			body.Append(row, false)
			cd.controls = append(cd.controls, ctl)
		}
	}
	if !c.spec.collapsed {
		header.AppendAligned(remove, false, widget.AlignCenter)
		fill()
		cd.root, _ = sectionCard(header, body, look.card)
		c.addClash(cd, i)
		return cd.root
	}
	var disclose *disclosure
	cd.root, disclose = c.k.foldedCard(header, body, look.card, fill)
	cd.disclose = disclose
	c.addClash(cd, i)
	header.AppendAligned(remove, false, widget.AlignCenter)
	return cd.root
}

// removeItem takes card i away, its Undo putting the item back where it
// stood.
func (c *cardList) removeItem(i int) {
	if i >= len(c.local) {
		return
	}
	item, name := c.local[i], c.itemName(i)
	c.local = append(c.local[:i:i], c.local[i+1:]...)
	c.rebuild()
	c.commit()
	c.k.offerUndo(name, func() {
		c.local = insertAt(c.local, i, item)
		c.rebuild()
		c.commit()
	})
}

// itemName is what card i is called: its title, else its identity.
func (c *cardList) itemName(i int) string {
	if c.spec.title != nil {
		return c.spec.title(c.local[i], i+1)
	}
	if id := c.spec.identity; id != nil {
		name, _ := c.local[i][id.key].(string)
		return name
	}
	return ""
}

// sectionCard is a list's card: lys-ui's card, header over body split
// by sep, each inset a padding from the card's edges and two from its
// sides.
func sectionCard(header, body *widget.Box, class string) (root *widget.Box, sep *widget.Separator) {
	band := cardInsets()
	header.SetPadding(band)
	body.SetPadding(band)
	root = widget.NewBox(widget.Column, 0, 0)
	root.AddClass(css.Card, class)
	sep = widget.NewSeparator(widget.Horizontal)
	root.Append(header, false)
	root.Append(sep, false)
	root.Append(body, false)
	return root, sep
}

// foldedCard is a sectionCard showing header alone until its disclosure,
// the chevron button it appends to header, opens it: the separator and
// body show only while open, fill building body before it first shows,
// so a long list builds only the cards opened.
func (k *kit) foldedCard(header, body *widget.Box, class string, fill func()) (*widget.Box, *disclosure) {
	root, sep := sectionCard(header, body, class)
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

// validate marks the card a list asks to mark: a duplicate key, a clash
// and a reset. A card the layout has yet to build is marked when it is.
func (c *cardList) validate() {
	c.markClashes()
	c.markResets()
	for i, cd := range c.cards {
		c.markUnique(i, cd)
	}
}

// markUnique marks card i's identity with the error class and tooltip
// while its unique key repeats another card's.
func (c *cardList) markUnique(i int, cd *card) {
	if c.spec.unique == "" || cd.identity == nil || i >= len(c.local) {
		return
	}
	w, ok := cd.identity.(interface {
		AddClass(...string)
		RemoveClass(...string)
		SetTooltip(string)
	})
	if !ok {
		return
	}
	s, _ := c.local[i][c.spec.unique].(string)
	if s != "" && c.keyCount(s) > 1 {
		w.AddClass(css.Error)
		w.SetTooltip(locale.T().Get("settings-toast-preset-id-duplicate"))
		return
	}
	w.RemoveClass(css.Error)
	w.SetTooltip("")
}

// keyCount is how many items hold value under the list's unique key.
func (c *cardList) keyCount(value string) int {
	n := 0
	for _, m := range c.local {
		if s, _ := m[c.spec.unique].(string); s == value {
			n++
		}
	}
	return n
}

// refresh follows the store (the watcher): with as many items as the
// cards keep, those cards take the stored values in place; with
// another count the cards are replaced.
func (c *cardList) refresh() {
	if c.drafting && reflect.DeepEqual(c.slot.get(), c.drafted) {
		return
	}
	c.drafting = false
	c.draft.Clear()
	stored := c.stored()
	var kept []int
	for i, m := range c.local {
		if c.spec.keep == nil || c.spec.keep(m) {
			kept = append(kept, i)
		}
	}
	if len(kept) != len(stored) {
		c.local = stored
		c.rebuild()
		return
	}
	for j, i := range kept {
		c.local[i] = stored[j]
	}
	for i, cd := range c.cards {
		if cd.root == nil {
			c.regroup(i)
			continue
		}
		if cd.identity != nil {
			cd.identity.refresh()
		}
		for _, ctl := range cd.controls {
			ctl.refresh()
		}
		c.retitle(i)
		c.regroup(i)
	}
	c.validate()
}

// cardRow makes a full-width row with the card list spec builds.
func cardRow(spec cardSpec) rowOpt {
	return cardRowFor(func(*kit) cardSpec { return spec })
}

// cardRowFor is cardRow over a spec that reads the kit it is built in.
func cardRowFor(spec func(k *kit) cardSpec) rowOpt {
	return func(r *rowSpec) {
		r.fullWidth = true
		r.editor = func(k *kit, s slot, _ config.FieldMeta) control { return newCardList(k, s, spec(k)) }
	}
}

// Threshold bounds (threshold_list: MAX_THRESHOLD, THRESHOLD_FALLBACK).
const (
	maxThreshold      = 100_000
	thresholdFallback = 50
)

// optionalColor is color_value_widget: the color-value control over an
// optional color, an unset one showing as auto and every pick setting
// it.
func optionalColor(k *kit, s slot) control {
	return newColorValueEditor(k, slot{
		get: func() any {
			if v := s.get(); v != nil {
				return v
			}
			return colorAuto
		},
		set: s.set, unset: s.unset,
	})
}

// thresholdList edits a list of thresholds: the bar over the metric's
// range above the cards with each threshold's colours.
var thresholdList = func(r *rowSpec) {
	r.fullWidth = true
	r.editor = func(k *kit, s slot, _ config.FieldMeta) control { return newThresholdEditor(k, s, nil) }
}

type thresholdEditor struct {
	*widget.Box
	bar   *thresholdBar
	cards *cardList
}

func newThresholdEditor(k *kit, s slot, levels *levelBands) *thresholdEditor {
	e := &thresholdEditor{Box: gapBox(widget.Column)}
	then := func(after func()) slot {
		return slot{get: s.get, set: func(v any) error {
			err := s.set(v)
			after()
			return err
		}, unset: func() {
			s.unset()
			after()
		}}
	}
	e.bar = newThresholdBar(k, then(func() { e.cards.refresh() }), levels)
	e.cards = newCardList(k, then(func() { e.bar.refresh() }), thresholdCards)
	e.Append(e.bar, false)
	e.Append(e.cards, false)
	return e
}

func (e *thresholdEditor) refresh() {
	e.bar.refresh()
	e.cards.refresh()
}

// thresholdClasses are the threshold cards' classes: their own list,
// rows and labels.
var thresholdClasses = func() cardClasses {
	c := cardFormClasses
	c.list, c.row, c.label = "threshold-list", "threshold-row", "threshold-label"
	return c
}()

var thresholdCards = cardSpec{
	classes: []string{"threshold-editor"}, classed: &thresholdClasses,
	blank: func() map[string]any { return map[string]any{} },
	title: thresholdTitle,
	fields: []cardField{
		{key: "above", label: "settings-threshold-above", editor: thresholdBound},
		{key: "below", label: "settings-threshold-below", editor: thresholdBound},
		{key: "icon-color", label: "settings-threshold-icon-color", editor: optionalColor},
		{key: "label-color", label: "settings-threshold-label-color", editor: optionalColor},
		{key: "icon-bg-color", label: "settings-threshold-icon-bg-color", editor: optionalColor},
		{key: "button-bg-color", label: "settings-threshold-button-bg-color", editor: optionalColor},
		{key: "border-color", label: "settings-threshold-border-color", editor: optionalColor},
	},
}

// thresholdBound is the override switch and spin over an optional
// bound (optional_number_f64_widget at whole numbers).
func thresholdBound(k *kit, s slot) control {
	return newOptionalNumber(k, s, 0, maxThreshold, 1, thresholdFallback, 0)
}

// thresholdTitle is card_title: the range the entry covers, every
// value for an entry bound on neither side.
func thresholdTitle(item map[string]any, _ int) string {
	num := func(v any) (string, bool) {
		var f float64
		switch n := v.(type) {
		case float64:
			f = n
		case int64:
			f = float64(n)
		default:
			return "", false
		}
		if f == math.Trunc(f) {
			return strconv.FormatInt(int64(f), 10), true
		}
		return strconv.FormatFloat(f, 'f', -1, 64), true
	}
	above, hasAbove := num(item["above"])
	below, hasBelow := num(item["below"])
	switch {
	case hasAbove && hasBelow:
		return above + " – " + below
	case hasAbove:
		return "≥ " + above
	case hasBelow:
		return "≤ " + below
	}
	return locale.T().Get("settings-threshold-card-any")
}

// liveText is an entry writing as it is typed.
type liveText struct {
	*widget.Entry
	slot    slot
	syncing bool
}

func newLiveText(k *kit, s slot, placeholder string) *liveText {
	c := &liveText{Entry: k.entry(), slot: s}
	c.SetPlaceholder(placeholder)
	c.OnChanged = func(text string) {
		if !c.syncing {
			_ = c.slot.set(text)
		}
	}
	c.refresh()
	return c
}

func (c *liveText) refresh() {
	if text := c.slot.text(); text != c.Text() {
		c.syncing = true
		c.SetText(text)
		c.syncing = false
	}
}

// toastPresetList is toast_preset_list: a card per preset with its id
// in the header (a duplicate one flagged), the label and the icon; a
// preset without an id is not stored, an empty label or icon is none.
var toastPresetList = cardRow(cardSpec{
	unique:   "id",
	identity: &cardField{key: "id", label: "settings-toast-preset-id", fill: true, editor: func(k *kit, s slot) control { return newLiveText(k, s, "id") }},
	fields: []cardField{
		{key: "label", label: "settings-toast-preset-label", editor: func(k *kit, s slot) control { return newLiveText(k, s, "label") }},
		{key: "icon", label: "settings-toast-preset-icon", editor: func(k *kit, s slot) control { return newIconEditor(k, s) }},
		{label: "settings-toast-preset-try", item: func(k *kit, field func(key string) slot) control { return newPresetTry(k, field("id")) }},
	},
	blank: func() map[string]any { return map[string]any{"id": ""} },
	keep:  func(m map[string]any) bool { id, _ := m["id"].(string); return id != "" },
	clean: func(m map[string]any) map[string]any {
		for _, key := range []string{"label", "icon"} {
			if s, _ := m[key].(string); s == "" {
				delete(m, key)
			}
		}
		return m
	},
})

func (c *cardList) addClash(cd *card, i int) {
	if c.spec.clashKey == "" {
		return
	}
	cd.clash = gapBox(widget.Row)
	cd.clash.AddClass("card-clash")
	cd.clash.SetPadding(cardInsets())
	cd.clashMsg = c.k.label("", css.Caption, css.Warning)
	cd.clashMsg.SetWrap(true)
	cd.clash.AppendAligned(cd.clashMsg, true, widget.AlignCenter)
	cd.clashFix = c.k.secondaryButton(locale.T().Get("settings-clash-replace"), func() { c.replace(i) })
	cd.clash.AppendAligned(cd.clashFix, false, widget.AlignCenter)
	cd.clash.SetVisible(false)
	cd.root.Append(cd.clash, false)
}

// markClashes marks the cards whose clashKey value another card, or a
// value outside the list, holds.
func (c *cardList) markClashes() {
	if c.spec.clashKey == "" {
		return
	}
	values := make([]string, len(c.local))
	for i, m := range c.local {
		values[i], _ = m[c.spec.clashKey].(string)
	}
	all := slices.Clone(values)
	for _, o := range c.clashOwners() {
		all = append(all, o.value)
	}
	c.partners = chordClashes(all, identifyChord)
	for i, cd := range c.cards {
		c.markClash(i, cd)
	}
}

// clashOwners are the values outside the list a card's clashKey value
// clashes with too.
func (c *cardList) clashOwners() []clashOwner {
	if c.spec.clashOthers == nil {
		return nil
	}
	return c.spec.clashOthers()
}

// markClash marks card i with the clash its clashKey value makes, and
// the card or value it clashes with.
func (c *cardList) markClash(i int, cd *card) {
	if c.spec.clashKey == "" || cd.clash == nil || i >= len(c.local) || i >= len(c.partners) {
		return
	}
	p := c.partners[i]
	cd.clash.SetVisible(p >= 0)
	if p < 0 {
		return
	}
	values := len(c.local)
	inside := p < values
	cd.clashFix.SetVisible(inside)
	other := ""
	if inside {
		other = c.spec.title(c.local[p], p+1)
	} else {
		other = c.clashOwners()[p-values].owner
	}
	value, _ := c.local[i][c.spec.clashKey].(string)
	cd.clashMsg.SetText(clashText(value, other))
}

// markResets shows the reset of each card with an item to go back to. A
// card the layout has yet to build shows it when it is.
func (c *cardList) markResets() {
	for i, cd := range c.cards {
		c.markReset(i, cd)
	}
}

// markReset shows card i's reset while there is an item to go back to.
func (c *cardList) markReset(i int, cd *card) {
	if c.spec.reset == nil || cd.reset.Button == nil || i >= len(c.local) {
		return
	}
	_, ok := c.spec.reset(c.local, i)
	cd.reset.show(ok)
}

// resetItem puts card i's item back to the one reset gives.
func (c *cardList) resetItem(i int) {
	if i >= len(c.local) || i >= len(c.cards) {
		return
	}
	item, ok := c.spec.reset(c.local, i)
	if !ok {
		return
	}
	c.local[i] = item
	for _, ctl := range c.cards[i].controls {
		ctl.refresh()
	}
	c.retitle(i)
	c.regroup(i)
	c.commit()
}

func (c *cardList) replace(i int) {
	if i >= len(c.partners) || c.partners[i] < 0 || c.partners[i] >= len(c.local) {
		return
	}
	p := c.partners[i]
	delete(c.local[p], c.spec.clashKey)
	if p < len(c.cards) {
		for _, ctl := range c.cards[p].controls {
			ctl.refresh()
		}
	}
	c.retitle(p)
	c.commit()
}
