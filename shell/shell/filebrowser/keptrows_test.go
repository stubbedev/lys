package filebrowser

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/ui/widget"
)

// shownRows are the widgets of the rows in view, by the name each shows.
func (hs *harness) shownRows() map[string]widget.Widget {
	out := map[string]widget.Widget{}
	hs.run(func() {
		view := hs.c.activeView()
		for _, r := range view.Children() {
			if i := view.IndexAt(center(r.(widget.Boundser))); i >= 0 {
				out[hs.c.s.entries[i].Name()] = r.(interface{ Children() []widget.Widget }).Children()[0]
			}
		}
	})
	return out
}

// remade are the names in view in both, sorted, whose rows were made again.
func remade(was, now map[string]widget.Widget) []string {
	var out []string
	for name, w := range now {
		if before, there := was[name]; there && before != w {
			out = append(out, name)
		}
	}
	slices.Sort(out)
	return out
}

// owed are the parts of the active view the next frame repaints.
func (hs *harness) owed(t *testing.T, d *treetest.Frames) []render.Rect {
	t.Helper()
	var out []render.Rect
	hs.run(func() {
		view := d.DeviceRect(hs.c.activeView().Bounds())
		for _, r := range d.Frame(t).Damage {
			if in := r.Intersect(view); !in.Empty() {
				out = append(out, in)
			}
		}
	})
	return out
}

// written writes data to name in the folder shown and waits until the
// session lists it at that size.
func (hs *harness) written(t *testing.T, name string, data []byte) {
	t.Helper()
	path := filepath.Join(hs.dir(), name)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	waittest.Until(t, func() bool {
		var listed bool
		hs.run(func() {
			listed = slices.ContainsFunc(hs.c.s.all, func(e Entry) bool { return e.Path == path && e.Size == int64(len(data)) })
		})
		return listed
	}, "the write to be listed")
	hs.flush()
}

// A write into the open folder costs the entry it changed, and one to a
// file that is not listed nothing: the scroll, the selection and a rename
// under way stay.
func TestAWriteIntoTheFolderCostsItsEntry(t *testing.T) {
	const selected, written = "holiday 012.txt", "holiday 014.txt"
	for _, grid := range []bool{false, true} {
		t.Run(viewIcon(!grid), func(t *testing.T) {
			hs, d := frameBrowser(t, treetest.DrawRaster, treetest.ReportSizes[1], grid)
			hs.pick(t, selected)
			hs.run(func() {
				view := hs.c.activeView()
				view.Lead(view.Selected())
				hs.c.Rename(filepath.Join(hs.c.s.dir, selected), func(string) {})
			})
			settleThumbs(t, hs, d)
			var at int
			hs.run(func() { at = hs.c.activeView().AxisRange(widget.Column).Offset })
			stands := func(after string) {
				t.Helper()
				hs.run(func() {
					if now := hs.c.activeView().AxisRange(widget.Column).Offset; now != at || at == 0 {
						t.Errorf("%s scrolled the view from %d to %d", after, at, now)
					}
					if filepath.Base(hs.c.Renaming()) != selected {
						t.Errorf("%s ended the rename", after)
					}
				})
				if got := hs.selectedNames(); !slices.Equal(got, []string{selected}) {
					t.Errorf("%s left %q selected", after, got)
				}
			}
			was := hs.shownRows()

			hs.written(t, ".holiday.part", []byte("half"))
			if owed := hs.owed(t, d); len(owed) > 0 {
				t.Errorf("a write to a hidden file repaints %v", owed)
			}
			stands("a write to a hidden file")

			row := d.DeviceRect(hs.viewRow(t, written).(widget.Boundser).Bounds())
			hs.written(t, written, []byte("more notes\n"))
			owed := hs.owed(t, d)
			if len(owed) == 0 {
				t.Error("a write to a file shown repaints nothing")
			}
			for _, r := range owed {
				if r.Intersect(row) != r {
					t.Errorf("a write repaints %v, want its row's %v alone", r, row)
				}
			}
			if got := remade(was, hs.shownRows()); !slices.Equal(got, []string{written}) {
				t.Errorf("a write made the rows of %q again", got)
			}
			stands("a write to a file shown")
			hs.run(func() { d.CheckWhole(t) })
		})
	}
}

// A search that lists the same leaves the view, and one that lists fewer
// keeps the rows of those.
func TestASearchKeepsTheRowsItLists(t *testing.T) {
	for _, grid := range []bool{false, true} {
		t.Run(viewIcon(!grid), func(t *testing.T) {
			hs, d := frameBrowser(t, treetest.DrawRaster, treetest.ReportSizes[1], grid)
			hs.pick(t, "holiday 001.png")
			hs.frames(t, d, 4)
			was := hs.shownRows()
			hs.do(func() { hs.c.setSearch("holiday") })
			if owed := hs.owed(t, d); len(owed) > 0 {
				t.Errorf("a search that lists the same repaints %v", owed)
			}
			hs.do(func() { hs.c.setSearch("holiday 00") })
			settleThumbs(t, hs, d)
			now := hs.shownRows()
			if got := remade(was, now); len(now) == 0 || len(got) > 0 {
				t.Errorf("a search that lists fewer shows %d rows and made those of %q again", len(now), got)
			}
			if got := hs.selectedNames(); !slices.Equal(got, []string{"holiday 001.png"}) {
				t.Errorf("a search that lists the one selected left %q selected", got)
			}
			hs.do(func() { hs.c.setSearch("holiday 1") })
			if got := hs.selectedNames(); len(got) > 0 {
				t.Errorf("a search without the one selected left %q selected", got)
			}
			hs.frames(t, d, 4)
			hs.run(func() { d.CheckWhole(t) })
		})
	}
}

// Typing on in a search of subfolders never empties the view: the rows
// that still match stay, the same widgets, until the walk has its own,
// and only a walk that ended says there is nothing.
func TestARecursiveSearchKeepsTheRowsThatStillMatch(t *testing.T) {
	hs, d := frameBrowser(t, treetest.DrawRaster, treetest.ReportSizes[1], false)
	walked := func() {
		t.Helper()
		waittest.Until(t, func() bool {
			var walking bool
			hs.run(func() { walking = hs.c.s.walking })
			return !walking
		}, "the walk to end")
		settleThumbs(t, hs, d)
	}
	search := func(query string) (text string, empty bool) {
		hs.run(func() {
			hs.c.setSearch(query)
			text, empty = hs.c.ui.empty.Text(), hs.c.ui.empty.Visible()
		})
		return text, empty
	}
	hs.run(func() { hs.c.toggleRecursive(true) })
	search("holiday 0")
	walked()
	was := hs.shownRows()
	if _, empty := search("holiday 00"); empty {
		t.Error("typing on emptied the view while matches were shown")
	}
	walked()
	now := hs.shownRows()
	if got := remade(was, now); len(now) == 0 || len(got) > 0 {
		t.Errorf("typing on shows %d rows and made those of %q again", len(now), got)
	}
	if text, empty := search("nothing-is-called-this"); !empty || text != shelllocale.T("file-chooser-loading") {
		t.Errorf("a walk under way with no match shows %q (shown %v), want %q", text, empty, shelllocale.T("file-chooser-loading"))
	}
	walked()
	hs.run(func() {
		if empty := hs.c.ui.empty; !empty.Visible() || empty.Text() != shelllocale.T("file-chooser-no-results") {
			t.Errorf("a walk that found nothing shows %q (shown %v), want %q", empty.Text(), empty.Visible(), shelllocale.T("file-chooser-no-results"))
		}
		d.CheckWhole(t)
	})
}

// Sorting by size counts the folders listed, where that order is the one
// there was.
func TestSortingBySizeCountsFoldersAlreadyInOrder(t *testing.T) {
	hs := newHarness(t, "")
	folder := filepath.Join(hs.root, "folders")
	for _, name := range []string{"a", "b"} {
		if err := os.MkdirAll(filepath.Join(folder, name), 0o750); err != nil {
			t.Fatal(err)
		}
	}
	hs.open(t, in(openFile, folder))
	hs.run(func() { hs.c.items = newItemSet() })
	hs.do(func() { hs.c.sortBy(SortSize) })
	hs.run(func() {
		if n := len(hs.c.items.found); n != 2 {
			t.Errorf("%d folders are counted, want both", n)
		}
	})
}

// Cutting files repaints theirs alone, and the view not showing holds
// nothing.
func TestCuttingAFileRepaintsItsRow(t *testing.T) {
	hs, d := frameBrowser(t, treetest.DrawRaster, treetest.ReportSizes[1], false)
	was := hs.shownRows()
	path := filepath.Join(hs.dir(), "holiday 001.txt")
	for _, cut := range [][]string{{path}, nil} {
		hs.do(func() { hs.c.SetCut(cut) })
		hs.frames(t, d, 1)
		now := hs.shownRows()
		if got := remade(was, now); !slices.Equal(got, []string{"holiday 001.txt"}) {
			t.Errorf("cutting %q made the rows of %q again", cut, got)
		}
		was = now
	}
	hs.do(func() { hs.c.SetCut([]string{path + ".elsewhere"}) })
	if owed := hs.owed(t, d); len(owed) > 0 {
		t.Errorf("cutting a file not listed repaints %v", owed)
	}
	hs.run(func() {
		if n := len(hs.c.ui.celled.All()); n > 0 {
			t.Errorf("the grid holds %d entries behind the list", n)
		}
	})
	hs.do(hs.c.toggleView)
	hs.run(func() {
		if list, grid := len(hs.c.ui.listed.All()), len(hs.c.ui.celled.All()); list > 0 || grid != 2*framePictures {
			t.Errorf("the grid shows %d entries and the list behind it %d", grid, list)
		}
	})
}

// The breadcrumbs stay while the folder does.
func TestTheCrumbsStayInTheirFolder(t *testing.T) {
	hs := newHarness(t, "")
	hs.open(t, openFile)
	crumbs := func() (out []widget.Widget) {
		hs.run(func() { out = slices.Clone(hs.c.ui.crumbs.Children()) })
		return out
	}
	was := crumbs()
	hs.do(func() { hs.c.setSearch("a") })
	if !slices.Equal(crumbs(), was) {
		t.Error("a search made the breadcrumbs again")
	}
	deeper := filepath.Join(hs.root, "pics")
	hs.do(func() { hs.c.goTo(deeper) })
	if now := crumbs(); len(now) != len(was)+2 {
		t.Errorf("a folder deeper leads there by %d widgets, was %d", len(now), len(was))
	}
}

// Locations read again keep the rows that read as they did, whose
// buttons do what the last reading says.
func TestLocationsKeepTheRowsThatStay(t *testing.T) {
	hs := newHarness(t, "")
	hs.open(t, openFile)
	computer, stick := Place{Label: "Computer", Path: "/"}, Place{Label: "USB stick", Path: "/run/stick"}
	var opened []string
	at := func(reading string, p Place) sidebarPlace {
		return sidebarPlace{Place: p, open: func() { opened = append(opened, reading+" "+p.Label) }}
	}
	hs.run(func() {
		l := hs.c.ui.locations
		l.become([]sidebarPlace{at("first", computer), at("first", stick), at("first", stick)})
		was := slices.Clone(l.Children())
		owed := widget.DamageGeneration()
		l.become([]sidebarPlace{at("second", computer), at("second", stick), at("second", stick)})
		if !slices.Equal(l.Children(), was) || widget.DamageGeneration() != owed {
			t.Error("the same locations made their rows again")
		}
		treetest.All[*widget.Button](was[1])[0].OnClick()
		if !slices.Equal(opened, []string{"second USB stick"}) {
			t.Errorf("a click opened %q, want what was read last", opened)
		}
		l.become([]sidebarPlace{at("third", stick)})
		if now := l.Children(); len(now) != 1 || now[0] != was[1] {
			t.Errorf("a location that stays has another row of %d", len(now))
		}
		treetest.All[*widget.Button](was[0])[0].OnClick()
		if len(opened) != 1 {
			t.Errorf("a location gone still opens: %q", opened)
		}
	})
}
