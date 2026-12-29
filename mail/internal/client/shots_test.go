package client

import (
	"fmt"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

type look struct {
	name  string
	style func(*config.StylingConfig)
}

var looks = []look{
	{"dark", func(s *config.StylingConfig) { s.Appearance = config.AppearanceDark }},
	{"light", func(s *config.StylingConfig) {
		s.Appearance, s.PaletteBaseTheme = config.AppearanceLight, "gruvbox-dark"
	}},
}

var scales = []config.ScaleFactor{1, 2}

func (hs *harness) panes() map[string]*widget.Box {
	panes := map[string]*widget.Box{"sidebar": hs.c.side.root, "list": hs.c.messages.root, "reader": hs.c.reader.root}
	if m := hs.c.composer; m != nil {
		panes["compose"] = m.root.Box
	}
	return panes
}

// Every pane lays out inside the window in light and dark themes at
// scale 1 and 2, each label inside its pane; with LYS_TEST_SHOTS set
// each pane is saved for a person to look at.
func TestEveryPaneLaysOutInsideItsBoundsInLightAndDarkAtTwoScales(t *testing.T) {
	for _, l := range looks {
		for _, scale := range scales {
			t.Run(fmt.Sprintf("%s-%v", l.name, scale), func(t *testing.T) {
				f := readingMessages(twoAccounts(t))
				f.contacts = known()
				f.compose().identities = []mailapi.Identity{work}
				f.compose().envelopes[3] = mailapi.Envelope{
					ID: 3, Account: "work", Folder: mailapi.Inbox, Date: now.Unix(), Subject: "Re: Compilers",
					From: mailapi.Address{Name: "Grace", Addr: "grace@example.org"}, To: []mailapi.Address{{Name: "Ada", Addr: "ada@work.example"}},
				}
				hs := newHarnessRemembering(t, f, func(s *config.StylingConfig) {
					l.style(s)
					s.Scale = scale
				}, remembering(t, Remembered{Sidebar: SidebarShown, Filter: listFilter{Period: lastWeek}}))
				hs.start()
				hs.pickMessage(t, "Re: Compilers")
				w, h := int(1280*scale), int(800*scale)
				win := newFrameWindow(t, hs, w, h)
				r := hs.c.reader
				win.settle(t, "the message", func() bool { return r.view.Document() != nil })
				for range 10 {
					hs.run(func() { win.d.Frame(t) })
				}
				suffix := fmt.Sprintf("-%s-%vx.png", l.name, scale)
				win.shot(t, "window"+suffix, render.Rect{W: w, H: h})
				hs.key(nil, 'n', app.ModCtrl)
				m := hs.composing(t)
				hs.do(func() { m.to.Input.SetText("Grace Hopper <grace@navy.example>, alan@example.net, gr") })
				hs.composeKey(m, 'c', app.ModCtrl|app.ModShift)
				for range 10 {
					hs.run(func() { win.d.Frame(t) })
				}
				win.shot(t, "window-writing"+suffix, render.Rect{W: w, H: h})
				for name, p := range hs.panes() {
					var b render.Rect
					hs.run(func() {
						b = p.Bounds()
						for _, label := range treetest.All[*widget.Label](p) {
							lb := label.Bounds()
							if !label.Visible() || lb.W == 0 || lb.H == 0 {
								continue
							}
							if lb.X < b.X || lb.Y < b.Y || lb.X+lb.W > b.X+b.W {
								t.Errorf("%s: %q lies at %+v outside its pane at %+v", name, label.Text(), lb, b)
							}
						}
					})
					win.shot(t, name+suffix, b)
				}
			})
		}
	}
}
