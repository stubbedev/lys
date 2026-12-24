package widget

import (
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/render"
)

// setupMultiList builds a 20-row multiple-mode list in a 100x100
// viewport (5 rows of 20px), painted so the row proxies are cached,
// with the selection callback recorded.
func setupMultiList(t *testing.T) (*List, *countingModel, *[]([]int)) {
	t.Helper()
	model := newCountingModel(20)
	l := NewList(model, 20)
	l.SetSelectionMode(SelectionMultiple)
	var got []([]int)
	l.OnSelectionChanged = func(rows []int) {
		got = append(got, rows)
	}
	SizeWithin(l, Size{W: 100, H: 1 << 20})
	l.Arrange(render.Rect{X: 0, Y: 0, W: 100, H: 100})
	cv := render.New(make([]uint8, 100*100*4), 100*4, 100, 100)
	l.Paint(cv)
	return l, model, &got
}

// selEquals fails unless the list's selection is exactly want.
func selEquals(t *testing.T, l *List, want ...int) {
	t.Helper()
	got := l.Selection()
	if len(got) != len(want) {
		t.Fatalf("selection = %v, want %v", got, want)
	}
	for i := range got {
		if got[i] != want[i] {
			t.Fatalf("selection = %v, want %v", got, want)
		}
	}
}

// TestListMultipleKeyboard pins the multiple-mode keyboard model:
// plain motion collapses to the cursor row, shift extends from the
// anchor, ctrl moves the cursor without selecting, ctrl+space toggles
// the cursor row, and ctrl+a (SelectAll) takes everything — each
// gesture reporting the full set exactly once.
func TestListMultipleKeyboard(t *testing.T) {
	l, _, notifications := setupMultiList(t)

	t.Run("plain arrows collapse to the cursor row", func(t *testing.T) {
		l.KeyAction(KeyDown, 0)
		l.KeyAction(KeyDown, 0)
		selEquals(t, l, 1)
		if n := len(*notifications); n != 2 {
			t.Errorf("notifications = %d after two plain arrows, want 2", n)
		}
	})

	t.Run("shift extends from the anchor", func(t *testing.T) {
		l.Select(2)
		*notifications = nil
		l.KeyAction(KeyDown, ModShift)
		l.KeyAction(KeyDown, ModShift)
		selEquals(t, l, 2, 3, 4)
		if n := len(*notifications); n != 2 {
			t.Errorf("notifications = %d for two extensions, want 2", n)
		}
		last := (*notifications)[len(*notifications)-1]
		if !reflect.DeepEqual(last, []int{2, 3, 4}) {
			t.Errorf("last notification = %v, want the full set [2 3 4]", last)
		}
	})

	t.Run("ctrl moves the cursor without selecting", func(t *testing.T) {
		l.Select(2)
		*notifications = nil
		l.KeyAction(KeyDown, ModCtrl)
		l.KeyAction(KeyDown, ModCtrl)
		selEquals(t, l, 2)
		if len(*notifications) != 0 {
			t.Errorf("cursor motion notified %d times, want 0", len(*notifications))
		}
		// The cursor moved to row 4: ctrl+space toggles it.
		l.KeyAction(KeySpace, ModCtrl)
		selEquals(t, l, 2, 4)
		if len(*notifications) != 1 {
			t.Errorf("ctrl+space notified %d times, want 1", len(*notifications))
		}
	})

	t.Run("home and end join the model", func(t *testing.T) {
		l.Select(2)
		l.KeyAction(KeyEnd, ModShift)
		selEquals(t, l, rangeOf(2, 20)...)
		l.KeyAction(KeyHome, 0)
		selEquals(t, l, 0)
	})

	t.Run("select all through the ctrl+a target", func(t *testing.T) {
		*notifications = nil
		l.SelectAll()
		if got := len(l.Selection()); got != 20 {
			t.Errorf("SelectAll left %d rows, want 20", got)
		}
		if len(*notifications) != 1 {
			t.Errorf("SelectAll notified %d times, want 1", len(*notifications))
		}
	})

	t.Run("enter activates every selected row once", func(t *testing.T) {
		var activated []int
		l.OnActivate = func(i int) { activated = append(activated, i) }
		l.Select(3)
		l.KeyAction(KeyDown, ModShift)
		l.KeyAction(KeyEnter, 0)
		if !reflect.DeepEqual(activated, []int{3, 4}) {
			t.Errorf("activated = %v, want [3 4]", activated)
		}
	})
}

// TestListMultipleKeyboardScroll pins that the keyboard cursor drives
// the virtualized window: ctrl+motion keys scroll without selecting,
// and the proxy rows re-resolve under the new offset.
func TestListMultipleKeyboardScroll(t *testing.T) {
	model := newCountingModel(50)
	l := NewList(model, 20)
	l.SetSelectionMode(SelectionMultiple)
	SizeWithin(l, Size{W: 100, H: 1 << 20})
	l.Arrange(render.Rect{X: 0, Y: 0, W: 100, H: 60}) // 3 rows visible
	cv := render.New(make([]uint8, 100*60*4), 100*4, 100, 60)
	l.Paint(cv)

	l.KeyAction(KeyEnd, ModCtrl)
	selEquals(t, l)
	if l.offY != 50*20-60 {
		t.Errorf("offY = %d after ctrl+End, want %d", l.offY, 50*20-60)
	}
	l.Paint(cv)
	if _, ok := l.rows[49]; !ok {
		t.Error("last row not cached after the cursor scrolled to it")
	}
}

// TestListMultiplePointer drives the Router end to end: a rubber-band
// drag selects the swept range and reports one notification with the
// full set; clicks toggle; a click after the band left the anchor row
// ends the gesture without toggling again.
func TestListMultiplePointer(t *testing.T) {
	l, _, notifications := setupMultiList(t)
	r := &Router{Root: l}
	pt := func(row int) Point { return Point{X: 50, Y: row*20 + 10} }

	t.Run("rubber band selects the swept range once", func(t *testing.T) {
		r.Press(evdev.BTNLeft, pt(2), 0, NoInputTime)
		r.Move(pt(3))
		r.Move(pt(4))
		selEquals(t, l, 2, 3, 4)
		if len(*notifications) != 0 {
			t.Errorf("mid-drag notifications = %d, want 0 until the gesture ends", len(*notifications))
		}
		r.Release(evdev.BTNLeft, pt(4), NoInputTime)
		selEquals(t, l, 2, 3, 4)
		if len(*notifications) != 1 {
			t.Errorf("notifications = %d for one drag, want 1", len(*notifications))
		}
		if !reflect.DeepEqual((*notifications)[0], []int{2, 3, 4}) {
			t.Errorf("notification = %v, want the full set [2 3 4]", (*notifications)[0])
		}
	})

	t.Run("clicks toggle", func(t *testing.T) {
		*notifications = nil
		r.Press(evdev.BTNLeft, pt(0), 0, NoInputTime)
		r.Release(evdev.BTNLeft, pt(0), NoInputTime)
		selEquals(t, l, 0, 2, 3, 4)
		r.Press(evdev.BTNLeft, pt(1), 0, NoInputTime)
		r.Release(evdev.BTNLeft, pt(1), NoInputTime)
		selEquals(t, l, 0, 1, 2, 3, 4)
		r.Press(evdev.BTNLeft, pt(0), 0, NoInputTime)
		r.Release(evdev.BTNLeft, pt(0), NoInputTime)
		selEquals(t, l, 1, 2, 3, 4)
		if len(*notifications) != 3 {
			t.Errorf("notifications = %d after three toggling clicks, want 3", len(*notifications))
		}
	})

	t.Run("a rapid second click activates, it does not toggle back", func(t *testing.T) {
		var activated []int
		l.OnActivate = func(i int) { activated = append(activated, i) }
		*notifications = nil
		first, second := InputTime(time.Second), InputTime(time.Second+100*time.Millisecond)
		r.Press(evdev.BTNLeft, pt(2), 0, first)
		r.Release(evdev.BTNLeft, pt(2), first)
		r.Press(evdev.BTNLeft, pt(2), 0, second)
		r.Release(evdev.BTNLeft, pt(2), second)
		selEquals(t, l, 1, 3, 4)
		if !reflect.DeepEqual(activated, []int{2}) {
			t.Errorf("activated = %v, want the double-clicked row [2]", activated)
		}
		if len(*notifications) != 1 {
			t.Errorf("notifications = %d across the pair, want 1 (the first click)", len(*notifications))
		}
	})

	t.Run("click after a drag ends the gesture, not a toggle", func(t *testing.T) {
		*notifications = nil
		r.Press(evdev.BTNLeft, pt(1), 0, NoInputTime)
		r.Move(pt(3))
		r.Move(pt(1))
		r.Release(evdev.BTNLeft, pt(1), NoInputTime)
		selEquals(t, l, 1)
		if len(*notifications) != 1 {
			t.Errorf("notifications = %d for drag-then-release-on-anchor, want 1", len(*notifications))
		}
	})

	t.Run("a cancelled press still concludes the gesture", func(t *testing.T) {
		*notifications = nil
		r.Press(evdev.BTNLeft, pt(1), 0, NoInputTime)
		r.Move(pt(2))
		r.CancelPress()
		if len(*notifications) != 1 {
			t.Errorf("notifications = %d after a cancelled press, want 1", len(*notifications))
		}
	})
}

// TestListModifierClicks pins SetModifierClicks, a desktop file
// view's clicks: a plain click selects its row alone, ctrl+click
// toggles, shift+click selects from the anchor to the row clicked,
// replacing the set, ctrl+shift+click adds that range; a plain click on
// a row already alone selected changes nothing and says nothing.
func TestListModifierClicks(t *testing.T) {
	l, _, notifications := setupMultiList(t)
	l.SetModifierClicks(true)
	click := func(row int, mods Mods) {
		r := &Router{Root: l}
		r.Press(evdev.BTNLeft, Point{X: 50, Y: row*20 + 10}, mods, NoInputTime)
		r.Release(evdev.BTNLeft, Point{X: 50, Y: row*20 + 10}, NoInputTime)
	}
	click(1, ModCtrl)
	click(3, ModCtrl)
	click(1, ModCtrl)
	selEquals(t, l, 3)
	click(1, 0)
	selEquals(t, l, 1)
	click(3, ModShift)
	selEquals(t, l, 1, 2, 3)
	click(0, ModShift)
	selEquals(t, l, 0, 1)
	click(4, ModCtrl)
	selEquals(t, l, 0, 1, 4)
	click(4, ModCtrl|ModShift)
	selEquals(t, l, 0, 1, 4)
	click(2, ModCtrl|ModShift)
	selEquals(t, l, 0, 1, 2, 3, 4)
	click(2, 0)
	selEquals(t, l, 2)
	*notifications = nil
	click(2, 0)
	selEquals(t, l, 2)
	if len(*notifications) != 0 {
		t.Errorf("a click on the row alone selected notified %v", *notifications)
	}
}

// TestListModifierClicksShiftWithoutAnchor pins a shift+click before
// anything was selected: the row clicked anchors and is selected alone.
func TestListModifierClicksShiftWithoutAnchor(t *testing.T) {
	l, _, _ := setupMultiList(t)
	l.SetModifierClicks(true)
	r := &Router{Root: l}
	r.Press(evdev.BTNLeft, Point{X: 50, Y: 50}, ModShift, NoInputTime)
	r.Release(evdev.BTNLeft, Point{X: 50, Y: 50}, NoInputTime)
	selEquals(t, l, 2)
	r.Press(evdev.BTNLeft, Point{X: 50, Y: 90}, ModShift, NoInputTime)
	r.Release(evdev.BTNLeft, Point{X: 50, Y: 90}, NoInputTime)
	selEquals(t, l, 2, 3, 4)
}

// TestListModifierClicksEmptyClears pins a click where no row is under
// SetModifierClicks: in multiple mode it clears the selection, unless
// ctrl or shift is held; without SetModifierClicks, or in single mode,
// it leaves the selection be.
func TestListModifierClicksEmptyClears(t *testing.T) {
	model := newCountingModel(3)
	l := NewList(model, 20)
	l.SetSelectionMode(SelectionMultiple)
	l.SetModifierClicks(true)
	frame(t, l, 100, 100)
	var notified int
	l.OnSelectionChanged = func([]int) { notified++ }
	below := Point{X: 50, Y: 90}
	click := func(mods Mods) {
		r := &Router{Root: l}
		r.Press(evdev.BTNLeft, below, mods, NoInputTime)
		r.Release(evdev.BTNLeft, below, NoInputTime)
	}
	l.SelectAll()
	notified = 0
	for _, mods := range []Mods{ModCtrl, ModShift} {
		click(mods)
		selEquals(t, l, 0, 1, 2)
	}
	click(0)
	selEquals(t, l)
	if notified != 1 {
		t.Errorf("notifications = %d for the clearing click, want 1", notified)
	}
	click(0)
	if notified != 1 {
		t.Errorf("a click on empty space with nothing selected notified (%d)", notified)
	}

	toggling := NewList(newCountingModel(3), 20)
	toggling.SetSelectionMode(SelectionMultiple)
	frame(t, toggling, 100, 100)
	toggling.SelectAll()
	tr := &Router{Root: toggling}
	tr.Press(evdev.BTNLeft, below, 0, NoInputTime)
	tr.Release(evdev.BTNLeft, below, NoInputTime)
	selEquals(t, toggling, 0, 1, 2)

	single := NewList(newCountingModel(3), 20)
	single.SetModifierClicks(true)
	frame(t, single, 100, 100)
	single.Select(1)
	sr := &Router{Root: single}
	sr.Press(evdev.BTNLeft, below, 0, NoInputTime)
	sr.Release(evdev.BTNLeft, below, NoInputTime)
	selEquals(t, single, 1)
}

// TestListModifierClicksGridGapClears pins a click in the gap between
// a grid's cells: no item's cell holds it, so it clears like empty
// space, while a click inside a cell selects that cell alone.
func TestListModifierClicksGridGapClears(t *testing.T) {
	l := NewGridView(newCountingModel(6), 40, 20)
	l.SetModifierClicks(true)
	l.SetColumnSpacing(10)
	l.SetRowSpacing(10)
	l.SetSelectionMode(SelectionMultiple)
	frame(t, l, 150, 100)
	click := func(p Point) {
		r := &Router{Root: l}
		r.Press(evdev.BTNLeft, p, 0, NoInputTime)
		r.Release(evdev.BTNLeft, p, NoInputTime)
	}
	l.SelectAll()
	cell := l.cellRect(1)
	click(Point{X: cell.X - 3, Y: cell.Y + 5})
	selEquals(t, &l.List)
	l.SelectAll()
	click(Point{X: cell.X + 5, Y: cell.Y + cell.H + 3})
	selEquals(t, &l.List)
	click(Point{X: cell.X + 5, Y: cell.Y + 5})
	selEquals(t, &l.List, 1)
}

// TestListUnselectAllAndInvert pins the selection commands a file view
// offers: UnselectAll empties the set and notifies only when it held
// something; InvertSelection selects exactly the rest, and does nothing
// outside multiple mode.
func TestListUnselectAllAndInvert(t *testing.T) {
	l, _, notifications := setupMultiList(t)
	l.SelectRows(1, 3, 4)
	*notifications = nil
	l.InvertSelection()
	want := []int{0, 2}
	for i := 5; i < 20; i++ {
		want = append(want, i)
	}
	selEquals(t, l, want...)
	l.UnselectAll()
	selEquals(t, l)
	l.UnselectAll()
	if len(*notifications) != 2 {
		t.Errorf("notifications = %d, want 2 (the invert, the one clear that dropped rows)", len(*notifications))
	}
	l.InvertSelection()
	if got := len(l.Selection()); got != 20 {
		t.Errorf("inverting nothing selected %d rows, want all 20", got)
	}

	single := NewList(newCountingModel(3), 20)
	single.Select(1)
	single.InvertSelection()
	selEquals(t, single, 1)
	single.UnselectAll()
	selEquals(t, single)

	browse := NewList(newCountingModel(3), 20)
	browse.SetSelectionMode(SelectionBrowse)
	browse.Select(2)
	browse.UnselectAll()
	selEquals(t, browse, 2)
}

// TestListMultipleChecks pins checkbox rows: in multiple mode the row's
// CheckButton reflects membership, a click toggles membership through
// the check, and the check's own click handling stays out of it.
func TestListMultipleChecks(t *testing.T) {
	checks := make([]*CheckButton, 6)
	model := &sliceModel{}
	for i := range checks {
		checks[i] = NewCheckButton(false)
		model.rows = append(model.rows, checks[i])
	}
	l := NewList(model, 20)
	l.SetSelectionMode(SelectionMultiple)
	SizeWithin(l, Size{W: 100, H: 1 << 20})
	l.Arrange(render.Rect{X: 0, Y: 0, W: 100, H: 120})
	cv := render.New(make([]uint8, 100*120*4), 100*4, 100, 120)
	l.Paint(cv)

	l.Select(1)
	l.toggle(3)
	if !checks[1].Checked() || !checks[3].Checked() {
		t.Error("checks do not reflect membership after selection")
	}
	if checks[0].Checked() || checks[2].Checked() {
		t.Error("unselected rows' checks are on")
	}

	r := &Router{Root: l}
	r.Press(evdev.BTNLeft, Point{X: 50, Y: 10}, 0, NoInputTime)
	r.Release(evdev.BTNLeft, Point{X: 50, Y: 10}, NoInputTime)
	if !checks[0].Checked() {
		t.Error("clicking row 0 did not reflect its new membership in the check")
	}
	selEquals(t, l, 0, 1, 3)

	// Keyboard toggles reflect too: ctrl+arrows walk the cursor (off row
	// 0 after the click), and ctrl+space flips the cursor row's
	// membership into its check.
	l.KeyAction(KeyDown, ModCtrl)
	l.KeyAction(KeySpace, ModCtrl)
	if checks[1].Checked() {
		t.Error("keyboard toggle-off did not reflect in the row's check")
	}
	if !checks[0].Checked() || !checks[3].Checked() {
		t.Error("untouched member rows lost their checks")
	}
	selEquals(t, l, 0, 3)
}

// TestListModifierClicksCheckRowsToggle pins checkbox rows under
// SetModifierClicks: a plain click on one still toggles its membership
// through the check, as a checklist's does.
func TestListModifierClicksCheckRowsToggle(t *testing.T) {
	model := &sliceModel{}
	for range 3 {
		model.rows = append(model.rows, NewCheckButton(false))
	}
	l := NewList(model, 20)
	l.SetSelectionMode(SelectionMultiple)
	l.SetModifierClicks(true)
	frame(t, l, 100, 60)
	l.Select(1)
	r := &Router{Root: l}
	r.Press(evdev.BTNLeft, Point{X: 50, Y: 10}, 0, NoInputTime)
	r.Release(evdev.BTNLeft, Point{X: 50, Y: 10}, NoInputTime)
	selEquals(t, l, 0, 1)
}

// sliceModel is a fixed list of row widgets.
type sliceModel struct {
	rows []Widget
}

func (m *sliceModel) Len() int { return len(m.rows) }

func (m *sliceModel) Row(i int) Widget { return m.rows[i] }

// TestListBrowse pins browse mode: pointer motion over a row selects
// nothing, a click selects, and a clearing gesture pins back to a row
// instead of emptying the selection.
func TestListBrowse(t *testing.T) {
	l, r := hoveredList(t, SelectionBrowse)
	r.Move(Point{X: 50, Y: 30})
	if got := l.Selected(); got != -1 {
		t.Errorf("browse hover selected %d, want nothing", got)
	}
	r.Press(evdev.BTNLeft, Point{X: 50, Y: 90}, 0, 0)
	r.Release(evdev.BTNLeft, Point{X: 50, Y: 90}, 0)
	if got := l.Selected(); got != 4 {
		t.Errorf("browse click selected %d, want 4", got)
	}
	l.Select(-1)
	if got := l.Selected(); got != 0 {
		t.Errorf("clearing browse selection left %d, want pinned 0", got)
	}
}

// TestListHoverSelect pins SetHoverSelect: in single and browse mode
// pointer motion selects the hovered row and reports it through
// OnSelect, while none and multiple mode keep motion out of the
// selection.
func TestListHoverSelect(t *testing.T) {
	for _, mode := range []SelectionMode{SelectionSingle, SelectionBrowse} {
		l, r := hoveredList(t, mode)
		l.SetHoverSelect(true)
		var heard []int
		l.OnSelect = func(i int) { heard = append(heard, i) }
		r.Move(Point{X: 50, Y: 30})
		r.Move(Point{X: 50, Y: 90})
		if got := l.Selected(); got != 4 || !slices.Equal(heard, []int{1, 4}) {
			t.Errorf("mode %d: hover selected %d and reported %v, want 4 after [1 4]", mode, got, heard)
		}
	}
	for _, mode := range []SelectionMode{SelectionNone, SelectionMultiple} {
		l, r := hoveredList(t, mode)
		l.SetHoverSelect(true)
		r.Move(Point{X: 50, Y: 30})
		if got := l.Selection(); len(got) != 0 {
			t.Errorf("mode %d: hover selected %v, want nothing", mode, got)
		}
	}
}

// hoveredList is a six-row list in mode, laid out and painted, with a
// Router over it.
func hoveredList(t *testing.T, mode SelectionMode) (*List, *Router) {
	t.Helper()
	l := NewList(newCountingModel(6), 20)
	l.SetSelectionMode(mode)
	SizeWithin(l, Size{W: 100, H: 1 << 20})
	l.Arrange(render.Rect{X: 0, Y: 0, W: 100, H: 120})
	cv := render.New(make([]uint8, 100*120*4), 100*4, 100, 120)
	l.Paint(cv)
	return l, &Router{Root: l}
}

// TestListSelectionInSingleMode pins that the default mode reports
// through the set API without touching the single-row contract.
func TestListSelectionInSingleMode(t *testing.T) {
	l, _, notifications := setupMultiList(t)
	l.SetSelectionMode(SelectionSingle)

	var selects []int
	l.OnSelect = func(i int) { selects = append(selects, i) }
	l.Select(3)
	selEquals(t, l, 3)
	if !reflect.DeepEqual(selects, []int{3}) {
		t.Errorf("OnSelect = %v, want [3]", selects)
	}
	if len(*notifications) != 1 || !reflect.DeepEqual((*notifications)[0], []int{3}) {
		t.Errorf("single-mode notifications = %v, want one [3]", *notifications)
	}
	l.Select(5)
	selEquals(t, l, 5)
	l.Select(-1)
	selEquals(t, l)
}

// TestListSelectionModeMigration pins the mode-switch contract:
// entering multiple mode seeds the set with the selection, leaving it
// keeps the lowest selected row, and an emptying switch notifies.
func TestListSelectionModeMigration(t *testing.T) {
	l, _, notifications := setupMultiList(t)
	l.Select(4)
	*notifications = nil
	l.SetSelectionMode(SelectionMultiple)
	selEquals(t, l, 4)
	l.SetSelectionMode(SelectionSingle)
	selEquals(t, l, 4)
	if len(*notifications) != 0 {
		t.Errorf("set-preserving switches notified %d times, want 0", len(*notifications))
	}

	l.Select(-1)
	l.SetSelectionMode(SelectionMultiple)
	l.toggle(2)
	l.toggle(2)
	*notifications = nil
	l.SetSelectionMode(SelectionSingle)
	selEquals(t, l)
	if len(*notifications) != 0 {
		t.Errorf("emptying switch notified %d times, want 0", len(*notifications))
	}
}

// TestListRefreshDropsMultiIndices pins model shrinkage against the
// multiple-mode set: out-of-range rows leave the set, the cursor and
// anchor clamp, and surviving membership stays.
func TestListRefreshDropsMultiIndices(t *testing.T) {
	model := newCountingModel(10)
	l := NewList(model, 20)
	l.SetSelectionMode(SelectionMultiple)
	SizeWithin(l, Size{W: 100, H: 1 << 20})
	l.Arrange(render.Rect{X: 0, Y: 0, W: 100, H: 60})
	l.Select(2)
	l.toggle(8)

	model.rows = 5
	l.Refresh()
	selEquals(t, l, 2)
	if l.cursor > 4 {
		t.Errorf("cursor = %d after shrink, want clamped", l.cursor)
	}
}

// TestListRubberBandAutoScroll pins the edge auto-scroll: a drag
// resting in the bottom edge band scrolls a row per step and extends
// the band under the stationary pointer, pins at the end of the list,
// and schedules nothing once the gesture ends.
func TestListRubberBandAutoScroll(t *testing.T) {
	c := pinAnimClock(t)
	model := newCountingModel(12)
	l := NewList(model, 20)
	c.host(t, l)
	l.SetSelectionMode(SelectionMultiple)
	SizeWithin(l, Size{W: 100, H: 1 << 20})
	l.Arrange(render.Rect{X: 0, Y: 0, W: 100, H: 60}) // 3 rows visible
	cv := render.New(make([]uint8, 100*60*4), 100*4, 100, 60)
	l.Paint(cv)

	r := &Router{Root: l}
	r.Press(evdev.BTNLeft, Point{X: 50, Y: 10}, 0, NoInputTime) // row 0
	r.Move(Point{X: 50, Y: 50})                                 // bottom edge band (60-24=36)
	selEquals(t, l, 0, 1, 2)

	c.drive()
	if l.offY != 12*20-60 {
		t.Errorf("offY = %d after the pinned auto-scroll, want %d", l.offY, 12*20-60)
	}
	selEquals(t, l, rangeOf(0, 12)...)
	r.Release(evdev.BTNLeft, Point{X: 50, Y: 50}, NoInputTime)

	if c.scheduled() {
		t.Error("auto-scroll kept scheduling after the gesture ended")
	}
}

// rangeOf builds the half-open row range lo..hi-1.
func rangeOf(lo, hi int) []int {
	rows := make([]int, 0, max(0, hi-lo))
	for i := lo; i < hi; i++ {
		rows = append(rows, i)
	}
	return rows
}

// TestListAutoScrollPinsAtEnds pins that the auto-scroll stops at the
// list end instead of scheduling forever: the schedule drains even
// with the pointer parked in the band.
func TestListAutoScrollPinsAtEnds(t *testing.T) {
	c := pinAnimClock(t)
	model := newCountingModel(4)
	l := NewList(model, 20)
	c.host(t, l)
	l.SetSelectionMode(SelectionMultiple)
	SizeWithin(l, Size{W: 100, H: 1 << 20})
	l.Arrange(render.Rect{X: 0, Y: 0, W: 100, H: 60})
	cv := render.New(make([]uint8, 100*60*4), 100*4, 100, 60)
	l.Paint(cv)

	r := &Router{Root: l}
	r.Press(evdev.BTNLeft, Point{X: 50, Y: 10}, 0, NoInputTime)
	r.Move(Point{X: 50, Y: 50})
	c.drive()
	if l.offY != 4*20-60 {
		t.Errorf("offY = %d, want pinned at %d", l.offY, 4*20-60)
	}
	r.Release(evdev.BTNLeft, Point{X: 50, Y: 50}, NoInputTime)
}

// TestListAutoScrollReducedMotion pins the instant-mode contract: the
// edge band steps one row per motion event, no tween scheduled.
func TestListAutoScrollReducedMotion(t *testing.T) {
	c := pinAnimClock(t).still()
	model := newCountingModel(12)
	l := NewList(model, 20)
	c.host(t, l)
	l.SetSelectionMode(SelectionMultiple)
	SizeWithin(l, Size{W: 100, H: 1 << 20})
	l.Arrange(render.Rect{X: 0, Y: 0, W: 100, H: 60})
	cv := render.New(make([]uint8, 100*60*4), 100*4, 100, 60)
	l.Paint(cv)

	r := &Router{Root: l}
	r.Press(evdev.BTNLeft, Point{X: 50, Y: 10}, 0, NoInputTime)
	r.Move(Point{X: 50, Y: 50})
	if l.offY != 20 {
		t.Errorf("offY = %d after one instant step, want 20", l.offY)
	}
	r.Move(Point{X: 50, Y: 51})
	if l.offY != 40 {
		t.Errorf("offY = %d after a second motion, want 40", l.offY)
	}
	if c.scheduled() {
		t.Error("reduced motion scheduled an auto-scroll tween")
	}
	r.Release(evdev.BTNLeft, Point{X: 50, Y: 50}, NoInputTime)
}

// The cursor shows as a ring only where the selection does not already
// mark it: after ctrl+arrows walked it off the selection, or at the end
// shift+arrows extended a selection of several to. A clicked or
// key-selected row alone is marked by its fill alone, and a pointer
// gesture after a ringed walk takes the ring away.
func TestListCursorRingOnlyOffTheSelection(t *testing.T) {
	l, _, _ := setupMultiList(t)
	ringed := func() []int {
		var rows []int
		for i := range 20 {
			if l.cursorRinged(i) {
				rows = append(rows, i)
			}
		}
		return rows
	}
	l.click(3)
	if got := ringed(); got != nil {
		t.Errorf("a clicked row is ringed: %v", got)
	}
	l.KeyAction(KeyDown, 0)
	if got := ringed(); got != nil {
		t.Errorf("a key-selected row is ringed: %v", got)
	}
	l.KeyAction(KeyDown, ModCtrl)
	if got := ringed(); !reflect.DeepEqual(got, []int{5}) {
		t.Errorf("ctrl+down off the selection rings %v, want [5]", got)
	}
	l.click(5)
	l.click(5)
	if got := ringed(); got != nil {
		t.Errorf("a row clicked off again is ringed: %v", got)
	}
	l.Select(2)
	l.KeyAction(KeyDown, ModShift)
	if got := ringed(); !reflect.DeepEqual(got, []int{3}) {
		t.Errorf("shift+down from row 2 rings %v, want the cursor's end [3]", got)
	}
	l.KeyAction(KeyUp, ModShift)
	if got := ringed(); got != nil {
		t.Errorf("shift+up back to the anchor alone rings %v", got)
	}
}

// TestListSelectRowsAnchors pins where a programmatic selection leaves
// the keys: SelectRows anchors at its lowest row with the cursor there,
// so shift extends from the rows it selected, not from the row clicked
// before; selecting the set already held moves neither, and notifies
// nothing.
func TestListSelectRowsAnchors(t *testing.T) {
	l, _, notifications := setupMultiList(t)
	l.pointerClick(0, 0)
	l.SelectRows(9, 5)
	if l.Selected() != 5 {
		t.Fatalf("anchor after SelectRows(9, 5) = %d, want 5", l.Selected())
	}
	l.KeyAction(KeyDown, ModShift)
	l.KeyAction(KeyDown, ModShift)
	selEquals(t, l, 5, 6, 7)
	l.KeyAction(KeyDown, 0)
	selEquals(t, l, 8)

	l.pointerClick(12, 0)
	l.pointerClick(10, ModShift)
	*notifications = nil
	l.SelectRows(10, 11, 12)
	if len(*notifications) != 0 {
		t.Errorf("SelectRows of the held set notified %d times, want none", len(*notifications))
	}
	l.pointerClick(14, ModShift)
	selEquals(t, l, 12, 13, 14)

	l.SelectRows()
	selEquals(t, l)
	if l.Selected() != -1 {
		t.Errorf("anchor after SelectRows() = %d, want -1", l.Selected())
	}
}
