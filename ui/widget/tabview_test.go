package widget

import (
	"runtime"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/ui/anim"
)

func titles(v *TabView) []string {
	var out []string
	for _, p := range v.Pages() {
		out = append(out, p.Title())
	}
	return out
}

func TestTabViewPagesSelectionPinningAndClose(t *testing.T) {
	v := NewTabView()
	a := v.Append(NewSpacer(10, 10), "a")
	b := v.Append(NewSpacer(10, 10), "b")
	c := v.Append(NewSpacer(10, 10), "c")
	if v.Selected() != a {
		t.Fatal("the first page is not selected")
	}
	v.SetPinned(c, true)
	if !slices.Equal(titles(v), []string{"c", "a", "b"}) || v.NPinned() != 1 {
		t.Errorf("after pinning c: %v pinned %d", titles(v), v.NPinned())
	}
	v.Reorder(b, 0)
	if !slices.Equal(titles(v), []string{"c", "b", "a"}) {
		t.Errorf("an unpinned page moved into the pinned run: %v", titles(v))
	}
	v.SelectPrevious()
	if v.Selected() != b {
		t.Errorf("previous from a selected %q", v.Selected().Title())
	}
	b.SetNeedsAttention(true)
	v.SelectNext()
	v.Select(b)
	if b.NeedsAttention() {
		t.Error("selecting a page did not clear its attention mark")
	}
	v.OnClosePage = func(p *TabPage) bool { return p != a }
	if v.ClosePage(a) || v.NPages() != 3 {
		t.Error("a vetoed close closed")
	}
	if !v.ClosePage(b) || v.Selected() != a || b.View() != nil {
		t.Errorf("closing the selected b: selected %v", v.Selected().Title())
	}
}

func TestTabTransferMovesThePageBetweenViews(t *testing.T) {
	src, dst := NewTabView(), NewTabView()
	child := NewSpacer(10, 10)
	p := src.Append(child, "moved")
	src.Append(NewSpacer(10, 10), "stays")
	dst.Append(NewSpacer(10, 10), "there")
	var detached, attached int
	src.OnPageDetached = func(*TabPage) { detached++ }
	dst.OnPageAttached = func(*TabPage) { attached++ }
	dst.TransferPage(p, 0)
	if p.View() != dst || dst.Selected() != p || p.Child() != child || detached != 1 || attached != 1 {
		t.Errorf("transfer: view ok=%v selected ok=%v detached=%d attached=%d", p.View() == dst, dst.Selected() == p, detached, attached)
	}
	if !slices.Equal(titles(src), []string{"stays"}) || !slices.Equal(titles(dst), []string{"moved", "there"}) {
		t.Errorf("src %v dst %v", titles(src), titles(dst))
	}
}

func TestTabBarFollowsItsViewAndDropsMovePages(t *testing.T) {
	face := testFace(t)
	v := NewTabView()
	a := v.Append(NewSpacer(10, 10), "a")
	b := v.Append(NewSpacer(10, 10), "b")
	bar := NewTabBar(TextFace{Font: face, Px: 12}, v)
	SizeWithin(bar, Size{W: 400, H: 40})
	bar.Arrange(render.Rect{W: 400, H: 40})
	tabs := bar.Tabs()
	if len(tabs) != 2 || !tabs[0].(*tabWidget).HasState(StateSelected) {
		t.Fatalf("bar shows %d tabs, first selected=%v", len(tabs), len(tabs) > 0 && tabs[0].(*tabWidget).HasState(StateSelected))
	}
	tabs[1].(*tabWidget).OnClick()
	if v.Selected() != b {
		t.Error("clicking a tab did not select it")
	}
	drag := tabs[1].(*tabWidget).DragContent()
	data, err := drag.Bytes(TabMime)
	if err != nil || string(data) != strconv.FormatUint(b.id, 10) {
		t.Fatalf("drag payload %q, %v", data, err)
	}
	if bar.DragEnter([]string{mediatype.Text, TabMime}, Point{}) != TabMime {
		t.Error("the bar rejected a tab drag")
	}
	bar.Drop(TabMime, data, Point{X: 0, Y: 5})
	if !slices.Equal(titles(v), []string{"b", "a"}) {
		t.Errorf("drop at the left edge reordered to %v", titles(v))
	}
	v.SetPinned(a, true)
	if got := len(bar.Tabs()); got != 2 || !bar.Tabs()[0].(*tabWidget).page.Pinned() {
		t.Error("the bar did not rebuild for a pinned page first")
	}
}

// A click on a tab's close button closes its page, and a click on the
// rest of the tab only selects it: the tab is a button holding buttons,
// and its hit test once swallowed the close button's clicks.
func TestTabBarCloseButtonTakesItsClick(t *testing.T) {
	face := testFace(t)
	v := NewTabView()
	a := v.Append(NewSpacer(10, 10), "a")
	b := v.Append(NewSpacer(10, 10), "b")
	bar := NewTabBar(TextFace{Font: face, Px: 12}, v)
	r := Router{Root: bar}
	SizeWithin(bar, Size{W: 400, H: 40})
	bar.Arrange(render.Rect{W: 400, H: 40})
	click := func(at Point) {
		r.Press(evdev.BTNLeft, at, 0, NoInputTime)
		r.Release(evdev.BTNLeft, at, NoInputTime)
	}
	tabB := bar.Tabs()[1].(*tabWidget)
	title := tabB.Bounds()
	click(Point{X: title.X + 8, Y: title.Y + title.H/2})
	if v.Selected() != b || v.NPages() != 2 {
		t.Fatalf("a click on the title: selected b=%v, pages %d", v.Selected() == b, v.NPages())
	}
	closeA := tabCloseButton(t, bar.Tabs()[0].(*tabWidget)).Bounds()
	click(Point{X: closeA.X + closeA.W/2, Y: closeA.Y + closeA.H/2})
	if a.View() != nil || !slices.Equal(titles(v), []string{"b"}) {
		t.Errorf("a click on a's close button left %v", titles(v))
	}
}

// A middle click on a tab closes its page, and on a pinned tab, which
// has no close button, closes nothing; the other buttons only select.
func TestTabBarMiddleClickClosesATab(t *testing.T) {
	face := testFace(t)
	v := NewTabView()
	pinned := v.Append(NewSpacer(10, 10), "pinned")
	a := v.Append(NewSpacer(10, 10), "a")
	v.Append(NewSpacer(10, 10), "b")
	v.SetPinned(pinned, true)
	bar := NewTabBar(TextFace{Font: face, Px: 12}, v)
	r := Router{Root: bar}
	SizeWithin(bar, Size{W: 600, H: 40})
	bar.Arrange(render.Rect{W: 600, H: 40})
	press := func(button uint32, tab int) {
		at := bar.Tabs()[tab].(*tabWidget).Bounds()
		p := Point{X: at.X + 8, Y: at.Y + at.H/2}
		r.Press(button, p, 0, NoInputTime)
		r.Release(button, p, NoInputTime)
	}
	press(evdev.BTNRight, 1)
	press(evdev.BTNMiddle, 0)
	if !slices.Equal(titles(v), []string{"pinned", "a", "b"}) {
		t.Fatalf("a right click and a middle click on the pinned tab left %v", titles(v))
	}
	press(evdev.BTNMiddle, 1)
	if a.View() != nil || !slices.Equal(titles(v), []string{"pinned", "b"}) {
		t.Errorf("a middle click on a left %v", titles(v))
	}
}

// A right click or the Menu key on a tab opens the view's TabMenu for
// that tab's page; without a TabMenu neither opens a menu.
func TestATabOpensItsPagesMenu(t *testing.T) {
	face := testFace(t)
	v := NewTabView()
	v.Append(NewSpacer(10, 10), "a")
	b := v.Append(NewSpacer(10, 10), "b")
	bar := NewTabBar(TextFace{Font: face, Px: 12}, v)
	host := &fakeSurfaceHost{}
	SetSurfaceHost(bar, host)
	r := Router{Root: bar}
	SizeWithin(bar, Size{W: 400, H: 40})
	bar.Arrange(render.Rect{W: 400, H: 40})
	tab := bar.Tabs()[1].(*tabWidget)
	at := Point{X: tab.Bounds().X + 8, Y: tab.Bounds().Y + tab.Bounds().H/2}
	menuKey := func() {
		if err := r.SetFocus(tab); err != nil {
			t.Fatal(err)
		}
		r.KeyAction(KeyContextMenu, 0)
	}
	r.Press(evdev.BTNRight, at, 0, NoInputTime)
	menuKey()
	if len(host.menus) != 0 {
		t.Fatalf("without a TabMenu the tab opened %v", host.menus)
	}
	var asked []*TabPage
	v.TabMenu = func(p *TabPage) []MenuItem {
		asked = append(asked, p)
		return []MenuItem{{Label: p.Title(), OnClick: func() {}}}
	}
	r.Press(evdev.BTNRight, at, 0, NoInputTime)
	menuKey()
	if len(host.menus) != 2 || host.menus[0][0].Label != "b" || host.menus[1][0].Label != "b" || !slices.Equal(asked, []*TabPage{b, b}) {
		t.Errorf("the tab of b opened %v for pages %v", host.menus, asked)
	}
}

// The unpinned tabs share one width, held to tabMaxEm text sizes in a
// wide bar, packed from its start, and narrowing alike in a crowded one.
func TestTabBarTabsShareAWidthUpToTheirMaximum(t *testing.T) {
	face := testFace(t)
	v := NewTabView()
	v.Append(NewSpacer(10, 10), "a")
	v.Append(NewSpacer(10, 10), "a much longer title than the other")
	bar := NewTabBar(TextFace{Font: face, Px: 12}, v)
	widths := func(w int) []int {
		SizeWithin(bar, Size{W: w, H: 40})
		bar.Arrange(render.Rect{W: w, H: 40})
		var out []int
		for _, tab := range bar.Tabs() {
			out = append(out, tab.(*tabWidget).Bounds().W)
		}
		return out
	}
	limit := 12 * tabMaxEm
	wide := widths(1200)
	if wide[0] != limit || wide[1] != limit {
		t.Errorf("in a 1200px bar the tabs are %v wide, want %d each", wide, limit)
	}
	first, second := bar.Tabs()[0].(*tabWidget).Bounds(), bar.Tabs()[1].(*tabWidget).Bounds()
	if in := bar.insets(); first.X > in.margin.Left+in.border.Left+in.padding.Left || second.X-(first.X+first.W) > bar.row.spacing {
		t.Errorf("the tabs at %v and %v are not packed from the bar's start", first, second)
	}
	narrow := widths(200)
	if narrow[0] != narrow[1] || narrow[0] >= limit || narrow[0]*2 > 200 {
		t.Errorf("in a 200px bar the tabs are %v wide", narrow)
	}
}

func tabCloseButton(t *testing.T, tab *tabWidget) *Button {
	t.Helper()
	for _, w := range tab.Children()[0].(*Box).Children() {
		if b, ok := w.(*Button); ok && b.HasClass("tab-close-button") {
			return b
		}
	}
	t.Fatal("the tab has no close button")
	return nil
}

func TestTabOverviewSnapshotsPagesAndSelects(t *testing.T) {
	face := testFace(t)
	v := NewTabView()
	v.Append(NewSpacer(50, 50), "one")
	two := v.Append(NewSpacer(50, 50), "two")
	o := NewTabOverview(TextFace{Font: face, Px: 12}, v, v)
	SizeWithin(o, Size{W: 640, H: 480})
	o.Arrange(render.Rect{W: 640, H: 480})
	o.SetOpen(true)
	if !o.Open() || o.grid.Len() != 2 {
		t.Fatalf("open=%v thumbnails=%d", o.Open(), o.grid.Len())
	}
	o.grid.ChildAt(1).Child().(*Button).OnClick()
	if v.Selected() != two || o.Open() {
		t.Errorf("clicking a thumbnail: selected two=%v, open=%v", v.Selected() == two, o.Open())
	}
}

// A page thumbnailed for the overview stands in its view again, where a
// change inside it is laid out.
func TestAnOverviewLeavesThePagesWhereTheirViewPutThem(t *testing.T) {
	face := testFace(t)
	v := NewTabView()
	label := textLabel(t, "x")
	page := NewBox(Column, 0, 0)
	page.Append(label, false)
	v.Append(page, "One")
	content := NewBox(Column, 0, 0)
	content.Append(NewSpacer(10, 60), false)
	content.Append(v, true)
	o := NewTabOverview(TextFace{Font: face, Px: 12}, v, content)
	lay := func() {
		SizeWithin(o, Size{W: 640, H: 480})
		ArrangeOwn(o, render.Rect{W: 640, H: 480})
	}
	lay()
	if page.Bounds().Y != 60 {
		t.Fatalf("the page stands at %v, want it below the spacer", page.Bounds())
	}
	o.SetOpen(true)
	if page.Bounds().Y != 60 || label.Bounds().Y != 60 {
		t.Errorf("after the overview opened the page stands at %v and its text at %v, want both at y 60", page.Bounds(), label.Bounds())
	}
}

func tabPageListed(id uint64) bool {
	tabPages.mu.Lock()
	defer tabPages.mu.Unlock()
	_, ok := tabPages.pages[id]
	return ok
}

func TestADroppedTabViewsPagesLeaveTheRegistry(t *testing.T) {
	dropped := func() []uint64 {
		v := NewTabView()
		return []uint64{v.Append(NewSpacer(1, 1), "a").id, v.Append(NewSpacer(1, 1), "b").id}
	}()
	kept := NewTabView()
	held := kept.Append(NewSpacer(1, 1), "held")
	waittest.Until(t, func() bool {
		runtime.GC()
		return !slices.ContainsFunc(dropped, tabPageListed)
	}, "a dropped view's pages to leave the registry")
	if tabPageByID(held.id) != held {
		t.Error("a page its view still holds no longer resolves by its id")
	}
	runtime.KeepAlive(kept)
}

func TestATabDropsOnlyIntoAViewOfItsOwnApplication(t *testing.T) {
	face := testFace(t)
	mine := anim.NewClock(time.Now)
	theirs := anim.NewClock(time.Now)
	src, sibling, foreign := NewTabView(), NewTabView(), NewTabView()
	t.Cleanup(Host(src, mine))
	t.Cleanup(Host(sibling, mine))
	t.Cleanup(Host(foreign, theirs))
	src.Append(NewSpacer(10, 10), "stays")
	moving := src.Append(NewSpacer(10, 10), "moving")
	payload := []byte(strconv.FormatUint(moving.id, 10))

	foreignBar := NewTabBar(TextFace{Font: face, Px: 12}, foreign)
	foreignBar.Drop(TabMime, payload, Point{})
	if moving.View() != src || foreign.NPages() != 0 {
		t.Errorf("a tab dropped into another application's view moved there: view is src %v, foreign has %d pages", moving.View() == src, foreign.NPages())
	}

	siblingBar := NewTabBar(TextFace{Font: face, Px: 12}, sibling)
	siblingBar.Drop(TabMime, payload, Point{})
	if moving.View() != sibling || sibling.Selected() != moving {
		t.Errorf("a tab dropped into a view of its own application did not move: view is sibling %v", moving.View() == sibling)
	}
}
