package search

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/desktopentry"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/shell/service/focus"
)

// fakeFocus is the Focus sessions, recording what was started.
type fakeFocus struct {
	mu      sync.Mutex
	now     time.Time
	session *focus.Session
	started []focus.Session
}

func (f *fakeFocus) Current() (focus.Session, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.session == nil {
		return focus.Session{}, false
	}
	return *f.session, true
}

func (f *fakeFocus) Start(p focus.Profile, ends time.Time) (focus.Session, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !ends.After(f.now) {
		return focus.Session{}, focus.ErrEndPassed
	}
	s := focus.Session{Profile: p, Started: f.now, Ends: ends}
	f.session = &s
	f.started = append(f.started, s)
	return s, nil
}

func (f *fakeFocus) End() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	ok := f.session != nil
	f.session = nil
	return ok
}

func (f *fakeFocus) Blocked(ids ...string) (focus.Session, bool) {
	s, ok := f.Current()
	if !ok || !s.Profile.BlocksAny(ids...) {
		return focus.Session{}, false
	}
	return s, true
}

var (
	focusNow  = time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)
	deepWork  = focus.Profile{Name: "Deep Work", BlockApps: []string{"slack"}}
	meetings  = focus.Profile{Name: "Meetings", BlockApps: []string{"mail"}}
	focusTime = func() time.Time { return focusNow }
)

func TestFocusAnswersALengthOrATimeWithEachProfileItNames(t *testing.T) {
	f := &fakeFocus{now: focusNow}
	a := NewFocusAnswer(f, []focus.Profile{deepWork, meetings}, focusTime)
	if got := entryTitles(a.Answer("focus 45m")); !slices.Equal(got, []string{
		shelllocale.T("launcher-focus-for", i18n.Str("profile", "Deep Work"), i18n.Str("span", "45m")),
		shelllocale.T("launcher-focus-for", i18n.Str("profile", "Meetings"), i18n.Str("span", "45m")),
	}) {
		t.Fatalf("focus 45m: %q", got)
	}
	rows := a.Answer("focus until 12:00 meet")
	if len(rows) != 1 || rows[0].Title != shelllocale.T("launcher-focus-until", i18n.Str("profile", "Meetings"), i18n.Str("time", "12:00")) {
		t.Fatalf("focus until 12:00 meet: %q", entryTitles(rows))
	}
	if o := a.Actions(rows[0])[0].Run(context.Background()); o != (Close{}) {
		t.Fatalf("starting gave %#v", o)
	}
	if s := f.started[0]; s.Profile.Name != "Meetings" || !s.Ends.Equal(focusNow.Add(3*time.Hour)) {
		t.Errorf("started %+v, want Meetings until 12:00", s)
	}
	for _, q := range []string{"focus", "focus soon", "focus 45m nobody", "focusing 45m", "45m"} {
		if rows := a.Answer(q); len(rows) != 0 {
			t.Errorf("%q answered %q", q, entryTitles(rows))
		}
	}
	quiet := NewFocusAnswer(f, nil, focusTime).Answer("focus for 1h")
	if len(quiet) != 1 || quiet[0].Title != shelllocale.T("launcher-focus-for", i18n.Str("profile", shelllocale.T("focus-no-profile")), i18n.Str("span", "1h")) {
		t.Errorf("without profiles: %q", entryTitles(quiet))
	}
}

func TestFocusRowsOfferEndFocusWhileOneRunsAndSayWhenItAlreadyEnded(t *testing.T) {
	f := &fakeFocus{now: focusNow}
	r := NewFocusRows(f, []focus.Profile{deepWork}, focusTime)
	var rows []Entry
	r.Load(context.Background(), func(e []Entry) { rows = e })
	if len(rows) != 1 || rows[0].Title != shelllocale.T("launcher-focus-start", i18n.Str("profile", "Deep Work")) || r.Suggests(&rows[0]) {
		t.Fatalf("with none running: %q", entryTitles(rows))
	}
	level := r.Actions(rows[0])[0].Run(context.Background()).(Push).Level
	if _, ok := level.Submit(context.Background(), "a while").(Stay); !ok {
		t.Error("a length that is none was taken")
	}
	presets := loadLevel(t, level)
	var offered []string
	for _, length := range []string{"25m", "45m", "1h", "2h"} {
		offered = append(offered, shelllocale.T("launcher-focus-for", i18n.Str("profile", "Deep Work"), i18n.Str("span", length)))
	}
	if got := entryTitles(presets); !slices.Equal(got, offered) {
		t.Fatalf("presets %q, want %q", got, offered)
	}
	if o := level.Providers[0].Actions(presets[1])[0].Run(context.Background()); o != (Close{}) {
		t.Fatalf("a preset gave %#v", o)
	}
	r.Load(context.Background(), func(e []Entry) { rows = e })
	if len(rows) != 1 || rows[0].Title != shelllocale.T("launcher-focus-end") || !r.Suggests(&rows[0]) {
		t.Fatalf("while running: %q", entryTitles(rows))
	}
	if want := shelllocale.T("focus-left", i18n.Str("profile", "Deep Work"), i18n.Int("minutes", 45)); rows[0].Subtitle != want {
		t.Errorf("the row says %q, want %q", rows[0].Subtitle, want)
	}
	end := r.Actions(rows[0])[0]
	if o := end.Run(context.Background()); o != (Close{}) {
		t.Fatalf("End Focus gave %#v", o)
	}
	if o, ok := end.Run(context.Background()).(Failed); !ok || !errors.Is(o.Err, errFocusOver) {
		t.Errorf("End Focus once it ended gave %#v, want it said", o)
	}
}

// loadApp is the desktop entry id with body's keys.
func loadApp(t *testing.T, id, body string) *desktopentry.App {
	t.Helper()
	path := filepath.Join(t.TempDir(), id)
	if err := os.WriteFile(path, []byte("[Desktop Entry]\nType=Application\nExec=sh\n"+body), 0o600); err != nil {
		t.Fatal(err)
	}
	app, ok := desktopentry.LoadApp(id, path, nil)
	if !ok {
		t.Fatalf("%s did not load", id)
	}
	return &app
}

func TestLaunchingAnAppAFocusSessionBlocksIsRefusedWithTheTimeLeft(t *testing.T) {
	f := &fakeFocus{now: focusNow}
	check := FocusCheck{Gate: f, Now: focusTime}
	slack := loadApp(t, "slack.desktop", "Name=Slack\n")
	byClass := loadApp(t, "com.example.Chat.desktop", "Name=Chat\nStartupWMClass=slack\n")
	firefox := loadApp(t, "firefox.desktop", "Name=Firefox\n")
	if o := check.refusal(slack); o != nil {
		t.Fatalf("refused with no session: %#v", o)
	}
	if _, err := f.Start(deepWork, focusNow.Add(25*time.Minute)); err != nil {
		t.Fatal(err)
	}
	want := Stay{Message: shelllocale.T("focus-blocked", i18n.Str("app", "Slack"), i18n.Int("minutes", 25))}
	if o := check.refusal(slack); o != want {
		t.Errorf("launching Slack gave %#v, want %#v", o, want)
	}
	if o, ok := check.refusal(byClass).(Stay); !ok || o.Message != shelllocale.T("focus-blocked", i18n.Str("app", "Chat"), i18n.Int("minutes", 25)) {
		t.Errorf("launching an app whose window class is blocked gave %#v", o)
	}
	if o := check.refusal(firefox); o != nil {
		t.Errorf("launching an app the profile does not block gave %#v", o)
	}
	if o := (FocusCheck{}).refusal(slack); o != nil {
		t.Errorf("no Focus service refused %#v", o)
	}
}

func TestTheAppsSourceRefusesToLaunchABlockedApp(t *testing.T) {
	app := loadApp(t, "slack.desktop", "Name=Slack\n")
	f := &fakeFocus{now: focusNow}
	if _, err := f.Start(deepWork, focusNow.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	ran := &spawned{}
	apps := NewApps(ran.env(), nil, nil, FocusCheck{Gate: f, Now: focusTime})
	for _, title := range []string{shelllocale.T("launcher-action-open"), shelllocale.T("launcher-action-run-in-terminal")} {
		if o, ok := runAction(t, apps.Actions(Entry{Data: appData{app: app}}), title).(Stay); !ok || o.Message == "" {
			t.Errorf("%s on a blocked app gave %#v, want it refused", title, o)
		}
	}
}
