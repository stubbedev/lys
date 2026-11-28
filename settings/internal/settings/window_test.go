package settings

import (
	"testing"

	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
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
	if err := w.k.store.set("styling.scale", 2.0); err != nil {
		t.Fatal(err)
	}
	w.refresh()
	if w.stack.Page(ids[0]) != nil || w.pages[ids[0]] != nil {
		t.Errorf("the page %q built at the old scale is still kept", ids[0])
	}
	if w.pageID != ids[1] || w.stack.Visible() != ids[1] || w.stack.Page(ids[1]) != w.pages[ids[1]] || w.page != w.pages[ids[1]].settingsPage {
		t.Errorf("the open page %q left the stack on the scale change: %q shows %q", ids[1], w.pageID, w.stack.Visible())
	}
	w.show(ids[0])
	if w.page == hidden {
		t.Errorf("the page %q built at the old scale showed again", ids[0])
	}
}

// sidebarRow is the sidebar's row for the page id, laid out in the window.
func sidebarRow(t *testing.T, w *window, id string) *widget.Button {
	t.Helper()
	spec, _ := pageByID(w.sections, id)
	row := sidebarItem(t, w, spec.navKey)
	b := row.Bounds()
	if b.Empty() || !w.root.Bounds().Contains(b.X+b.W/2, b.Y+b.H/2) {
		t.Fatalf("the sidebar row of %q at %v is not in the window %v", id, b, w.root.Bounds())
	}
	return row
}

// pointAt moves the pointer onto the sidebar's row for the page id.
func pointAt(t *testing.T, r *widget.Router, w *window, id string) {
	t.Helper()
	b := sidebarRow(t, w, id).Bounds()
	r.Move(widget.Point{X: b.X + b.W/2, Y: b.Y + b.H/2})
}

// pointAway moves the pointer off the sidebar, onto the page.
func pointAway(r *widget.Router) {
	r.Move(widget.Point{X: windowWidth - 1, Y: windowHeight - 1})
}

func laidOutWindow(t *testing.T) (*window, *fakeAfter, *widget.Router) {
	t.Helper()
	w, f := testWindow(t)
	widget.SizeWithin(w.root, widget.Size{W: windowWidth, H: windowHeight})
	w.root.Arrange(render.Rect{W: windowWidth, H: windowHeight})
	return w, f, &widget.Router{Root: w.root}
}

func TestAPageThePointerRestsOnInTheSidebarIsBuiltBeforeTheClick(t *testing.T) {
	w, f, r := laidOutWindow(t)
	open := w.pageID
	target := pagesOf(t, w, 1, false)[0]
	pointAt(t, r, w, target)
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
	sidebarRow(t, w, target).ClickAt(widget.Point{})
	if w.pageID != target || w.page != ahead.settingsPage {
		t.Errorf("the click on %q showed %q, not the page built ahead", target, w.pageID)
	}
}

func TestAPageTheKeysRestOnInTheSidebarIsBuiltBeforeThePick(t *testing.T) {
	w, f, r := laidOutWindow(t)
	ids := pagesOf(t, w, 2, false)
	for _, id := range ids {
		if err := r.SetFocus(sidebarRow(t, w, id)); err != nil {
			t.Fatal(err)
		}
	}
	f.run()
	if w.pages[ids[0]] != nil || w.pages[ids[1]] == nil || w.ahead != ids[1] {
		t.Errorf("the keys passing %q and resting on %q built %q ahead, want only %q", ids[0], ids[1], w.ahead, ids[1])
	}
}

func TestAPointerPassingOverTheSidebarBuildsNothing(t *testing.T) {
	w, f, r := laidOutWindow(t)
	ids := pagesOf(t, w, 2, false)
	pointAt(t, r, w, ids[0])
	pointAt(t, r, w, ids[1])
	pointAway(r)
	f.run()
	if len(w.pages) != 1 {
		t.Errorf("a pointer passing over the rows of %v built %d pages, want only the open one", ids, len(w.pages)-1)
	}
}

func TestOnlyOnePageIsBuiltAheadAndNoLiveOne(t *testing.T) {
	w, f, r := laidOutWindow(t)
	ids := pagesOf(t, w, 2, false)
	for _, id := range ids {
		pointAt(t, r, w, id)
		f.run()
	}
	if w.pages[ids[0]] != nil || w.pages[ids[1]] == nil || w.ahead != ids[1] {
		t.Errorf("after resting on %v the pages %v are built ahead, want only the last", ids, w.ahead)
	}
	live := pagesOf(t, w, 1, true)[0]
	pointAt(t, r, w, live)
	f.run()
	if w.pages[live] != nil || w.stack.Page(live) != nil {
		t.Errorf("resting on the live %q kept it built", live)
	}
	pointAt(t, r, w, ids[0])
	pointAt(t, r, w, live)
	f.run()
	if w.pages[live] != nil || !w.live[live] {
		t.Errorf("a live page is built ahead again")
	}
}

// scaledPage is what the styling scale sizes on a page: its column's
// cap and its text.
func scaledPage(t *testing.T, p *settingsPage) (column int, text float64) {
	t.Helper()
	return treetest.First[*widget.Clamp](t, p).Maximum(), treetest.First[*widget.Label](t, p).SizePx()
}

func TestTheOpenPageFollowsAStylingScaleChangeAndKeepsTheKeys(t *testing.T) {
	w, _, r := laidOutWindow(t)
	w.show("fonts")
	w.root.Arrange(render.Rect{W: windowWidth, H: windowHeight})
	before := w.page
	row := rowOf(t, before, "styling.scale")
	target := widget.FirstFocusable(row.ctl)
	for range 1000 {
		if widget.FocusVisible(target) {
			break
		}
		r.FocusNext()
	}
	if !widget.FocusVisible(target) {
		t.Fatal("the keys never reached the scale row")
	}
	var focused widget.Widget
	w.focus = func(f widget.Widget) { focused = f }
	if err := w.k.store.set("styling.scale", 2.0); err != nil {
		t.Fatal(err)
	}
	w.refresh()
	if w.page == before || w.pages["fonts"].settingsPage != w.page || w.stack.Page("fonts") != w.pages["fonts"] {
		t.Fatal("the open page was not built again at the new scale")
	}
	if before.releases != nil {
		t.Error("the page built at the old scale was not closed")
	}
	spec, _ := pageByID(w.sections, "fonts")
	wantColumn, wantText := scaledPage(t, buildPage(w.k, spec))
	if column, text := scaledPage(t, w.page); column != wantColumn || text != wantText {
		t.Errorf("at scale 2 the open page's column caps at %d and its text is %.0f px, want %d and %.0f", column, text, wantColumn, wantText)
	}
	w.root.Arrange(render.Rect{W: windowWidth, H: windowHeight})
	if want := widget.FirstFocusable(rowOf(t, w.page, "styling.scale").ctl); focused != want {
		t.Errorf("the keys went to %T, want the scale row's control again", focused)
	}
	page := w.page
	if err := w.k.store.set("styling.rounding", "none"); err != nil {
		t.Fatal(err)
	}
	w.refresh()
	if w.page != page {
		t.Error("a change that leaves the scale built the open page again")
	}
}
