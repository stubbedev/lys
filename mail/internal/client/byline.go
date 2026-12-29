package client

import (
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
)

// senderW is the room the name of a sender has before a button beside it keeps
// its words.
const senderW = 200

// byline is whom a message is from and to, with the buttons that answer it. Where
// it is narrow the last of them lose their words first.
type byline struct {
	*widget.Box
	actions *widget.Box
	answers []*wordedButton
	least   int
	width   int
}

func (b *byline) Arrange(r render.Rect) {
	if r.W != b.width {
		b.width = r.W
		b.fit(r.W)
	}
	b.Box.Arrange(r)
}

func (b *byline) fit(width int) {
	for worded := len(b.answers); worded >= 0; worded-- {
		for i, a := range b.answers {
			a.show(i < worded)
		}
		if width-b.actions.Measure(widget.Row, widget.Unknown).Nat >= b.least {
			return
		}
	}
}
