package bar

import (
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/ui/widget"
)

func TestDropdownCardsOwnTheirMotion(t *testing.T) {
	anchor := widget.NewBox(widget.Row, 0, 0)
	if pc := dropdownPopover(config.Defaults(), anchor, anchor, widget.Size{H: 1000}); !pc.OwnMotion {
		t.Error("a bar dropdown's popover takes the menus' motion on top of its card's own")
	}
}
