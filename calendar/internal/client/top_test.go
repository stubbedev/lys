package client

import (
	"testing"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
)

func TestWhatIsShorterThanItsPlaceStartsAtTheTopOfIt(t *testing.T) {
	hs := newHarness(t, aWeek(t)).start()
	hs.do(func() {
		hs.c.sheetBody.Append(widget.NewSpacer(10, 10), false)
		hs.c.sheet.SetOpen(true)
	})
	for name, w := range map[string]*widget.Box{"the calendars": hs.c.side.rows, "an event": hs.c.sheetBody.Box} {
		top := func(height int) (y int) {
			hs.run(func() {
				widget.ArrangeOwn(hs.c.Root(), render.Rect{W: windowWidth, H: height})
				y = w.Bounds().Y
			})
			return y
		}
		if at, tall := top(2000), top(3000); at != tall {
			t.Errorf("%s: at %d in a window of 2000, %d in one of 3000", name, at, tall)
		}
	}
}
