package client

import (
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/shell/shell/keys"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"

	"github.com/stubbedev/lys/mail/mailto"
)

func (c *Client) OnKey() func(r *widget.Router, code uint32, mods app.Mods) {
	return keys.OnKey(c.cfg.KeySym, c.key)
}

func (c *Client) key(r *widget.Router, sym xkb.Keysym, mods app.Mods) {
	held := mods & (app.ModCtrl | app.ModAlt | app.ModSuper | app.ModShift)
	plain, ctrl, shift := held == 0, held == app.ModCtrl, held == app.ModShift
	ctrlShift := held == app.ModCtrl|app.ModShift
	focused := r.Focused()
	inList := focused == widget.Widget(c.messages.list)
	switch {
	case widget.Editable(focused):
	case ctrl && sym == 't':
		c.messages.flip()
	case ctrl && sym == 'f':
		c.focus(c.messages.search)
	case ctrl && sym == 'z':
		c.undo()
	case ctrl && sym == 'e':
		c.archive()
	case ctrl && sym == 'u':
		c.toggleRead()
	case ctrl && sym == 'k':
		c.toggleFlag()
	case ctrl && sym == 'm':
		c.moveTo()
	case ctrl && sym == 'n':
		c.compose(NewMessage(mailto.Mail{}))
	case ctrl && sym == 'r':
		c.answer(Reply)
	case ctrlShift && sym == 'r':
		c.answer(ReplyAll)
	case ctrl && sym == 'l':
		c.answer(Forward)
	case plain && sym == xkb.KeyDelete:
		c.trash()
	case shift && sym == xkb.KeyDelete:
		c.deleteForever()
	case plain && sym == xkb.KeyF5:
		c.sync()
	case plain && sym == xkb.KeyF6, shift && sym == xkb.KeyF6:
		c.cycleFocus(focused)
	case plain && inList && sym == xkb.KeyRight:
		c.messages.expand(true)
	case plain && inList && sym == xkb.KeyLeft:
		c.messages.expand(false)
	case plain && sym == xkb.KeySpace:
		c.reader.page(1)
	case shift && sym == xkb.KeySpace:
		c.reader.page(-1)
	}
}

func (c *Client) cycleFocus(focused widget.Widget) {
	if focused == widget.Widget(c.messages.list) {
		c.focus(c.side.list)
		return
	}
	c.focus(c.messages.list)
}

func (c *Client) focus(w widget.Widget) {
	if err := c.cfg.Host.Focus(w); err != nil {
		c.cfg.Log.Printf("mail: move the keyboard focus: %v", err)
	}
}
