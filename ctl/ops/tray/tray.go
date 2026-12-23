// Package tray is the operations on the items that apps put in the tray,
// and on their menus.
package tray

import (
	"context"
	"iter"
	"slices"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/changed"
	"github.com/stubbedev/lys/ctl/ops/internal/named"
	"github.com/stubbedev/lys/shell/service/trayipc"
)

// Noun is `lysctl tray`.
func Noun(c *dial.Connections) op.Noun { return noun(onTray1(c)) }

func noun(on op.Service[tray]) op.Noun {
	return op.Noun{
		Name:    "tray",
		Area:    op.Shell,
		Summary: "The items that apps put in the tray, and their menus",
		Declare: func() []op.Operation {
			return []op.Operation{list(on), activate(on), menu(on), choose(on), watch(on)}
		},
	}
}

func statusValue(s trayipc.Status) op.Value {
	switch s {
	case trayipc.Attention:
		return op.Text(s).In(op.Warn)
	case trayipc.Passive:
		return op.Text(s).In(op.Muted)
	}
	return op.Text(s)
}

var itemFields = op.Fields[trayipc.Item]{
	{Label: "ID", Value: func(i trayipc.Item) op.Value { return op.Text(i.ID) }},
	{Label: "Title", Value: func(i trayipc.Item) op.Value { return op.Text(i.Title) }},
	{Label: "Status", Value: func(i trayipc.Item) op.Value { return statusValue(i.Status) }},
	{Label: "Menu", Value: func(i trayipc.Item) op.Value { return op.YesNo(i.Menu) }},
	{Label: "Icon", Value: func(i trayipc.Item) op.Value { return op.Text(i.Icon).In(op.Muted) }},
}

func list(on op.Service[tray]) op.Operation {
	return op.New(on, op.Spec[tray, op.None, []trayipc.Item]{
		Verb: "list", Effect: op.Read, Public: true,
		Summary: "List the items in the tray",
		Help:    "An item is active, passive when its app has nothing to tell, or asks for attention.",
		Run: func(ctx context.Context, t tray, _ op.None) ([]trayipc.Item, error) {
			return t.Items(ctx)
		},
		View: itemFields.Table("The tray is empty.", nil),
	})
}

// one is the thing of all that has the id name, else the only one that is
// labelled so.
func one[T any](kind string, all []T, name string, id, label func(T) string) (T, error) {
	if i := slices.IndexFunc(all, func(v T) bool { return id(v) == name }); i >= 0 {
		return all[i], nil
	}
	return named.One(named.Kind{Word: kind, Key: "ID"}, all, name, func(v T, name string) bool {
		return strings.EqualFold(label(v), name)
	})
}

type itemParams struct{ Item string }

func (p *itemParams) param(on op.Service[tray], fits func(trayipc.Item) bool) op.Param {
	return op.Arg("item", &p.Item, "The ID or the title of an item, as list shows them").Completing(named.Completing(on,
		func(ctx context.Context, t tray) ([]trayipc.Item, error) {
			items, err := t.Items(ctx)
			return slices.DeleteFunc(items, func(i trayipc.Item) bool { return !fits(i) }), err
		},
		func(i trayipc.Item) op.Candidate { return op.Candidate{Value: i.ID, Help: i.Title} }))
}

func (p itemParams) id(ctx context.Context, t tray) (string, error) {
	items, err := t.Items(ctx)
	if err != nil {
		return "", err
	}
	item, err := one("tray item", items, p.Item,
		func(i trayipc.Item) string { return i.ID },
		func(i trayipc.Item) string { return i.Title })
	return item.ID, err
}

func anyItem(trayipc.Item) bool { return true }

func hasMenu(i trayipc.Item) bool { return i.Menu }

func activate(on op.Service[tray]) op.Operation {
	return op.New(on, op.Spec[tray, itemParams, op.None]{
		Verb: "activate", Effect: op.Write, Public: true,
		Summary: "Do what a click on an item does",
		Help:    "What that is, its app decides. An item that only has a menu cannot be activated.",
		Params:  func(p *itemParams) []op.Param { return []op.Param{p.param(on, anyItem)} },
		Run: func(ctx context.Context, t tray, p itemParams) (op.None, error) {
			id, err := p.id(ctx, t)
			if err != nil {
				return op.None{}, err
			}
			return op.None{}, t.Activate(ctx, id)
		},
		View: op.Done,
	})
}

// Entry is an entry of a menu that does something when it is chosen.
type Entry struct {
	ID    int32  `json:"id"`
	Label string `json:"label"`
	// Submenu is the labels of the submenus to open to see it, the first
	// one first.
	Submenu []string `json:"submenu"`
	// Enabled is whether it can be chosen now.
	Enabled bool `json:"enabled"`
}

func (e Entry) id() string { return strconv.Itoa(int(e.ID)) }

func (e Entry) label() string { return e.Label }

func (e Entry) path() string { return strings.Join(append(slices.Clip(e.Submenu), e.Label), " > ") }

var entryFields = op.Fields[Entry]{
	{Label: "ID", Value: func(e Entry) op.Value { return op.Count(e.ID) }},
	{Label: "Entry", Value: func(e Entry) op.Value { return op.Text(e.path()) }},
	{Label: "Enabled", Value: func(e Entry) op.Value { return op.YesNo(e.Enabled) }},
}

// entriesOf is the entries of a menu that do something: neither separators
// nor what opens a submenu.
func entriesOf(shown []trayipc.Entry) []Entry {
	parents := make(map[int32]bool, len(shown))
	for _, e := range shown {
		parents[e.Parent] = true
	}
	submenus := make(map[int32][]string, len(parents))
	entries := make([]Entry, 0, len(shown))
	for _, e := range shown {
		switch above := submenus[e.Parent]; {
		case parents[e.ID]:
			submenus[e.ID] = append(slices.Clip(above), e.Label)
		case !e.Separator:
			entries = append(entries, Entry{ID: e.ID, Label: e.Label, Submenu: above, Enabled: e.Enabled})
		}
	}
	return entries
}

// menu is the item's ID and the entries of its menu.
func (p itemParams) menu(ctx context.Context, t tray) (string, []Entry, error) {
	id, err := p.id(ctx, t)
	if err != nil {
		return "", nil, err
	}
	shown, err := t.Menu(ctx, id)
	return id, entriesOf(shown), err
}

func menu(on op.Service[tray]) op.Operation {
	return op.New(on, op.Spec[tray, itemParams, []Entry]{
		Verb: "menu", Effect: op.Read,
		Summary: "List what can be chosen in the menu of an item",
		Help:    "An entry of a submenu is listed after the names of the submenus it is in. An app may number its entries anew whenever its menu opens.",
		Params:  func(p *itemParams) []op.Param { return []op.Param{p.param(on, hasMenu)} },
		Run: func(ctx context.Context, t tray, p itemParams) ([]Entry, error) {
			_, entries, err := p.menu(ctx, t)
			return entries, err
		},
		View: entryFields.Table("The menu is empty.", nil),
	})
}

type chooseParams struct {
	itemParams
	Entry string
}

func choose(on op.Service[tray]) op.Operation {
	return op.New(on, op.Spec[tray, chooseParams, op.None]{
		Verb: "choose", Effect: op.Write,
		Summary: "Choose an entry in the menu of an item",
		Examples: []op.Example{
			{Args: "nm-applet 'Enable Wi-Fi'", Does: "choose an entry by its label"},
		},
		Params: func(p *chooseParams) []op.Param {
			return []op.Param{
				p.param(on, hasMenu),
				op.Arg("entry", &p.Entry, "The ID or the label of an entry, as menu shows them").Completing(named.Completing(on,
					func(ctx context.Context, t tray) ([]Entry, error) {
						_, entries, err := p.menu(ctx, t)
						return slices.DeleteFunc(entries, func(e Entry) bool { return !e.Enabled }), err
					},
					func(e Entry) op.Candidate { return op.Candidate{Value: e.id(), Help: e.path()} })),
			}
		},
		Run: func(ctx context.Context, t tray, p chooseParams) (op.None, error) {
			id, entries, err := p.menu(ctx, t)
			if err != nil {
				return op.None{}, err
			}
			entry, err := one("choice", entries, p.Entry, Entry.id, Entry.label)
			if err != nil {
				return op.None{}, err
			}
			return op.None{}, t.Invoke(ctx, id, entry.ID)
		},
		View: op.Done,
	})
}

// Change is an item as it is now, or was when it left the tray.
type Change struct {
	trayipc.Item
	Gone bool `json:"gone"`
}

func (c Change) view() op.Document {
	status := statusValue(c.Status)
	if c.Gone {
		status = op.Text("gone").In(op.Muted)
	}
	return op.Answer(op.Text(c.ID), status, op.Text(c.Title))
}

func watch(on op.Service[tray]) op.Operation {
	return op.Watch(on, op.WatchSpec[tray, op.None, Change]{
		Verb:    "watch",
		Summary: "Print each item now and when it comes, changes or goes",
		Run: func(ctx context.Context, t tray, _ op.None) iter.Seq2[Change, error] {
			return changes(t.Follow(ctx))
		},
		View: Change.view,
	})
}

func changes(lists iter.Seq2[[]trayipc.Item, error]) iter.Seq2[Change, error] {
	return func(yield func(Change, error) bool) {
		same := func(a, b trayipc.Item) bool { return a.ID == b.ID }
		equal := func(a, b trayipc.Item) bool { return a == b }
		for change, err := range changed.Of(lists, same, equal) {
			if !yield(Change{Item: change.Item, Gone: change.Gone}, err) {
				return
			}
		}
	}
}
