package filebrowser

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

func TestALookReadsBackAsWrittenAndTakesTheDefaultForWhatItCannotRead(t *testing.T) {
	def := LoadLook("").String()
	for _, c := range []struct{ name, text, want string }{
		{"nothing", "", def},
		{"an older file", "size desc grid\n", "size desc grid\n"},
		{"all of it", "name asc list hidden preview icon-size=96 sidebar=260 preview-width=320 columns=90,120,150\n", "name asc list hidden preview icon-size=96 sidebar=260 preview-width=320 columns=90,120,150\n"},
		{"out of bounds", "name asc list icon-size=50 sidebar=3 preview-width=99999 columns=1,x,150\n", "name asc list columns=80,110,150\n"},
		{"an unknown token", "name asc list sparkles\n", "name asc list\n"},
	} {
		if got := parseLook(c.text).String(); got != c.want {
			t.Errorf("%s: %q reads as %q, want %q", c.name, c.text, got, c.want)
		}
	}
}

// Dragging the divider beside the sidebar resizes it, down to its floor, and
// the width is there in the next browser.
func TestTheSidebarResizesAndKeepsItsWidth(t *testing.T) {
	file := filepath.Join(t.TempDir(), "look")
	hs := newHarness(t, file)
	hs.open(t, openFile)
	sidebar := classed(t, hs.cfg.Root, "file-chooser-sidebar-scroll")
	dragTo := func(x int) int {
		hs.do(func() {
			lay(hs.cfg.Root, defaultW, defaultH)
			b := sidebar.Bounds()
			from := widget.Point{X: b.X + b.W, Y: b.Y + b.H/2}
			drag(&widget.Router{Root: hs.cfg.Root}, from, widget.Point{X: x, Y: from.Y})
			lay(hs.cfg.Root, defaultW, defaultH)
		})
		return sidebar.Bounds().W
	}
	if w := dragTo(260); w != 260 {
		t.Errorf("dragged to 260 the sidebar is %d wide", w)
	}
	hs.c.look.Wait()
	if again := LoadLook(file); again.sidebarW != 260 {
		t.Errorf("the next browser's sidebar is %d wide, want 260", again.sidebarW)
	}
	if w := dragTo(5); w != minSidebarW {
		t.Errorf("dragged to the edge the sidebar is %d wide, want its floor %d", w, minSidebarW)
	}
}

// Two browsers of one look show alike once the second comes into sight.
func TestBrowsersSharingALookFollowEachOther(t *testing.T) {
	look := LoadLook("")
	share := func(d *Deps) { d.Look = look }
	a, b := newHarnessWith(t, "", share), newHarnessWith(t, "", share)
	a.open(t, openFile)
	b.open(t, openFile)
	a.key('h', app.ModCtrl, nil)
	a.do(func() { a.c.togglePreview(true) })
	b.do(func() { b.c.SyncLook() })
	if got, want := b.shown(), a.shown(); len(got) != len(want) {
		t.Errorf("the second browser shows %v, want the hidden files too: %v", got, want)
	}
	if !b.c.ui.preview.Visible() || !b.c.ui.previewToggle.Active() {
		t.Error("the second browser shows no preview pane")
	}
}

func TestZoomStepsTheIconsWithinTheirSizesInTheGridAlone(t *testing.T) {
	hs := newHarness(t, "")
	hs.open(t, openFile)
	hs.key('+', app.ModCtrl, nil)
	if hs.c.look.icon != defaultGridIcon {
		t.Fatalf("Ctrl++ in the list made the icons %d", hs.c.look.icon)
	}
	hs.do(func() { hs.c.toggleView() })
	for _, step := range []struct {
		sym  rune
		want int
	}{{'+', 64}, {'+', 96}, {'+', 128}, {'+', 128}, {'0', defaultGridIcon}, {'-', 32}, {'-', 32}} {
		hs.key(xkb.Keysym(step.sym), app.ModCtrl, nil)
		if hs.c.look.icon != step.want {
			t.Errorf("after Ctrl+%c the icons are %d, want %d", step.sym, hs.c.look.icon, step.want)
		}
	}
	for _, turn := range []struct {
		mods widget.Mods
		want int
	}{{0, 32}, {widget.ModCtrl, 48}} {
		hs.do(func() {
			lay(hs.cfg.Root, defaultW, defaultH)
			r := &widget.Router{Root: hs.cfg.Root}
			r.Move(center(hs.c.ui.grid))
			r.Axis(0, -1, turn.mods)
		})
		if hs.c.look.icon != turn.want {
			t.Errorf("the wheel with %v held made the icons %d, want %d", turn.mods, hs.c.look.icon, turn.want)
		}
	}
}

// A press on an unselected file's name drags that file, which it selects; one
// beside the name sweeps.
func TestAnUnselectedFileIsDraggedByItsName(t *testing.T) {
	hs := newHarness(t, "")
	o := openFile
	o.Selection, o.DragActions = widget.SelectionMultiple, 1
	hs.open(t, o)
	hs.pick(t, "docs")
	_, cells := hs.listRowCells(t, 1, defaultW, defaultH)
	date := cells[1].(widget.Boundser).Bounds()
	name := treetest.LabelReading(t, hs.c.ui.list, hs.shown()[1]).Bounds()
	press := func(p widget.Point) *widget.DragContent {
		var got *widget.DragContent
		hs.do(func() {
			r := &widget.Router{Root: hs.cfg.Root}
			r.Press(evdev.BTNLeft, p, 0, widget.NoInputTime)
			if src, ok := r.Pressed().(interface{ DragContent() *widget.DragContent }); ok {
				got = src.DragContent()
			}
			r.Release(evdev.BTNLeft, p, widget.NoInputTime)
		})
		return got
	}
	if press(widget.Point{X: date.X + date.W - 1, Y: date.Y + date.H/2}) != nil {
		t.Error("a press beside the name of an unselected file drags it")
	}
	hs.pick(t, "docs")
	if press(widget.Point{X: name.X + 3, Y: name.Y + name.H/2}) == nil {
		t.Error("a press on the name of an unselected file does not drag it")
	}
	if got := hs.c.Selected(); len(got) != 1 || got[0].Name() != hs.shown()[1] {
		t.Errorf("the drag selected %v, want the file dragged", got)
	}
}

func TestCutFilesReadAsCutUntilTheyAreNot(t *testing.T) {
	hs := newHarness(t, "")
	hs.open(t, openFile)
	path := filepath.Join(hs.root, "b.txt")
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
	marked := func() int {
		n := 0
		hs.do(func() {
			lay(hs.cfg.Root, defaultW, defaultH)
			for _, row := range treetest.All[*columnRow](hs.c.ui.list) {
				if row.HasClass(cutClass) {
					n++
				}
			}
		})
		return n
	}
	hs.do(func() { hs.c.SetCut([]string{path}) })
	if n := marked(); n != 1 {
		t.Errorf("%d rows read as cut, want the one cut", n)
	}
	hs.do(func() { hs.c.SetCut(nil) })
	if n := marked(); n != 0 {
		t.Errorf("%d rows read as cut once nothing is", n)
	}
}

// The icons a rubber band touches are tinted while it is still drawn.
func TestTheIconsUnderARubberBandAreTintedAsItIsDrawn(t *testing.T) {
	hs := newHarness(t, "")
	o := openFile
	o.Selection = widget.SelectionMultiple
	hs.open(t, o)
	hs.do(func() { hs.c.toggleView() })
	cells, before := hs.gridCells(t)
	var from, to widget.Point
	hs.run(func() {
		g := hs.c.ui.grid.Bounds()
		from = widget.Point{X: g.X + g.W - 4, Y: g.Y + g.H - 4}
		to = widget.Point{X: cells[1].X + cells[1].W - 6, Y: cells[1].Y + cells[1].H - 6}
	})
	hs.do(func() {
		r := &widget.Router{Root: hs.cfg.Root}
		r.Move(from)
		r.Press(evdev.BTNLeft, from, 0, widget.NoInputTime)
		r.Move(to)
	})
	during := hs.frame(defaultW, defaultH)
	x, y := cells[1].X+cells[1].W/2, cells[1].Y+3
	if during(x, y) == before(x, y) {
		t.Error("the icon the band touches is not tinted while the band is drawn")
	}
}
