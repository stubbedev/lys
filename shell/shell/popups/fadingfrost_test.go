package popups

import (
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/apptheme"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/ui/anim"
	"github.com/stubbedev/lys/ui/widget"
)

const frostApart = 4

func newMovingSurface(t *testing.T) (*surface, func(time.Duration)) {
	t.Helper()
	p, svc, fake := newClockedPopups(t, config.DefaultsNotification())
	t.Setenv(xdg.ConfigHomeEnv, t.TempDir())
	p.sheet = apptheme.New(p.cfg).Sheet
	s := &surface{t: t, p: p, svc: svc, clock: fake}
	host, list := p.newHost()
	now := time.Unix(1750000000, 0)
	clock := anim.NewClock(func() time.Time { return now })
	t.Cleanup(widget.Host(host, clock))
	p.root, s.host = list, host
	p.layout()
	s.layout()
	return s, func(d time.Duration) {
		now = now.Add(d)
		clock.Tick(now)
		s.layout()
		widget.AttachAnimations(clock)
		widget.CollectDamage(s.host)
		s.paint()
	}
}

func TestALeavingCardsFrostFadesApartFromTheStack(t *testing.T) {
	s, advance := newMovingSurface(t)
	stay := s.notify("mail", "Stays")
	leave := s.notify("chat", "Leaves")
	s.sync()
	for range 60 {
		advance(motionFrame)
	}
	if _, fading := widget.BackdropLayers(s.host, frostApart); len(fading) != 0 {
		t.Fatalf("cards at rest fade %d frosts apart", len(fading))
	}
	leaving := s.card(leave)
	s.svc.DismissPopup(leave)
	s.sync()
	advance(motionFrame)
	advance(2 * motionFrame)
	p := leaving.rev.Progress()
	if p <= 0 || p >= 1 {
		t.Fatalf("the card's exit stands at %v, not mid-way", p)
	}
	rest, fading := widget.BackdropLayers(s.host, frostApart)
	if len(fading) != 1 {
		t.Fatalf("%d frosts fade apart, want the leaving card's", len(fading))
	}
	if fading[0].Alpha != p {
		t.Errorf("the leaving card's frost is at %v, want its exit's %v", fading[0].Alpha, p)
	}
	if want := leaving.rev.BackdropRegion(); len(want) == 0 || !slices.Equal(fading[0].Shape, want) {
		t.Errorf("the leaving card's frost covers %v, want where its exit draws it %v", fading[0].Shape, want)
	}
	if want := widget.BackdropRegion(s.stackOf(stay).root); !slices.Equal(rest, want) {
		t.Errorf("the surface's region %v, want the staying stack's %v", rest, want)
	}
	if whole, _ := widget.BackdropLayers(s.host, 0); len(whole) <= len(rest) {
		t.Errorf("with no frost apart the region %v leaves the leaving card out", whole)
	}
	leaving.rev.Finish()
	s.layout()
	if _, fading := widget.BackdropLayers(s.host, frostApart); len(fading) != 0 {
		t.Errorf("the card gone, %d frosts still fade apart", len(fading))
	}
}

func TestACardLeavingWithoutMotionFadesNoFrostApart(t *testing.T) {
	s := newSurface(t, config.DefaultsNotification())
	s.notify("mail", "Stays")
	leave := s.notify("chat", "Leaves")
	s.sync()
	s.svc.DismissPopup(leave)
	s.sync()
	if _, fading := widget.BackdropLayers(s.host, frostApart); len(fading) != 0 {
		t.Errorf("a card snapping away faded %d frosts apart", len(fading))
	}
}
