package sharepicker

import (
	"testing"

	"github.com/stubbedev/lys/desktop/swaytest"
	"github.com/stubbedev/lys/lib/capture"
	"github.com/stubbedev/lys/shell/service/sharepreview"
)

// Real previews of a private headless sway without a window.
func TestHeadlessPreviews(t *testing.T) {
	swaytest.Start(t)
	c, err := capture.Connect()
	if err != nil {
		t.Fatal(err)
	}
	infos := outputInfos(c.Outputs())
	_ = c.Close()
	if len(infos) == 0 {
		t.Fatal("no outputs")
	}
	img, err := outputThumb(infos[0].name, 100)
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); min(b.Dx(), b.Dy()) != 100 {
		t.Fatalf("preview %v, want the smaller side at 100", b)
	}
	if _, err := outputThumb("NOPE-1", 100); err == nil {
		t.Fatal("a missing output previewed")
	}
	if _, err := sharepreview.WindowThumb(sharepreview.Toplevel{Class: "no.such.app", Title: "x"}, 100); err == nil {
		t.Fatal("a missing window previewed")
	}
	if got := fallbackToplevels(); len(got) != 0 {
		t.Errorf("a compositor without a window lists %+v", got)
	}
}
