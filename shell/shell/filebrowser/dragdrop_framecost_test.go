package filebrowser

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/transfer"
	"github.com/stubbedev/lys/ui/widget"
)

// dropFolders is how many folders the drag folder holds before its
// pictures, and dropPictures how many pictures, each with a text file.
const (
	dropFolders  = 20
	dropPictures = 60
)

// dropFolder writes the drag folder under root: folders a drag drops
// into, then pictures and text files it passes over.
func dropFolder(t *testing.T, root string) string {
	t.Helper()
	dir := pictureFolder(t, filepath.Join(root, "drag"), "shot", dropPictures)
	for i := range dropFolders {
		if err := os.Mkdir(filepath.Join(dir, fmt.Sprintf("album %02d", i)), 0o750); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// dragScene is a file drag over the browser's active view: where it
// enters, the router the window routes it through, and the folder the
// last drop went into.
type dragScene struct {
	hs   *harness
	d    *treetest.Frames
	r    *widget.Router
	view render.Rect
	into string
}

func newDragScene(t *testing.T, mode treetest.DrawMode, size treetest.ReportSize, grid bool) *dragScene {
	t.Helper()
	s := &dragScene{}
	o := Options{OnDrop: func(_ []string, into string, _ widget.Dropped) { s.into = into }}
	s.hs, s.d = frameBrowserOver(t, mode, size, grid, o, dropFolder)
	s.hs.run(func() {
		s.r = &widget.Router{Root: s.hs.cfg.Root}
		s.view = s.hs.c.activeView().Bounds()
	})
	return s
}

// at is the point dy logical px down the active view, dx in.
func (s *dragScene) at(dx, dy int) widget.Point {
	return widget.Point{X: s.view.X + dx, Y: s.view.Y + dy}
}

// hover enters the view with a file drag and moves it down step px a
// frame for n frames, from the view's top, drawing each frame.
func (s *dragScene) hover(t *testing.T, name string, n, step int) (enter, hover treetest.Scenario) {
	t.Helper()
	enter = treetest.Scenario{Name: name + ", its enter"}
	s.hs.run(func() {
		if got := s.r.DragEnter([]string{uriListMime}, s.at(40, 4)); got != uriListMime {
			t.Fatalf("the view took a file drag as %q", got)
		}
		enter.Frames = append(enter.Frames, s.d.Frame(t))
	})
	hover = treetest.Scenario{Name: name + ", " + strconv.Itoa(step) + " px a frame"}
	for i := range n {
		s.hs.run(func() {
			s.r.DragHover(s.at(40, 4+step*(i+1)))
			hover.Frames = append(hover.Frames, s.d.Frame(t))
		})
	}
	return enter, hover
}

// dropOn drops the drag on the active view's row i and draws the drop's
// frame and the frames after it until the browser rests.
func (s *dragScene) dropOn(t *testing.T, i int) (drop, after treetest.Scenario) {
	t.Helper()
	drop = treetest.Scenario{Name: "drop on a folder, its frame"}
	s.hs.run(func() {
		row := s.hs.c.activeView().Children()[i].(widget.Boundser).Bounds()
		p := widget.Point{X: row.X + row.W/2, Y: row.Y + row.H/2}
		s.r.DragHover(p)
		s.r.Drop(uriListMime, []byte(s.hs.uri("drag/shot 000.png")+"\r\n"), p, widget.Dropped{Action: transfer.ActionMove})
		drop.Frames = append(drop.Frames, s.d.Frame(t))
	})
	s.hs.run(func() { after = s.d.Run(t, "drop on a folder, the frames after", 12, nil) })
	return drop, after
}

// painting is the frames of s that painted.
func painting(s treetest.Scenario) treetest.Scenario {
	out := treetest.Scenario{Name: s.Name + ", those painting"}
	for _, f := range s.Frames {
		if f.Painted > 0 {
			out.Frames = append(out.Frames, f)
		}
	}
	return out
}

// TestDragAndDropFrameCostReport measures a file drag entering the
// list and the grid, moving over their rows and dropping on a folder,
// at the owner's laptop size and at 1920x1080, on the CPU and on
// Vulkan when LYS_TEST_GPU names a device. It runs only when
// LYS_FRAMECOST is set: the times are for reading, not for gating.
func TestDragAndDropFrameCostReport(t *testing.T) {
	treetest.RequireFrameCost(t)
	for _, mode := range treetest.ReportModes() {
		for _, size := range treetest.ReportSizes {
			for _, grid := range []bool{false, true} {
				s := newDragScene(t, mode, size, grid)
				view := "list"
				if grid {
					view = "grid"
				}
				tag := size.Tag(mode) + " " + view
				enter, hover := s.hover(t, "drag", 90, 4)
				t.Log(tag, enter)
				t.Log(tag, hover)
				t.Log(tag, painting(hover))
				drop, after := s.dropOn(t, 1)
				t.Log(tag, drop)
				t.Log(tag, after)
			}
		}
	}
}

// TestAFileDragRepaintsOnlyTheRowsItsRingCrosses is the gate of a file
// drag over lys-files' list and grid, at the owner's laptop size
// through the GPU path's recording: entering on a folder rings it, each
// frame the drag moves the ring repaints at most the row it leaves and
// the row it reaches (the bounds of two rows one above the other, the
// band between them included; the whole view before), at least half its
// frames, moving within a row or over files, paint nothing, and dropping on a folder hands the
// host that folder and repaints at most its row and the one the ring
// left; the window shows what painting it whole would. It counts work,
// never time.
func TestAFileDragRepaintsOnlyTheRowsItsRingCrosses(t *testing.T) {
	for _, grid := range []bool{false, true} {
		s := newDragScene(t, treetest.DrawRecorded, treetest.ReportSizes[0], grid)
		var limit int
		var view render.Rect
		s.hs.run(func() {
			below := 1
			if grid {
				below = s.hs.c.ui.grid.Columns()
			}
			kids := s.hs.c.activeView().Children()
			rows := s.d.DeviceRect(kids[0].(widget.Boundser).Bounds().Union(kids[below].(widget.Boundser).Bounds()))
			limit, view = rows.W*rows.H, s.d.DeviceRect(s.view)
		})
		enter, hover := s.hover(t, "drag", 90, 4)
		s.hs.run(func() {
			if got := s.hs.c.activeView().DropRow(); got < 0 {
				t.Errorf("grid %v: the drag over the folders rings none", grid)
			}
		})
		if got := enter.Frames[0].Painted; got == 0 || got > limit {
			t.Errorf("grid %v: the drag's enter on a folder painted %d device px, want its ring's row, at most %d of the view's %d", grid, got, limit, view.W*view.H)
		}
		rings := painting(hover)
		if len(rings.Frames) == 0 {
			t.Errorf("grid %v: no frame of the drag over the rows moved its ring", grid)
		}
		if got := treetest.Max(hover, func(f treetest.FrameStat) int { return f.Painted }); got > limit {
			t.Errorf("grid %v: a frame of the drag painted %d device px, want at most the two rows its ring crossed, %d of the view's %d", grid, got, limit, view.W*view.H)
		}
		if quiet := len(hover.Frames) - len(rings.Frames); quiet < len(hover.Frames)/2 {
			t.Errorf("grid %v: %d of %d frames of the drag painted, want only those moving its ring", grid, len(rings.Frames), len(hover.Frames))
		}
		s.hs.run(func() { s.d.CheckWhole(t) })
		drop, _ := s.dropOn(t, 1)
		var want string
		s.hs.run(func() {
			want = s.hs.c.s.entries[1].Path
			if got := s.hs.c.activeView().DropRow(); got != -1 {
				t.Errorf("grid %v: the drop left row %d ringed", grid, got)
			}
			s.d.CheckWhole(t)
		})
		if s.into != want {
			t.Errorf("grid %v: the drop went into %q, want the folder under it, %q", grid, s.into, want)
		}
		if got := drop.Frames[0].Painted; got > limit {
			t.Errorf("grid %v: the drop's frame painted %d device px, want at most its row and the one its ring left, %d", grid, got, limit)
		}
	}
}
