package settings

import (
	"log"
	"maps"
	"reflect"
	"slices"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/icons"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// The list editors (string_list, icon_list, enum_list): one row per
// item with move up, move down and remove, the list's end below, every
// edit writing the whole list; an outside change rebuilds the rows.

// listItem is one row's control over one item.
type listItem[E any] interface {
	part
	itemValue() E
}

// listSpec shapes a list editor: the add button's message key, the
// row's class, whether rows reorder, the item control for a value
// (changed writes the list, or says why it is refused), and a new item's
// value.
type listSpec[E comparable] struct {
	addKey   string
	rowClass string
	reorder  bool
	item     func(k *kit, v E, changed func() error) listItem[E]
	blank    func(listed []E) E
	classes  []string
	// listCls is the rows container's class (string-list).
	listCls string
	// decode turns the stored value into items, encode items into the
	// stored value (a map's pairs); nil for a plain list.
	decode func(v any) ([]E, error)
	encode func(items []E) any
	// pick, when set, chooses a new item instead of adding blank: it opens
	// beside the add button and calls choose with each value the user
	// settles on, the first adding the item and later ones replacing it, so
	// a dismissed pick adds nothing.
	pick func(anchor widget.Widget, choose func(v E))
	// full reports whether the listed items take no more; nil never do.
	full func(listed []E) bool
	// settle, when set, turns the rows into the list they stand for
	// before each write, given the stored items they were edited from;
	// rows it changes are rebuilt.
	settle func(stored, listed []E) []E
}

// slot is the list at at, its items as the spec reads and writes them.
func (s listSpec[E]) slot(at valuePlace) slot[[]E] {
	if s.decode == nil {
		return slotOf[[]E](at)
	}
	return codedSlot(at, s.decode, s.encode)
}

// stored is items as the config holds them.
func (s listSpec[E]) stored(items []E) any {
	if s.encode == nil {
		return items
	}
	return s.encode(items)
}

// listLine is an item's row; up and down move it, nil without reordering.
type listLine[E any] struct {
	listItem[E]
	row      *widget.Box
	up, down *widget.Button
}

type listEditor[E comparable] struct {
	onBox
	k     *kit
	slot  slot[[]E]
	spec  listSpec[E]
	rows  *widget.Box
	end   listEnd
	items []*listLine[E]
	// drafting says the config refused the rows, which stay for their user
	// to finish while it still holds drafted.
	drafting bool
	drafted  []E
}

func newListEditor[E comparable](k *kit, s slot[[]E], spec listSpec[E]) *listEditor[E] {
	c := &listEditor[E]{k: k, slot: s, spec: spec}
	c.root = rootBox{gapBox(widget.Column), owned{c}}
	c.root.AddClass(append([]string{"string-list-editor"}, spec.classes...)...)
	c.rows = gapBox(widget.Column)
	listCls := spec.listCls
	if listCls == "" {
		listCls = "string-list"
	}
	c.rows.AddClass(listCls)
	c.root.Append(c.rows, false)
	// A new row writes only when it changes the stored value: a blank
	// list item does, a map's keyless pair encodes away and does not.
	c.end = k.listEnd(c.root.Box, "", spec.addKey, func() {
		if spec.pick != nil {
			c.pickNew()
			return
		}
		c.appendRow(spec.blank(c.values()))
		if !c.shows(c.slot.shown()) {
			c.addDraft()
		}
	})
	c.rebuild(c.slot.shown())
	return c
}

// addValue appends an item to the list (a typed pattern beside Add).
func (c *listEditor[E]) addValue(v E) {
	c.rebuild(append(c.values(), v))
	c.commit()
}

// shows reports whether the rows stand for the stored list.
func (c *listEditor[E]) shows(stored []E) bool {
	return sameStored(c.spec.stored(stored), c.spec.stored(c.values()))
}

func (c *listEditor[E]) values() []E {
	out := make([]E, len(c.items))
	for i, it := range c.items {
		out[i] = it.itemValue()
	}
	return out
}

// commit writes the rows, or puts them back to the stored list.
func (c *listEditor[E]) commit() {
	err := c.write()
	c.drafting = false
	restoreOn(c, err)
}

// draft writes the rows as an item is edited: refused, they stay to be
// finished.
func (c *listEditor[E]) draft() error {
	err := c.write()
	c.drafting, c.drafted = err != nil, c.slot.shown()
	return err
}

// addDraft writes a new blank item, which its user fills where the config
// refuses it blank.
func (c *listEditor[E]) addDraft() {
	if err := c.draft(); err != nil {
		log.Printf("settings: a new list item is still a draft: %v", err)
	}
}

// discardDraft puts the rows back to the stored list.
func (c *listEditor[E]) discardDraft() {
	c.rebuild(c.slot.shown())
	c.drafting = false
}

// write stores the rows over the list they were edited from: one that
// cannot be read stays as it is.
func (c *listEditor[E]) write() error {
	stored, err := c.slot.get()
	if err != nil {
		c.slot.unread(err)
		return err
	}
	if c.spec.settle != nil {
		values := c.values()
		if settled := c.spec.settle(stored, values); !slices.Equal(settled, values) {
			c.rebuild(settled)
		}
	}
	c.fit()
	return c.slot.set(c.values())
}

// rebuild makes values the rows, each held by a row that has it: the rows of
// a refused draft are marked, so none of them stays.
func (c *listEditor[E]) rebuild(values []E) {
	held := slices.Clone(c.items)
	if c.drafting {
		held = nil
	}
	c.items = make([]*listLine[E], len(values))
	for i, v := range values {
		at := slices.IndexFunc(held, func(l *listLine[E]) bool { return l != nil && l.itemValue() == v })
		if i < len(held) && held[i] != nil && held[i].itemValue() == v {
			at = i
		}
		if at < 0 {
			c.items[i] = c.line(v)
			continue
		}
		c.items[i], held[at] = held[at], nil
	}
	c.lay()
}

func (c *listEditor[E]) lay() {
	rows := make([]widget.Widget, len(c.items))
	for i, l := range c.items {
		rows[i] = l.row
	}
	c.rows.SetChildren(rows...)
	c.fit()
}

// fit shows the empty line while there is no row, hides the add button
// once the list is full, and enables each row's arrows only toward a row
// they can swap with. An empty list that nothing can be added to is
// disabled.
func (c *listEditor[E]) fit() {
	c.end.show(len(c.items))
	takes := c.spec.full == nil || !c.spec.full(c.values())
	c.end.add.SetVisible(takes)
	c.root.SetEnabled(takes || len(c.items) > 0)
	if !c.spec.reorder {
		return
	}
	for i, l := range c.items {
		l.up.SetEnabled(i > 0)
		l.down.SetEnabled(i < len(c.items)-1)
	}
}

// pickNew has the spec's pick choose a new item: its first choice adds
// the item, each later one replaces it.
func (c *listEditor[E]) pickNew() {
	at := -1
	c.spec.pick(c.end.add, func(v E) {
		values := c.values()
		if at < 0 || at >= len(values) {
			at = len(values)
			values = append(values, v)
		} else {
			values[at] = v
		}
		c.rebuild(values)
		c.commit()
	})
}

func (c *listEditor[E]) appendRow(v E) {
	c.items = append(c.items, c.line(v))
	c.lay()
}

func (c *listEditor[E]) line(v E) *listLine[E] {
	l := &listLine[E]{listItem: c.spec.item(c.k, v, c.draft), row: gapBox(widget.Row)}
	l.row.AddClass(c.spec.rowClass)
	l.row.AppendAligned(l.widget(), true, widget.AlignCenter)
	if c.spec.reorder {
		l.up, l.down = c.k.moveButtons(func(by int) { c.move(l, by) })
		l.row.AppendAligned(l.up, false, widget.AlignCenter)
		l.row.AppendAligned(l.down, false, widget.AlignCenter)
	}
	l.row.AppendAligned(c.k.removeButton("settings-list-remove", func() { c.remove(l) }), false, widget.AlignCenter)
	return l
}

func (c *listEditor[E]) remove(item *listLine[E]) {
	i := slices.Index(c.items, item)
	if i < 0 {
		return
	}
	values := c.values()
	removed := values[i]
	c.rebuild(slices.Delete(values, i, i+1))
	c.commit()
	c.k.offerUndo(listEntryName(removed), func() {
		c.rebuild(insertAt(c.slot.shown(), i, removed))
		c.commit()
	})
}

// listEntryName names a list editor's entry in its undo: a word itself,
// a pair by its key.
func listEntryName(v any) string {
	switch v := v.(type) {
	case string:
		return v
	case pair:
		return v[0]
	}
	return ""
}

func (c *listEditor[E]) move(item *listLine[E], delta int) {
	i := slices.Index(c.items, item)
	j := i + delta
	if i < 0 || j < 0 || j >= len(c.items) {
		return
	}
	values := c.values()
	values[i], values[j] = values[j], values[i]
	c.rebuild(values)
	c.commit()
}

// refresh rebuilds only when the stored list moved away from the rows
// (the watcher's check), so typing keeps its entry.
func (c *listEditor[E]) refresh() {
	stored := c.slot.shown()
	if c.drafting && sameStored(stored, c.drafted) {
		return
	}
	if !c.shows(stored) {
		c.rebuild(stored)
	}
	c.drafting = false
}

// listRow makes a full-width row with the list editor spec builds.
func listRow[E comparable](spec func(k *kit, meta config.FieldMeta) listSpec[E]) rowOpt {
	return func(r *rowSpec) {
		r.fullWidth = true
		r.editor = func(k *kit, at valuePlace, meta config.FieldMeta) control {
			s := spec(k, meta)
			return newListEditor(k, s.slot(at), s)
		}
	}
}

// textItem is a string_list row: an entry.
type textItem struct{ onEntry }

func (t *textItem) itemValue() string { return t.root.Text() }

// stringList edits a list of strings.
var stringList = listRow(func(*kit, config.FieldMeta) listSpec[string] { return stringListSpec() })

// stringListSpec is a list of words, an entry per item.
func stringListSpec() listSpec[string] { return textListSpec("") }

// hintedList is a list of words whose empty entries show the message
// key's text, what an item holds.
func hintedList(key string) rowOpt {
	return listRow(func(*kit, config.FieldMeta) listSpec[string] { return textListSpec(locale.T().Get(key)) })
}

// textListSpec is a list of words, an entry per item showing
// placeholder while empty.
func textListSpec(placeholder string) listSpec[string] {
	return listSpec[string]{
		addKey: "settings-list-add", rowClass: "string-list-row", reorder: true, blank: always(""),
		item: func(k *kit, v string, changed func() error) listItem[string] {
			e := k.entry()
			e.SetText(v)
			e.SetPlaceholder(placeholder)
			e.OnChanged = typed(e, changed)
			c := &textItem{}
			c.root = rootEntry{e, owned{c}}
			return c
		},
	}
}

// iconItem is an icon_list row: the icon picker over the item.
type iconItem struct {
	*iconEditor
	value *string
}

func (i *iconItem) itemValue() string { return *i.value }

// iconList edits a list of icon names, or holds one stateful icon: a
// module steps a stateful icon through its states itself, so choosing
// one makes it the whole list and the list takes no more until it is
// changed back to a plain icon.
var iconList = listRow(func(k *kit, _ config.FieldMeta) listSpec[string] { return iconListSpec(k) })

func iconListSpec(k *kit) listSpec[string] {
	cache := k.iconCache
	return listSpec[string]{
		addKey: "settings-list-add", rowClass: "string-list-row", reorder: true, blank: always(""),
		item: func(k *kit, v string, changed func() error) listItem[string] {
			item := &iconItem{iconEditor: newIconEditor(k, stringSlot(&v, changed)), value: &v}
			item.root.claim(item)
			return item
		},
		full:   func(listed []string) bool { return slices.ContainsFunc(listed, statefulIconItemIn(cache)) },
		settle: func(stored, listed []string) []string { return settleIconList(cache, stored, listed) },
	}
}

// settleIconList is the icon list the rows stand for, as cache
// resolves its icons: a stateful icon alone, the one just chosen over
// one the list held before, else the rows as they are.
func settleIconList(cache *icons.Cache, stored, listed []string) []string {
	if len(listed) < 2 {
		return listed
	}
	stateful := statefulIconItemIn(cache)
	i := slices.IndexFunc(listed, func(v string) bool { return !slices.Contains(stored, v) && stateful(v) })
	if i < 0 {
		i = slices.IndexFunc(listed, stateful)
	}
	if i < 0 {
		return listed
	}
	return listed[i : i+1]
}

// statefulIconItemIn reports whether an icon list item names an icon
// cache resolves to a stateful one; one that cannot be loaded is logged
// and counts as plain, which every list entry may be.
func statefulIconItemIn(cache *icons.Cache) func(name string) bool {
	return func(name string) bool {
		stateful, err := iconHasStates(cache, name)
		if err != nil {
			log.Printf("settings: icon list: %v", err)
		}
		return stateful
	}
}

// enumItem is an enum_list row: the variants' closed choice.
type enumItem struct {
	*choiceControl
	value *string
}

func (e *enumItem) itemValue() string { return *e.value }

func enumListSpec(elem config.FieldMeta) listSpec[string] {
	return listSpec[string]{
		addKey: "settings-list-add", rowClass: "string-list-row", reorder: true,
		blank: func(listed []string) string {
			for _, v := range elem.Variants {
				if !slices.Contains(listed, v) {
					return v
				}
			}
			return ""
		},
		full: func(listed []string) bool { return len(listed) >= len(elem.Variants) },
		item: func(k *kit, v string, changed func() error) listItem[string] {
			item := &enumItem{choiceControl: newChoiceControl(k, stringSlot(&v, changed), enumChoice(elem)).filling(), value: &v}
			item.root.claim(item)
			return item
		},
	}
}

func always[E any](v E) func([]E) E { return func([]E) E { return v } }

// sameStored compares stored values, an empty list or map equal to
// none.
func sameStored(a, b any) bool {
	return emptyStored(a) && emptyStored(b) || reflect.DeepEqual(a, b)
}

// emptyStored is whether a stored value holds nothing: none, or an empty
// list or map.
func emptyStored(v any) bool {
	rv := reflect.ValueOf(v)
	return v == nil || ((rv.Kind() == reflect.Slice || rv.Kind() == reflect.Map) && rv.Len() == 0)
}

// pair is a map's entry: its key and its value.
type pair = [2]string

type mapItem struct {
	onBox
	key    *widget.Entry
	value  *string
	editor widget.Widget
}

func (m *mapItem) itemValue() pair { return pair{m.key.Text(), *m.value} }

var iconMap = listRow(func(*kit, config.FieldMeta) listSpec[pair] { return iconMapSpec() })

// typed is what an item's entry does as it is typed into: a text the list
// is refused with stays in the entry, marked, to be typed right.
func typed(e *widget.Entry, changed func() error) func(string) {
	return func(string) { e.SetClass(css.Error, changed() != nil) }
}

// stringSlot is the item value holds, changed writing the list it is in;
// a refused one is taken back. "" is no value.
func stringSlot(value *string, changed func() error) slot[string] {
	set := func(v string) error {
		was := *value
		*value = v
		err := changed()
		if err != nil {
			*value = was
		}
		return err
	}
	return slot[string]{
		read:  func() (string, bool, error) { return *value, *value != "", nil },
		write: set,
		drop:  func() error { return set("") },
		say:   func(err error) { logUnread("a list's item", err) },
	}
}

func iconMapSpec() listSpec[pair] {
	return pairMapSpec("settings-map-pattern-placeholder", false, func(k *kit, value slot[string]) widget.Widget {
		return newIconEditor(k, value).widget()
	})
}

func pairMapSpec(keyPlaceholder string, fill bool, value func(k *kit, value slot[string]) widget.Widget) listSpec[pair] {
	return mapSpec(func(k *kit, p pair, changed func() error) listItem[pair] {
		row := &mapItem{key: k.entry(), value: &p[1]}
		row.root = rootBox{gapBox(widget.Row), owned{row}}
		row.key.SetPlaceholder(locale.T().Get(keyPlaceholder))
		row.key.SetText(p[0])
		row.key.OnChanged = typed(row.key, changed)
		row.root.Append(row.key, true)
		row.editor = value(k, stringSlot(row.value, changed))
		row.root.AppendAligned(row.editor, fill, widget.AlignCenter)
		return row
	}, func(key string) bool { return key != "" })
}

// mapSpec is a map of strings as a row per pair, a pair stored once keep
// holds for its key.
func mapSpec(item func(k *kit, p pair, changed func() error) listItem[pair], keep func(key string) bool) listSpec[pair] {
	return listSpec[pair]{
		addKey: "settings-map-add", rowClass: "string-map-row", blank: always(pair{}), classes: []string{"string-map-editor"}, listCls: "string-map",
		item:   item,
		decode: decodePairs,
		encode: encodePairs(func(p pair) bool { return keep(p[0]) }),
	}
}

func decodePairs(v any) ([]pair, error) {
	texts, err := decodeTexts(v)
	if err != nil {
		return nil, err
	}
	out := make([]pair, 0, len(texts))
	for _, key := range slices.Sorted(maps.Keys(texts)) {
		out = append(out, pair{key, texts[key]})
	}
	return out, nil
}

func encodePairs(keep func(pair) bool) func([]pair) any {
	return func(pairs []pair) any {
		out := map[string]any{}
		for _, p := range pairs {
			if keep(p) {
				out[p[0]] = p[1]
			}
		}
		return out
	}
}
