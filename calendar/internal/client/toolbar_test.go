package client

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/calendar/internal/client/locale"
	"github.com/stubbedev/lys/desktop/i18n/i18ntest"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
)

// The number of the week gives way first, then the names of the views, then the
// sidebar, and then the buttons, which the menu has. The title never does.
func TestTheTitleOfTheToolbarIsWholeAtEveryWidth(t *testing.T) {
	treetest.BundledIcons(t)
	for _, c := range []struct {
		name string
		lang string
		kind viewKind
		day  widget.Date
	}{
		{"a week", "en-US", weekView, october(21)},
		{"a week of two years", "en-US", weekView, widget.Date{Year: 2026, Month: time.December, Day: 30}},
		{"a day", "en-US", dayView, widget.Date{Year: 2026, Month: time.September, Day: 30}},
		{"todos", "en-US", todosView, october(21)},
		{"a day in Spanish", "es", dayView, widget.Date{Year: 2026, Month: time.September, Day: 30}},
		{"a week of two years in Portuguese", "pt", weekView, widget.Date{Year: 2026, Month: time.December, Day: 30}},
	} {
		t.Run(c.name, func(t *testing.T) {
			i18ntest.Speak(t, c.lang, i18ntest.Messages{T: &locale.T, Assets: locale.Assets()}, i18ntest.Messages{T: &shelllocale.Desktop, Assets: shelllocale.Assets()})
			hs := newHarnessWith(t, aWeek(t), setup{faces: treetest.ShippedFaces(t)}).start()
			hs.do(func() {
				hs.c.goTo(c.day)
				hs.c.views.open(c.kind)
			})
			var order []toolbarHas
			for width := 1700; width >= leastViewW; width -= 4 {
				got := hs.toolbarAt(t, width)
				if len(order) == 0 || order[len(order)-1] != got {
					order = append(order, got)
				}
			}
			if first := order[0]; !first.names || !first.sidebar || !first.buttons || first.week != (c.kind != todosView) {
				t.Errorf("with room for all it has %+v", first)
			}
			if last := order[len(order)-1]; last.names || last.sidebar || last.buttons || last.week {
				t.Errorf("in the least width it has %+v", last)
			}
			for i, has := range order {
				if has.sidebar && !has.buttons {
					t.Errorf("the buttons give way before the sidebar in step %d of %+v", i, order)
				}
			}
		})
	}
}

// toolbarHas is what is beside the title.
type toolbarHas struct{ week, names, sidebar, buttons bool }

// toolbarAt lays the window out at width, and holds its toolbar to have the
// title whole, and what is not in it in its menu.
func (hs *harness) toolbarAt(t *testing.T, width int) (has toolbarHas) {
	t.Helper()
	hs.run(func() {
		for range 2 {
			widget.ArrangeOwn(hs.c.Root(), render.Rect{W: width, H: windowHeight})
		}
		b := hs.c.bar
		if got, whole := b.text.Bounds().W, natural(b.text); got < whole {
			t.Errorf("at %d the title %q has %d of %d", width, b.text.Text(), got, whole)
		}
		if at, end := b.more.Bounds(), hs.c.root.Bounds(); at.X+at.W > end.X+end.W {
			t.Errorf("at %d the menu lies at %+v outside of the window", width, at)
		}
		has = toolbarHas{
			week: b.week.Visible() && b.week.Text() != "", names: b.kinds.Visible(),
			sidebar: hs.c.panes.showing() == wideLayout, buttons: b.kind.Visible() || b.kinds.Visible(),
		}
		menu := func(a action) bool {
			return slices.ContainsFunc(b.away, func(g []action) bool { return slices.ContainsFunc(g, func(m action) bool { return m.Name == a.Name }) })
		}
		has.buttons = has.buttons && b.search.Visible()
		if b.search.Visible() == menu(findAction) || b.add.Visible() == menu(newAction) || (b.kind.Visible() || b.kinds.Visible()) == menu(viewActions()[0]) {
			t.Errorf("at %d the menu has not just what the toolbar lacks: %+v", width, has)
		}
	})
	return has
}

func TestTheMenuOfANarrowToolbarHasItsButtons(t *testing.T) {
	treetest.BundledIcons(t)
	hs := newHarness(t, aWeek(t)).start()
	labels := func(width int) (out []string) {
		hs.toolbarAt(t, width)
		hs.run(func() {
			for _, item := range hs.c.bar.menu(hs.c.bar.more) {
				out = append(out, item.Label)
			}
		})
		return out
	}
	narrow, wide := labels(leastViewW), labels(windowWidth)
	for _, name := range []string{"Week", "Agenda", "Today"} {
		if !slices.ContainsFunc(narrow, func(l string) bool { return strings.Contains(l, name) }) {
			t.Errorf("the menu lacks %s: %q", name, narrow)
		}
		if slices.Contains(wide, name) {
			t.Errorf("the menu has %s, which the toolbar shows", name)
		}
	}
}

func TestTheNamesOfTheViewsStayFromMonthToMonth(t *testing.T) {
	treetest.BundledIcons(t)
	hs := newHarnessWith(t, aWeek(t), setup{faces: treetest.ShippedFaces(t)}).start()
	for width := 1100; width <= 1500; width += 20 {
		var named [2]bool
		for i, month := range []widget.Date{{Year: 2026, Month: 5, Day: 13}, {Year: 2026, Month: 9, Day: 16}} {
			hs.do(func() { hs.c.goTo(month) })
			hs.run(func() {
				widget.ArrangeOwn(hs.c.Root(), render.Rect{W: width, H: windowHeight})
				named[i] = hs.c.bar.kinds.Visible()
			})
		}
		if named[0] != named[1] {
			t.Errorf("at %d the names of the views are on show in May: %t, and in September: %t", width, named[0], named[1])
		}
	}
}
