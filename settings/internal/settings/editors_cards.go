package settings

import (
	"cmp"
	"fmt"
	"maps"
	"reflect"
	"slices"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
)

// The card lists (card_form, threshold_list, the preset and override
// lists): one card per list item, its fields the ordinary editors over
// slots into the item, a remove button in the card's header and the
// list's end below.

// cardField is one field of a card: the item key, its label key, and
// the editor over the field's slot; or, for a control over several
// keys of the item, item over the item's field slots. fill gives the
// control the row's spare width instead of the label. One without a label
// has the whole row.
type cardField struct {
	key, label string
	editor     func(k *kit, s valuePlace) control
	item       func(k *kit, field func(key string) valuePlace) control
	keys       []string
	fill       bool
}

// identityField is the field a card's header shows beside its label,
// naming the item. A unique identity is a name no two items share: its
// editor is marked while two do.
type identityField struct {
	key, label string
	editor     func(k *kit, s valuePlace) identityControl
	unique     bool
}

// identityControl is an identity's editor, which a repeated unique name
// marks with the error class and a tooltip.
type identityControl interface {
	control
	marked() markable
}

// markable is a widget a mark shows on: its classes and its tooltip.
type markable interface {
	AddClass(names ...string)
	RemoveClass(names ...string)
	SetTooltip(text string)
}

// build is the field's control over the item whose key slots field gives.
func (f cardField) build(k *kit, field func(key string) valuePlace) control {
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
	identity *identityField
	fields   []cardField
	blank    func() map[string]any
	keep     func(item map[string]any) bool
	clean    func(item map[string]any) map[string]any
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
	check func(items []map[string]any) func() error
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
	onBox
	k *kit
	// page is the page the cards are built on, whose work off the loop a
	// card built after it belongs to.
	page *settingsPage
	// spins are the spin widths of the page the list was built on, which
	// a card built later joins too.
	spins *spinWidths
	// reads is what notes the config a card built later reads.
	reads []reads
	slot  slot[[]map[string]any]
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
	drafted  []map[string]any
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
	part
	show(item map[string]any)
}

type card struct {
	// at is where the card's item stands in the list, -1 once it is gone.
	at int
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
	identity identityControl
	controls []control
	clash    *widget.Box
	clashMsg *widget.Label
	clashFix *widget.Button
	reset    resetButton
	// opens says the card is opened as it is built: it was just added.
	opens bool
	// disclose opens a collapsed list's card, nil on a card always open.
	disclose *disclosure
}

func newCardList(k *kit, s slot[[]map[string]any], spec cardSpec) *cardList {
	c := &cardList{k: k, page: k.page, spins: k.spins, reads: k.store.log.held(), slot: s, spec: spec}
	c.root = rootBox{gapBox(widget.Column), owned{c}}
	c.root.AddClass(append([]string{spec.look().editor}, spec.classes...)...)
	switch {
	case spec.filter != nil:
		c.filter = spec.filter
	case spec.searchable:
		c.ownFilter = true
		c.filter = widget.NewSearchEntry(widget.TextFace{Font: k.face, Px: k.textPx()}, locale.T().Get(cmp.Or(spec.filterKey, "settings-list-filter")))
		c.filter.SetDelay(0)
		c.filter.OnSearchChanged = func(string) { c.applyFilter() }
		c.root.Append(c.filter, false)
	}
	c.list = gapBox(widget.Column)
	c.list.AddClass(spec.look().list)
	c.list.SetLazy(true)
	c.root.Append(c.list, false)
	c.draft = k.inlineState()
	addKey := cmp.Or(spec.addKey, "settings-list-add")
	add := func() { c.appendItem(spec.blank()) }
	if spec.pick == nil {
		c.end = k.listEnd(c.root.Box, "", addKey, add)
	} else {
		c.end = k.listEnd(c.root.Box, "", addKey, add, c.pickButton(*spec.pick))
		c.picking = k.inlineState()
		c.root.Append(c.picking.widget(), false)
	}
	c.root.Append(c.draft.widget(), false)
	c.local = s.shown()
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
	c.addCard(len(c.local) - 1).opens = true
	c.settle()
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

// written is what the cards store: the kept items, cleaned.
func (c *cardList) written() []map[string]any {
	out := make([]map[string]any, 0, len(c.local))
	for _, m := range c.local {
		if !c.keeps(m) {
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

// write stores items over the list the cards were made of: one that
// cannot be read stays as it is.
func (c *cardList) write(items []map[string]any) {
	_, err := c.slot.get()
	if err == nil {
		err = c.slot.set(items)
	}
	if err != nil {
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
	c.dropUnkept()
	c.settle()
}

func (c *cardList) keeps(item map[string]any) bool { return c.spec.keep == nil || c.spec.keep(item) }

// dropUnkept takes away the cards whose items are not stored.
func (c *cardList) dropUnkept() {
	for i, item := range slices.Backward(c.local) {
		if !c.keeps(item) {
			c.local = slices.Delete(c.local, i, i+1)
			c.dropCard(i)
		}
	}
}

// hold keeps the cards as a draft over what is stored, saying why the
// target refuses them.
func (c *cardList) hold(err error) {
	c.drafting, c.drafted = true, c.slot.shown()
	c.draft.Error(locale.T().Get("settings-list-draft"), err, nil)
}

// fieldSlot is the slot of one key of card i: unset removes the key.
func (c *cardList) fieldSlot(i int, key string) valuePlace {
	return cardPlace{cards: c, card: c.cards[i], key: key}
}

// cardPlace is one key of a card's item, wherever the card stands.
type cardPlace struct {
	cards *cardList
	card  *card
	key   string
}

func (p cardPlace) get() (any, error) {
	if at := p.card.at; at >= 0 && at < len(p.cards.local) {
		return p.cards.local[at][p.key], nil
	}
	return nil, nil
}

// edit commits what change makes of the card's item.
func (p cardPlace) edit(change func(item map[string]any)) {
	c, at := p.cards, p.card.at
	if at < 0 || at >= len(c.local) {
		return
	}
	if c.local[at] == nil {
		c.local[at] = map[string]any{}
	}
	change(c.local[at])
	c.commit()
	if at = p.card.at; at < 0 {
		return
	}
	c.retitle(at)
	c.regroup(at)
}

func (p cardPlace) set(v any) error {
	p.edit(func(item map[string]any) { item[p.key] = v })
	return nil
}

func (p cardPlace) unset() error {
	p.edit(func(item map[string]any) { delete(item, p.key) })
	return nil
}

func (p cardPlace) unread(err error) {
	p.cards.slot.unread(fmt.Errorf("item %d: %s: %w", p.card.at+1, p.key, err))
}

func (c *cardList) rebuild() {
	c.list.Clear()
	c.cards = nil
	c.groups = nil
	for i := range c.local {
		c.addCard(i)
	}
	c.settle()
}

// settle shows what the cards around one say of it, once cards came or went.
func (c *cardList) settle() {
	c.end.show(len(c.local))
	c.retitleAll()
	c.validate()
	c.applyFilter()
}

// removeItem takes card i away, its Undo putting the item back where it
// stood.
func (c *cardList) removeItem(i int) {
	if i < 0 || i >= len(c.local) {
		return
	}
	item, name := c.local[i], c.itemName(i)
	c.local = append(c.local[:i:i], c.local[i+1:]...)
	c.dropCard(i)
	c.settle()
	c.commit()
	c.k.offerUndo(name, func() {
		at := min(i, len(c.local))
		c.local = insertAt(c.local, at, item)
		c.addCard(at)
		c.settle()
		c.commit()
	})
}

// itemName is what card i is called: its title, else its identity.
func (c *cardList) itemName(i int) string {
	if c.spec.title != nil {
		return c.spec.title(c.local[i], i+1)
	}
	if id := c.spec.identity; id != nil {
		return valueText(c.local[i][id.key])
	}
	return ""
}

// refresh follows the store (the watcher): with as many items as the
// cards keep, those cards take the stored values in place; with
// another count cards come or go where the lists differ.
func (c *cardList) refresh() {
	if c.drafting && reflect.DeepEqual(c.slot.shown(), c.drafted) {
		return
	}
	c.drafting = false
	c.draft.Clear()
	stored := c.slot.shown()
	if !reflect.DeepEqual(stored, c.local) {
		var kept []int
		for i, m := range c.local {
			if c.keeps(m) {
				kept = append(kept, i)
			}
		}
		if len(kept) != len(stored) {
			c.recount(stored)
		} else {
			for j, i := range kept {
				c.local[i] = stored[j]
			}
		}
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

// recount makes stored, of another count than the cards, their items: a card
// comes or goes past the items both start with, ahead of those both end with.
func (c *cardList) recount(stored []map[string]any) {
	c.dropUnkept()
	first, last := 0, 0
	for first < min(len(c.local), len(stored)) && reflect.DeepEqual(c.local[first], stored[first]) {
		first++
	}
	for last < min(len(c.local), len(stored))-first && reflect.DeepEqual(c.local[len(c.local)-1-last], stored[len(stored)-1-last]) {
		last++
	}
	was := len(c.local)
	c.local = stored
	for at := was - last - 1; at >= max(first, len(stored)-last); at-- {
		c.dropCard(at)
	}
	for at := was - last; at < len(stored)-last; at++ {
		c.addCard(at)
	}
	c.settle()
}

// cardRow makes a full-width row with the card list spec builds.
func cardRow(spec cardSpec) rowOpt {
	return cardRowFor(func(*kit) cardSpec { return spec })
}

// cardRowFor is cardRow over a spec that reads the kit it is built in.
func cardRowFor(spec func(k *kit) cardSpec) rowOpt {
	return func(r *rowSpec) {
		r.fullWidth = true
		r.editor = func(k *kit, s valuePlace, _ config.FieldMeta) control {
			return newCardList(k, slotOf[[]map[string]any](s), spec(k))
		}
	}
}
