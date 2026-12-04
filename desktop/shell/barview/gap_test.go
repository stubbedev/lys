package barview

import (
	"testing"

	"github.com/stubbedev/lys/lib/render"

	"github.com/stubbedev/lys/desktop/config"
)

// systray's internal-padding pads the tray row at both ends, left and
// right on a horizontal bar and top and bottom on a vertical one, at the
// bar scale; a zero value pads neither end.
func TestTrayRowPaddingPadsBothEnds(t *testing.T) {
	cfg := config.Defaults()
	cfg.Systray.InternalPadding = config.Px(6)
	if got, want := TrayRowPadding(cfg), (render.Insets{Right: 6, Left: 6}); got != want {
		t.Errorf("a horizontal bar's tray padding = %+v, want %+v", got, want)
	}
	cfg.Bar.Location, cfg.Bar.Scale = config.LocationLeft, 2
	cfg.Systray.InternalPadding = config.Scale(0.5)
	want := render.Insets{Top: 16, Bottom: 16}
	if got := TrayRowPadding(cfg); got != want {
		t.Errorf("a vertical bar's tray padding at scale 2 = %+v, want %+v", got, want)
	}
	cfg.Systray.InternalPadding = config.Size{}
	if got := TrayRowPadding(cfg); !got.Zero() {
		t.Errorf("a zero internal-padding gives %+v, want no padding", got)
	}
}
