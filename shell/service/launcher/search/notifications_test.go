package search

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/service/notifications/notifymodel"
	"github.com/stubbedev/lys/shell/service/notifications"
)

// fakeNotifications is the notification history, counting its reads and
// recording what was done to it.
type fakeNotifications struct {
	mu        sync.Mutex
	list      []HistoryNotification
	err       error
	reach     notifications.Reach
	reachErr  error
	reads     int
	invoked   []string
	dismissed []uint32
	cleared   int
	ticks     chan struct{}
}

func (f *fakeNotifications) History(context.Context) ([]HistoryNotification, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reads++
	return slices.Clone(f.list), f.err
}

func (f *fakeNotifications) Changes() (<-chan struct{}, func()) {
	return f.ticks, func() {}
}

func (f *fakeNotifications) Reach(context.Context, uint32) (notifications.Reach, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.reach, f.reachErr
}

func (f *fakeNotifications) Invoke(_ uint32, key string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.invoked = append(f.invoked, key)
}

func (f *fakeNotifications) Dismiss(id uint32) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.dismissed = append(f.dismissed, id)
}

func (f *fakeNotifications) DismissAll() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.cleared++
}

func (f *fakeNotifications) readCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.reads
}

var (
	mailNote = HistoryNotification{
		ID: 3, App: "Mail", Summary: "Invoice from Acme", Body: "Your invoice is attached", Default: true,
		Actions: []NotificationAction{{Key: "archive", Label: "Archive"}},
	}
	buildNote  = HistoryNotification{ID: 2, App: "Terminal", Summary: "Build finished", Body: "make: done"}
	backupNote = HistoryNotification{ID: 1, App: "Backup", Summary: "Backup finished", Body: ""}
)

func notificationRows(t *testing.T, f *fakeNotifications, query string, want ...string) (*Notifications, *sink) {
	t.Helper()
	n := NewNotifications(f)
	s := &sink{}
	e := start(t, s, nil, n)
	e.SetQuery(query, 1)
	untilHas(t, s, want...)
	return n, s
}

func TestTheHistoryIsSearchedByAppSummaryAndBodyNewestFirst(t *testing.T) {
	f := &fakeNotifications{list: []HistoryNotification{mailNote, buildNote, backupNote}}
	_, s := notificationRows(t, f, "finished", "Build finished", "Backup finished")
	got := titles(s.last())
	if slices.Index(got, "Build finished") > slices.Index(got, "Backup finished") {
		t.Errorf("rows %q, want the newer of two alike first", got)
	}
	notificationRows(t, f, "terminal", "Build finished")
	_, s = notificationRows(t, f, "attached", "Invoice from Acme")
	if slices.Contains(titles(s.last()), "Build finished") {
		t.Errorf("rows %q match what the query is not in", titles(s.last()))
	}
	notificationRows(t, f, "clear all", shelllocale.T("launcher-notifications-clear-all"))
}

func TestChoosingANotificationRunsItsDefaultActionOnceThePanelLeft(t *testing.T) {
	f := &fakeNotifications{list: []HistoryNotification{mailNote}, reach: notifications.ReachSender}
	n, s := notificationRows(t, f, "invoice", "Invoice from Acme")
	row := *rowTitled(t, s.last(), "Invoice from Acme").Entry
	want := []string{shelllocale.T("launcher-action-open-notification"), shelllocale.T("launcher-action-copy-text"), "Archive", shelllocale.T("launcher-action-dismiss")}
	actions := n.Actions(row)
	if got := actionTitles(actions); !slices.Equal(got, want) {
		t.Fatalf("actions %q, want %q", got, want)
	}
	o, ok := actions[0].Run(context.Background()).(CloseThen)
	if !ok {
		t.Fatalf("open: %#v, want the panel closed first", o)
	}
	if len(f.invoked) != 0 {
		t.Fatal("invoked before the panel left")
	}
	o.Run()
	archive, _ := actions[2].Run(context.Background()).(CloseThen)
	archive.Run()
	if !slices.Equal(f.invoked, []string{notifymodel.DefaultActionID, "archive"}) {
		t.Errorf("invoked %q", f.invoked)
	}
	if o := actions[1].Run(context.Background()); o != (Copy{Text: "Invoice from Acme\nYour invoice is attached"}) {
		t.Errorf("copy text: %#v", o)
	}
	if o := actions[3].Run(context.Background()); o != (Close{}) || !slices.Equal(f.dismissed, []uint32{3}) {
		t.Errorf("dismiss: %#v, dismissed %v", o, f.dismissed)
	}
	if actions[3].Key != ActionKeyDelete {
		t.Error("Dismiss is not on Ctrl+Backspace")
	}
}

func TestANotificationWithoutADefaultActionOpensNothing(t *testing.T) {
	f := &fakeNotifications{list: []HistoryNotification{backupNote}, reach: notifications.ReachSender}
	n, s := notificationRows(t, f, "backup", "Backup finished")
	actions := n.Actions(*rowTitled(t, s.last(), "Backup finished").Entry)
	if got := actionTitles(actions); !slices.Equal(got, []string{shelllocale.T("launcher-action-copy-text"), shelllocale.T("launcher-action-dismiss")}) {
		t.Errorf("actions %q", got)
	}
	if o := actions[0].Run(context.Background()); o != (Copy{Text: "Backup finished"}) {
		t.Errorf("Enter: %#v, want the text copied", o)
	}
}

func TestAnActionWhoseSenderOrNotificationIsGoneSaysSo(t *testing.T) {
	f := &fakeNotifications{list: []HistoryNotification{mailNote}, reach: notifications.ReachHistory}
	n, s := notificationRows(t, f, "invoice", "Invoice from Acme")
	row := *rowTitled(t, s.last(), "Invoice from Acme").Entry
	o, ok := n.Actions(row)[0].Run(context.Background()).(Failed)
	if !ok || !errors.Is(o.Err, errNotificationSender) || o.Summary != shelllocale.T("launcher-notification-sender-gone", i18n.Str("app", "Mail")) {
		t.Errorf("the sender gone: %#v", o)
	}
	f.reach = notifications.ReachGone
	for _, a := range []Action{n.Actions(row)[0], n.Actions(row)[3]} {
		if o, ok := a.Run(context.Background()).(Failed); !ok || !errors.Is(o.Err, errNotificationGone) {
			t.Errorf("%s of a notification gone: %#v", a.Title, o)
		}
	}
	f.reach, f.reachErr = notifications.ReachHistory, errors.New("bus down")
	if _, ok := n.Actions(row)[0].Run(context.Background()).(Failed); !ok {
		t.Error("a failed check ran the action")
	}
	if len(f.invoked) != 0 || len(f.dismissed) != 0 {
		t.Errorf("invoked %q, dismissed %v", f.invoked, f.dismissed)
	}
}

func TestClearAllAsksFirst(t *testing.T) {
	f := &fakeNotifications{list: []HistoryNotification{buildNote}}
	n, s := notificationRows(t, f, "clear all", shelllocale.T("launcher-notifications-clear-all"))
	push, ok := n.Actions(*rowTitled(t, s.last(), shelllocale.T("launcher-notifications-clear-all")).Entry)[0].Run(context.Background()).(Push)
	if !ok || f.cleared != 0 {
		t.Fatalf("Clear All: %#v, cleared %d", push, f.cleared)
	}
	fixed := push.Level.Providers[0].(*fixedProvider)
	if o := fixed.Actions(fixed.entries[0])[0].Run(context.Background()); o != (Close{}) || f.cleared != 1 {
		t.Errorf("confirmed: %#v, cleared %d", o, f.cleared)
	}
}

func TestAnEmptyOrUnreadableHistoryOffersNothing(t *testing.T) {
	for _, f := range []*fakeNotifications{{}, {err: errors.New("store gone")}} {
		s := &sink{}
		e := start(t, s, nil, NewNotifications(f))
		e.SetQuery("clear all notifications", 1)
		until(t, s)
		s.mu.Lock()
		if len(s.notices) != 0 {
			t.Errorf("notices %q", s.notices)
		}
		s.mu.Unlock()
	}
}

func TestTheHistoryIsReadAgainOnlyOnceItChanged(t *testing.T) {
	f := &fakeNotifications{list: []HistoryNotification{buildNote}, ticks: make(chan struct{})}
	src := NewSources(nil, time.Now)
	level := func() *Level {
		return &Level{Query: "build", Providers: []Provider{src.keep("notifications", wholeSource(NewNotifications(f)), keepSpec{changes: f.Changes})}}
	}
	for range 3 {
		s := &sink{}
		stop := session(t, s, level(), nil)
		untilHas(t, s, "Build finished")
		stop()
	}
	if n := f.readCount(); n != 1 {
		t.Fatalf("read %d times over three unchanged sessions, want once", n)
	}
	f.mu.Lock()
	f.list = []HistoryNotification{backupNote, buildNote}
	f.mu.Unlock()
	f.ticks <- struct{}{}
	f.ticks <- struct{}{}
	s := &sink{}
	session(t, s, &Level{Query: "finished", Providers: level().Providers}, nil)
	untilHas(t, s, "Build finished", "Backup finished")
	if n := f.readCount(); n != 2 {
		t.Errorf("read %d times, want once more after the change", n)
	}
}
