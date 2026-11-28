package harness

import (
	"image"
	"testing"
	"time"

	"github.com/stubbedev/lys/wm/internal/backend"
	"github.com/stubbedev/lys/wm/internal/backend/headless"
	"github.com/stubbedev/lys/wm/internal/compositor"
	clcd "github.com/stubbedev/lys/wm/internal/protocol/client/lyscommitdeadline"
	"github.com/stubbedev/lys/wm/internal/testclient"
	"github.com/stubbedev/lys/wm/internal/wm"
)

var halfRate = backend.Mode{Size: small.Size, RefreshMHz: 30000}

type leads struct{ got []uint32 }

func (l *leads) Lead(_ *clcd.LysCommitDeadlineV1, nsec uint32) error {
	l.got = append(l.got, nsec)
	return nil
}

func (l *leads) last() uint32 {
	if len(l.got) == 0 {
		return 0
	}
	return l.got[len(l.got)-1]
}

func TestACommitDeadlineFollowsTheOutputsLatchAcrossAModeChange(t *testing.T) {
	t.Parallel()
	var cfg compositor.Config
	h := StartWith(t, func(c *compositor.Config) { cfg = *c })
	h.Do(func(b *headless.Backend, _ *compositor.Compositor) error {
		_, err := b.AddOutput(small, halfRate)
		return err
	})
	c := testclient.Connect(t, h.Socket())
	m, err := clcd.NewLysCommitDeadlineManagerV1(c.Display, 1)
	if err != nil {
		t.Fatal(err)
	}
	c.Bind(m)
	w := c.Window("paced", quadrants)
	shown := &leads{}
	if _, err := m.GetDeadline(shown, w.Surface); err != nil {
		t.Fatal(err)
	}
	hidden := &leads{}
	if _, err := m.GetDeadline(hidden, c.Surface()); err != nil {
		t.Fatal(err)
	}
	near := func(lead uint32, latch time.Duration) bool {
		d := time.Duration(lead)
		return d >= latch && d < latch+250*time.Microsecond
	}
	half60, half30 := small.Interval()/2, halfRate.Interval()/2
	c.DispatchUntil("the shown surface's lead", func() bool { return len(shown.got) > 0 })
	if !near(shown.got[0], half60) {
		t.Fatalf("lead %d ns on a 60 Hz output that latches half a refresh ahead, want %v rounded up to a quarter millisecond", shown.got[0], half60)
	}
	for range 4 {
		if err := w.Redraw(); err != nil {
			t.Fatal(err)
		}
		c.Sync()
	}
	if len(shown.got) != 1 {
		t.Fatalf("leads %v while the latch stood, want it sent once", shown.got)
	}
	child := c.Surface()
	if _, err := c.Subcompositor.GetSubsurface(child, w.Surface); err != nil {
		t.Fatal(err)
	}
	still := &leads{}
	if _, err := m.GetDeadline(still, child); err != nil {
		t.Fatal(err)
	}
	replace(t, c, child, image.Pt(8, 8), testclient.Fill(0xff, 0, 0))
	c.DispatchUntil("the subsurface's lead", func() bool {
		return len(still.got) > 0
	})
	cfg.Outputs = compositor.OutputRules{Named: []compositor.OutputRule{{Match: wm.OutputMatch{Name: "HEADLESS-1"}, Mode: compositor.ExactMode{Size: image.Pt(160, 100), RefreshMHz: halfRate.RefreshMHz}}}}
	h.Do(func(_ *headless.Backend, comp *compositor.Compositor) error { return comp.Reconfigure(cfg) })
	c.DispatchUntil("the lead at the new mode", func() bool {
		if err := w.Redraw(); err != nil {
			t.Fatal(err)
		}
		return near(shown.last(), half30)
	})
	if len(hidden.got) != 0 {
		t.Errorf("a surface never presented got leads %v", hidden.got)
	}
	if len(still.got) != 1 {
		t.Fatalf("leads %v to a subsurface that committed nothing since its first, want none while it is idle", still.got)
	}
	replace(t, c, child, image.Pt(8, 8), testclient.Fill(0, 0xff, 0))
	c.DispatchUntil("the subsurface's lead once it commits again", func() bool {
		return near(still.last(), half30)
	})
}
