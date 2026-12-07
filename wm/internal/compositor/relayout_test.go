package compositor

import (
	"image"
	"slices"
	"testing"

	"github.com/stubbedev/lys/wm/internal/wm"
)

func TestRelayoutNamesWhatAnArrangementChanged(t *testing.T) {
	t.Parallel()
	left := wm.Placement{ID: 1, Rect: image.Rect(0, 0, 80, 100), Visible: true}
	right := wm.Placement{ID: 2, Rect: image.Rect(80, 0, 160, 100), Visible: true}
	over := wm.Placement{ID: 3, Rect: image.Rect(40, 20, 120, 80), Visible: true, Layer: wm.LayerFloating}
	away := wm.Placement{ID: 4, Rect: image.Rect(200, 0, 300, 100), Visible: true, Layer: wm.LayerFloating}
	hidden := wm.Placement{ID: 5, Rect: image.Rect(0, 0, 160, 100)}
	bar := wm.TabBar{Rect: image.Rect(0, 0, 80, 10), Tabs: []wm.WindowID{1, 6}, Shown: true}
	was := wm.Arrangement{Windows: []wm.Placement{hidden, left, right, over, away}, TabBars: []wm.TabBar{bar}}
	moved := right
	moved.Rect = image.Rect(100, 0, 160, 100)
	switched := bar
	switched.Active = 1
	ring := wm.GroupRing{Rect: image.Rect(0, 0, 160, 100), Shown: true}
	var r relayouts
	for _, c := range []struct {
		name    string
		now     wm.Arrangement
		windows []wm.WindowID
		areas   []image.Rectangle
	}{
		{name: "the same arrangement", now: was},
		{name: "a window moved", now: wm.Arrangement{Windows: []wm.Placement{hidden, left, moved, over, away}, TabBars: was.TabBars}, windows: []wm.WindowID{2}},
		{name: "a window gone", now: wm.Arrangement{Windows: []wm.Placement{hidden, left, over, away}, TabBars: was.TabBars}, windows: []wm.WindowID{2}, areas: []image.Rectangle{right.Rect}},
		{name: "a hidden window gone", now: wm.Arrangement{Windows: []wm.Placement{left, right, over, away}, TabBars: was.TabBars}, windows: []wm.WindowID{5}},
		{name: "a window raised over one it overlaps", now: wm.Arrangement{Windows: []wm.Placement{hidden, over, left, right, away}, TabBars: was.TabBars}, areas: []image.Rectangle{image.Rect(40, 20, 80, 80), image.Rect(80, 20, 120, 80)}},
		{name: "a window raised over one it does not overlap", now: wm.Arrangement{Windows: []wm.Placement{hidden, left, right, away, over}, TabBars: was.TabBars}},
		{name: "a hidden window raised", now: wm.Arrangement{Windows: []wm.Placement{left, right, over, away, hidden}, TabBars: was.TabBars}},
		{name: "a tab bar's active tab", now: wm.Arrangement{Windows: was.Windows, TabBars: []wm.TabBar{switched}}, areas: []image.Rectangle{bar.Rect, bar.Rect}},
		{name: "a ring drawn", now: wm.Arrangement{Windows: was.Windows, TabBars: was.TabBars, Rings: []wm.GroupRing{ring}}, areas: []image.Rectangle{ring.Rect}},
	} {
		windows, areas := r.diff(was, c.now)
		if !slices.Equal(windows, c.windows) || !slices.Equal(areas, c.areas) {
			t.Errorf("%s: changed windows %v and areas %v, want %v and %v", c.name, windows, areas, c.windows, c.areas)
		}
	}
}
