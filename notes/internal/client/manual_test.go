package client

import (
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/desktop/shell/windowtest"
	"github.com/stubbedev/lys/notes/notesapi"
)

const move = `---
pinned: true
---
# Moving the bakery

The keys are ours on Monday, and the first bread is baked on Friday. #bakery

> [!IMPORTANT]
> The oven comes at eight. [Nora Lind](lys:contact/village/nora) lets the drivers in.

## Before the oven comes

- [x] Measure the door
- [ ] [Call the electrician](lys:todo/electrician), before [Thu, Dec 17](lys:day/2026-12-17)
- [ ] Clear the yard for the van
- [ ] Send everyone the [new recipe for rye](rye.md)

## Who carries what

| Day | What | Who |
| --- | --- | --- |
| Monday | Tables and shelves | Jonas |
| Tuesday | The mixer | Ana and Hugo |
| Wednesday | Flour, 40 sacks | Everyone |
`

func bakery(t *testing.T) func(*served) {
	return func(s *served) {
		for _, n := range []struct {
			id   notesapi.ID
			text string
			ago  time.Duration
		}{
			{"bakery/move.md", move, 12 * time.Minute},
			{"bakery/rye.md", "# New recipe for rye\n\nA sourdough of two days, 80 % rye and a spoon of honey. #bakery #recipes\n", 2 * time.Hour},
			{"bakery/opening.md", "# The opening\n\nMusic from ten, bread for all, and a word from the mayor. #bakery\n", 26 * time.Hour},
			{"home/garden.md", "# The garden in spring\n\nBeans along the wall, and the apple tree wants pruning. #garden\n", 50 * time.Hour},
			{"home/soup.md", "# Leek soup\n\nThree leeks, two potatoes and a little cream. #recipes\n", 74 * time.Hour},
			{"travel/coast.md", "# Walk along the coast\n\nFrom the harbour to the lighthouse, and back with the last ferry. #travel\n", 220 * time.Hour},
		} {
			s.written(t, n.id, n.text, n.ago)
		}
	}
}

func TestTheManualShowsTheWindow(t *testing.T) {
	treetest.BundledIcons(t)
	windowtest.ForTheManual(t, func(t *testing.T, name func(string) string, style func(*config.StylingConfig)) {
		hs := newHarness(t, bakery(t), setup{style: style, faces: treetest.ShippedFaces(t)})
		win := hs.StillFrames(hs.c.Root(), windowWidth, windowHeight)
		win.SetScale(windowtest.ManualScale)
		hs.Do(func() { hs.c.page.open("bakery/move.md") })
		hs.Do(hs.c.list.mark)
		win.Draw()
		win.Within("the window", hs.c.Root())
		win.Shot(nil, name("notes"))
	})
}
