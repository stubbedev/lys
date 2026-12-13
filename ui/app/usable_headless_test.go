package app_test

import (
	"testing"

	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/wltest"

	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/internal/headlesstest/inproc"
	"github.com/stubbedev/lys/ui/widget"
)

// usableBar is the thickness of the test's bar and of its zone.
const usableBar = 30

// An output's usable area is its size until a bar reserves an edge,
// less the bar's zone while it does, and its size again once it goes;
// a layer along the same edge that reserves nothing changes nothing
// (#886).
func TestHeadlessTheUsableAreaLeavesOutExclusiveZones(t *testing.T) {
	wltest.Require(t)
	reports := make(chan widget.Size, 8)
	type shown struct {
		a   *app.Application
		out *app.Output
	}
	ready := make(chan shown, 1)
	inproc.Show(t, func(a *app.Application, out *app.Output) error {
		a.Hold()
		_, err := a.WatchUsable(out, func(s widget.Size) { reports <- s })
		ready <- shown{a, out}
		return err
	})
	s := <-ready
	full := widget.Size{W: int(s.out.LogicalW), H: int(s.out.LogicalH)}
	next := func(what string) widget.Size {
		t.Helper()
		return waittest.For(t, reports, what)
	}
	if got := next("the first usable area"); got != full {
		t.Fatalf("the usable area of a bare output is %v, want its %v", got, full)
	}
	layer := func(zone int32) *app.LayerWindow {
		t.Helper()
		made := make(chan *app.LayerWindow, 1)
		failed := make(chan error, 1)
		s.a.Invoke(func() {
			w, err := s.a.NewLayer(app.LayerConfig{
				Output: s.out, Layer: app.LayerTop, Anchor: app.AnchorTop | app.AnchorLeft | app.AnchorRight,
				Height: usableBar, ExclusiveZone: zone, Root: widget.NewBox(widget.Column, 0, 0), Namespace: "lys-ui-usable-test",
			})
			if err != nil {
				failed <- err
				return
			}
			made <- w
		})
		select {
		case err := <-failed:
			t.Fatal(err)
		case w := <-made:
			waittest.Until(t, func() bool {
				usable := make(chan bool, 1)
				s.a.Invoke(func() { usable <- w.EnsureUsable() == nil })
				return <-usable
			}, "the layer's first configure")
			return w
		}
		return nil
	}
	plain := layer(0)
	bar := layer(usableBar)
	if got, want := next("the usable area beside the bar"), (widget.Size{W: full.W, H: full.H - usableBar}); got != want {
		t.Fatalf("with a %dpx bar and a layer that reserves nothing the usable area is %v, want %v", usableBar, got, want)
	}
	s.a.Invoke(bar.Close)
	if got := next("the usable area once the bar went"); got != full {
		t.Errorf("the bar gone, the usable area is %v, want the output's %v", got, full)
	}
	s.a.Invoke(plain.Close)
}
