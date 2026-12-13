package popups

import (
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"

	"github.com/stubbedev/lys/shell/service/notifications"
)

// framed is the surface after a burst from three apps, three settled
// stacks, hosted in a frame driver at the owner's scale through the GPU
// path's recording and drawn until it rests.
func framed(t *testing.T) (*surface, *treetest.Frames) {
	t.Helper()
	s := newSurface(t, config.Defaults().Notification)
	for _, app := range []string{"mail", "chat", "calendar"} {
		for i := range 2 {
			s.notify(app, app+" "+string(rune('A'+i)))
		}
	}
	s.sync()
	if len(s.p.stacks) != 3 {
		t.Fatalf("%d stacks, want 3", len(s.p.stacks))
	}
	size := widget.SizeWithin(s.host, widget.Size{W: surfaceW, H: surfaceH})
	d := treetest.NewFrames(treetest.DrawRecorded)
	d.Start(t, s.host, size.W, size.H, treetest.ReportSizes[0].Num, render.Color(0))
	d.Settle(t, 4)
	return s, d
}

// The popups at rest repaint nothing, and replacing the front card's
// summary repaints that card alone: every arrange of the surface
// repainted every card (SwipeDismiss invalidated on every arrange,
// 310,590 device px a frame at rest) and the cards' own backdrop-filter
// widened every change across the stacks (488,808 px for the summary),
// where the compositor already blurs behind the surface (#777). The
// frames show what painting the surface whole would. It counts work,
// never time.
func TestPopupsRepaintOnlyWhatChanged(t *testing.T) {
	s, d := framed(t)
	rest := d.Run(t, "at rest", 8, nil)
	if got := treetest.Max(rest, func(f treetest.FrameStat) int { return f.Painted }); got != 0 {
		t.Errorf("the popups at rest paint %d device px in a frame, want none", got)
	}
	front := s.p.stacks[0].front()
	s.clock.Advance(1)
	s.svc.Receive(notifications.Request{AppName: front.shown.AppName, ReplacesID: front.id, Summary: "Replaced summary", Body: "body of " + front.shown.Summary, ExpireTimeout: -1})
	s.p.sync()
	if s.p.stacks[0].front() != front || front.shown.Summary != "Replaced summary" {
		t.Fatal("the replacement did not update the front card in place")
	}
	step := d.Frame(t)
	card := d.DeviceRect(front.Root.Bounds())
	if step.Painted == 0 || step.Painted > card.W*card.H {
		t.Errorf("replacing the front card's summary paints %d device px, want some and at most the card's %d", step.Painted, card.W*card.H)
	}
	d.CheckWhole(t)
}
