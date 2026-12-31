package settings

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/settingspage"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

const listedPagesBudget = 256 << 10

func TestASettingLaunchOpensItsPageFocusedAndHighlighted(t *testing.T) {
	k := testKit(t, "")
	f := &fakeAfter{}
	w := newWindow(k, k.store.svc.Config(), f.after)
	var focused widget.Widget
	w.focus = func(x widget.Widget) { focused = x }
	w.open(launch{setting: "bar.location"})
	w.root.Arrange(render.Rect{W: windowWidth, H: windowHeight})
	if w.pageID != "bar" {
		t.Fatalf("page %q, want bar", w.pageID)
	}
	i := slices.IndexFunc(w.page.rows, func(r *fieldRow) bool { return r.path == "bar.location" })
	if i < 0 {
		t.Fatal("no bar.location row")
	}
	row := w.page.rows[i]
	if want := widget.FirstFocusable(row.ctl.widget()); focused == nil || focused != want {
		t.Fatalf("focused %T, want the row's control %T", focused, want)
	}
	if !widget.HasClass(treetest.WithClass(row.widget(), "title")[0], css.Accent) {
		t.Fatal("the revealed row is not highlighted")
	}
	f.run()
	if widget.HasClass(treetest.WithClass(row.widget(), "title")[0], css.Accent) {
		t.Fatal("the highlight stayed")
	}
	w.open(launch{setting: "no.such.setting"})
	if w.pageID != "bar" {
		t.Fatalf("an unknown setting moved the window to %q", w.pageID)
	}
	w.open(launch{page: "theme"})
	if w.pageID != "theme" {
		t.Fatalf("a page launch went to %q", w.pageID)
	}
}

func TestASettingLinkToTheShownPageKeepsItsControlFocusedThroughTheNextLayout(t *testing.T) {
	k := testKit(t, "")
	w := newWindow(k, k.store.svc.Config(), (&fakeAfter{}).after)
	var focused widget.Widget
	w.focus = func(x widget.Widget) { focused = x }
	arrange := func() { w.root.Arrange(render.Rect{W: windowWidth, H: windowHeight}) }
	w.open(launch{setting: "bar.location"})
	arrange()
	row := w.page.rows[slices.IndexFunc(w.page.rows, func(r *fieldRow) bool { return r.path == "bar.location" })]
	control := widget.FirstFocusable(row.ctl.widget())
	for _, l := range []launch{{setting: "bar.location"}, {page: "bar"}, {setting: "bar.location"}} {
		focused = nil
		w.open(l)
		arrange()
		want := widget.Widget(w.page)
		if l.setting != "" {
			want = control
		}
		if focused != want {
			t.Fatalf("after %+v on the laid-out page and a layout: focused %T, want %T", l, focused, want)
		}
	}
}

func TestAWMSettingResolvesWithAndWithoutItsPrefix(t *testing.T) {
	index := []settingEntry{
		{page: "animations", path: "animations.enabled"},
		{page: "wm-motion", path: "wm:animations.enabled"},
		{page: "wm-pointer", path: "wm:input.touchpad.natural_scroll"},
	}
	for path, page := range map[string]string{
		"animations.enabled":               "animations",
		"wm:animations.enabled":            "wm-motion",
		"input.touchpad.natural_scroll":    "wm-pointer",
		"wm:input.touchpad.natural_scroll": "wm-pointer",
	} {
		if hit, ok := findSetting(index, path); !ok || hit.page != page {
			t.Errorf("%s: %+v %v, want page %s", path, hit, ok, page)
		}
	}
	for _, path := range []string{"", "wm:", "wm:wm:input.touchpad.natural_scroll", "does.not.exist"} {
		if hit, ok := findSetting(index, path); ok {
			t.Errorf("%q found %+v", path, hit)
		}
	}
}

func TestCheckSettingNamesTheUnknownPathAndAWrongPage(t *testing.T) {
	if err := checkSetting(bothParts, "", "bar.location"); err != nil {
		t.Fatal(err)
	}
	if err := checkSetting(bothParts, "bar", "bar.location"); err != nil {
		t.Fatal(err)
	}
	if err := checkSetting(bothParts, "", "does.not.exist"); err == nil || !strings.Contains(err.Error(), `"does.not.exist"`) {
		t.Fatalf("%v", err)
	}
	if err := checkSetting(bothParts, "theme", "bar.location"); err == nil || !strings.Contains(err.Error(), `"bar"`) {
		t.Fatalf("%v", err)
	}
}

func TestTheListedPagesCarryEveryRowOnceWithinBudget(t *testing.T) {
	sections := layout(config.Defaults(), bothParts)
	index := settingIndex(sections)
	pages := pages(config.Defaults(), bothParts)
	listed := map[string]string{}
	for _, p := range pages {
		for _, s := range p.Settings {
			listed[s.Path] = p.ID
			if s.Title == "" || len(s.Keywords) == 0 {
				t.Errorf("%s: %+v", s.Path, s)
			}
		}
	}
	for _, sec := range sections {
		for _, p := range sec.pages {
			for _, s := range p.sections {
				for _, r := range s.flatRows() {
					path := settingPath(p, r)
					on, ok := listed[path]
					if !ok {
						t.Errorf("row %s of %s is not listed", path, p.id)
						continue
					}
					if hit, _ := findSetting(index, path); hit.page != on {
						t.Errorf("%s is listed on %s but opens %s", path, on, hit.page)
					}
				}
			}
		}
	}
	data, err := settingspage.Encode(pages)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) > listedPagesBudget {
		t.Fatalf("the page list is %d bytes, over its %d byte budget", len(data), listedPagesBudget)
	}
	t.Logf("the page list is %d bytes of %d", len(data), listedPagesBudget)
}

func TestSearchFindsARowByItsKeywords(t *testing.T) {
	index := []settingEntry{
		{page: "a", label: "Natural scroll", keywords: []string{"reverse scrolling"}, order: 0},
		{page: "b", label: "Width", order: 1},
	}
	if got := newSettingSearch(index).find("reverse"); len(got) != 1 || got[0].page != "a" {
		t.Fatalf("%+v", got)
	}
}

func TestASettingBelowTheFoldIsScrolledIntoView(t *testing.T) {
	k := testKit(t, "")
	w := newWindow(k, k.store.svc.Config(), func(_ time.Duration, fn func()) { fn() })
	w.stack.SetTransition(widget.StackNone, 0)
	w.openPage("bar")
	const width, height = 900, 600
	w.root.Arrange(render.Rect{W: width, H: height})
	var last *fieldRow
	for i := len(w.page.rows) - 1; i >= 0 && last == nil; i-- {
		if b := w.page.rows[i].root.Bounds(); !b.Empty() && b.H <= height {
			last = w.page.rows[i]
		}
	}
	if last.root.Bounds().Y+last.root.Bounds().H <= height {
		t.Fatalf("the last row at %+v is not below the fold", last.root.Bounds())
	}
	w.open(launch{setting: last.path})
	w.root.Arrange(render.Rect{W: width, H: height})
	if b, view := last.root.Bounds(), w.page.Bounds(); b.Y < view.Y || b.Y+b.H > view.Y+view.H {
		t.Fatalf("the revealed row at %+v is outside the page's view %+v", b, view)
	}
}

func TestALaunchShowsItsPageInTheSidebar(t *testing.T) {
	k := testKit(t, "")
	w := newWindow(k, k.store.svc.Config(), (&fakeAfter{}).after)
	arrange := func() {
		for range 2 {
			w.root.Arrange(render.Rect{W: windowWidth, H: windowHeight})
		}
	}
	arrange()
	for _, page := range []string{agentsPageID, overviewID} {
		w.open(launch{page: page})
		arrange()
		var marked []render.Rect
		for _, b := range treetest.All[*widget.Button](w.sidebar) {
			if b.HasState(widget.StateChecked) && widget.HasClass(b, "item") {
				marked = append(marked, b.Bounds())
			}
		}
		if len(marked) != 1 || marked[0].Empty() || marked[0].Y < 0 || marked[0].Y+marked[0].H > windowHeight {
			t.Errorf("%s: the sidebar marks %+v", page, marked)
		}
	}
}

func TestTheNewestLaunchBeforeTheWindowShowsIsTheOneItOpens(t *testing.T) {
	k := testKit(t, "")
	w := newWindow(k, k.store.svc.Config(), (&fakeAfter{}).after)
	var focused widget.Widget
	w.focus = func(x widget.Widget) { focused = x }
	w.request(launch{page: "theme"})
	w.request(launch{setting: "bar.location"})
	w.request(launch{})
	if w.pageID != "bar" || focused != nil {
		t.Fatalf("before the window shows: page %q, focused %T", w.pageID, focused)
	}
	w.presentedFirst()
	w.root.Arrange(render.Rect{W: windowWidth, H: windowHeight})
	if w.pageID != "bar" || focused == nil {
		t.Fatalf("once shown: page %q, focused %T", w.pageID, focused)
	}
	w.request(launch{page: "theme"})
	w.presentedFirst()
	if w.pageID != "theme" {
		t.Fatalf("a launch after the window showed went to %q, or a second presentation moved it", w.pageID)
	}
}

func TestASettingOnAnotherPageBelowTheFoldIsScrolledIntoView(t *testing.T) {
	k := testKit(t, "")
	w := newWindow(k, k.store.svc.Config(), func(_ time.Duration, fn func()) { fn() })
	w.stack.SetTransition(widget.StackNone, 0)
	w.openPage("theme")
	const width, height = 900, 600
	w.root.Arrange(render.Rect{W: width, H: height})
	const below = "bar.dropdown-opacity"
	w.open(launch{setting: below})
	for range 3 {
		w.root.Arrange(render.Rect{W: width, H: height})
	}
	last := w.page.rows[slices.IndexFunc(w.page.rows, func(r *fieldRow) bool { return r.path == below })]
	if b, view := last.root.Bounds(), w.page.Bounds(); b.Y < view.Y || b.Y+b.H > view.Y+view.H {
		t.Fatalf("the revealed row at %+v is outside the page's view %+v", b, view)
	}
}

func TestANestedSettingIsListedAndOpensItsPage(t *testing.T) {
	for _, path := range []string{"wallpaper.cycling-mode", "wallpaper.cycling-interval-minutes", "wallpaper.cycling-same-image"} {
		if err := checkSetting(bothParts, "wallpaper", path); err != nil {
			t.Errorf("%s: %v", path, err)
		}
		index := settingIndex(layout(config.Defaults(), bothParts))
		hit, _ := findSetting(index, path)
		if hits := newSettingSearch(index).find(hit.label); hit.label == "" || !slices.ContainsFunc(hits, func(e settingEntry) bool { return e.path == path }) {
			t.Errorf("searching %q does not find %s", hit.label, path)
		}
	}
	if err := checkSetting(bothParts, "wallpaper", "wallpaper.cycling-nothing"); err == nil {
		t.Error("an unknown nested path was accepted")
	}
}

func TestANestedSettingLaunchFocusesItOnceItsGroupShows(t *testing.T) {
	for _, c := range []struct {
		config string
		want   string
	}{
		{"wallpaper:\n  cycling-directory: /walls\n", "wallpaper.cycling-mode"},
		{"", "wallpaper.cycling-directory"},
	} {
		k := testKit(t, c.config)
		w := newWindow(k, k.store.svc.Config(), (&fakeAfter{}).after)
		var focused widget.Widget
		w.focus = func(x widget.Widget) { focused = x }
		w.open(launch{setting: "wallpaper.cycling-mode"})
		w.root.Arrange(render.Rect{W: windowWidth, H: windowHeight})
		if w.pageID != "wallpaper" {
			t.Fatalf("page %q, want wallpaper", w.pageID)
		}
		i := slices.IndexFunc(w.page.targets, func(r *fieldRow) bool { return r != nil && r.path == "wallpaper.cycling-mode" })
		if i < 0 {
			t.Fatal("no nested cycling-mode row among the page's targets")
		}
		row := w.page.shown(w.page.targets[i])
		if row.path != c.want || row.action {
			t.Fatalf("%q: revealed %s (action %v), want %s", c.config, row.path, row.action, c.want)
		}
		if want := widget.FirstFocusable(row.ctl.widget()); focused == nil || focused != want {
			t.Fatalf("%q: focused %T, want %T", c.config, focused, want)
		}
	}
}

func TestASettingInAnAdvancedSectionOpensItAndIsScrolledIntoView(t *testing.T) {
	k := testKit(t, "")
	w := newWindow(k, k.store.svc.Config(), func(_ time.Duration, fn func()) { fn() })
	w.stack.SetTransition(widget.StackNone, 0)
	w.openPage("bar")
	const width, height = 900, 600
	w.root.Arrange(render.Rect{W: width, H: height})
	if len(w.page.advanced) == 0 || w.page.advanced[0].group.Visible() {
		t.Fatal("the bar page has no advanced section collapsed")
	}
	w.open(launch{setting: "bar.button-group-opacity"})
	w.root.Arrange(render.Rect{W: width, H: height})
	i := slices.IndexFunc(w.page.rows, func(r *fieldRow) bool { return r.path == "bar.button-group-opacity" })
	row := w.page.rows[i]
	if b, view := row.root.Bounds(), w.page.Bounds(); b.Empty() || b.Y < view.Y || b.Y+b.H > view.Y+view.H {
		t.Fatalf("the revealed row at %+v is not shown in the page's view %+v", b, view)
	}
	if d := foldedAt(w.page, i); d != nil && !d.group.Visible() {
		t.Error("the row's advanced section stayed collapsed")
	}
	d := w.page.advanced[0]
	was := d.group.Visible()
	d.button.OnClick()
	if d.group.Visible() == was || d.isOpen() != d.group.Visible() || d.chevron.HasState(widget.StateChecked) != d.group.Visible() {
		t.Error("the header's chevron does not follow the section")
	}
}
