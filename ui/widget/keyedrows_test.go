package widget

import (
	"bytes"
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/render"
)

// keyedTile is a row by key: tall and count are what it shows.
type keyedTile struct{ id, count, tall int }

func tileID(r keyedTile) int { return r.id }

func tilesOf(ids ...int) []keyedTile {
	out := make([]keyedTile, len(ids))
	for i, id := range ids {
		out[i] = keyedTile{id: id, tall: tileH}
	}
	return out
}

// keyedView is rows by key in a window, whose pixels follow what the list
// says is damaged and nothing else.
type keyedView struct {
	t     *testing.T
	rows  *KeyedRows[keyedTile, int]
	list  *List
	root  Widget
	w, h  int
	cv    *render.Canvas
	pix   []byte
	made  []int
	of    map[*tile]keyedTile
	fresh func() (*KeyedRows[keyedTile, int], *List, Widget)
}

func (v *keyedView) tile(r keyedTile) Widget {
	w := &tile{tall: r.tall, color: render.Color(0xff000000 | (0x050b13*uint32(r.id+1)+0x200000*uint32(r.count))&0xffffff)}
	v.made, v.of[w] = append(v.made, r.id), r
	return w
}

func newKeyedView(t *testing.T, w, h int, grid bool, setup func(l *List)) *keyedView {
	t.Helper()
	v := &keyedView{t: t, of: map[*tile]keyedTile{}}
	v.fresh = func() (*KeyedRows[keyedTile, int], *List, Widget) {
		if grid {
			rows, g := NewKeyedGrid(KeyedBy(tileID), v.tile, tileW/4, tileH)
			setup(&g.List)
			return rows, &g.List, g
		}
		rows, l := NewKeyedList(KeyedBy(tileID), v.tile, 0)
		setup(l)
		return rows, l, l
	}
	v.rows, v.list, v.root = v.fresh()
	v.resize(w, h)
	return v
}

func (v *keyedView) resize(w, h int) {
	v.w, v.h = w, h
	v.pix = make([]byte, render.Stride(w)*h)
	v.cv = render.New(v.pix, render.Stride(w), w, h)
	v.frame()
	v.paint(v.cv, render.Rect{W: w, H: h})
}

func (v *keyedView) paint(cv *render.Canvas, r render.Rect) {
	prev := cv.PushClip(r)
	cv.Clear(r, 0xff101010)
	v.root.Paint(cv)
	cv.PopClip(prev)
}

// frame lays out and repaints what is owed, which it returns.
func (v *keyedView) frame() []render.Rect {
	layUntilSettled(v.t, v.root, v.w, v.h)
	rects, _ := CollectDamage(v.root)
	rects = slices.Clone(rects)
	for _, r := range rects {
		v.paint(v.cv, r)
	}
	return rects
}

// checkPixels fails unless what was repainted is all that changed.
func (v *keyedView) checkPixels(after string) {
	v.t.Helper()
	whole := make([]byte, len(v.pix))
	v.paint(render.New(whole, render.Stride(v.w), v.w, v.h), render.Rect{W: v.w, H: v.h})
	if !bytes.Equal(whole, v.pix) {
		v.t.Fatalf("after %s: the view shows what it no longer holds", after)
	}
}

// shown are the rows in view and where each is.
func (v *keyedView) shown(l *List) (rows []keyedTile, at []render.Rect) {
	for _, r := range l.realized() {
		rows, at = append(rows, v.of[r.row.(*tile)]), append(at, r.Bounds())
	}
	return rows, at
}

func TestEqualRowsCostNothing(t *testing.T) {
	for _, grid := range []bool{false, true} {
		t.Run(fmt.Sprintf("grid %t", grid), func(t *testing.T) {
			v := newKeyedView(t, tileW, tilesView*tileH, grid, func(l *List) { l.SetVariedHeights(true) })
			v.rows.Become(tilesOf(idsUpTo(100)...))
			v.frame()
			v.list.Select(20)
			v.frame()
			v.made = nil
			at, arranged := v.list.offY, ArrangeCount(v.root)
			v.frame()
			idle := ArrangeCount(v.root) - arranged
			damaged := DamageGeneration()
			v.rows.Become(slices.Clone(v.rows.All()))
			if owes := v.frame(); DamageGeneration() != damaged || ArrangeCount(v.root) != arranged+2*idle || len(v.made) > 0 || len(owes) > 0 {
				t.Errorf("they repaint %v, lay out %d past the %d of a frame and make %v", owes, ArrangeCount(v.root)-arranged-2*idle, idle, v.made)
			}
			if v.list.offY != at || v.list.Selected() != 20 {
				t.Errorf("the list went from %d to %d with %d selected", at, v.list.offY, v.list.Selected())
			}
		})
	}
}

func TestRowsByKeyCostWhatIsSeenToChange(t *testing.T) {
	swap := func(from, to int) func([]keyedTile) []keyedTile {
		return func(rows []keyedTile) []keyedTile {
			r := rows[from]
			return slices.Insert(slices.Delete(rows, from, from+1), to, r)
		}
	}
	change := func(i int) func([]keyedTile) []keyedTile {
		return func(rows []keyedTile) []keyedTile {
			rows[i].count++
			return rows
		}
	}
	for _, tc := range []struct {
		name string
		to   func([]keyedTile) []keyedTile
		owes render.Rect
		made []int
	}{
		{"one changes", change(4), rowsFrom(4, 1), []int{4}},
		{"one out of view changes", change(25), rowsFrom(0, 0), nil},
		{"one moves", swap(2, 5), rowsFrom(2, 4), nil},
		{"one moves the other way", swap(5, 2), rowsFrom(2, 4), nil},
		{"one moves out of view", swap(20, 25), rowsFrom(0, 0), nil},
		{"one moves into view", swap(20, 8), rowsFrom(8, 2), []int{20}},
		{"one moves out of the view", swap(8, 20), rowsFrom(8, 2), []int{10}},
		{"two trade places", func(rows []keyedTile) []keyedTile {
			rows[3], rows[4] = rows[4], rows[3]
			return rows
		}, rowsFrom(3, 2), nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v := newKeyedView(t, tileW, tilesView*tileH, false, func(*List) {})
			v.rows.Become(tilesOf(idsUpTo(30)...))
			v.frame()
			v.made = nil
			v.rows.Become(tc.to(slices.Clone(v.rows.All())))
			if got := render.UnionAll(v.frame()); got != tc.owes {
				t.Errorf("it repaints %+v, want %+v", got, tc.owes)
			}
			if !slices.Equal(v.made, tc.made) {
				t.Errorf("rows %v are made, want %v", v.made, tc.made)
			}
			v.checkPixels(tc.name)
		})
	}
}

// A list that becomes other rows shows what one filled with them does, and
// repaints all that changed, through scrolls, selections and resizes.
func TestRowsByKeyShowWhatAFreshListDoes(t *testing.T) {
	for _, tc := range []struct {
		name         string
		grid, varied bool
	}{{"even", false, false}, {"varied", false, true}, {"grid", true, false}, {"varied grid", true, true}} {
		t.Run(tc.name, func(t *testing.T) {
			r := rand.New(rand.NewPCG(1324, 1))
			v := newKeyedView(t, tileW, tilesView*tileH, tc.grid, func(l *List) {
				l.SetVariedHeights(tc.varied)
				l.SetSelectionMode(SelectionMultiple)
			})
			told := 0
			v.list.OnSelectionChanged = func([]int) { told++ }
			tall := func() int {
				if tc.varied {
					return tileH/2 + r.IntN(2*tileH)
				}
				return tileH
			}
			next := 0
			for step := range 400 {
				rows := slices.Clone(v.rows.All())
				var done string
				switch r.IntN(7) {
				case 0, 1:
					done = "some join"
					for range 1 + r.IntN(6) {
						rows = slices.Insert(rows, r.IntN(len(rows)+1), keyedTile{id: next, tall: tall()})
						next++
					}
				case 2:
					done = "some leave"
					rows = slices.DeleteFunc(rows, func(keyedTile) bool { return r.IntN(5) == 0 })
				case 3:
					done = "one moves"
					if n := len(rows); n > 0 {
						from := r.IntN(n)
						one := rows[from]
						rows = slices.Insert(slices.Delete(rows, from, from+1), r.IntN(n), one)
					}
				case 4:
					done = "some change"
					for i := range rows {
						if r.IntN(6) == 0 {
							rows[i].count, rows[i].tall = (rows[i].count+1)%3, tall()
						}
					}
				case 5:
					done = "all of it"
					r.Shuffle(len(rows), func(i, j int) { rows[i], rows[j] = rows[j], rows[i] })
				case 6:
					done = "a scroll before"
					v.list.SetAxisOffset(Column, r.IntN(v.list.scrollMax()+1))
				}
				if n := len(rows); n > 0 && r.IntN(3) == 0 && len(v.rows.All()) > 0 {
					v.list.SelectRows(r.IntN(len(v.rows.All())), r.IntN(len(v.rows.All())))
				}
				was := map[int]bool{}
				for _, i := range v.list.Selection() {
					was[v.rows.All()[i].id] = true
				}
				kept, lost := []int{}, len(was)
				for i, row := range rows {
					if was[row.id] {
						kept = append(kept, i)
						lost--
					}
				}
				told = 0
				v.rows.Become(rows)
				if want := min(lost, 1); told != want {
					t.Fatalf("step %d, %s: the selection was told of %d times, want %d", step, done, told, want)
				}
				if got := v.list.Selection(); !slices.Equal(got, kept) {
					t.Fatalf("step %d, %s: %v are selected, want %v", step, done, got, kept)
				}
				if r.IntN(5) == 0 {
					done += " and a scroll"
					v.list.SetAxisOffset(Column, v.list.offY+r.IntN(4*tileH)-2*tileH)
				}
				v.frame()
				v.checkPixels(fmt.Sprintf("step %d, %s", step, done))
				if r.IntN(12) == 0 {
					v.resize(tileW/2+r.IntN(tileW), (3+r.IntN(tilesView))*tileH)
				}
				got, at := v.shown(v.list)
				if len(got) == 0 {
					if len(rows) > 0 {
						t.Fatalf("step %d, %s: no row of %d is in view", step, done, len(rows))
					}
					continue
				}
				first := v.list.realized()[0].idx
				if want := rows[first:min(len(rows), first+len(got))]; !slices.Equal(got, want) {
					t.Fatalf("step %d, %s: it shows %v, want %v", step, done, got, want)
				}
				if tc.varied {
					continue
				}
				plain, l, root := v.fresh()
				plain.Become(slices.Clone(rows))
				layUntilSettled(t, root, v.w, v.h)
				l.SetAxisOffset(Column, v.list.offY)
				if want, places := v.shown(l); !slices.Equal(got, want) || !slices.Equal(at, places) {
					t.Fatalf("step %d, %s: it shows %v at %v, a fresh one %v at %v", step, done, got, at, want, places)
				}
			}
		})
	}
}

func TestRowsOfAnotherPlaceStartAtTheTop(t *testing.T) {
	v := newKeyedView(t, tileW, tilesView*tileH, false, func(*List) {})
	v.rows.Become(tilesOf(idsUpTo(30)...))
	v.frame()
	v.list.Select(20)
	v.rows.Reset(tilesOf(idsUpTo(30)...))
	v.frame()
	if _, any := v.rows.Selected(); any || v.list.offY != 0 {
		t.Errorf("the list is at %d and a row selected: %t", v.list.offY, any)
	}
	v.checkPixels("another place")
}

func TestRowsOfOneKeyAreEachShown(t *testing.T) {
	v := newKeyedView(t, tileW, tilesView*tileH, false, func(*List) {})
	v.rows.Become(tilesOf(1, 2, 1))
	v.frame()
	v.rows.Become(tilesOf(1, 1, 2, 1))
	v.frame()
	if got, _ := v.shown(v.list); !slices.Equal(got, tilesOf(1, 1, 2, 1)) {
		t.Errorf("it shows %v", got)
	}
}

// A ListBox by key keeps the rows that stay, repaints what changed and shows
// what one filled with the same rows does.
func TestAKeyedListBoxShowsItsRows(t *testing.T) {
	r := rand.New(rand.NewPCG(1324, 2))
	v := &keyedView{t: t, of: map[*tile]keyedTile{}}
	rows, box := NewKeyedListBox(KeyedBy(tileID), func(r keyedTile) *ListBoxRow { return NewListBoxRow(v.tile(r)) })
	box.SetSelectionMode(SelectionMultiple)
	v.root = box
	v.resize(tileW, 30*tileH)
	next := 0
	for step := range 300 {
		was, before := rows.All(), map[int]Widget{}
		for i, row := range was {
			before[row.id] = box.RowAt(i)
		}
		if len(was) > 0 {
			box.SelectRows(r.IntN(len(was)), r.IntN(len(was)))
		}
		chosen := map[int]bool{}
		for _, i := range box.Selection() {
			chosen[was[i].id] = true
		}
		now := slices.DeleteFunc(slices.Clone(was), func(keyedTile) bool { return r.IntN(6) == 0 })
		for range r.IntN(3) {
			now = slices.Insert(now, r.IntN(len(now)+1), keyedTile{id: next, tall: tileH/2 + r.IntN(tileH)})
			next++
		}
		if n := len(now); n > 1 {
			a, b := r.IntN(n), r.IntN(n)
			now[a], now[b] = now[b], now[a]
			now[r.IntN(n)].count = r.IntN(3)
		}
		v.made = nil
		rows.Become(slices.Clone(now))
		v.frame()
		v.checkPixels(fmt.Sprintf("step %d", step))
		y := 0
		for i, row := range now {
			w := box.RowAt(i)
			if !slices.Contains(v.made, row.id) && Widget(w) != before[row.id] {
				t.Fatalf("step %d: row %d is another one", step, row.id)
			}
			if at := w.Bounds(); v.of[w.child.(*tile)] != row || at.Y != y {
				t.Fatalf("step %d: row %d at %v, want %v at %d", step, i, at, row, y)
			}
			y += w.Bounds().H
			if box.isSelected(i) != chosen[row.id] {
				t.Fatalf("step %d: row %d is selected: %t", step, i, box.isSelected(i))
			}
		}
		v.made = nil
		damaged := DamageGeneration()
		rows.Become(slices.Clone(now))
		if owes := v.frame(); DamageGeneration() != damaged || len(owes) > 0 || len(v.made) > 0 {
			t.Fatalf("step %d: the same rows repaint %v and make %v", step, owes, v.made)
		}
	}
	rows.Reset(tilesOf(next))
	if box.Len() != 1 || box.Selected() >= 0 {
		t.Errorf("%d rows with %d selected after a reset", box.Len(), box.Selected())
	}
}
