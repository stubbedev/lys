package launcher

import (
	"fmt"
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/emoji"
	"github.com/stubbedev/lys/desktop/shell/apptheme"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/shell/service/launcheripc"
	"github.com/stubbedev/lys/ui/widget"
)

// owedIn are the parts of view one frame repaints.
func owedIn(t *testing.T, d *treetest.Frames, view render.Rect) []render.Rect {
	t.Helper()
	var out []render.Rect
	for _, r := range d.Frame(t).Damage {
		if in := r.Intersect(d.DeviceRect(view)); !in.Empty() {
			out = append(out, in)
		}
	}
	return out
}

func TestTheRowsOfASessionStayWhileTheyMatch(t *testing.T) {
	h := &panelHarness{harness: newHarness(t)}
	h.cfg.Launcher.FixedNumLines = true
	h.s.d.Sheet = apptheme.New(h.cfg).Sheet
	d := hostFrames(t, h, treetest.DrawRaster, treetest.ReportSizes[0])
	h.open(dmenu(), false, "alpha", "beta", "gamma", "delta")
	h.until("the rows", func() bool { return h.s.cur != nil && h.s.model.len() == 4 })
	d.Settle(t, 4)
	v, items := h.s.cur.views, h.s.model.items
	rows := func(positions ...int) []widget.Widget {
		var out []widget.Widget
		for _, pos := range positions {
			out = append(out, listRow(t, v, pos))
		}
		return out
	}
	was := rows(0, 1, 2, 3)

	h.s.onMatches(engineMatches{items: items, matched: []uint32{0, 1, 2, 3}})
	if owed := owedIn(t, d, v.List.Bounds()); len(owed) > 0 {
		t.Errorf("the same matches repaint %v", owed)
	}
	if !slices.Equal(rows(0, 1, 2, 3), was) {
		t.Error("the same matches made rows again")
	}

	h.s.onMatches(engineMatches{items: items, matched: []uint32{0, 2}})
	d.Settle(t, 4)
	if !slices.Equal(rows(0, 1), []widget.Widget{was[0], was[2]}) {
		t.Error("fewer matches made the rows that stay again")
	}
	h.s.rowPressedOn(t, v, 1)
	if h.s.sel != 1 {
		t.Errorf("a press on the row that moved selects %d, want 1", h.s.sel)
	}
}

// rowPressedOn moves the pointer to the row at pos of v and presses it.
func (s *Surface) rowPressedOn(t *testing.T, v *views, pos int) {
	t.Helper()
	b := listRow(t, v, pos).Bounds()
	r := &widget.Router{Root: v.root}
	r.Press(evdev.BTNLeft, widget.Point{X: b.X + b.W/2, Y: b.Y + b.H/2}, 0, widget.NoInputTime)
}

func TestTheSearchRepaintsTheRowsThatDiffer(t *testing.T) {
	for _, num := range []int{120, 150, 180} {
		size := treetest.ReportSize{W: 1920, H: 1200, Num: num}
		t.Run(size.Tag(treetest.DrawRaster), func(t *testing.T) {
			h, p, d := framePanel(t, treetest.DrawRaster, size)
			h.typed(p, "e")
			settleFrames(t, h, p, d)
			p.setSelected(1)
			d.Settle(t, 4)
			l := p.v.list
			l.ScrollBy(0, 2)
			d.Settle(t, 60)
			at, made := l.offset, len(l.pool)
			if at == 0 {
				t.Fatal("the list did not scroll")
			}
			d.CheckWhole(t)

			l.setRows(slices.Clone(l.rows), -1)
			if owed := owedIn(t, d, l.Bounds()); len(owed) > 0 || l.offset != at || len(l.pool) != made {
				t.Errorf("equal rows repaint %v, scroll from %v to %v and make %d rows", owed, at, l.offset, len(l.pool)-made)
			}

			first := l.firstShown() + 1
			p.setSelected(first)
			d.Settle(t, 4)
			p.setSelected(first + 1)
			both := d.DeviceRect(l.bound[first].Bounds().Union(l.bound[first+1].Bounds()))
			owed := owedIn(t, d, l.Bounds())
			if len(owed) == 0 {
				t.Error("another selection repaints nothing")
			}
			for _, r := range owed {
				if r.Intersect(both) != r {
					t.Errorf("another selection repaints %v, want the two rows' %v alone", r, both)
				}
			}
			d.CheckWhole(t)

			l.setRows(slices.Clone(l.rows[:3]), 0)
			d.Settle(t, 60)
			if l.offset != 0 || len(l.shown) != 3 {
				t.Errorf("other rows show %d at %v, want 3 at the top", len(l.shown), l.offset)
			}
			d.CheckWhole(t)
			l.setRows(nil, -1)
			d.Settle(t, 4)
			d.CheckWhole(t)
		})
	}
}

// letterEmoji are emoji any font has a glyph for.
func letterEmoji() []emoji.Emoji {
	out := make([]emoji.Emoji, 0, 26)
	for i := range 26 {
		out = append(out, emoji.Emoji{Glyph: string(rune('A' + i)), Name: fmt.Sprintf("letter %02d", i), Keywords: []string{map[bool]string{true: "early", false: "late"}[i < 13]}})
	}
	return out
}

// A grid that filters keeps the cells of what still matches, and a query
// that finds the same leaves its cells, scroll and selection.
func TestAFilteredGridKeepsTheCellsThatMatch(t *testing.T) {
	type filtered struct {
		grid         *widget.GridView
		filter       func(text string)
		same, narrow string
		stays        int
	}
	for _, c := range []struct {
		name string
		open func(t *testing.T) filtered
	}{
		{"emoji", func(t *testing.T) filtered {
			h := newHarness(t)
			h.s.d.Emoji = letterEmoji
			mode := config.LauncherModeEmoji
			h.open(launcheripc.SessionOptions{Mode: &mode}, false)
			h.until("the grid", func() bool { return h.s.emojiGrid != nil && h.s.emojiGrid.win != nil })
			g := h.s.emojiGrid
			return filtered{g.grid, g.filter, "letter", "early", 13}
		}},
		{"wallpapers", func(t *testing.T) filtered {
			paths := make([]string, 12)
			for i := range paths {
				paths[i] = fmt.Sprintf("/w/wall-%02d-%s.png", i, map[bool]string{true: "day", false: "night"}[i < 6])
			}
			p := newPickerHarness(t, paths...).openPicker()
			return filtered{p.grid, p.filter, "wall", "day", 6}
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := c.open(t)
			lay := func() []widget.Widget {
				widget.ArrangeOwn(f.grid, render.Rect{W: 1000, H: 1000})
				return f.grid.Children()
			}
			lay()
			f.grid.Select(3)
			was := lay()
			owed := widget.DamageGeneration()
			f.filter("")
			f.filter(f.same)
			if !slices.Equal(lay(), was) || widget.DamageGeneration() != owed || f.grid.Selected() != 3 {
				t.Errorf("a query that finds the same makes the cells again, with %d selected", f.grid.Selected())
			}
			f.filter(f.narrow)
			if now := lay(); !slices.Equal(now, was[:f.stays]) || f.grid.Selected() != 0 {
				t.Errorf("%d cells stay of %d, with %d selected, want the first %d and the first selected", len(now), len(was), f.grid.Selected(), f.stays)
			}
		})
	}
}
