package client

import (
	"fmt"
	"testing"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/desktop/shell/windowtest"
	"github.com/stubbedev/lys/ui/anim"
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

// goldens are the shots that are held to what they were.
var goldens = windowtest.Goldens{
	"window-dark-1120": true, "window-light-1120": true, "window-light-480": true, "sidebar-dark-480": true, "empty-light-1120": true,
}

// desk is that of someone who has agents at work.
func desk(s *served) {
	s.has(home("dotfiles"), "d1", "Sort the shell aliases", 400*time.Hour)
	s.has(home("work/site"), "w1", "Colors of the new header", 3*time.Hour)
	s.has(home("work/site"), "w2", "Why the images load twice", 26*time.Hour)
	s.happens("w1", begins)
	s.has(home("lys"), "l1", "Rounding of the tooltip at 125 %", 4*time.Minute)
	s.has(home("lys"), "l2", "Retry uploads on 503", 40*time.Minute)
	s.has(home("lys"), "l3", "Notes of the release", 5*time.Hour)
	s.has(home("lys"), "l4", "A test for the search in files with long names", 50*time.Hour)
	s.happens("l1", begins)
	s.happens("l2", begins, approval)
	s.session("l3", func(s *agentsapi.Session) { s.Failed = agentsapi.Errorf(agentsapi.CodeModel, "overloaded") })
}

func scaled(l look, scale config.ScaleFactor) func(*config.StylingConfig) {
	return func(s *config.StylingConfig) {
		l.style(s)
		s.Scale = scale
	}
}

// The window lays out at every width, in both schemes and at twice the scale;
// with LYS_TEST_SHOTS set each is saved to be looked at.
func TestTheWindowLaysOut(t *testing.T) {
	treetest.BundledIcons(t)
	for _, l := range looks {
		for _, size := range []struct {
			w, h  int
			scale config.ScaleFactor
		}{{windowWidth, windowHeight, 1}, {480, 700, 1}, {2 * windowWidth, 2 * windowHeight, 2}} {
			t.Run(fmt.Sprintf("%s-%d", l.name, size.w), func(t *testing.T) {
				hs := newHarness(t, talk, setup{style: scaled(l, size.scale), memory: Remembered{Session: "l1"}})
				win := hs.Frames(hs.c.Root(), size.w, size.h)
				win.SetMotion(anim.MotionNone)
				shot := func(name string) {
					t.Helper()
					win.Draw()
					win.Within(name, hs.c.Root())
					hs.Named(name, hs.c.Root())
					win.Shot(goldens, fmt.Sprintf("%s-%s-%d", name, l.name, size.w))
				}
				hs.until("the conversation", func() bool { return hs.c.page.talk.shown != nil })
				hs.Do(func() {
					hs.c.page.talk.lines.View.SetFolded("2.4", false)
					hs.c.page.talk.lines.View.Home()
				})
				shot("window")
				hs.Do(func() { hs.c.page.talk.lines.View.End() })
				shot("end")
				if size.w == 480 {
					hs.Do(func() { hs.c.panes.toggle(nil) })
					shot("sidebar")
				}
			})
		}
		hs := newHarness(t, func(*served) {}, setup{style: l.style})
		win := hs.Frames(hs.c.Root(), windowWidth, windowHeight)
		win.Within("empty", hs.c.Root())
		win.Shot(goldens, fmt.Sprintf("empty-%s-%d", l.name, windowWidth))
	}
}
