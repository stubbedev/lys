package search

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/settingspage"
	"github.com/stubbedev/lys/lib/logtest"
)

func settingsEntries(t *testing.T, pages *SettingsPages) []Entry {
	t.Helper()
	var got []Entry
	NewSettings(Env{}, pages).Load(context.Background(), func(e []Entry) { got = e })
	return got
}

func TestSettingsOffersThePagesAndOpensTheOneChosen(t *testing.T) {
	var spawned [][]string
	env := Env{Spawn: func(argv []string) { spawned = append(spawned, argv) }}
	p := NewSettings(env, NewSettingsPages(func(context.Context) ([]settingspage.Page, error) {
		return []settingspage.Page{{ID: "wm-input", Title: "Input", Icon: symbolic.Keyboard}}, nil
	}))
	var got []Entry
	p.Load(context.Background(), func(e []Entry) { got = e })
	if len(got) != 1 || got[0].Title != "Input" || got[0].ID != "settings:wm-input" {
		t.Fatalf("%+v", got)
	}
	actions := p.Actions(got[0])
	if len(actions) != 1 {
		t.Fatalf("%d actions", len(actions))
	}
	actions[0].Run(context.Background())
	if len(spawned) != 1 || !slices.Equal(spawned[0], []string{settingspage.Program, "--page", "wm-input"}) {
		t.Fatalf("%q", spawned)
	}
}

func TestSettingsWithoutTheAppOffersNothingAndSaysSoOnce(t *testing.T) {
	logged := logtest.Capture(t)
	missing := func(context.Context) ([]settingspage.Page, error) { return nil, settingspage.ErrNotInstalled }
	session := NewSettingsPages(missing)
	for range 3 {
		if got := settingsEntries(t, session); got != nil {
			t.Fatalf("%+v", got)
		}
	}
	if n := strings.Count(logged.String(), "not installed"); n != 1 {
		t.Fatalf("one session said %d times: %s", n, logged.String())
	}
	if got := settingsEntries(t, NewSettingsPages(missing)); got != nil {
		t.Fatalf("%+v", got)
	}
	if n := strings.Count(logged.String(), "not installed"); n != 2 {
		t.Fatalf("a second session said it %d times in all, want once more: %s", n, logged.String())
	}
}

func TestSettingsReportsAnAppThatFailsEveryTime(t *testing.T) {
	logged := logtest.Capture(t)
	for range 2 {
		got := settingsEntries(t, NewSettingsPages(func(context.Context) ([]settingspage.Page, error) {
			return nil, errors.New("the app broke")
		}))
		if got != nil {
			t.Fatalf("%+v", got)
		}
	}
	if n := strings.Count(logged.String(), "the app broke"); n != 2 {
		t.Fatalf("said %d times: %s", n, logged.String())
	}
}

func TestSettingsOffersEachSettingAndOpensItFocused(t *testing.T) {
	var spawned [][]string
	env := Env{Spawn: func(argv []string) { spawned = append(spawned, argv) }}
	p := NewSettings(env, NewSettingsPages(func(context.Context) ([]settingspage.Page, error) {
		return []settingspage.Page{{ID: "wm-input", Title: "Input", Icon: symbolic.Keyboard, Settings: []settingspage.Setting{
			{Path: "wm:input.touchpad.natural_scroll", Title: "Natural scroll", Keywords: []string{"reverse", "scrolling"}},
		}}}, nil
	}))
	var got []Entry
	p.Load(context.Background(), func(e []Entry) { got = e })
	if len(got) != 2 {
		t.Fatalf("%+v", got)
	}
	s := got[1]
	if s.ID != "setting:wm:input.touchpad.natural_scroll" || s.Title != "Natural scroll" || s.Keywords != "reverse scrolling" || !strings.Contains(s.Subtitle, "Input") || s.Icon != got[0].Icon {
		t.Fatalf("%+v", s)
	}
	actions := p.Actions(s)
	if len(actions) != 1 {
		t.Fatalf("%d actions", len(actions))
	}
	actions[0].Run(context.Background())
	if len(spawned) != 1 || !slices.Equal(spawned[0], []string{settingspage.Program, "--setting", "wm:input.touchpad.natural_scroll"}) {
		t.Fatalf("%q", spawned)
	}
	if p.Actions(Entry{Data: "not a page"}) != nil {
		t.Fatal("an entry of another provider has actions")
	}
}
