package settings

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/ui/widget"
)

// testAppList is an app list over stored, each row with one check that
// records the writes its handler makes.
func testAppList(t *testing.T, stored *[]string) (*appList, *int) {
	t.Helper()
	dockAppsFixture(t)
	k := testKit(t, "")
	writes := 0
	checks := map[string]*widget.CheckButton{}
	l := newAppList(k, appListSpec{
		addKey: "settings-notify-apps-add", emptyKey: "settings-notify-apps-none", rowClass: "notify-app",
		stored: func() []string { return slices.Clone(*stored) },
		controls: func(list *appList, app string) []widget.Widget {
			c := widget.NewCheckButton(false)
			c.OnChanged = func(bool) {
				if !list.syncing {
					writes++
				}
			}
			checks[app] = c
			return []widget.Widget{c}
		},
		show: func(rows []string) {
			for _, app := range rows {
				if check, ok := checks[app]; ok {
					check.SetChecked(slices.Contains(*stored, app))
				}
			}
		},
		drop: func(app string) func() {
			at := slices.Index(*stored, app)
			*stored = slices.DeleteFunc(*stored, func(s string) bool { return s == app })
			return func() {
				if at >= 0 {
					*stored = insertAt(*stored, at, app)
				}
			}
		},
	})
	layOutAt(l.widget(), 900)
	return l, &writes
}

// An app list stands as places until a layout reaches them, so a long
// list of apps builds the rows its view shows first (#577): no row
// before a layout, every row of a layout that reaches it.
func TestTheAppListBuildsEachRowWhenALayoutReachesIt(t *testing.T) {
	stored := []string{"firefox", "org.gnome.Calculator"}
	dockAppsFixture(t)
	k := testKit(t, "")
	l := newAppList(k, appListSpec{
		addKey: "settings-notify-apps-add", emptyKey: "settings-notify-apps-none", rowClass: "notify-app",
		stored:   func() []string { return slices.Clone(stored) },
		controls: func(*appList, string) []widget.Widget { return nil },
		show:     func([]string) {},
		drop:     func(string) func() { return func() {} },
	})
	if n := len(treetest.All[*widget.Button](l.list)); n != 0 {
		t.Errorf("the list holds %d rows before a layout reached it, want none", n)
	}
	if n := waitingPlaces(l.widget()); n != len(l.rows) {
		t.Errorf("%d places wait before a layout reached the list, want its %d rows", n, len(l.rows))
	}
	layOutAt(l.widget(), 900)
	if got, want := len(treetest.Labels(l.list)), len(l.rows); got != want {
		t.Errorf("the list shows %d row labels after a layout reached it, want %d", got, want)
	}
	if n := waitingPlaces(l.widget()); n != 0 {
		t.Errorf("%d places wait after the layout reached the list, want none", n)
	}
	l.addApp("org.example.*")
	if n := waitingPlaces(l.widget()); n != len(l.rows) {
		t.Errorf("a rebuild left %d places waiting of %d rows, want every row waiting for the next layout", n, len(l.rows))
	}
}

// The shared app list: one row per app the config names, an app added
// keeping its row before the config names it and never twice, showing
// the config writing nothing, and a removal dropping the app from both.
func TestTheAppListKeepsOneRowPerAppAndAnAddedOneUntilRemoved(t *testing.T) {
	stored := []string{"firefox", "org.gnome.Calculator"}
	l, writes := testAppList(t, &stored)
	if !slices.Equal(l.rows, stored) || l.end.empty.Visible() || *writes != 0 {
		t.Fatalf("rows %q, empty state %v, %d writes from showing", l.rows, l.end.empty.Visible(), *writes)
	}
	if got := treetest.Labels(l.list); !slices.Contains(got, "Firefox") || !slices.Contains(got, "Calculator") {
		t.Errorf("the rows read %q, want the installed apps' names", got)
	}
	l.addApp("org.example.*")
	l.addApp("firefox")
	if !slices.Equal(l.rows, []string{"firefox", "org.gnome.Calculator", "org.example.*"}) {
		t.Fatalf("rows after adding %q", l.rows)
	}
	l.refresh()
	if !slices.Contains(l.rows, "org.example.*") {
		t.Fatal("a refresh dropped the app added before the config names it")
	}
	l.remove("org.example.*")
	l.remove("firefox")
	if !slices.Equal(l.rows, []string{"org.gnome.Calculator"}) || !slices.Equal(stored, []string{"org.gnome.Calculator"}) {
		t.Fatalf("after removing: rows %q, stored %q", l.rows, stored)
	}
	l.remove("org.gnome.Calculator")
	if !l.end.empty.Visible() || len(l.rows) != 0 {
		t.Fatalf("an empty list shows its state %v over rows %q", l.end.empty.Visible(), l.rows)
	}
}

// The picker offers only the shown installed apps the list lacks.
func TestTheAppListOffersOnlyTheAppsItLacks(t *testing.T) {
	stored := []string{"firefox"}
	l, _ := testAppList(t, &stored)
	f := &fakePickers{}
	l.k.pickers = f
	l.end.add.ClickAt(widget.Point{})
	if f.content == nil || f.anchor != widget.Widget(l.end.add) {
		t.Fatal("Add opened no picker at the button")
	}
	if got := shownLabels(treetest.First[*widget.FlowBox](t, f.content)); slices.Contains(got, "Firefox") || slices.Contains(got, "Hidden") || len(got) != 2 {
		t.Fatalf("offered %q, want the shown apps the list lacks", got)
	}
}

// One scan hands over every installed app by ID and the shown ones by
// name, the hidden ones left out of those shown.
func TestTheInstalledAppsAreScannedOnceForBothIndexes(t *testing.T) {
	dockAppsFixture(t)
	k := testKit(t, "")
	var ix installedApps
	k.withInstalledApps(func(got installedApps) { ix = got })
	if _, ok := ix.byID["hidden"]; !ok || len(ix.byID) != 4 {
		t.Fatalf("by ID %d apps, hidden among them %v", len(ix.byID), ok)
	}
	names := make([]string, len(ix.shown))
	for i, a := range ix.shown {
		names[i] = a.DisplayName()
	}
	if !slices.Equal(names, []string{"Calculator", "Fichiers", "Firefox"}) {
		t.Fatalf("shown %q, want the shown apps by name", names)
	}
}
