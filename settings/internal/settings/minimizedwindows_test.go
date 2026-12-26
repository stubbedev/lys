package settings

import (
	"bytes"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
)

func paintedPicture(t *testing.T, p picture, w, h int) []byte {
	t.Helper()
	data := make([]byte, render.Stride(w)*h)
	p.draw(render.NewScaled(data, render.Stride(w), w, h, render.DeviceScale{Num: 1, Denom: 1}), render.Rect{W: w, H: h}, testBackdrop(t))
	return data
}

func TestTheWindowScopeIsChosenOnAPictureOfTwoDisplays(t *testing.T) {
	k := testKit(t, "")
	c, ok := partAt[*choiceCards](fieldControl(k, k.store, pageRow(t, "minimized-windows", "modules.minimized-windows.scope")).widget())
	if !ok {
		t.Fatal("the window scope is not picture cards")
	}
	if c.current != string(config.WindowScopeOutput) {
		t.Fatalf("the default scope shows %q", c.current)
	}
	for _, card := range c.cards {
		if card.value == string(config.WindowScopeAll) {
			card.PressAt(widget.Point{})
		}
	}
	if v := k.store.value("modules.minimized-windows.scope"); v != string(config.WindowScopeAll) {
		t.Errorf("All Displays stored %v", v)
	}
}

func TestOnlyAllDisplaysListsTheOtherDisplaysWindows(t *testing.T) {
	const w, h = 96, 48
	here := paintedPicture(t, windowScopePictures[string(config.WindowScopeOutput)], w, h)
	all := paintedPicture(t, windowScopePictures[string(config.WindowScopeAll)], w, h)
	stride := render.Stride(w)
	half := stride / 2
	for y := range h {
		row := y * stride
		if !bytes.Equal(here[row:row+half], all[row:row+half]) {
			t.Fatalf("the two scopes draw the bar's own display differently at row %d", y)
		}
	}
	differ := false
	for y := range h {
		row := y * stride
		differ = differ || !bytes.Equal(here[row+half:row+stride], all[row+half:row+stride])
	}
	if !differ {
		t.Error("This Display and All Displays draw the other display alike")
	}
}
