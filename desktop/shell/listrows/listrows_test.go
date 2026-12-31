package listrows

import (
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
)

type row struct{ id, count int }

func keysOf(rows []row) []int {
	out := make([]int, len(rows))
	for i, r := range rows {
		out[i] = r.id
	}
	return out
}

const (
	rowH  = 20
	viewW = 100
	viewH = 10 * rowH
)

// shown is a list in a window, which counts the rows it makes.
type shown struct {
	t    *testing.T
	rows *Rows[string, row, int]
	list *widget.List
	made []int
	ids  map[widget.Widget]int
}

func newShown(t *testing.T, mode widget.SelectionMode) *shown {
	t.Helper()
	s := &shown{t: t, ids: map[widget.Widget]int{}}
	s.rows, s.list = New[string](keysOf, func(r row) widget.Widget {
		w := widget.NewSpacer(1, rowH)
		s.made, s.ids[w] = append(s.made, r.id), r.id
		return w
	})
	s.list.SetVariedHeights(true)
	s.list.SetSelectionMode(mode)
	return s
}

// lay is a frame: it lays the list out and reports whether anything is drawn.
func (s *shown) lay() bool {
	widget.ArrangeOwn(s.list, render.Rect{W: viewW, H: viewH})
	_, drawn := widget.CollectDamage(s.list)
	return drawn
}

func (s *shown) answers(q Query[string], ids ...int) (another bool) {
	now := make([]row, len(ids))
	for i, id := range ids {
		now[i].id = id
	}
	another = s.rows.Answer(q, now)
	s.lay()
	return another
}

// widgets are those the list has, by the rows they show.
func (s *shown) widgets() map[int]widget.Widget {
	out := map[int]widget.Widget{}
	s.list.EachRow(func(w widget.Widget) { out[s.ids[w]] = w })
	return out
}

func (s *shown) offset() int { return s.list.AxisRange(widget.Column).Offset }

func upTo(n int) []int {
	out := make([]int, n)
	for i := range out {
		out[i] = i + 1
	}
	return out
}

func TestTheSameAnswerCostsNothing(t *testing.T) {
	s := newShown(t, widget.SelectionBrowse)
	s.answers(Query[string]{Words: "a"}, upTo(30)...)
	s.list.Select(20)
	s.lay()
	s.made = nil
	at, generation := s.offset(), widget.DamageGeneration()
	now := slices.Clone(s.rows.All())
	s.rows.Answer(Query[string]{Words: "ab"}, now)
	if widget.DamageGeneration() != generation || s.lay() || len(s.made) > 0 {
		t.Errorf("the same rows are drawn again, and %v made", s.made)
	}
	if s.offset() != at || s.list.Selected() != 20 {
		t.Errorf("the list went from %d to %d, with %d selected", at, s.offset(), s.list.Selected())
	}
}

func TestAnAnswerMakesOnlyTheRowsThatJoin(t *testing.T) {
	for _, tc := range []struct {
		name     string
		was, now []int
		made     []int
	}{
		{"some leave", []int{1, 2, 3, 4, 5}, []int{2, 5}, nil},
		{"some join", []int{2, 5}, []int{1, 2, 3, 4, 5}, []int{1, 3, 4}},
		{"both", []int{1, 2, 3}, []int{2, 4, 3}, []int{4}},
		{"none stay", []int{1, 2}, []int{3}, []int{3}},
		{"none are left", []int{1, 2}, nil, nil},
		{"the last comes first", []int{1, 2, 3, 4}, []int{4, 1, 2, 3}, []int{4}},
		{"the first goes last", []int{1, 2, 3, 4}, []int{2, 3, 4, 1}, []int{1}},
		{"one moves and one joins", []int{1, 2, 3, 4}, []int{1, 5, 4, 2, 3}, []int{4, 5}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newShown(t, widget.SelectionBrowse)
			s.answers(Query[string]{Words: "a"}, tc.was...)
			before := s.widgets()
			s.made = nil
			s.answers(Query[string]{Words: "ab"}, tc.now...)
			slices.Sort(s.made)
			if !slices.Equal(s.made, tc.made) {
				t.Errorf("rows %v are made, want %v", s.made, tc.made)
			}
			after := s.widgets()
			if len(after) != len(tc.now) {
				t.Errorf("the list has %d widgets for %v", len(after), tc.now)
			}
			for id, w := range after {
				if !slices.Contains(tc.made, id) && before[id] != w {
					t.Errorf("row %d has another widget", id)
				}
			}
			for i, w := range s.list.Children() {
				if got := s.ids[w.(interface{ Children() []widget.Widget }).Children()[0]]; got != tc.now[i] {
					t.Errorf("row %d shows %d, want %d", i, got, tc.now[i])
				}
			}
		})
	}
}

func TestOnlyARowThatChangedIsMadeAgain(t *testing.T) {
	s := newShown(t, widget.SelectionBrowse)
	q := Query[string]{Place: "a"}
	s.answers(q, 1, 2, 3)
	s.made = nil
	s.rows.Answer(q, []row{{id: 1}, {id: 2, count: 1}, {id: 3}})
	s.lay()
	if !slices.Equal(s.made, []int{2}) {
		t.Errorf("rows %v are made", s.made)
	}
}

func TestWhereAnAnswerLeavesTheList(t *testing.T) {
	const at = 15
	for _, tc := range []struct {
		name     string
		was, now Query[string]
		another  bool
		selected bool
		inView   func(offset int) bool
	}{
		{"another place", Query[string]{Place: "a"}, Query[string]{Place: "b"}, true, false, func(y int) bool { return y == 0 }},
		{"another place than one searched in", Query[string]{Place: "a", Words: "x"}, Query[string]{Place: "b"}, true, false, func(y int) bool { return y == 0 }},
		{"a search begins", Query[string]{Place: "a"}, Query[string]{Place: "a", Words: "x"}, false, true, func(y int) bool { return y == 0 }},
		{"a search goes on", Query[string]{Place: "a", Words: "x"}, Query[string]{Place: "a", Words: "xy"}, false, true, func(y int) bool { return y == 10*rowH }},
		{"a search ends", Query[string]{Place: "a", Words: "x"}, Query[string]{Place: "a"}, false, true, func(y int) bool { return y <= at*rowH && y+viewH >= (at+1)*rowH }},
		{"the same again", Query[string]{Place: "a"}, Query[string]{Place: "a"}, false, true, func(y int) bool { return y == 10*rowH }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newShown(t, widget.SelectionBrowse)
			s.answers(tc.was, upTo(40)...)
			s.list.Select(at)
			s.list.SetAxisOffset(widget.Column, 10*rowH)
			s.lay()
			if got := s.answers(tc.now, upTo(40)...); got != tc.another {
				t.Errorf("it is another place: %t", got)
			}
			if _, any := s.rows.Selected(); any != tc.selected {
				t.Errorf("a row is selected: %t", any)
			}
			if !tc.inView(s.offset()) {
				t.Errorf("the list is at %d", s.offset())
			}
		})
	}
}

// A search ends with the row chosen in it in view, wherever that is in the place.
func TestARowChosenInASearchIsInViewAfterIt(t *testing.T) {
	s := newShown(t, widget.SelectionBrowse)
	s.answers(Query[string]{Words: "x"}, 35)
	s.list.Select(0)
	s.answers(Query[string]{}, upTo(40)...)
	if r, _ := s.rows.Selected(); r.id != 35 || s.offset() < 35*rowH-viewH {
		t.Errorf("row %d is selected and the list at %d", r.id, s.offset())
	}
}

func TestTheListReadsOnNearItsEnd(t *testing.T) {
	s := newShown(t, widget.SelectionBrowse)
	asked := 0
	s.rows.ReadOn(5, func() { asked++ })
	s.answers(Query[string]{}, upTo(60)...)
	if asked > 0 {
		t.Fatal("it reads on from the top of a long list")
	}
	s.list.SetAxisOffset(widget.Column, 60*rowH)
	s.lay()
	if asked == 0 {
		t.Fatal("it does not read on at the end")
	}
	asked = 0
	s.answers(Query[string]{}, upTo(60)...)
	if asked == 0 {
		t.Error("rows it has already keep it from reading on after an answer")
	}
	s.list.SetAxisOffset(widget.Column, 45*rowH)
	s.lay()
	asked = 0
	s.list.SetAxisOffset(widget.Column, 48*rowH)
	s.lay()
	if asked == 0 {
		t.Error("rows it has already keep it from reading on as it comes back to them")
	}
	asked = 0
	s.answers(Query[string]{}, upTo(200)...)
	if asked > 0 {
		t.Error("it reads on where there is enough")
	}
}

func TestRowsThatStayKeepTheSelection(t *testing.T) {
	for name, mode := range map[string]widget.SelectionMode{"one": widget.SelectionBrowse, "several": widget.SelectionMultiple} {
		t.Run(name, func(t *testing.T) {
			r := rand.New(rand.NewPCG(3, 4))
			version := func() []row {
				var out []row
				for id := range 40 {
					if r.IntN(3) > 0 {
						out = append(out, row{id: id + 1, count: r.IntN(3)})
					}
				}
				for range r.IntN(4) {
					a, b := r.IntN(len(out)), r.IntN(len(out))
					out[a], out[b] = out[b], out[a]
				}
				return out
			}
			s := newShown(t, mode)
			chosen := func() []int {
				var out []int
				for _, i := range s.list.Selection() {
					out = append(out, s.rows.All()[i].id)
				}
				slices.Sort(out)
				return out
			}
			s.rows.Answer(Query[string]{}, version())
			for range 300 {
				s.lay()
				s.list.Select(r.IntN(len(s.rows.All())))
				s.list.SelectRows(r.IntN(len(s.rows.All())), r.IntN(len(s.rows.All())))
				was, now := chosen(), version()
				s.rows.Answer(Query[string]{}, slices.Clone(now))
				if !slices.Equal(s.rows.All(), now) || (model[string, row, int]{rows: s.rows}).Len() != len(now) {
					t.Fatalf("the list holds %v, want %v", s.rows.All(), now)
				}
				want := slices.DeleteFunc(was, func(id int) bool { return !slices.Contains(keysOf(now), id) })
				if got := chosen(); !slices.Equal(got, want) {
					t.Fatalf("%v are selected, want %v", got, want)
				}
			}
		})
	}
}

func TestThereIsNoRowBeforeTheFirst(t *testing.T) {
	s := newShown(t, widget.SelectionBrowse)
	s.answers(Query[string]{}, 1)
	if _, there := s.rows.At(-1); there {
		t.Error("there is a row before the first")
	}
}
