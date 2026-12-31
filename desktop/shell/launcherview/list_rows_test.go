package launcherview

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/apptheme"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
)

const testRowH = 40

// shownList is a list over rows in a window, and which rows it built.
type shownList struct {
	*List
	rows   []Row
	built  []string
	frames *treetest.Frames
}

func newShownList(t *testing.T, visible int, rows []Row) *shownList {
	t.Helper()
	st := rowStyle(t)
	l := &shownList{rows: rows, frames: treetest.NewFrames(treetest.DrawRaster)}
	l.List = NewList(testRowH, render.Insets{}, Rows{Visible: visible, Fixed: true}, func(i int) widget.Widget {
		l.built = append(l.built, l.rows[i].Text)
		return NewRow(l.rows[i], i == l.selected, st)
	}, func(i int) Row { return l.rows[i] })
	root := widget.NewBox(widget.Column, 0, 0)
	root.Append(l.List, true)
	apptheme.New(config.Defaults()).Attach(root)
	l.frames.Start(t, root, 600, visible*testRowH, render.FractionalDenom, render.Color(0xff000000))
	l.become(rows)
	l.SetSelected(0)
	l.frames.Settle(t, 4)
	l.built = nil
	return l
}

func (l *shownList) become(rows []Row) {
	l.rows = rows
	l.Reset(len(rows))
}

// painted are the places in the view one frame repaints a part of.
func (l *shownList) painted(t *testing.T) []int {
	t.Helper()
	var out []int
	for _, r := range l.frames.Frame(t).Damage {
		for at := r.Y / testRowH; at*testRowH < r.Y+r.H; at++ {
			out = append(out, at)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

func rowsOf(texts ...string) []Row {
	rows := make([]Row, len(texts))
	for i, text := range texts {
		rows[i] = Row{Text: text}
	}
	return rows
}

func TestAListBuildsAndPaintsWhatChanged(t *testing.T) {
	marked, unmarked := "x ", "o "
	balloted := func(ballots ...*string) []Row {
		rows := rowsOf("a", "b", "c")
		for i := range rows {
			rows[i].Ballot = ballots[i]
		}
		return rows
	}
	for _, c := range []struct {
		name    string
		from    []Row
		do      func(l *shownList)
		built   []string
		painted []int
	}{
		{"the same rows", rowsOf("a", "b", "c"), func(l *shownList) { l.become(rowsOf("a", "b", "c")) }, nil, nil},
		{"rows alike", rowsOf("a", "a", "a"), func(l *shownList) { l.become(rowsOf("a", "a", "a")) }, nil, nil},
		{"the last gone", rowsOf("a", "b", "c"), func(l *shownList) { l.become(rowsOf("a", "b")) }, nil, []int{2}},
		{"one between gone", rowsOf("a", "b", "c"), func(l *shownList) { l.become(rowsOf("a", "c")) }, nil, []int{1, 2}},
		{"one more", rowsOf("a", "b"), func(l *shownList) { l.become(rowsOf("a", "b", "c")) }, []string{"c"}, []int{2}},
		{"one changed", rowsOf("a", "b", "c"), func(l *shownList) { l.become(rowsOf("a", "B", "c")) }, []string{"B"}, []int{1}},
		{"none left", rowsOf("a", "b", "c"), func(l *shownList) { l.become(nil) }, nil, []int{0, 1, 2}},
		{"another selected", rowsOf("a", "b", "c", "d", "e"), func(l *shownList) { l.SetSelected(4) }, nil, []int{0, 4}},
		{"the same selected", rowsOf("a", "b", "c", "d"), func(l *shownList) { l.SetSelected(0) }, nil, nil},
		{"one marked", balloted(&unmarked, &unmarked, &unmarked), func(l *shownList) {
			l.rows = balloted(&unmarked, &marked, &unmarked)
			l.Refresh(1)
		}, nil, []int{1}},
		{"a row that is as it was", rowsOf("a", "b"), func(l *shownList) { l.Refresh(1) }, nil, nil},
		{"a row that is another", rowsOf("a", "b"), func(l *shownList) {
			l.rows = rowsOf("a", "B")
			l.Refresh(1)
		}, []string{"B"}, []int{1}},
	} {
		t.Run(c.name, func(t *testing.T) {
			l := newShownList(t, 5, c.from)
			c.do(l)
			if got := l.painted(t); !slices.Equal(got, c.painted) {
				t.Errorf("places %v repaint, want %v", got, c.painted)
			}
			if !slices.Equal(l.built, c.built) {
				t.Errorf("it built %q, want %q", l.built, c.built)
			}
			l.frames.CheckWhole(t)
		})
	}
}

// Rows that stay keep the scroll and the selection where they are, and a
// row is found where it went.
func TestAListKeepsItsPlaceOverRowsThatStay(t *testing.T) {
	texts := []string{"a", "b", "c", "d", "e", "f", "g", "h"}
	l := newShownList(t, 3, rowsOf(texts...))
	l.SetSelected(4)
	l.ScrollBy(0, 1)
	l.frames.Settle(t, 4)
	row, ok := l.Row(4)
	if !ok || l.offset != 3 {
		t.Fatalf("row 4 is in view %t at %d, want it in view at 3", ok, l.offset)
	}
	l.built = nil
	l.become(rowsOf(texts...))
	if got := l.painted(t); len(got) > 0 || len(l.built) > 0 || l.offset != 3 || l.selected != 4 {
		t.Errorf("equal rows repaint %v, build %q, show row %d first with %d selected", got, l.built, l.offset, l.selected)
	}
	l.become(rowsOf(slices.Delete(slices.Clone(texts), 3, 4)...))
	l.frames.Frame(t)
	if at, ok := l.Position(row); !ok || at != 3 {
		t.Errorf("the row that moved up is at %d (%t), want 3", at, ok)
	}
	if !row.(*RowView).HasState(widget.StateSelected) == (l.selected == 3) {
		t.Errorf("the row at 3 shows selected %t with %d selected", row.(*RowView).HasState(widget.StateSelected), l.selected)
	}
	l.frames.CheckWhole(t)
	l.become(nil)
	if at, ok := l.Position(row); ok {
		t.Errorf("a row of an empty list is at %d", at)
	}
}

// A state that names the modes there are keeps their buttons.
func TestTabsAreMadeOncePerSetOfModes(t *testing.T) {
	s := testSession(t, Look{Width: 500, Lines: 3, Sidebar: true})
	picked := -1
	show := func(active int, modes ...string) []*widget.Button {
		s.SetTabs(modes, nil, active, func(i int) { picked = i })
		return treetest.All[*widget.Button](s.Tabs)
	}
	first := show(0, "drun", "run")
	again := show(1, "drun", "run")
	if !slices.Equal(first, again) {
		t.Error("the same modes made other buttons")
	}
	for i, b := range again {
		if b.HasState(widget.StateChecked) != (i == 1) || widget.HasClass(b, "active") != (i == 1) {
			t.Errorf("tab %d shows active %t", i, b.HasState(widget.StateChecked))
		}
	}
	again[0].OnClick()
	if picked != 0 {
		t.Errorf("the first tab picks %d", picked)
	}
	if other := show(0, "drun", "ssh"); slices.Equal(first, other) || !slices.Equal(treetest.Labels(s.Tabs), []string{"drun", "ssh"}) {
		t.Errorf("other modes read %q", treetest.Labels(s.Tabs))
	}
}

func TestTheBufferKeepsTheLabelsOfWhatStays(t *testing.T) {
	s := testSession(t, Look{Width: 500, Lines: 3})
	s.SetBuffer([]string{"a", "b"})
	was := slices.Clone(s.Buffer.Children())
	owed := widget.DamageGeneration()
	s.SetBuffer([]string{"a", "b"})
	if widget.DamageGeneration() != owed {
		t.Error("the same buffer owes a frame")
	}
	s.SetBuffer([]string{"a", "b", "c"})
	if now := s.Buffer.Children(); len(now) != 3 || !slices.Equal(now[:2], was) || !slices.Equal(treetest.Labels(s.Buffer), []string{"a", "b", "c"}) {
		t.Errorf("one more reads %q", treetest.Labels(s.Buffer))
	}
	s.SetBuffer(nil)
	if s.Buffer.Visible() || len(s.Buffer.Children()) > 0 {
		t.Errorf("an empty buffer shows %q", treetest.Labels(s.Buffer))
	}
}
