package files

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/shell/shell/filebrowser"
	"github.com/stubbedev/lys/shell/shell/menutest"
	"github.com/stubbedev/lys/ui/transfer"
	"github.com/stubbedev/lys/ui/widget"
)

var menuWindow = widget.Size{W: 900, H: 600}

type spot render.Rect

func (s spot) Bounds() render.Rect { return render.Rect(s) }

func (hs *harness) tabWidget(t *testing.T, i int) widget.Widget {
	t.Helper()
	tabs := treetest.First[*widget.TabBar](t, hs.f.Root()).Tabs()
	if i >= len(tabs) {
		t.Fatalf("no tab %d of %d", i, len(tabs))
	}
	return tabs[i]
}

func (hs *harness) choose(t *testing.T, items []widget.MenuItem, label string) {
	t.Helper()
	hs.do(func() { menutest.Choose(t, items, label) })
}

func TestATabOpensItsMenu(t *testing.T) {
	hs := newHarness(t)
	hs.write(t, "a/x", "")
	hs.write(t, "b/y", "")
	hs.open(hs.path("a"), hs.path("b"))
	want := []string{msg("files-new-tab"), msg("files-reopen-tab"), "", msg("files-close-tab")}
	var items, byKey []widget.MenuItem
	hs.run(func() {
		items = menutest.RightClick(t, hs.f.Root(), hs.tabWidget(t, 1).(widget.Boundser), menuWindow)
		byKey = menutest.MenuKey(t, hs.f.Root(), hs.tabWidget(t, 0), menuWindow)
	})
	if got := menutest.Labels(items); !slices.Equal(got, want) {
		t.Fatalf("a right click on a tab opened %q, want %q", got, want)
	}
	if got := menutest.Labels(byKey); !slices.Equal(got, want) {
		t.Fatalf("the Menu key on a tab opened %q, want %q", got, want)
	}
	if menutest.Entry(t, items, msg("files-reopen-tab")).Enabled() {
		t.Error("Reopen Closed Tab is enabled with no tab closed")
	}
	hs.choose(t, items, msg("files-close-tab"))
	if got := hs.tabs(); !slices.Equal(got, []string{hs.path("a")}) {
		t.Fatalf("Close Tab on the second tab left %q", got)
	}
	hs.choose(t, byKey, msg("files-reopen-tab"))
	if got := hs.tabs(); !slices.Equal(got, []string{hs.path("a"), hs.path("b")}) {
		t.Fatalf("Reopen Closed Tab left %q", got)
	}
	if menutest.Entry(t, items, msg("files-reopen-tab")).Enabled() {
		t.Error("Reopen Closed Tab stays enabled with every closed tab reopened")
	}
	hs.choose(t, items, msg("files-new-tab"))
	if got := hs.tabs(); len(got) != 3 {
		t.Errorf("New Tab left %q", got)
	}
}

func TestTheTabBarPastItsTabsOpensNoMenu(t *testing.T) {
	hs := newHarness(t)
	hs.open()
	hs.run(func() {
		bar := treetest.First[*widget.TabBar](t, hs.f.Root())
		widget.SizeWithin(hs.f.Root(), menuWindow)
		hs.f.Root().Arrange(render.Rect{W: menuWindow.W, H: menuWindow.H})
		b, last := bar.Bounds(), hs.tabWidget(t, 0).(widget.Boundser).Bounds()
		past := spot{X: last.X + last.W + (b.X+b.W-last.X-last.W)/2, Y: b.Y, W: 1, H: b.H}
		if past.X <= last.X+last.W {
			t.Fatalf("the bar at %v has no room past its tab at %v", b, last)
		}
		if items := menutest.RightClick(t, hs.f.Root(), past, menuWindow); items != nil {
			t.Errorf("a right click past the tabs opened %q", menutest.Labels(items))
		}
	})
}

func TestARunningOperationsMenuCancelsIt(t *testing.T) {
	hs := newHarness(t)
	hs.write(t, "from/x.txt", "new")
	hs.write(t, "x.txt", "old")
	hs.open(hs.root)
	hs.clip.content = filebrowser.FilesContent([]string{hs.path("from/x.txt")}, transfer.ActionCopy)
	hs.backgroundMenu(t, msg("files-paste"))
	var items []widget.MenuItem
	hs.run(func() {
		items = menutest.RightClick(t, hs.f.Root(), hs.f.jobs.running[0].label, menuWindow)
	})
	if got := menutest.Labels(items); !slices.Equal(got, []string{msg("files-cancel")}) {
		t.Fatalf("a right click on a running operation opened %q", got)
	}
	hs.choose(t, items, msg("files-cancel"))
	var shown bool
	hs.run(func() { shown = hs.f.jobs.panel.Visible() })
	if hs.read(t, "x.txt") != "old" || shown || hs.asking() != nil {
		t.Errorf("Cancel left x.txt %q, the panel %v, a question %v", hs.read(t, "x.txt"), shown, hs.asking() != nil)
	}
}
