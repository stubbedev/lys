package search

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/desktopentry"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/lib/statusnotifier"
	"github.com/stubbedev/lys/shell/service/launcher/modes"
	"github.com/stubbedev/lys/shell/service/sni"
)

// chatApp is the desktop entry of the app in front, with two actions.
func chatApp(t *testing.T) desktopentry.App {
	t.Helper()
	path := filepath.Join(t.TempDir(), "chat.desktop")
	body := "[Desktop Entry]\nType=Application\nName=Chat\nExec=sh\nActions=new;quiet;\n\n[Desktop Action new]\nName=New Message\nExec=sh -c new\n\n[Desktop Action quiet]\nName=Mute\nExec=sh -c mute\n"
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	app, ok := desktopentry.LoadApp("chat.desktop", path, nil)
	if !ok {
		t.Fatal("the entry did not load")
	}
	return app
}

var chatItem = sni.Item{Bus: ":1.9", Path: statusnotifier.ItemPath, ID: "chat", Title: "Chat", MenuPath: "/Menu"}

func focusedRows(t *testing.T, d FocusedAppDeps) (*FocusedApp, []Entry) {
	t.Helper()
	f := NewFocusedApp(d)
	var rows []Entry
	f.Load(context.Background(), func(e []Entry) { rows = e })
	return f, rows
}

func TestTheFocusedAppOffersItsDesktopActionsTrayMenuAndWindowActions(t *testing.T) {
	wm := &fakeWM{windows: []modes.WindowInfo{{ID: "1", Title: "inbox", Class: "chat", Focused: true}, {ID: "2", Title: "docs", Class: "firefox"}}}
	tray := newFakeTray(chatItem, playerItem)
	tray.setMenu(chatItem, sni.MenuItem{Children: []sni.MenuItem{leaf(1, "Set Away")}})
	tray.setMenu(playerItem, playerMenu(sni.ToggleUnchecked))
	app := chatApp(t)
	f, rows := focusedRows(t, FocusedAppDeps{
		Windows: wm, Tray: tray,
		Find: func(id string) (desktopentry.App, bool) { return app, id == "chat" },
	})
	got := entryTitles(rows)
	want := []string{
		"New Message", "Mute", "Chat › Set Away", shelllocale.T("launcher-action-move-to-workspace"), shelllocale.T("launcher-action-move-to-output"),
		shelllocale.T("launcher-action-toggle-floating"), shelllocale.T("launcher-action-toggle-fullscreen"), shelllocale.T("launcher-action-minimize-window"),
		shelllocale.T("launcher-action-close-window"), shelllocale.T("launcher-action-copy-title"),
	}
	if !slices.Equal(got, want) {
		t.Fatalf("rows %q, want %q", got, want)
	}
	for _, r := range rows {
		if r.Subtitle != "Chat" || !f.Suggests(&r) || len(f.Actions(r)) == 0 {
			t.Errorf("row %q: subtitle %q, suggested %v, %d actions", r.Title, r.Subtitle, f.Suggests(&r), len(f.Actions(r)))
		}
	}
	if rows[1].Learn != "focused:chat:desktop:quiet" || rows[2].Learn != "focused:chat:tray:Chat › Set Away" {
		t.Errorf("learn keys %q %q, want each kept under the app", rows[1].Learn, rows[2].Learn)
	}
	if o := f.Actions(rows[2])[0].Run(context.Background()); o != (Close{}) {
		t.Errorf("the tray entry ran to %#v", o)
	}
	if o := f.Actions(rows[7])[0].Run(context.Background()); o != (Close{}) {
		t.Errorf("Minimize ran to %#v", o)
	}
	if ran, _ := wm.record(); !slices.Equal(ran, []string{"minimize 1"}) {
		t.Errorf("the compositor was asked %q, want the focused window minimized", ran)
	}
}

func TestAWindowGoneByTheTimeItsActionIsChosenSaysSo(t *testing.T) {
	wm := &fakeWM{windows: []modes.WindowInfo{{ID: "1", Title: "inbox", Class: "chat", Focused: true}}}
	f, rows := focusedRows(t, FocusedAppDeps{Windows: wm, Find: func(string) (desktopentry.App, bool) { return desktopentry.App{}, false }})
	if len(rows) == 0 || rows[0].Subtitle != "chat" {
		t.Fatalf("an app without an entry offers %q", entryTitles(rows))
	}
	wm.mu.Lock()
	wm.windows = nil
	wm.mu.Unlock()
	o, ok := f.Actions(rows[0])[0].Run(context.Background()).(Push)
	if ok {
		o2, gone := o.Level.Providers[0].Actions(Entry{Data: modes.WorkspaceInfo{Number: 2}})[0].Run(context.Background()).(Failed)
		if !gone || !errors.Is(o2.Err, errWindowGone) {
			t.Errorf("moving a window closed since gave %#v", o2)
		}
		return
	}
	t.Fatalf("Move to Workspace gave %#v", o)
}

func TestNoFocusedWindowOrNoCompositorOffersNothing(t *testing.T) {
	none := func(string) (desktopentry.App, bool) { return desktopentry.App{}, false }
	for name, wm := range map[string]*fakeWM{
		"no window focused": {windows: []modes.WindowInfo{{ID: "2", Class: "firefox"}}},
		"no compositor":     {err: errors.New("no socket")},
	} {
		if _, rows := focusedRows(t, FocusedAppDeps{Windows: wm, Find: none}); len(rows) != 0 {
			t.Errorf("%s: rows %q", name, entryTitles(rows))
		}
	}
}
