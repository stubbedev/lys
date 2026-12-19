package viewer

import (
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/viewer/internal/locale"
)

const (
	copyKey       = "ctrl+c"
	findKey       = "ctrl+f"
	outlineKey    = "F9"
	fullscreenKey = "F11"
	trashKey      = "Delete"
	loopKey       = "l"
)

var (
	menuKeys = []string{"Menu", "shift+F10"}
	zoomKeys = [zoomKeyCount][]string{
		zoomIn:     {"plus", "shift+plus", "equal", "KP_Add"},
		zoomOut:    {"minus", "KP_Subtract"},
		zoomFit:    {"0", "KP_0"},
		zoomActual: {"1", "KP_1"},
	}
	zoomLabels = [zoomKeyCount]string{zoomIn: "viewer-zoom-in", zoomOut: "viewer-zoom-out", zoomFit: "viewer-zoom-fit", zoomActual: "viewer-zoom-actual"}
)

func actionItem(id string, a widget.Activatable) widget.MenuItem {
	return widget.ActionItem(locale.T().Get(id), a)
}

func keyedItem(id string, a widget.Activatable, key string) widget.MenuItem {
	it := actionItem(id, a)
	it.Accel = mustAccel(key).String()
	return it
}

func checkItem(id string, a *widget.StateAction[bool], key string) widget.MenuItem {
	it := keyedItem(id, widget.Toggle(a), key)
	it.Kind = widget.ItemCheck
	return it
}

type zoomActions [zoomKeyCount]*widget.Action

func newZoomActions(zoom func(zoomKey) bool) zoomActions {
	var z zoomActions
	for k := range zoomKeyCount {
		z[k] = widget.NewAction(zoomLabels[k], func() { zoom(k) })
	}
	return z
}

func (z zoomActions) setEnabled(on bool) {
	for _, a := range z {
		a.SetEnabled(on)
	}
}

func (z zoomActions) items() []widget.MenuItem {
	items := make([]widget.MenuItem, len(z))
	for k, a := range z {
		items[k] = keyedItem(zoomLabels[k], a, zoomKeys[k][0])
	}
	return items
}

func centre(w widget.Boundser) widget.Point {
	b := w.Bounds()
	return widget.Point{X: b.X + b.W/2, Y: b.Y + b.H/2}
}
