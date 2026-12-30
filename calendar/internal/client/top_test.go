package client

import (
	"testing"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/ui/widget"
)

func TestWhatIsShorterThanItsPlaceStartsAtTheTopOfIt(t *testing.T) {
	hs := newHarness(t, aWeek(t)).start()
	hs.do(func() {
		hs.c.sheetBody.Append(widget.NewSpacer(10, 10), false)
		hs.c.sheet.SetOpen(true)
	})
	for name, w := range map[string]*widget.Box{"the calendars": hs.c.side.rows.Box, "an event": hs.c.sheetBody.Box} {
		top := func(height int) (y int) {
			hs.run(func() {
				widget.ArrangeOwn(hs.c.Root(), render.Rect{W: windowWidth, H: height})
				y = w.Bounds().Y
			})
			return y
		}
		waittest.Until(t, func() bool { return top(2000) == top(3000) }, name+" to start as high in a window of 2000 as in one of 3000")
	}
}
