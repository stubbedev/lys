package settings

import (
	"testing"

	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"

	"github.com/stubbedev/lys/settings/internal/locale"
)

// pagesOf are the ids of n listed pages other than the open one whose
// build holds nothing running (quiet), or that holds something (live).
func pagesOf(t *testing.T, w *window, n int, live bool) []string {
	t.Helper()
	var ids []string
	for _, s := range w.sections {
		for _, spec := range s.pages {
			if len(ids) == n {
				return ids
			}
			if spec.unlisted || spec.id == w.pageID {
				continue
			}
			p := buildPage(w.k, spec)
			if p.live == live {
				ids = append(ids, spec.id)
			}
			p.close()
		}
	}
	if len(ids) < n {
		t.Fatalf("the layout lists %d pages with live %v, want %d", len(ids), live, n)
	}
	return ids
}

func testWindow(t *testing.T) (*window, *fakeAfter) {
	t.Helper()
	k := testKit(t, "")
	f := &fakeAfter{}
	w := newWindow(k, k.store.svc.Config(), f.after)
	t.Cleanup(func() {
		for _, p := range w.pages {
			p.close()
		}
	})
	return w, f
}

func TestWindowNavigatesThroughTheSidebar(t *testing.T) {
	w, f := testWindow(t)
	first := w.pageID
	firstSpec, _ := pageByID(w.sections, first)
	if first == "" || !sidebarItem(t, w, firstSpec.navKey).HasState(widget.StateChecked) {
		t.Fatalf("opened on %q, want the first page active", first)
	}
	second := otherPage(w, first)
	sidebarItem(t, w, second.navKey).ClickAt(widget.Point{})
	if w.pageID != second.id || w.stack.Visible() != second.id || !sidebarItem(t, w, second.navKey).HasState(widget.StateChecked) || sidebarItem(t, w, firstSpec.navKey).HasState(widget.StateChecked) {
		t.Fatalf("navigate: page %q showing %q", w.pageID, w.stack.Visible())
	}
	sidebarItem(t, w, firstSpec.navKey).ClickAt(widget.Point{})
	f.run()
	if w.pageID != first || w.stack.Visible() != first {
		t.Errorf("back on %q: page %q showing %q", first, w.pageID, w.stack.Visible())
	}
	page := w.page
	w.show(first)
	if w.page != page {
		t.Error("re-selecting the current page rebuilt it")
	}
}

func TestWindowKeepsTheLastPagesShownBuilt(t *testing.T) {
	w, f := testWindow(t)
	ids := pagesOf(t, w, keptPages+1, false)
	built := map[string]*settingsPage{}
	for _, id := range ids {
		w.show(id)
		built[id] = w.page
		f.run()
	}
	if len(w.pages) != keptPages {
		t.Fatalf("%d pages kept after showing %d, want %d", len(w.pages), len(ids)+1, keptPages)
	}
	for _, id := range ids[1:] {
		if w.stack.Page(id) != w.pages[id] {
			t.Errorf("the page %q shown last is not kept in the stack", id)
		}
	}
	if w.stack.Page(ids[0]) != nil || w.pages[ids[0]] != nil {
		t.Errorf("the page %q shown longest ago is still kept", ids[0])
	}
	again := ids[1]
	w.show(again)
	if w.page != built[again] {
		t.Errorf("showing the kept %q again built it again", again)
	}
	f.run()
	w.show(ids[0])
	if w.page == built[ids[0]] || w.page == nil {
		t.Errorf("the dropped %q showed the page it dropped", ids[0])
	}
}

func TestWindowDropsALivePageOnceItLeaves(t *testing.T) {
	w, f := testWindow(t)
	live := pagesOf(t, w, 1, true)[0]
	quiet := pagesOf(t, w, 2, false)
	w.show(live)
	livePage := w.page
	w.show(quiet[0])
	f.run()
	if w.stack.Page(live) == nil {
		t.Fatal("the live page left the stack while the switch leaving it runs")
	}
	w.show(quiet[1])
	f.run()
	if w.stack.Page(live) != nil || w.pages[live] != nil {
		t.Errorf("the live page %q is kept once it left", live)
	}
	if livePage.releases != nil {
		t.Errorf("the live page %q was not closed", live)
	}
	w.show(live)
	if w.page == livePage {
		t.Errorf("the live page %q showed again without being built", live)
	}
}

func TestAKeptPageShowsTheConfigChangedWhileItWasHidden(t *testing.T) {
	w, f := testWindow(t)
	w.show(barPageID)
	bar := w.page
	w.show(otherPage(w, barPageID).id)
	f.run()
	if err := w.k.store.set("bar.location", "left"); err != nil {
		t.Fatal(err)
	}
	w.refresh()
	w.show(barPageID)
	if w.page != bar {
		t.Fatal("the kept bar page was built again")
	}
	if got := previewedBar(t, w.page).Edge(); got != widget.BarLeft {
		t.Errorf("the kept bar page previews the bar on the %v edge after it moved left", got)
	}
}

func TestAPageKeptAtAnotherScaleIsBuiltAgain(t *testing.T) {
	w, f := testWindow(t)
	ids := pagesOf(t, w, 2, false)
	w.show(ids[0])
	hidden := w.page
	w.show(ids[1])
	f.run()
	open := w.page
	if err := w.k.store.set("styling.scale", 2.0); err != nil {
		t.Fatal(err)
	}
	w.refresh()
	if w.stack.Page(ids[0]) != nil || w.pages[ids[0]] != nil {
		t.Errorf("the page %q built at the old scale is still kept", ids[0])
	}
	if w.page != open || w.stack.Page(ids[1]) != w.pages[ids[1]] {
		t.Error("the open page was dropped by the scale change")
	}
	w.show(ids[0])
	if w.page == hidden {
		t.Errorf("the page %q built at the old scale showed again", ids[0])
	}
}

// pointAt hovers the pointer over the sidebar's row for the page id, as
// the router finds what is under it.
func pointAt(t *testing.T, w *window, id string) {
	t.Helper()
	spec, _ := pageByID(w.sections, id)
	b := sidebarItem(t, w, spec.navKey).Bounds()
	at := widget.Point{X: b.X + b.W/2, Y: b.Y + b.H/2}
	if b.Empty() || !w.root.Bounds().Contains(at.X, at.Y) {
		t.Fatalf("the sidebar row of %q at %v is not in the window %v", id, b, w.root.Bounds())
	}
	w.root.HitTest(at)
}

func laidOutWindow(t *testing.T) (*window, *fakeAfter) {
	t.Helper()
	w, f := testWindow(t)
	widget.SizeWithin(w.root, widget.Size{W: windowWidth, H: windowHeight})
	w.root.Arrange(render.Rect{W: windowWidth, H: windowHeight})
	return w, f
}

func TestAPageThePointerRestsOnInTheSidebarIsBuiltBeforeTheClick(t *testing.T) {
	w, f := laidOutWindow(t)
	open := w.pageID
	target := pagesOf(t, w, 1, false)[0]
	pointAt(t, w, target)
	if w.pages[target] != nil {
		t.Fatal("the page was built before the pointer rested on its row")
	}
	f.run()
	ahead := w.pages[target]
	if ahead == nil || w.stack.Page(target) != ahead {
		t.Fatalf("resting on the row of %q left it unbuilt", target)
	}
	if w.pageID != open || w.stack.Visible() != open {
		t.Fatalf("building %q ahead showed it: page %q showing %q", target, w.pageID, w.stack.Visible())
	}
	spec, _ := pageByID(w.sections, target)
	sidebarItem(t, w, spec.navKey).ClickAt(widget.Point{})
	if w.pageID != target || w.page != ahead.settingsPage {
		t.Errorf("the click on %q showed %q, not the page built ahead", target, w.pageID)
	}
}

func TestAPointerPassingOverTheSidebarBuildsNothing(t *testing.T) {
	w, f := laidOutWindow(t)
	ids := pagesOf(t, w, 2, false)
	pointAt(t, w, ids[0])
	pointAt(t, w, ids[1])
	w.root.HitTest(widget.Point{X: windowWidth - 1, Y: windowHeight - 1})
	f.run()
	if len(w.pages) != 1 {
		t.Errorf("a pointer passing over the rows of %v built %d pages, want only the open one", ids, len(w.pages)-1)
	}
}

func TestOnlyOnePageIsBuiltAheadAndNoLiveOne(t *testing.T) {
	w, f := laidOutWindow(t)
	ids := pagesOf(t, w, 2, false)
	for _, id := range ids {
		pointAt(t, w, id)
		f.run()
	}
	if w.pages[ids[0]] != nil || w.pages[ids[1]] == nil || w.ahead != ids[1] {
		t.Errorf("after resting on %v the pages %v are built ahead, want only the last", ids, w.ahead)
	}
	live := pagesOf(t, w, 1, true)[0]
	pointAt(t, w, live)
	f.run()
	if w.pages[live] != nil || w.stack.Page(live) != nil {
		t.Errorf("resting on the live %q kept it built", live)
	}
	pointAt(t, w, ids[0])
	pointAt(t, w, live)
	f.run()
	if w.pages[live] != nil || !w.live[live] {
		t.Errorf("a live page is built ahead again")
	}
}

func TestTheSidebarTellsTheRowUnderThePointer(t *testing.T) {
	w, _ := laidOutWindow(t)
	var heard []string
	w.sidebar.onHover = func(id string) { heard = append(heard, id) }
	target := otherPage(w, w.pageID).id
	pointAt(t, w, target)
	w.root.HitTest(widget.Point{X: windowWidth - 1, Y: windowHeight - 1})
	if len(heard) != 2 || heard[0] != target || heard[1] != "" {
		t.Errorf("the sidebar told %q, want %q then none", heard, target)
	}
	if got := w.sidebar.rowOf(treetest.Button(t, w.sidebar, locale.T().Get("settings-reset-all"))); got != "" {
		t.Errorf("the reset button reads as the row of %q", got)
	}
}
