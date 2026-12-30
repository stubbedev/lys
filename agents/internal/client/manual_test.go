package client

import (
	"testing"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/servicetest"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/desktop/shell/windowtest"
	"github.com/stubbedev/lys/ui/widget"
)

func TestTheManualShowsTheWindow(t *testing.T) {
	treetest.BundledIcons(t)
	windowtest.ForTheManual(t, func(t *testing.T, name func(string) string, style func(*config.StylingConfig)) {
		hs := newHarness(t, servicetest.ForTheManual, setup{style: style, faces: treetest.ShippedFaces(t), memory: Remembered{Session: servicetest.Knots}})
		win := hs.StillFrames(hs.c.Root(), windowWidth, windowHeight)
		win.SetScale(windowtest.ManualScale)
		hs.shows(servicetest.Knots)
		hs.Do(hs.c.page.takeKeyboard)
		win.Draw()
		hs.Do(func() { hs.c.page.talk.lines.View.End() })
		win.Draw()
		win.Within("the window", hs.c.Root())
		win.Shot(nil, name("agents"))
	})
}

// weatherBrings is what the project of the manual's pictures comes with.
func weatherBrings() agentsapi.Brings {
	return agentsapi.Brings{Digest: "d1", Things: []agentsapi.Brought{
		{Kind: agentsapi.BroughtServer, Name: "stations", Path: servicetest.Weather + "/.mcp.json", Text: "stations-mcp --read-only"},
		{Kind: agentsapi.BroughtHook, Name: "Stop", Path: servicetest.Weather + "/.lys/hooks.json", Text: "gofmt -l ."},
		{Kind: agentsapi.BroughtCommand, Name: "release", Path: servicetest.Weather + "/.lys/commands/release.md", Text: "Write the notes of the release from the commits since the last tag."},
	}}
}

func TestTheManualShowsTheReviewOfAProject(t *testing.T) {
	treetest.BundledIcons(t)
	windowtest.ForTheManual(t, func(t *testing.T, name func(string) string, style func(*config.StylingConfig)) {
		hs := newHarness(t, func(s *servicetest.Service) {
			s.Has(servicetest.Weather, servicetest.Knots, "Wind in knots", 0)
			s.Brought = weatherBrings()
		}, setup{style: style, faces: treetest.ShippedFaces(t), memory: Remembered{Session: servicetest.Knots}})
		hs.shows(servicetest.Knots)
		trust := hs.composer().trust
		hs.until("the line over the field", func() bool { return trust.root.Visible() })
		hs.Do(func() { hs.c.review(trust.of, trust.root) })
		hs.until("the review", func() bool { return len(hs.Popovers) > 0 })
		card := hs.cardOpened()
		var size widget.Size
		hs.Run(func() { size = widget.SizeWithinAsChild(card, widget.Size{W: cardW, H: 1000}) })
		of := hs.StillFrames(card, cardW, size.H)
		of.SetScale(windowtest.ManualScale)
		of.Within("the review", card)
		of.Shot(nil, name("agents-review"))
	})
}
