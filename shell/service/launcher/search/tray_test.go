package search

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/lib/statusnotifier"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/shell/service/sni"
)

// fakeTray is the tray items and their menus, counting the bus calls a
// panel would make.
type fakeTray struct {
	mu        sync.Mutex
	items     []sni.Item
	menus     map[string]sni.MenuItem
	feeds     map[string]chan struct{}
	layouts   int
	openings  int
	clicked   []int32
	activated []string
}

func newFakeTray(items ...sni.Item) *fakeTray {
	return &fakeTray{items: items, menus: map[string]sni.MenuItem{}, feeds: map[string]chan struct{}{}}
}

func (f *fakeTray) Items() []sni.Item {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.items)
}

func (f *fakeTray) Item(key string) (sni.Item, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, it := range f.items {
		if it.Key() == key {
			return it, true
		}
	}
	return sni.Item{}, false
}

func (f *fakeTray) MenuOpening(context.Context, sni.Item) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.openings++
	return nil
}

func (f *fakeTray) MenuLayout(_ context.Context, it sni.Item) (sni.MenuItem, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.layouts++
	m, ok := f.menus[it.Key()]
	if !ok {
		return sni.MenuItem{}, errors.New("no menu")
	}
	return m, nil
}

func (f *fakeTray) MenuClicked(_ context.Context, _ sni.Item, id int32) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.clicked = append(f.clicked, id)
	return nil
}

func (f *fakeTray) WatchMenu(key string) (<-chan struct{}, func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	ch := make(chan struct{})
	f.feeds[key] = ch
	var once sync.Once
	return ch, func() { once.Do(func() { close(ch) }) }
}

func (f *fakeTray) Activate(_ context.Context, it sni.Item) error {
	f.activated = append(f.activated, "activate "+it.ID)
	return nil
}

func (f *fakeTray) SecondaryActivate(_ context.Context, it sni.Item) error {
	f.activated = append(f.activated, "secondary "+it.ID)
	return nil
}

func (f *fakeTray) setMenu(it sni.Item, m sni.MenuItem) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.menus[it.Key()] = m
}

func (f *fakeTray) feed(it sni.Item) chan struct{} {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.feeds[it.Key()]
}

func (f *fakeTray) counts() (openings, layouts int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.openings, f.layouts
}

func leaf(id int32, label string) sni.MenuItem {
	return sni.MenuItem{ID: id, Label: label, Enabled: true, Visible: true}
}

var playerItem = sni.Item{Bus: ":1.4", Path: statusnotifier.ItemPath, ID: "player", Title: "Player", IconName: "player", MenuPath: "/Menu"}

func playerMenu(shuffle sni.ToggleState) sni.MenuItem {
	repeat := leaf(5, "Repeat")
	repeat.Toggle, repeat.ToggleState = sni.ToggleCheckmark, shuffle
	hidden := leaf(6, "Hidden")
	hidden.Visible = false
	disabled := leaf(7, "Disabled")
	disabled.Enabled = false
	playback := leaf(3, "_Playback")
	playback.Children = []sni.MenuItem{leaf(4, "Next"), repeat}
	return sni.MenuItem{Children: []sni.MenuItem{leaf(1, "_Quit"), {ID: 2, Separator: true, Visible: true, Enabled: true}, playback, hidden, disabled}}
}

const (
	quitRow   = "Player › Quit"
	nextRow   = "Player › Playback › Next"
	repeatRow = "Player › Playback › Repeat"
)

func trayRows(t *testing.T, f *fakeTray, query string, want ...string) (*Tray, *sink) {
	t.Helper()
	tray := NewTray(f)
	s := &sink{}
	e := start(t, s, nil, tray)
	e.SetQuery(query, 1)
	untilHas(t, s, want...)
	return tray, s
}

func TestTheTrayMenusAreRowsByTheirPathLeavingOutHiddenAndDisabledEntries(t *testing.T) {
	f := newFakeTray(playerItem)
	f.setMenu(playerItem, playerMenu(sni.ToggleUnchecked))
	_, s := trayRows(t, f, "player", "Player", quitRow, nextRow, repeatRow)
	for _, title := range titles(s.last()) {
		if title == "Player › Hidden" || title == "Player › Disabled" || title == "Player › Playback" {
			t.Errorf("row %q shown", title)
		}
	}
	if got := rowTitled(t, s.last(), repeatRow).Entry.Hint; got != shelllocale.T("launcher-tray-off") {
		t.Errorf("the checkbox reads %q, want its state", got)
	}
	if got := rowTitled(t, s.last(), quitRow).Entry.Hint; got != "" {
		t.Errorf("a plain entry reads %q", got)
	}
}

func TestChoosingAnEntrySendsItsClickedEvent(t *testing.T) {
	f := newFakeTray(playerItem)
	f.setMenu(playerItem, playerMenu(sni.ToggleUnchecked))
	tray, s := trayRows(t, f, "next", nextRow)
	if o := tray.Actions(*rowTitled(t, s.last(), nextRow).Entry)[0].Run(context.Background()); o != (Close{}) {
		t.Fatalf("invoke: %#v", o)
	}
	if !slices.Equal(f.clicked, []int32{4}) {
		t.Errorf("clicked %v", f.clicked)
	}
}

func TestACheckboxTogglesInPlaceAndItsRowFollowsTheMenu(t *testing.T) {
	f := newFakeTray(playerItem)
	f.setMenu(playerItem, playerMenu(sni.ToggleUnchecked))
	tray, s := trayRows(t, f, "repeat", repeatRow)
	if o := tray.Actions(*rowTitled(t, s.last(), repeatRow).Entry)[0].Run(context.Background()); o != (Stay{}) {
		t.Fatalf("toggle: %#v, want the panel to stay", o)
	}
	f.setMenu(playerItem, playerMenu(sni.ToggleChecked))
	f.feed(playerItem) <- struct{}{}
	waitHint(t, s, repeatRow, shelllocale.T("launcher-tray-on"))
}

func waitHint(t *testing.T, s *sink, title, hint string) {
	t.Helper()
	waittest.Until(t, func() bool {
		for _, r := range s.last().Rows {
			if r.Entry != nil && r.Entry.Title == title {
				return r.Entry.Hint == hint
			}
		}
		return false
	}, title+" reading "+hint)
}

func TestAnEntryGoneFromItsMenuOrAnItemGoneFromTheTraySaysSo(t *testing.T) {
	f := newFakeTray(playerItem)
	f.setMenu(playerItem, playerMenu(sni.ToggleUnchecked))
	tray, s := trayRows(t, f, "player", nextRow, "Player")
	next, item := *rowTitled(t, s.last(), nextRow).Entry, *rowTitled(t, s.last(), "Player").Entry
	f.setMenu(playerItem, sni.MenuItem{Children: []sni.MenuItem{leaf(1, "Quit")}})
	if o, ok := tray.Actions(next)[0].Run(context.Background()).(Failed); !ok || !errors.Is(o.Err, errTrayEntryGone) {
		t.Errorf("an entry gone: %#v", o)
	}
	f.items = nil
	if o, ok := tray.Actions(next)[0].Run(context.Background()).(Failed); !ok || !errors.Is(o.Err, errTrayItemGone) || o.Summary != shelllocale.T("launcher-tray-item-gone", i18n.Str("app", "Player")) {
		t.Errorf("an item gone: %#v", o)
	}
	if o, ok := tray.Actions(item)[0].Run(context.Background()).(Failed); !ok || !errors.Is(o.Err, errTrayItemGone) {
		t.Errorf("activating an item gone: %#v", o)
	}
	if len(f.clicked) != 0 || len(f.activated) != 0 {
		t.Errorf("clicked %v, activated %v", f.clicked, f.activated)
	}
}

func TestAnItemsRowActivatesAndSecondaryActivatesIt(t *testing.T) {
	plain := sni.Item{Bus: ":1.5", Path: statusnotifier.ItemPath, ID: "chat"}
	f := newFakeTray(plain)
	tray, s := trayRows(t, f, "chat", "chat")
	actions := tray.Actions(*rowTitled(t, s.last(), "chat").Entry)
	if got := actionTitles(actions); !slices.Equal(got, []string{shelllocale.T("launcher-action-activate"), shelllocale.T("launcher-action-secondary-activate")}) {
		t.Fatalf("actions %q", got)
	}
	for _, a := range actions {
		if o := a.Run(context.Background()); o != (Close{}) {
			t.Fatal(o)
		}
	}
	if !slices.Equal(f.activated, []string{"activate chat", "secondary chat"}) {
		t.Errorf("activated %v", f.activated)
	}
	if openings, layouts := f.counts(); openings != 0 || layouts != 0 {
		t.Errorf("an item without a menu: %d openings, %d layout reads", openings, layouts)
	}
}

func TestTypingReadsEachMenuOnceAPanel(t *testing.T) {
	f := newFakeTray(playerItem)
	f.setMenu(playerItem, playerMenu(sni.ToggleUnchecked))
	s := &sink{}
	e := start(t, s, nil, NewTray(f))
	for i, q := range []string{"x", "xy", "xyz"} {
		e.SetQuery(q, uint64(i+1))
		until(t, s)
	}
	e.SetQuery("quit", 4)
	untilHas(t, s, quitRow)
	if openings, layouts := f.counts(); openings != 1 || layouts != 1 {
		t.Errorf("%d openings and %d layout reads over four keystrokes, want one each as the panel opened", openings, layouts)
	}
}

func TestAnEmptyTrayOffersNothing(t *testing.T) {
	s := &sink{}
	e := start(t, s, nil, NewTray(newFakeTray()))
	e.SetQuery("tray", 1)
	until(t, s)
}
