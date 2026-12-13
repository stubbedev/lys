package popup

import (
	"testing"

	"github.com/stubbedev/lys/lib/render"

	"github.com/stubbedev/lys/ui/internal/surfx"
	"github.com/stubbedev/lys/ui/internal/wlsession"
	"github.com/stubbedev/lys/ui/widget"
)

// shownRoot is a surface root whose content shows at shown, smaller
// than the surface holding it.
type shownRoot struct {
	*widget.Spacer
	shown render.Rect
}

func (r shownRoot) ShownRect() render.Rect { return r.shown }

// A popup takes input on its content as it shows, not on the room a
// surface held larger than the content keeps around it, which reaches
// what is beneath; it takes the whole surface while it catches all, and
// a dismissed popup reopens nothing.
func TestAPopupTakesInputOnlyWhereItsContentShows(t *testing.T) {
	p, _ := wireFreePopup(t, surfx.KindMenu)
	p.w, p.h, p.gutter = 300, 200, 8
	root := &shownRoot{Spacer: widget.NewSpacer(284, 184), shown: render.Rect{X: 58, Y: 8, W: 184, H: 90}}
	pc := p.NewPainter(wlsession.Unconnected(), nil, 0, root, render.RGB(0, 0, 0))
	pc.arrange(300, 200)
	if p.inputRect != root.shown {
		t.Errorf("held larger than its content, the popup takes input on %v, want the content's %v", p.inputRect, root.shown)
	}
	root.shown = render.Rect{X: 8, Y: 8, W: 284, H: 184}
	pc.arrange(300, 200)
	if p.inputRect != root.shown {
		t.Errorf("with the content filling it, the popup takes input on %v, want %v", p.inputRect, root.shown)
	}
	p.catchAll = true
	pc.arrange(300, 200)
	if want := (render.Rect{W: 300, H: 200}); p.inputRect != want {
		t.Errorf("catching all, the popup takes input on %v, want the whole surface", p.inputRect)
	}
	p.catchAll = false
	p.Dismiss()
	pc.arrange(300, 200)
	if want := (render.Rect{W: 300, H: 200}); p.inputRect != want {
		t.Errorf("a dismissed popup's frame moved its input to %v", p.inputRect)
	}
}
