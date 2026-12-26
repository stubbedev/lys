package settings

import (
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/service/idle/idlepolicy"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
)

func idleTableOf(t *testing.T, k *kit) *idleTable {
	t.Helper()
	g, ok := partAt[*idleTable](fieldControl(k, k.store, idleTimesRow()).widget())
	if !ok {
		t.Fatal("the idle times are not a table")
	}
	return g
}

func (g *idleTable) cell(t *testing.T, stage idleStage, source idleSource) *idleCell {
	t.Helper()
	i := slices.IndexFunc(g.cells, func(c *idleCell) bool { return c.stage == stage && c.source == source })
	if i < 0 {
		t.Fatalf("the table has no %s cell %s", stage, source)
	}
	return g.cells[i]
}

func TestTheIdleTableHasACellPerStageAndSource(t *testing.T) {
	k := testKit(t, "")
	spec := idleTimesRow()
	paths := append([]string{spec.path}, spec.also...)
	if len(paths) != len(idleStages)*len(idleSources) {
		t.Fatalf("the table edits %v", paths)
	}
	g := idleTableOf(t, k)
	if len(g.cells) != len(paths) {
		t.Fatalf("%d cells for %d times", len(g.cells), len(paths))
	}
	labels := treetest.Labels(g.widget())
	for _, want := range []string{idleOnAC.name(), idleOnBattery.name(), idleDim.name(), idleSuspend.name()} {
		if !slices.Contains(labels, want) {
			t.Errorf("the table lacks %q: %q", want, labels)
		}
	}
	presets := make([]string, len(idleChoices))
	for i, c := range idleChoices {
		presets[i] = c.label()
	}
	if presets[len(presets)-1] != locale.T().Get("settings-duration-never") {
		t.Fatalf("the idle presets end in %q, not Never", presets[len(presets)-1])
	}
	for _, c := range g.cells {
		items := c.times.pick.Items()
		if !slices.Equal(items[:len(presets)], presets) || items[len(items)-1] != locale.T().Get("settings-duration-custom") {
			t.Errorf("%s %s offers %q, want the presets, Never and Custom…", c.stage, c.source, items)
		}
	}
}

func TestAnIdleDropdownWritesItsDuration(t *testing.T) {
	k := testKit(t, "")
	g := idleTableOf(t, k)
	lock := g.cell(t, idleLock, idleOnBattery).times
	pickChoice(lock.pick, len(idleChoices)-1)
	if v := k.store.value("idle.lock.battery"); v != "never" {
		t.Errorf("choosing Never on battery stored %v", v)
	}
	pickChoice(lock.pick, 0)
	if v := k.store.value("idle.lock.battery"); v != "1m" || lock.pick.Selected() != 0 {
		t.Errorf("choosing 1 minute on battery stored %v and shows %d", v, lock.pick.Selected())
	}
	pickChoice(g.cell(t, idleSuspend, idleOnAC).times.pick, 6)
	if v := k.store.value("idle.suspend.ac"); v != "1h" {
		t.Errorf("choosing 1 hour plugged in stored %v", v)
	}
	if v := k.store.value("idle.lock.ac"); v != "5m" {
		t.Errorf("another cell's dropdown changed the lock plugged in to %v", v)
	}
}

// A time no preset holds is listed in words before Custom… and shown;
// Custom… opens the minutes in a popover from the dropdown, each step
// written and shown in it, and the dropdown still shows the stored time
// rather than Custom…. Without a popover host Custom… opens nothing and
// writes nothing.
func TestAnIdleTimeOffThePresetsIsListedInWordsAndEditedInMinutes(t *testing.T) {
	k := testKit(t, "idle:\n  lock:\n    ac: 90s\n")
	d := idleTableOf(t, k).cell(t, idleLock, idleOnAC).times
	words := durationWords(90 * time.Second)
	if items := d.pick.Items(); d.pick.Selected() != len(idleChoices) || items[len(idleChoices)] != words {
		t.Fatalf("90s shows %d of %q, want %q after the presets", d.pick.Selected(), items, words)
	}
	pickChoice(d.pick, d.customIndex())
	if v := k.store.value("idle.lock.ac"); v != "1m30s" || d.pick.Selected() != len(idleChoices) {
		t.Errorf("Custom… without a popover host stored %v and shows %d", v, d.pick.Selected())
	}
	f := &fakePickers{}
	k.pickers = f
	pickChoice(d.pick, d.customIndex())
	if f.anchor != d.pick {
		t.Fatalf("Custom… opened its popover from %T, want the dropdown", f.anchor)
	}
	n, ok := partAt[*number](f.focus)
	if !ok || len(partsIn[*number](f.content)) != 1 {
		t.Fatalf("the popover takes the keys in %T, want its one number", f.focus)
	}
	if got := n.root.Value(); got != 1.5 || d.pick.Selected() != len(idleChoices) {
		t.Errorf("the popover opened at %v minutes, the dropdown showing %d", got, d.pick.Selected())
	}
	if lo, _ := n.root.Range(); lo <= 0 {
		t.Errorf("a custom time can be %v minutes, which is no idle time", lo)
	}
	n.root.OnValueChanged(7)
	if v := k.store.value("idle.lock.ac"); v != "7m" {
		t.Errorf("stepping to 7 minutes stored %v", v)
	}
	if got := d.pick.Items()[d.pick.Selected()]; got != durationWords(7*time.Minute) {
		t.Errorf("after 7 minutes the dropdown shows %q", got)
	}
	n.root.OnValueChanged(5)
	if got, items := d.pick.Selected(), d.pick.Items(); got != 2 || len(items) != len(idleChoices)+1 {
		t.Errorf("stepping onto 5 minutes shows %d of %q, want the preset and no time in words", got, items)
	}
}

func TestAnIdleTimeIsRefusedOutsideMinutes(t *testing.T) {
	k := testKit(t, "")
	s := idleMinutes(idleTimeSlot(k.store.place("idle.dim.ac")))
	if err := s.set(2 * idlepolicy.MaxTimeout.Minutes()); err == nil {
		t.Error("an idle time past the longest was taken")
	}
	if v := k.store.value("idle.dim.ac"); v != "4m" {
		t.Errorf("a refused idle time left %v", v)
	}
}

func TestAnIdleTimeFieldAnywhereIsAPresetDropdown(t *testing.T) {
	k := testKit(t, "")
	meta, ok := config.Field("idle.screen-off.battery")
	if !ok {
		t.Fatal("no idle.screen-off.battery field")
	}
	c, ok := semanticEditor(k, k.store.place("idle.screen-off.battery"), "idle.screen-off.battery", meta)
	if _, dropdown := partAt[*presetDropdown](c.widget()); !ok || !dropdown {
		t.Fatalf("an idle time is edited by %T", c)
	}
}

func TestTheIdleTableWarnsWhenALaterStageComesFirst(t *testing.T) {
	k := testKit(t, "idle:\n  dim:\n    ac: 10m\n    battery: 1m\n  screen-off:\n    ac: 5m\n    battery: 5m\n")
	g := idleTableOf(t, k)
	ac, battery := g.cell(t, idleDim, idleOnAC), g.cell(t, idleDim, idleOnBattery)
	want := locale.T().Get("settings-idle-overtaken", i18n.Str("source", "ac"), i18n.Str("then", "screen-off"))
	if !ac.state.root.Visible() || ac.state.Text() != want || ac.state.kind != stateError {
		t.Fatalf("plugged in the dim cell warns %v (%v): %q", ac.state.root.Visible(), ac.state.kind, ac.state.Text())
	}
	if battery.state.root.Visible() {
		t.Error("on battery, dimming before the screens turn off is warned about")
	}
	if err := k.store.set("idle.dim.ac", "2m"); err != nil {
		t.Fatal(err)
	}
	g.refresh()
	if ac.state.root.Visible() {
		t.Error("the warning stays once the order is fixed")
	}
	ac.showTimes(nil, errors.New("read idle.dim.ac: not a duration"))
	wantClosedFailure(t, "a cell over unreadable times", ac.state.stateParts, ac.state.Text(), locale.T().Get("settings-idle-times-unreadable"), "not a duration")
	g.refresh()
	if ac.state.root.Visible() {
		t.Errorf("read again, the cell still says %q", ac.state.Text())
	}
}

// The warning that a stage never comes widened its column to the
// sentence's width, so the battery column moved. A warning wraps inside
// the column the dropdowns set, and moves no dropdown.
func TestAnIdleWarningMovesNoDropdown(t *testing.T) {
	for name, c := range map[string]struct {
		quiet, warned string
		warns         int
	}{
		"both":       {"", "idle:\n  screen-off:\n    ac: 1m\n    battery: 1m\n", 2},
		"plugged in": {"idle:\n  dim:\n    ac: 5m\n", "idle:\n  dim:\n    ac: 15m\n", 1},
	} {
		t.Run(name, func(t *testing.T) {
			q, w := idleCellsOn(t, c.quiet, windowWidth), idleCellsOn(t, c.warned, windowWidth)
			shown := 0
			for i := range q {
				if w[i].state.root.Visible() {
					shown++
				}
				if qb, wb := q[i].times.Bounds(), w[i].times.Bounds(); qb.X != wb.X || qb.W != wb.W || qb.H != wb.H {
					t.Errorf("%s %s: dropdown at %+v quiet, %+v beside a warning", q[i].stage, q[i].source, qb, wb)
				}
			}
			if shown != c.warns {
				t.Fatalf("%d cells warn, want %d", shown, c.warns)
			}
		})
	}
}

// Each stage's chips started right after its name, so the columns
// started at another x on every stage, their headings over none of
// them. Every stage's dropdown of one source starts and ends at one x,
// its heading starts there, and every stage's name ends before the
// first column, at the default window's width and at a wide one.
func TestTheIdleTablesColumnsShareOneEdgeUnderTheirHeadings(t *testing.T) {
	for _, width := range []int{windowWidth, 1600} {
		win := laidOutPage(t, "", "idle", width)
		g := idleTableIn(t, win)
		if g.root.folded {
			t.Fatalf("at %dpx the idle table is stacked", width)
		}
		wantIdleColumns(t, g, fmt.Sprintf("at %dpx", width))
		for c, col := range g.root.columns {
			at := g.cellsOf(idleSources[c])[0].times.Bounds().X
			if h := boundsOf(col.heading); h.X != at {
				t.Errorf("at %dpx the %s heading starts at x %d, its dropdowns at %d", width, idleSources[c], h.X, at)
			}
		}
	}
}

// Choosing Custom… on one stage, and stepping its minutes off the
// presets, moves no stage's name or dropdown, its own included.
func TestACustomIdleTimeMovesNoRow(t *testing.T) {
	win := laidOutPage(t, "", "idle", windowWidth)
	f := &fakePickers{}
	win.k.pickers = f
	g := idleTableIn(t, win)
	before := idleBounds(g)
	dim := g.cell(t, idleDim, idleOnAC).times
	pickChoice(dim.pick, dim.customIndex())
	n, ok := partAt[*number](f.focus)
	if !ok {
		t.Fatalf("Custom… opened %T", f.focus)
	}
	n.root.OnValueChanged(4.5)
	if v := win.k.store.value("idle.dim.ac"); v != "4m30s" {
		t.Fatalf("4.5 minutes stored %v", v)
	}
	layOut(win, windowWidth)
	for name, b := range idleBounds(g) {
		if b != before[name] {
			t.Errorf("a custom dim plugged in moved %s from %+v to %+v", name, before[name], b)
		}
	}
}

// A stage's name in German or French, longer than the column the
// dropdowns leave it, wraps or ends in an ellipsis inside that column:
// its dropdowns start at the x of every other stage's.
func TestALongStageNameStaysInItsColumn(t *testing.T) {
	for _, lang := range []string{"de", "fr"} {
		t.Run(lang, func(t *testing.T) {
			inLanguage(t, lang)
			cut := false
			for _, width := range []int{windowWidth, narrowWindowWidth} {
				win := laidOutPage(t, "", "idle", width)
				g := idleTableIn(t, win)
				if g.root.folded {
					t.Fatalf("at %dpx the idle table is stacked", width)
				}
				wantIdleColumns(t, g, fmt.Sprintf("%s at %dpx", lang, width))
				for _, r := range g.root.rows {
					cut = cut || boundsOf(r.head).W < widget.MeasureAsChild(r.head, widget.Row, widget.Unknown).Nat
				}
			}
			if !cut {
				t.Error("no stage's name runs longer than its column, so none is shown to stay in it")
			}
		})
	}
}

// A table narrower than its names and columns stacks each stage's
// dropdowns under its name, each captioned by its source, and nothing
// it shows overlaps anything else.
func TestANarrowIdleTableStacksItsColumnsWithoutOverlap(t *testing.T) {
	win := laidOutPage(t, "", "idle", windowWidth)
	g := idleTableIn(t, win)
	standing, _ := g.root.sizes()
	layOutAt(g.widget(), standing.Min-1)
	if !g.root.folded {
		t.Fatalf("%dpx wide, under the %dpx its columns need, the table stands", standing.Min-1, standing.Min)
	}
	var shown []widget.Widget
	for _, r := range g.root.rows {
		shown = append(shown, r.head)
		for _, tile := range r.tiles {
			if !shownPart(tile.caption) {
				t.Errorf("a stacked dropdown has no caption naming its source")
			}
			shown = append(shown, tile.caption, tile.cell)
		}
	}
	table := g.root.Bounds()
	for i, a := range shown {
		ab := boundsOf(a)
		if ab.W == 0 || ab.Union(table) != table {
			t.Errorf("%T at %+v is not shown inside the table at %+v", a, ab, table)
		}
		for _, b := range shown[i+1:] {
			if in := ab.Intersect(boundsOf(b)); !in.Empty() {
				t.Errorf("%T at %+v overlaps %T at %+v", a, ab, b, boundsOf(b))
			}
		}
	}
}

// wantIdleColumns fails unless every stage's dropdown of one source
// starts at one x and is one width, and every stage's name ends before
// the first column.
func wantIdleColumns(t *testing.T, g *idleTable, where string) {
	t.Helper()
	first := g.cellsOf(idleSources[0])[0].times.Bounds().X
	for _, source := range idleSources {
		cells := g.cellsOf(source)
		want := cells[0].times.Bounds()
		for _, c := range cells[1:] {
			if b := c.times.Bounds(); b.X != want.X || b.W != want.W {
				t.Errorf("%s the %s dropdown of %s spans x %d+%d, %s's %d+%d", where, source, c.stage, b.X, b.W, cells[0].stage, want.X, want.W)
			}
		}
	}
	for i, r := range g.root.rows {
		if b := boundsOf(r.head); b.X+b.W > first {
			t.Errorf("%s the name of %s ends at x %d, past the first column at %d", where, idleStages[i], b.X+b.W, first)
		}
	}
}

// idleTableIn is the idle times table on win's page.
func idleTableIn(t *testing.T, win *window) *idleTable {
	t.Helper()
	tables := partsIn[*idleTable](win.page)
	if len(tables) != 1 {
		t.Fatalf("the page shows %d idle tables", len(tables))
	}
	return tables[0]
}

// cellsOf are the table's cells of source, stage by stage.
func (g *idleTable) cellsOf(source idleSource) []*idleCell {
	var out []*idleCell
	for _, c := range g.cells {
		if c.source == source {
			out = append(out, c)
		}
	}
	return out
}

// idleBounds are the bounds of every stage's name and dropdowns.
func idleBounds(g *idleTable) map[string]render.Rect {
	out := map[string]render.Rect{}
	for i, r := range g.root.rows {
		out[string(idleStages[i])] = boundsOf(r.head)
	}
	for _, c := range g.cells {
		out[string(c.stage)+" "+string(c.source)] = c.times.Bounds()
	}
	return out
}

// A custom time in one source's column widened that column and
// narrowed the other. Every source's column is as wide as the others,
// whichever cells hold a custom time.
func TestACustomIdleTimeMovesNoColumn(t *testing.T) {
	base := idleCellsOn(t, "idle:\n  dim:\n    ac: 5m\n  lock:\n    battery: 5m\n", windowWidth)
	for name, yaml := range map[string]string{
		"plugged in": "idle:\n  dim:\n    ac: 4m\n  lock:\n    battery: 5m\n",
		"on battery": "idle:\n  dim:\n    ac: 5m\n  lock:\n    battery: 3m\n",
	} {
		for i, c := range idleCellsOn(t, yaml, windowWidth) {
			if b, own := base[i].times.Bounds(), c.times.Bounds(); b != own {
				t.Errorf("custom %s: %s %s dropdown at %+v; %+v with every time a preset", name, c.stage, c.source, own, b)
			}
		}
	}
}

// idleCellsOn is the idle page's cells laid out over yaml, width wide.
func idleCellsOn(t *testing.T, yaml string, width int) []*idleCell {
	t.Helper()
	cells := partsIn[*idleCell](laidOutPage(t, yaml, "idle", width).page)
	if len(cells) != len(idleStages)*len(idleSources) {
		t.Fatalf("%d idle cells over %q", len(cells), yaml)
	}
	return cells
}

func TestTheBatteryColumnLeavesWithoutABattery(t *testing.T) {
	desktop := laptop()
	desktop.state.battery.IsPresent = false
	for name, c := range map[string]struct {
		power func() (powerControl, error)
		shown bool
	}{
		"a laptop":          {func() (powerControl, error) { return laptop(), nil }, true},
		"a desktop":         {func() (powerControl, error) { return desktop, nil }, false},
		"no battery to ask": {func() (powerControl, error) { return nil, errors.New("no battery") }, true},
	} {
		k := testKit(t, "")
		asked := 0
		k.power = func() (powerControl, error) { asked++; return c.power() }
		g := idleTableOf(t, k)
		idleTimelineOf(t, k)
		if asked != 1 {
			t.Errorf("%s: the table and timeline asked for the battery %d times", name, asked)
		}
		battery := slices.ContainsFunc(g.cells, func(c *idleCell) bool { return c.source == idleOnBattery })
		labels := treetest.Labels(g.widget())
		if battery != c.shown || slices.Contains(labels, idleOnBattery.name()) != c.shown {
			t.Errorf("%s: the battery column shown %v (heading %v), want %v", name, battery, slices.Contains(labels, idleOnBattery.name()), c.shown)
		}
		columns := len(g.cells) / len(idleStages)
		if len(g.root.columns) != columns || len(partsIn[*idleCell](g.widget())) != len(g.cells) {
			t.Errorf("%s: %d columns and %d cells left in the table for %d cells", name, len(g.root.columns), len(partsIn[*idleCell](g.widget())), len(g.cells))
		}
		for i, r := range g.root.rows {
			if len(r.tiles) != columns {
				t.Errorf("%s: stage %d holds %d cells, want %d", name, i, len(r.tiles), columns)
			}
		}
	}
}

func TestTheBatteryTimeHasItsOwnSettingLink(t *testing.T) {
	if err := checkSetting(bothParts, "idle", "idle.suspend.battery"); err != nil {
		t.Error(err)
	}
}

func TestAStageReachedOnlyAfterALaterOneIsOvertaken(t *testing.T) {
	at := func(d time.Duration) idleTime { return idleTime{after: d} }
	never := idleTime{never: true}
	ordered := map[idleStage]idleTime{idleDim: at(time.Minute), idleLock: at(5 * time.Minute), idleScreenOff: at(3 * time.Minute), idleSuspend: at(time.Hour)}
	for _, stage := range idleStages {
		if then, ok := idleOvertaken(ordered, stage); ok {
			t.Errorf("in order, %s is overtaken by %s", stage, then)
		}
	}
	for name, c := range map[string]struct {
		times       map[idleStage]idleTime
		stage, then idleStage
	}{
		"dim with the screens off":  {map[idleStage]idleTime{idleDim: at(10 * time.Minute), idleScreenOff: at(10 * time.Minute), idleSuspend: never}, idleDim, idleScreenOff},
		"dim after suspend":         {map[idleStage]idleTime{idleDim: at(20 * time.Minute), idleScreenOff: never, idleSuspend: at(15 * time.Minute)}, idleDim, idleSuspend},
		"lock after suspend":        {map[idleStage]idleTime{idleLock: at(time.Hour), idleSuspend: at(15 * time.Minute)}, idleLock, idleSuspend},
		"screens off after suspend": {map[idleStage]idleTime{idleScreenOff: at(30 * time.Minute), idleSuspend: at(30 * time.Minute)}, idleScreenOff, idleSuspend},
	} {
		if then, ok := idleOvertaken(c.times, c.stage); !ok || then != c.then {
			t.Errorf("%s: overtaken by %q (%v), want %q", name, then, ok, c.then)
		}
	}
	if _, ok := idleOvertaken(map[idleStage]idleTime{idleDim: never, idleScreenOff: at(time.Minute), idleSuspend: never}, idleDim); ok {
		t.Error("a stage that never runs is overtaken")
	}
	if _, ok := idleOvertaken(map[idleStage]idleTime{idleLock: at(time.Hour), idleSuspend: never}, idleLock); ok {
		t.Error("a stage is overtaken by one that never runs")
	}
}

func TestIdleRowsFollowTheBuiltInIdleSwitch(t *testing.T) {
	k := testKit(t, "idle:\n  enable: false\n")
	p := buildPage(k, idlePage(nil))
	for _, r := range p.rows {
		if r.path == "idle.enable" || r.path == "lid_action" {
			if !widget.IsEnabled(r.widget()) {
				t.Errorf("%s, which does not hang on the built-in idle, is disabled", r.path)
			}
			continue
		}
		if widget.IsEnabled(r.widget()) {
			t.Errorf("%s is enabled while the built-in idle is off", r.path)
		}
	}
	if err := k.store.set("idle.enable", true); err != nil {
		t.Fatal(err)
	}
	p.showSections()
	for _, r := range p.rows {
		if !widget.IsEnabled(r.widget()) {
			t.Errorf("%s stays disabled with the built-in idle on", r.path)
		}
	}
}
