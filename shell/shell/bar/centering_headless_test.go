package bar

import (
	"bytes"
	"fmt"
	"image"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/swaytest"
	"github.com/stubbedev/lys/lib/capture"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/wltest"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/shell/service/mail"
	"github.com/stubbedev/lys/shell/shell/quicklook"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

// framedCards rings every dropdown's card in menuInk alone and drops its
// shadow, so the ink's bounds on the screen are the card's.
const framedCards = `
popover.background { border: 2px solid #2050a0; border-radius: 0; box-shadow: none; }`

// cardInk is where menuInk lies in f. It searches the bytes captured:
// converting every frame to an image took the race detector most of these
// tests' time.
func cardInk(t *testing.T, f *capture.Frame) render.Rect {
	t.Helper()
	var ink []byte
	switch f.Format {
	case capture.FormatXRGB8888, capture.FormatARGB8888:
		ink = []byte{menuInk.B(), menuInk.G(), menuInk.R()}
	case capture.FormatXBGR8888, capture.FormatABGR8888:
		ink = []byte{menuInk.R(), menuInk.G(), menuInk.B()}
	default:
		t.Fatalf("the compositor's captures are %v", f.Format)
	}
	const pixel = 4
	from, to := image.Pt(f.Width, f.Height), image.Point{}
	for i := range f.Height {
		row := f.Data[i*f.Stride:][:f.Width*pixel]
		first, last := bytes.Index(row, ink), bytes.LastIndex(row, ink)
		for first >= 0 && first%pixel != 0 {
			next := bytes.Index(row[first+1:], ink)
			if next < 0 {
				first = -1
				break
			}
			first += 1 + next
		}
		if first < 0 {
			continue
		}
		for last%pixel != 0 {
			last = bytes.LastIndex(row[:last+len(ink)-1], ink)
		}
		y := i
		if f.YInvert {
			y = f.Height - 1 - i
		}
		from.X, from.Y = min(from.X, first/pixel), min(from.Y, y)
		to.X, to.Y = max(to.X, last/pixel+1), max(to.Y, y+1)
	}
	if to.X <= from.X {
		return render.Rect{}
	}
	return render.Rect{X: from.X, Y: from.Y, W: to.X - from.X, H: to.Y - from.Y}
}

// cardScreen watches the open dropdown of one bar as the compositor shows
// it.
type cardScreen struct {
	t      *testing.T
	h      *headlessBar
	loc    config.Location
	client *capture.Client
	size   image.Point
}

func newCardScreen(t *testing.T, cfg *config.Config, layout config.BarLayout, fill ...func(*ModuleContext)) *cardScreen {
	t.Helper()
	swaytest.Start(t)
	t.Cleanup(widget.AddStylesheet(framedCards, widget.StylePriorityUser).Remove)
	cfg.Bar.DropdownAutohide = false
	s := &cardScreen{t: t, h: openHeadlessBar(t, cfg, layout, fill...), loc: cfg.Bar.Location}
	client, err := capture.Connect()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	s.client = client
	f := s.shot()
	s.size = image.Pt(f.Width, f.Height)
	return s
}

func (s *cardScreen) shot() *capture.Frame {
	s.t.Helper()
	f, err := s.client.CaptureOutput(s.client.Outputs()[0], capture.Options{})
	if err != nil {
		s.t.Fatal(err)
	}
	return f
}

// card is where the open dropdown's card shows.
func (s *cardScreen) card() render.Rect {
	s.t.Helper()
	return cardInk(s.t, s.shot())
}

// icon is where btn shows on the screen.
func (s *cardScreen) icon(btn *barButton) render.Rect {
	var at render.Rect
	doOn(s.h.app, func() {
		at = btn.Bounds()
		w, h := s.h.bar.layer.Size()
		switch s.loc {
		case config.LocationBottom:
			at.Y += s.size.Y - h
		case config.LocationRight:
			at.X += s.size.X - w
		}
	})
	return at
}

// offCentre is how far a card at card is from where it belongs beside
// icon, along the bar, in half pixels, and its distance from icon.
func (s *cardScreen) offCentre(card, icon render.Rect) (halves, gap int) {
	at, extent, mid, room := card.X, card.W, 2*icon.X+icon.W, s.size.X
	switch s.loc {
	case config.LocationTop:
		gap = card.Y - icon.Y - icon.H
	case config.LocationBottom:
		gap = icon.Y - card.Y - card.H
	case config.LocationLeft:
		gap = card.X - icon.X - icon.W
	default:
		gap = icon.X - card.X - card.W
	}
	if s.loc == config.LocationLeft || s.loc == config.LocationRight {
		at, extent, mid, room = card.Y, card.H, 2*icon.Y+icon.H, s.size.Y
	}
	return 2*at - max(0, min(mid-extent, 2*(room-extent))), gap
}

// settled waits until btn's dropdown rests where it belongs and returns
// its card.
func (s *cardScreen) settled(what string, btn *barButton, gap int) render.Rect {
	s.t.Helper()
	var card render.Rect
	wltest.Eventually(s.t, what, func() error {
		icon := s.icon(btn)
		before := card
		card = s.card()
		if card.Empty() || card != before {
			return fmt.Errorf("the card moves: %v after %v", card, before)
		}
		if off, g := s.offCentre(card, icon); max(off, -off) > 1 || g != gap {
			return fmt.Errorf("the card rests at %v, %+d/2 px off the icon at %v and %d px away, want it centred and %d away", card, off, icon, g, gap)
		}
		return nil
	})
	return card
}

// throughFrames runs act, which leaves the icon where it is, and holds
// every frame the compositor shows until the card rests at another size
// to the icon.
func (s *cardScreen) throughFrames(what string, btn *barButton, gap int, act func()) {
	s.t.Helper()
	icon := s.icon(btn)
	start := s.card()
	doOn(s.h.app, act)
	last, same := start, 0
	for deadline := time.Now().Add(5 * time.Second); same < 4; {
		if time.Now().After(deadline) {
			s.t.Errorf("%s: the card still shows at %v", what, last)
			return
		}
		card := s.card()
		if off, g := s.offCentre(card, icon); max(off, -off) > 1 || g != gap {
			s.t.Errorf("%s: a frame shows the card at %v, %+d/2 px off the icon at %v and %d px away, want it centred and %d away", what, card, off, icon, g, gap)
			return
		}
		if card == last && card != start {
			same++
		} else {
			same = 0
		}
		last = card
	}
}

// barEdges is the edges of the output a bar lies on.
func barEdges() []config.Location {
	return []config.Location{config.LocationTop, config.LocationBottom, config.LocationLeft, config.LocationRight}
}

// Every dropdown stands on its icon's middle on every edge of the output,
// as it opens and in every frame of a change of its size, and comes along
// when the icon moves. The springs take their time, so in motion each edge
// has its share of the dropdowns.
func TestHeadlessDropdownsStayCentredUnderTheirIcon(t *testing.T) {
	clock := []config.BarItem{{Module: config.ModuleClock}}
	edges := barEdges()
	for edge, loc := range edges {
		for name, tc := range map[string]struct {
			cfg         *config.Config
			first, step int
		}{
			"at once":   {config.Defaults(), 0, 1},
			"in motion": {movingDropdowns(), edge, len(edges)},
		} {
			t.Run(fmt.Sprintf("%s %s", loc, name), func(t *testing.T) {
				cfg := tc.cfg
				cfg.Bar.Location, cfg.Bar.DropdownFreezeLabel = loc, false
				s := newCardScreen(t, cfg, config.BarLayout{Monitor: "*", Left: clock, Center: clock, Right: clock})
				btn := s.h.buttons(3)[1]
				reg := s.h.rt.ctx.Dropdowns
				names := reg.Names()
				slices.Sort(names)
				for i := tc.first; i < len(names); i += tc.step {
					s.checkDropdown(reg, names[i], btn)
				}
			})
		}
	}
}

func (s *cardScreen) checkDropdown(reg *dropdownRegistry, name config.Dropdown, btn *barButton) {
	s.t.Helper()
	gap := widget.PopoverGap()
	var pop *app.Popover
	var err error
	doOn(s.h.app, func() { pop, err = reg.popup(s.h.output.Name, name, btn, openedByAnchor) })
	if err != nil {
		s.t.Errorf("%s: %v", name, err)
		return
	}
	defer doOn(s.h.app, func() { pop.Close(); reg.release() })
	card := s.settled(string(name)+" opened", btn, gap)
	content, ok := reg.instances[name].content.(interface{ SetSizeRequest(w, h int) })
	if !ok {
		s.t.Fatalf("%s: %T takes no size request", name, reg.instances[name].content)
	}
	for _, step := range []struct {
		what string
		w, h int
	}{{"wider", card.W + 80, 0}, {"narrower", 0, 0}, {"taller", 0, card.H + 60}, {"shorter", 0, 0}} {
		s.throughFrames(fmt.Sprintf("%s %s", name, step.what), btn, gap, func() { content.SetSizeRequest(step.w, step.h) })
	}
	text := ""
	doOn(s.h.app, func() { text = btn.Text(); btn.SetLabel(text + " and then some") })
	s.settled(string(name)+" under a wider icon", btn, gap)
	doOn(s.h.app, func() { btn.SetLabel(text) })
	s.settled(string(name)+" under its icon again", btn, gap)
}

// An icon at the bar's end keeps its dropdown as near its middle as the
// output's edge lets it be.
func TestHeadlessADropdownStopsAtTheOutputsEdge(t *testing.T) {
	clock := config.BarItem{Module: config.ModuleClock}
	for _, loc := range barEdges() {
		t.Run(string(loc), func(t *testing.T) {
			cfg := movingDropdowns()
			cfg.Bar.Location = loc
			s := newCardScreen(t, cfg, config.BarLayout{Monitor: "*", Right: []config.BarItem{clock, clock, clock}})
			s.checkDropdown(s.h.rt.ctx.Dropdowns, config.DropdownCalendar, s.h.buttons(3)[2])
		})
	}
}

// A size set in the config reaches the dropdown that is open: its card takes
// the new width and height where it stands, wider and narrower, centred
// under its icon.
func TestHeadlessAnOpenDropdownTakesItsNewSize(t *testing.T) {
	clock := config.BarItem{Module: config.ModuleClock}
	cfg := config.Defaults()
	s := newCardScreen(t, cfg, config.BarLayout{Monitor: "*", Center: []config.BarItem{clock}})
	btn := s.h.buttons(1)[0]
	reg := s.h.rt.ctx.Dropdowns
	var pop *app.Popover
	var err error
	doOn(s.h.app, func() { pop, err = reg.popup(s.h.output.Name, config.DropdownCalendar, btn, openedByAnchor) })
	if err != nil {
		t.Fatal(err)
	}
	gap := widget.PopoverGap()
	opened := s.settled("the calendar opened", btn, gap)
	for _, by := range []int{160, 40, 90} {
		want := opened.W + by
		width := config.Px(float32(want))
		resized := *s.h.rt.ctx.Config
		resized.Dropdowns.Calendar.Width = &width
		doOn(s.h.app, func() { reg.setConfig(&resized) })
		wltest.Eventually(t, fmt.Sprintf("the card growing to %d", want), func() error {
			if card := s.card(); card.W != want {
				return fmt.Errorf("the card is %d wide", card.W)
			}
			return nil
		})
		s.settled(fmt.Sprintf("the calendar %d wide", want), btn, gap)
	}
	if pop.Closed() {
		t.Error("the new size closed the dropdown")
	}
}

// All mail read with the mail dropdown open: it narrows, its neighbours
// may move, and the icon, which hide-when-zero hides, stays until the
// dropdown closes, which rests centred under it.
func TestHeadlessTheMailDropdownStaysCentredAsTheMailIsRead(t *testing.T) {
	for name, cfg := range map[string]*config.Config{"at once": config.Defaults(), "in motion": movingDropdowns()} {
		t.Run(name, func(t *testing.T) {
			clock := config.BarItem{Module: config.ModuleClock}
			var backend *liveMail
			s := newCardScreen(t, cfg, config.BarLayout{Monitor: "*", Right: []config.BarItem{{Module: config.ModuleMail}, clock, clock, clock}}, func(ctx *ModuleContext) {
				var list []mailapi.Summary
				for i := range 12 {
					list = append(list, peekMessage(int64(i+1), ctx.Clock.Now().Add(-time.Hour).Unix(), layoutSender, layoutSubject, "Björn Langfeldt mentioned you on KON-14777"))
				}
				ctx.Mail, backend = liveMailService(t, cfg.Mail, staticMail{
					unread:   12,
					accounts: []mailapi.Account{{ID: "work", Name: "Work", State: mailapi.StateOnline}},
					newest:   map[string][]mailapi.Summary{"work/INBOX": list},
				})
				ctx.MailLook = func([]quicklook.Message, int) {}
			})
			btn := s.h.buttons(4)[0]
			reg := s.h.rt.ctx.Dropdowns
			open := func() (pop *app.Popover) {
				var err error
				doOn(s.h.app, func() { pop, err = reg.popup(s.h.output.Name, config.DropdownMail, btn, openedByAnchor) })
				if err != nil {
					t.Fatal(err)
				}
				return pop
			}
			gap := widget.PopoverGap()
			pop := open()
			s.settled("the mail dropdown", btn, gap)
			view := reg.instances[config.DropdownMail].panel.child.(*mailView)
			toggle(s.h.rt.ctx, sectionNamed(t, view, "Work"))
			s.settled("its section open", btn, gap)
			doOn(s.h.app, func() { pop.Close() })
			pop = open()
			unread := s.settled("opened again, its section open", btn, gap)
			icon := s.icon(btn)

			backend.set(func(st *staticMail) { st.newest["work/INBOX"], st.unread = nil, 0 })
			backend.send(mail.CountsChanged{Account: "work", Folder: mailapi.Inbox, Unread: 0})
			wltest.Eventually(t, "the messages going", func() error {
				if card := s.card(); card == unread {
					return fmt.Errorf("the card still shows at %v", card)
				}
				return nil
			})
			s.settled("all read", btn, gap)
			if now := s.icon(btn); now != icon {
				t.Errorf("with its dropdown open the mail icon went from %v to %v", icon, now)
			}
			doOn(s.h.app, func() { pop.Close() })
			wltest.Eventually(t, "the icon going with its dropdown", func() error {
				if at := s.icon(btn); !at.Empty() {
					return fmt.Errorf("it still shows at %v", at)
				}
				return nil
			})
		})
	}
}
