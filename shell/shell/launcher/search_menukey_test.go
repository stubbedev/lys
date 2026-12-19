package launcher

import (
	"slices"
	"testing"
)

func TestTheMenuKeysOpenTheSelectedRowsActions(t *testing.T) {
	for _, key := range []string{"Menu", "Shift+F10"} {
		t.Run(key, func(t *testing.T) {
			h := newPanelHarness(t)
			p, _ := h.openPanel()
			h.typed(p, "alpha")
			h.waitTitles(p, "Alpha Docs", "Alpha Issues", webRow("alpha"))
			h.key("Down")
			if !h.key(key) {
				t.Fatalf("%s did not reach the panel", key)
			}
			h.until("the actions", func() bool { return p.depth == 1 })
			if got := p.rowTitles(); !slices.Contains(got, "Copy URL") {
				t.Errorf("%s opened %v, want Alpha Issues' actions", key, got)
			}
		})
	}
}
