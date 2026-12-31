package settings

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/settings/internal/wmconfig"
	"github.com/stubbedev/lys/ui/widget"
)

const (
	workspacesPath  = "workspaces"
	scratchpadsPath = "scratchpads"
	itemNameKey     = "name"
)

// wmWorkspacesRow is lys-wm's workspace rules as cards: each titled by
// its name, its number or the workspaces it matches, a new one taking the
// lowest number no rule holds yet.
func wmWorkspacesRow() rowSpec {
	return wmField(workspacesPath, func(r *rowSpec) {
		r.fullWidth = true
		r.editor = func(k *kit, s valuePlace, _ config.FieldMeta) control {
			rules := slotOf[[]map[string]any](s)
			return newCardList(k, rules, cardSpec{
				check:      k.wm.checkItems(workspacesPath),
				title:      workspaceTitle,
				fields:     wmItemFields(k.wm, wmObject([]string{workspacesPath, wmconfig.Each}, workspacesPath)),
				blank:      func() map[string]any { return map[string]any{"id": nextWorkspaceID(rules.shown())} },
				searchable: true,
				collapsed:  true,
			})
		}
	})
}

func workspaceTitle(item map[string]any, number int) string {
	t := locale.T()
	if name := valueText(item[itemNameKey]); name != "" {
		return name
	}
	if id, ok := numeric(item["id"]); ok {
		return t.Get("wm-workspace-number", i18n.Int("number", int64(id)))
	}
	if match, ok := item["match"].(string); ok {
		if key := config.EnumLabelKey(wmChoiceType("workspaces.match"), match); t.Has(key) {
			return t.Get(key)
		}
		return match
	}
	return t.Get("wm-card-number", i18n.Int("number", int64(number)))
}

func nextWorkspaceID(rules []map[string]any) int64 {
	taken := map[int64]bool{}
	for _, rule := range rules {
		if id, ok := numeric(rule["id"]); ok {
			taken[int64(id)] = true
		}
	}
	id := int64(1)
	for taken[id] {
		id++
	}
	return id
}

// wmScratchpadsRow is lys-wm's named scratchpads as cards, the name
// in each card's header.
func wmScratchpadsRow() rowSpec {
	return wmNamedCards(scratchpadsPath, "wm-scratchpads-name", nil)
}

// namedCardBody is what a named card holds below its name, and what a new
// one starts as.
type namedCardBody struct {
	fields []cardField
	blank  func() map[string]any
}

// wmNamedCards is the lys-wm mapping at path as cards: each entry a card
// with its name in the header and, unless body says otherwise, its
// value's keys below it.
func wmNamedCards(path, nameKey string, body func(k *kit) namedCardBody) rowSpec {
	return wmField(path, func(r *rowSpec) {
		r.fullWidth = true
		r.editor = func(k *kit, s valuePlace, _ config.FieldMeta) control {
			check := k.wm.checker(path)
			var b namedCardBody
			if body != nil {
				b = body(k)
			} else {
				b = namedCardBody{fields: wmItemFields(k.wm, wmObject([]string{path, wmconfig.Each}, path)), blank: func() map[string]any { return map[string]any{} }}
			}
			return newCardList(k, namedItemsSlot(slotOf[map[string]any](s)), cardSpec{
				check: func(items []map[string]any) func() error {
					named, err := namedItems(items)
					if err != nil {
						return func() error { return err }
					}
					return check(named)
				},
				identity: &identityField{key: itemNameKey, label: nameKey, unique: true, editor: func(k *kit, s valuePlace) identityControl {
					return newLiveText(k, slotOf[string](s), locale.T().Get(nameKey))
				}},
				fields: b.fields,
				blank:  b.blank,
				keep:   presetNamed,
			})
		}
	})
}

// namedItemsSlot shows a mapping of names to objects as a list of
// objects, each holding its name under name; a list written back is the
// mapping again. They stay in the order they were written in, new ones
// after them in the order of the names, so that no card changes places
// with another while it is renamed.
func namedItemsSlot(s slot[map[string]any]) slot[[]map[string]any] {
	var order []string
	place := func(name string) int {
		if i := slices.Index(order, name); i >= 0 {
			return i
		}
		return len(order)
	}
	items := mapped(s, func(m map[string]any) ([]map[string]any, error) {
		names := slices.SortedFunc(maps.Keys(m), func(a, b string) int { return cmp.Or(cmp.Compare(place(a), place(b)), cmp.Compare(a, b)) })
		out := make([]map[string]any, 0, len(m))
		for _, name := range names {
			item, err := readAs[map[string]any](m[name])
			if err != nil {
				return nil, fmt.Errorf("%s: %w", name, err)
			}
			if item = maps.Clone(item); item == nil {
				item = map[string]any{}
			}
			item[itemNameKey] = name
			out = append(out, item)
		}
		return out, nil
	}, func(items []map[string]any) (map[string]any, error) {
		m, err := namedItems(items)
		if err != nil {
			return nil, err
		}
		order = make([]string, len(items))
		for i, it := range items {
			order[i] = valueText(it[itemNameKey])
		}
		return m, nil
	})
	write := items.write
	items.write = func(list []map[string]any) error {
		if len(list) == 0 {
			return s.unset()
		}
		return write(list)
	}
	return items
}

// namedItems is the mapping a list of named objects stands for, refusing
// an item without a name and a name given twice.
func namedItems(items []map[string]any) (map[string]any, error) {
	out := make(map[string]any, len(items))
	for _, it := range items {
		item := maps.Clone(it)
		name := valueText(item[itemNameKey])
		if name == "" {
			return nil, errors.New("settings: an item has no name")
		}
		if _, dup := out[name]; dup {
			return nil, fmt.Errorf("settings: %q names two items", name)
		}
		delete(item, itemNameKey)
		out[name] = item
	}
	return out, nil
}

// percentSizeEditor is a size written as <width>%x<height>%: a number
// for each, from 1 to 100, named by its leading addon and in percent by
// its trailing one; a value of another form is kept and marked
// until one of them is changed.
type percentSizeEditor struct {
	onBox
	slot    slot[string]
	sides   [2]*widget.SpinButton
	unknown *widget.Badge
	syncing bool
}

var percentSizeLabels = [2]string{"wm-size-width", "wm-size-height"}

func newPercentSizeEditor(k *kit, s valuePlace, _ []string) control {
	t := locale.T()
	c := &percentSizeEditor{slot: slotOf[string](s)}
	c.root = rootBox{gapBox(widget.Row), owned{c}}
	c.unknown = k.unknownBadge()
	c.root.AppendAligned(c.unknown, false, widget.AlignCenter)
	for i := range c.sides {
		sb := k.spinButton(wholeSpin(1, 100))
		name := t.Get(percentSizeLabels[i])
		sb.SetOptional(t.Get("settings-inherited"))
		sb.SetTooltip(name)
		sb.SetAccessibleName(name)
		sb.OnCleared = func() { c.slot.clear(c) }
		sb.OnValueChanged = func(float64) { c.write() }
		c.sides[i] = sb
		field := k.inUnit(sb, unitPercent)
		field.Prepend(k.label(name))
		c.root.AppendAligned(field, false, widget.AlignCenter)
	}
	c.refresh()
	return c
}

func (c *percentSizeEditor) write() {
	if c.syncing {
		return
	}
	var parts [2]string
	for i, sb := range c.sides {
		if sb.Empty() {
			sb.SetValue(100)
		}
		parts[i] = strconv.Itoa(int(math.Round(sb.Value()))) + "%"
	}
	c.slot.commit(c, parts[0]+"x"+parts[1])
}

func (c *percentSizeEditor) refresh() {
	c.syncing = true
	defer func() { c.syncing = false }()
	text := c.slot.shown()
	w, h, ok := parsePercentSize(text)
	c.unknown.SetVisible(text != "" && !ok)
	if !ok {
		for _, sb := range c.sides {
			sb.Clear()
		}
		return
	}
	c.sides[0].SetValue(float64(w))
	c.sides[1].SetValue(float64(h))
}

func parsePercentSize(text string) (w, h int, ok bool) {
	ws, hs, found := strings.Cut(text, "x")
	if !found {
		return 0, 0, false
	}
	w, okW := percentPart(ws)
	h, okH := percentPart(hs)
	return w, h, okW && okH
}

func percentPart(s string) (int, bool) {
	digits, ok := strings.CutSuffix(s, "%")
	if !ok {
		return 0, false
	}
	n, err := strconv.Atoi(digits)
	return n, err == nil && n >= 1 && n <= 100
}
