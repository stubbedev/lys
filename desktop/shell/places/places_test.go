package places

import (
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/testhome"
	"github.com/stubbedev/lys/ui/widget"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestPlacesTellWhichIsChosenByHandAlone(t *testing.T) {
	var shown, dropped []string
	s := New(Config[string]{
		Font: treetest.Font(t), Scale: 1, Name: "Places",
		Show: func(k string) { shown = append(shown, k) }, Activate: func() {},
		Menu: func(widget.Widget) []widget.MenuItem { return nil },
		Takes: func(k string, mimes []string) string {
			if k == "work" {
				return mimes[0]
			}
			return ""
		},
		Drop: func(k, _ string, data []byte) { dropped = append(dropped, k+string(data)) },
	})
	rows := []Row[string]{
		{Key: "all", Icon: symbolic.User, Title: "All"},
		{Key: "work", Icon: symbolic.Tag, Title: "Work", Heading: "Groups", Count: "2", Said: "two people"},
		{Key: "home", Icon: symbolic.Tag, Title: "Home", Heading: "Groups"},
	}
	if !s.Become(rows) || s.Become(slices.Clone(rows)) {
		t.Error("only other rows are others")
	}
	if !s.Mark("home") || s.Mark("gone") || len(shown) != 0 {
		t.Errorf("marking shows %q", shown)
	}
	at, _ := s.Index("work")
	s.List.Select(at)
	if !slices.Equal(shown, []string{"work"}) {
		t.Errorf("shown are %q", shown)
	}
	if _, chosen := s.Chosen(); !chosen {
		t.Error("none is chosen")
	}
	headings := 0
	for _, text := range treetest.Labels(s.Root) {
		if text == "Groups" {
			headings++
		}
	}
	if headings != 1 {
		t.Errorf("%d headings over two rows of one", headings)
	}
	for i, d := range treetest.All[*placeDrop[string]](s.Root) {
		takes := d.DragEnter([]string{mediatype.Text}, widget.Point{}) != ""
		if takes != (rows[i].Key == "work") || takes != d.HasClass(dropping) {
			t.Errorf("%s takes a drop: %t", rows[i].Title, takes)
		}
		if takes {
			d.Drop(mediatype.Text, []byte("!"), widget.Point{})
		}
		if d.HasClass(dropping) {
			t.Errorf("%s is left marked", rows[i].Title)
		}
	}
	if !slices.Equal(dropped, []string{"work!"}) {
		t.Errorf("dropped are %q", dropped)
	}
}

func TestAPlaceThatSaysSomethingElseLeavesTheOthersBe(t *testing.T) {
	heads := 0
	s := New(Config[string]{
		Font: treetest.Font(t), Scale: 1, Name: "Places",
		Show: func(k string) { t.Errorf("%s is shown", k) }, Activate: func() {},
		Head: func(first string, line *widget.Box) widget.Widget {
			heads++
			if first != "work" {
				t.Errorf("a heading over %q", first)
			}
			return widget.NewBox(widget.Column, 0, 0).Append(line, false)
		},
		Menu:  func(widget.Widget) []widget.MenuItem { return nil },
		Takes: func(string, []string) string { return "" },
	})
	rows := []Row[string]{{Key: "all", Title: "All"}, {Key: "work", Title: "Work", Heading: "Groups"}, {Key: "home", Title: "Home", Heading: "Groups"}}
	s.Become(rows)
	s.Mark("work")
	was := []widget.Widget{s.List.RowAt(0), s.List.RowAt(1), s.List.RowAt(2)}
	now := slices.Clone(rows)
	now[1].Count = "3"
	heads = 0
	if !s.Become(now) || heads != 1 {
		t.Errorf("a new count makes %d headings, want one", heads)
	}
	for i, same := range []bool{true, false, true} {
		if (was[i] == widget.Widget(s.List.RowAt(i))) != same {
			t.Errorf("the row of %s stays: %t, want %t", rows[i].Title, !same, same)
		}
	}
	if at := s.List.Selected(); at != 1 {
		t.Errorf("row %d is chosen after it, want that of work", at)
	}
}

func TestPlacesKeepTheirRowsWhereverTheyGo(t *testing.T) {
	a, b, c, d := Row[string]{Key: "a", Title: "A"}, Row[string]{Key: "b", Title: "B"}, Row[string]{Key: "c", Title: "C"}, Row[string]{Key: "d", Title: "D"}
	said := b
	said.Count = "1"
	for name, tt := range map[string]struct {
		now  []Row[string]
		kept string
		left bool
	}{
		"one joins":                  {now: []Row[string]{d, a, b, c}, kept: "abc"},
		"one leaves":                 {now: []Row[string]{b, c}, kept: "bc"},
		"one moves":                  {now: []Row[string]{c, a, b}, kept: "abc"},
		"one joins, one says more":   {now: []Row[string]{a, said, c, d}, kept: "ac"},
		"the one that is shown goes": {now: []Row[string]{a, c}, kept: "ac", left: true},
	} {
		t.Run(name, func(t *testing.T) {
			s := New(Config[string]{
				Font: treetest.Font(t), Scale: 1, Name: "Places",
				Show: func(k string) { t.Errorf("%s is shown", k) }, Activate: func() {},
				Menu:  func(widget.Widget) []widget.MenuItem { return nil },
				Takes: func(string, []string) string { return "" },
			})
			s.Become([]Row[string]{a, b, c})
			s.Mark("b")
			was := map[string]*widget.ListBoxRow{}
			for i, r := range s.Rows() {
				was[r.Key] = s.List.RowAt(i)
			}
			s.Become(tt.now)
			var kept []string
			for _, r := range []Row[string]{a, b, c} {
				if at, there := s.Index(r.Key); there && s.List.RowAt(at) == was[r.Key] {
					kept = append(kept, r.Key)
				}
			}
			if got := strings.Join(kept, ""); got != tt.kept {
				t.Errorf("the rows of %q are kept, want those of %q", got, tt.kept)
			}
			at, there := s.Index("b")
			if _, chosen := s.Chosen(); chosen == tt.left || there && s.List.Selected() != at {
				t.Errorf("row %d is chosen, want that of b at %d", s.List.Selected(), at)
			}
		})
	}
}

func TestAPlaceIsWrittenAnewInItsRow(t *testing.T) {
	edited := ""
	s := New(Config[string]{
		Font: treetest.Font(t), Scale: 1, Name: "Places",
		Show: func(k string) { t.Errorf("%s is shown", k) }, Activate: func() {},
		Edit: func(k string) widget.Widget {
			edited = k
			return widget.NewLabel(widget.TextFace{Font: treetest.Font(t), Px: 14}, "entry", 0)
		},
		Menu:  func(widget.Widget) []widget.MenuItem { return nil },
		Takes: func(string, []string) string { return "" },
	})
	s.List.SetSelectionMode(widget.SelectionSingle)
	rows := []Row[string]{{Key: "a", Title: "One", Count: "Works", Class: "works", Said: "at work"}, {Key: "b", Title: "Two"}}
	s.Become(rows)
	s.Mark("a")
	rows = slices.Clone(rows)
	rows[0].Edits = true
	s.Become(rows)
	if got := treetest.Labels(s.Root); edited != "a" || !slices.Equal(got, []string{"entry", "Two"}) {
		t.Errorf("%q is written, the rows are %q", edited, got)
	}
	s.Unmark()
	if _, chosen := s.Chosen(); chosen {
		t.Error("one is still chosen")
	}
}

func TestAPlaceAfterTheGroupsStandsApart(t *testing.T) {
	s := New(Config[string]{
		Font: treetest.Font(t), Scale: 1, Name: "Places", Show: func(string) {}, Activate: func() {},
		Menu:  func(widget.Widget) []widget.MenuItem { return nil },
		Takes: func(string, []string) string { return "" },
	})
	s.Become([]Row[string]{{Key: "all"}, {Key: "own"}, {Key: "work", Heading: "Groups"}, {Key: "home", Heading: "Groups"}, {Key: "gone"}, {Key: "last"}})
	for i, apart := range []bool{false, false, true, false, true, false} {
		if got := s.List.RowAt(i).Header() != nil; got != apart {
			t.Errorf("row %d stands apart: %t", i, got)
		}
	}
}

func TestASignSaysWhatGoesOn(t *testing.T) {
	s := New(Config[string]{
		Font: treetest.Font(t), Scale: 1, Name: "Places", Show: func(string) {}, Activate: func() {},
		Menu: func(widget.Widget) []widget.MenuItem { return nil }, Takes: func(string, []string) string { return "" },
	})
	s.Become([]Row[string]{{Key: "a", Title: "A"}, {Key: "b", Title: "B", Sign: SignBusy, Why: "Working"}, {Key: "c", Title: "C", Sign: SignNews, Why: "Waits"}})
	if n := len(treetest.All[*widget.ProgressRing](s.Root)); n != 1 {
		t.Errorf("%d rows are busy", n)
	}
	for i, want := range []string{"A", "B, Working", "C, Waits"} {
		row := treetest.All[*placeDrop[string]](s.Root)[i]
		if got := widget.Describe(row).Name; got != want {
			t.Errorf("row %d is called %q, want %q", i, got, want)
		}
	}
}

// menus is a host that notes the menus that open.
type menus struct {
	widget.SurfaceHost
	opened int
}

func (m *menus) OpenMenu(widget.Boundser, widget.TextFace, []widget.MenuItem, widget.MenuOptions) {
	m.opened++
}

// The menu of a row is about that row, whichever was chosen, and only the rows
// that have something to do offer it.
func TestARowOffersItsMenu(t *testing.T) {
	var shown []string
	asked := 0
	s := New(Config[string]{
		Font: treetest.Font(t), Scale: 1, Name: "Places", Show: func(k string) { shown = append(shown, k) }, Activate: func() {},
		Menu: func(widget.Widget) []widget.MenuItem { asked++; return nil }, MenuName: "More", Takes: func(string, []string) string { return "" },
	})
	s.Become([]Row[string]{{Key: "a", Title: "A", Count: "Mon"}, {Key: "b", Title: "B", Count: "Tue", Acts: true}})
	s.Mark("a")
	host := &menus{}
	widget.SetSurfaceHost(s.Root, host)
	widget.ArrangeOwn(s.Root, render.Rect{W: 200, H: 200})
	offered := treetest.WithClass(s.Root, "place-more")
	if len(offered) != 1 {
		t.Fatalf("%d rows offer a menu", len(offered))
	}
	treetest.Button(t, s.Root, "More").ClickAt(widget.Point{})
	if asked != 1 || host.opened != 1 || !slices.Equal(shown, []string{"b"}) {
		t.Errorf("the menu was asked for %d times, with %q chosen", asked, shown)
	}
}
