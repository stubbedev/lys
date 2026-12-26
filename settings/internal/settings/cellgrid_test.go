package settings

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

func TestTheNetworkIconsAreAGridOfConnectionsByState(t *testing.T) {
	const m = "modules.network"
	k := testKit(t, "")
	spec := pageRow(t, "network", m+".wifi-disabled-icon")
	want := []string{
		m + ".wifi-offline-icon", m + ".wired-disconnected-icon",
		m + ".wifi-acquiring-icon", m + ".wired-acquiring-icon",
		m + ".wifi-connected-icon", m + ".wired-connected-icon",
		m + ".no-internet-icon", m + ".sign-in-icon",
	}
	if !slices.Equal(spec.also, want) {
		t.Fatalf("the grid also edits %v, want %v", spec.also, want)
	}
	g, ok := partAt[*cellGrid](fieldControl(k, k.store, spec).widget())
	if !ok {
		t.Fatal("the network icons are not a grid")
	}
	if len(g.cells) != 1+len(want) {
		t.Fatalf("%d cells, want one per icon (%d)", len(g.cells), 1+len(want))
	}
	labels := treetest.Labels(g)
	tr := locale.T()
	for _, key := range []string{"settings-wifi-title", "settings-wifi-wired", "settings-network-link", "settings-state-off", "settings-state-connected", "settings-state-no-internet"} {
		if !slices.Contains(labels, tr.Get(key)) {
			t.Errorf("the grid lacks the heading %q: %q", tr.Get(key), labels)
		}
	}
	if slices.Contains(labels, tr.Get("settings-vpn-section")) {
		t.Errorf("the grid has a VPN column, though a VPN marks the link's icon: %q", labels)
	}
	wired, ok := partAt[*iconEditor](g.cells[1+slices.Index(want, m+".wired-connected-icon")].ctl.widget())
	if !ok {
		t.Fatalf("the wired connected cell is a %T", g.cells[1+slices.Index(want, m+".wired-connected-icon")].ctl)
	}
	if err := wired.slot.set(symbolic.Lock); err != nil {
		t.Fatal(err)
	}
	if v := k.store.value(m + ".wired-connected-icon"); v != symbolic.Lock {
		t.Errorf("the wired connected cell wrote %v", v)
	}
}

func TestAStripHasNoRowHeadings(t *testing.T) {
	k := testKit(t, "")
	g := mustPartAt[*cellGrid](fieldControl(k, k.store, pageRow(t, "treeman", "modules.treeman.icon-name")).widget())
	tr := locale.T()
	labels := treetest.Labels(g)
	want := []string{tr.Get("settings-state-ready"), tr.Get("settings-state-preparing"), tr.Get("settings-state-tearing-down"), tr.Get("settings-state-failed")}
	if !slices.Equal(labels, want) {
		t.Errorf("the strip reads %q, want only the states %q", labels, want)
	}
}

func TestAGridRowWithTheWrongNumberOfCellsRefusesToBuild(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("a grid row with too few cells built")
		}
	}()
	cellGridRow("settings-state-icons", []string{"settings-wifi-title", "settings-wifi-wired"},
		gridRow{cells: gridCells([]string{"modules.network.wifi-disabled-icon"}, iconRow)})
}

// State icon columns were each as wide as their heading, so Bluetooth's
// four started at uneven steps and the second column of every two-icon
// grid stood at its own x. The columns share one width: they start at
// even steps, and grids of as many columns start them at one x.
func TestACellGridsColumnsAreEvenWhateverTheirHeadingsRead(t *testing.T) {
	starts := func(id string) []int {
		win := laidOutPage(t, "", id, sweepW)
		grids := treetest.All[*cellGrid](win.page)
		if len(grids) != 1 {
			t.Fatalf("%s holds %d cell grids, want one", id, len(grids))
		}
		var xs []int
		for _, c := range grids[0].cells {
			xs = append(xs, c.ctl.widget().(widget.Boundser).Bounds().X)
		}
		return xs
	}
	bt := starts("bluetooth")
	if len(bt) != 4 {
		t.Fatalf("Bluetooth's grid holds %d icons, want four", len(bt))
	}
	for i := 2; i < len(bt); i++ {
		if step, first := bt[i]-bt[i-1], bt[1]-bt[0]; step < first-1 || step > first+1 {
			t.Errorf("Bluetooth's columns start at %v: step %d after %d", bt, step, first)
		}
	}
	second := map[string]int{}
	for _, id := range []string{"bitwarden", "idle-inhibit", "media"} {
		xs := starts(id)
		if len(xs) != 2 {
			t.Fatalf("%s's grid holds %d icons, want two", id, len(xs))
		}
		second[id] = xs[1]
	}
	if second["bitwarden"] != second["idle-inhibit"] || second["bitwarden"] != second["media"] {
		t.Errorf("two-icon grids start their second column at %v", second)
	}
}

// Panel Sizes split its spare width over the module, Width and Height
// columns alike, so an 84px dead gap stood between a width's spin box
// and the height column. A table reads as rows do: each module at the
// start, its sizes packed at the end, one gap between them, every
// column at one x down the table.
func TestATablesCellsArePackedAtTheEndInColumns(t *testing.T) {
	win := laidOutPage(t, "", "bar", sweepW)
	var g *cellGrid
	for _, c := range treetest.All[*cellGrid](win.page) {
		if len(c.cells) > 2 {
			g = c
		}
	}
	if g == nil {
		t.Fatal("the bar page has no panel sizes table")
	}
	bounds := func(c control) render.Rect { return c.widget().(widget.Boundser).Bounds() }
	end := g.Bounds().X + g.Bounds().W
	firstWidth, firstHeight := bounds(g.cells[0].ctl), bounds(g.cells[1].ctl)
	for i := 0; i+1 < len(g.cells); i += 2 {
		width, height := bounds(g.cells[i].ctl), bounds(g.cells[i+1].ctl)
		if width.X != firstWidth.X || height.X != firstHeight.X {
			t.Fatalf("row %d's cells start at %d and %d, the first row's at %d and %d", i/2, width.X, height.X, firstWidth.X, firstHeight.X)
		}
		if gap := height.X - inkEnd(g.cells[i].ctl.widget()); gap > choiceCardGap*4 {
			t.Errorf("row %d leaves %dpx between its width and its height", i/2, gap)
		}
		if right := end - (height.X + height.W); right > 0 {
			t.Errorf("row %d's height ends %dpx before the table's end", i/2, right)
		}
	}
}

// inkEnd is where the last thing w shows ends: the right edge of its
// rightmost visible leaf, whatever room w itself was given.
func inkEnd(w widget.Widget) int {
	end := 0
	treetest.Walk(w, func(x widget.Widget) {
		if c, ok := x.(interface{ Children() []widget.Widget }); ok && len(c.Children()) > 0 {
			return
		}
		if b := x.(widget.Boundser).Bounds(); widget.IsVisible(x) && b.W > 0 {
			end = max(end, b.X+b.W)
		}
	})
	return end
}

// A table's column headings started at their column's left edge, so
// "Wi-Fi" over a wider icon tile sat 5-6px left of it. Each heading spans
// its column and reads centred over it.
func TestATablesHeadingsAreCentredOverTheirColumns(t *testing.T) {
	win := laidOutPage(t, "", "network", 1664)
	tr := locale.T()
	var g *cellGrid
	for _, c := range treetest.All[*cellGrid](win.page) {
		if slices.Contains(treetest.Labels(c), tr.Get("settings-wifi-wired")) {
			g = c
		}
	}
	if g == nil {
		t.Fatal("the network page has no icon table")
	}
	tile := g.cells[len(g.cells)-1].ctl.widget().(widget.Boundser).Bounds()
	for _, l := range treetest.All[*widget.Label](g) {
		if l.Text() != tr.Get("settings-network-link") {
			continue
		}
		b := l.Bounds()
		text := widget.SizeWithin(l, widget.Size{W: 1 << 20, H: 1 << 20}).W
		if b.X+b.W/2 != tile.X+tile.W/2 || l.Alignment() != render.AlignCenter {
			t.Errorf("the last heading spans %d..%d aligned %v, its tile %d..%d", b.X, b.X+b.W, l.Alignment(), tile.X, tile.X+tile.W)
		}
		if text > b.W {
			t.Errorf("the last heading's %dpx of text overflow its %dpx column", text, b.W)
		}
		return
	}
	t.Fatal("the icon table has no heading over its last column")
}

// Power Profiles' state headings were centred over their columns while
// each icon picker sat at its column's left edge. A table cell narrower
// than its column is centred in it, under its heading.
func TestATablesNarrowCellsAreCentredUnderTheirHeadings(t *testing.T) {
	win := laidOutPage(t, "", "power-profiles", sweepW)
	headings, pickers := map[int]int{}, 0
	for _, g := range treetest.All[*cellGrid](win.page) {
		for _, l := range treetest.WithClass(g, css.Caption) {
			b := l.(widget.Boundser).Bounds()
			headings[b.X+b.W/2] = b.W
		}
		for _, b := range treetest.All[*widget.Button](g) {
			r := b.Bounds()
			if r.W > 60 {
				continue
			}
			pickers++
			if _, ok := headings[r.X+r.W/2]; !ok {
				t.Errorf("an icon picker centred at %d stands under no heading's centre %v", r.X+r.W/2, headings)
			}
		}
	}
	if pickers == 0 {
		t.Fatal("Power Profiles shows no icon picker in its table")
	}
}

// Workspaces' two state icons stood half the card apart, as if on a grid
// of four, while a colour strip packs its colours at the line's start. A
// strip's columns are one width, the widest cell's or heading's, packed
// at the start of the line.
func TestAStripsColumnsArePackedAtTheLineStart(t *testing.T) {
	win := laidOutPage(t, "", "workspaces", sweepW)
	checked := 0
	for _, g := range treetest.All[*cellGrid](win.page) {
		heads := treetest.WithClass(g, css.Caption)
		if len(heads) < 2 {
			continue
		}
		first, second := heads[0].(widget.Boundser).Bounds(), heads[1].(widget.Boundser).Bounds()
		if first.X != g.Bounds().X {
			t.Errorf("the strip's first column starts at %d, the line at %d", first.X, g.Bounds().X)
		}
		if first.W != second.W || second.X != first.X+first.W+2*choiceCardGap {
			t.Errorf("the strip's columns are %v and %v, want one width %dpx apart", first, second, 2*choiceCardGap)
		}
		checked++
	}
	if checked == 0 {
		t.Fatal("Workspaces shows no strip of two or more columns")
	}
}

// Given less than its columns ask for but more than its least, Power
// Profiles' table shrank its header and its rows by different rules: the
// header's lead gave way first, a row's heading less, so the cells left
// their headings. The header and every row share one column solution:
// each column starts and ends at one x down the table.
func TestASqueezedTablesColumnsStayUnderTheirHeadings(t *testing.T) {
	win := laidOutPage(t, "", "power-profiles", sweepW)
	ft := treetest.First[*cellGrid](t, win.page)
	tables := partsIn[*foldTable](ft)
	if len(tables) != 1 {
		t.Fatalf("Power Profiles' grid holds %d tables", len(tables))
	}
	table := tables[0]
	standing, _ := table.sizes()
	if standing.Nat-standing.Min < 40 {
		t.Fatalf("test premise: the table asks %d..%dpx, no room to squeeze it", standing.Min, standing.Nat)
	}
	for _, w := range []int{standing.Min, (standing.Min + standing.Nat) / 2, standing.Nat - 1} {
		layOutAt(table, w)
		if table.folded {
			t.Fatalf("in %dpx the table folded, its least %d", w, standing.Min)
		}
		for c, col := range table.columns {
			head := boundsOf(col.member)
			for i, r := range table.rows {
				if r.tiles[c].cell == nil {
					continue
				}
				if cell := boundsOf(r.tiles[c].member); cell.X != head.X || cell.W != head.W {
					t.Errorf("in %dpx row %d's column %d spans x=%d+%d, its heading %d+%d", w, i, c, cell.X, cell.W, head.X, head.W)
				}
			}
		}
	}
}

// Squeezed, Power Profiles' table kept its colour pickers at their full
// width and cut its row headings to an ellipsis. The headings keep
// their width while the columns can give way, the columns giving way
// first.
func TestASqueezedTableKeepsItsRowHeadingsWhole(t *testing.T) {
	win := laidOutPage(t, "", "power-profiles", windowWidth)
	table := treetest.First[*foldTable](t, treetest.First[*cellGrid](t, win.page))
	if table.folded {
		t.Fatal("test premise: the table folded at the default width")
	}
	for i, r := range table.rows {
		head, ok := r.head.(*widget.Label)
		if !ok {
			continue
		}
		if got, want := head.Bounds().W, head.Measure(widget.Row, widget.Unknown).Nat; got < want {
			t.Errorf("row %d's heading %q is %dpx wide, %dpx whole", i, head.Text(), got, want)
		}
	}
}
