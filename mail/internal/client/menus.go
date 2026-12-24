package client

import (
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/mail/answer"
	"github.com/stubbedev/lys/mail/internal/client/locale"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/mail/mailto"
	"github.com/stubbedev/lys/ui/transfer"
	"github.com/stubbedev/lys/ui/widget"
)

type boundAction struct {
	c  *Client
	a  action
	at widget.Widget
}

func (b boundAction) Name() string { return b.a.name }

func (b boundAction) Enabled() bool { return b.a.appliesTo(b.c, b.at) }

func (b boundAction) Activate() { b.a.run(b.c, b.at) }

func (b boundAction) Subscribe(func()) (cancel func()) { return func() {} }

func (c *Client) actionItems(at widget.Widget, groups ...[]action) []widget.MenuItem {
	var items []widget.MenuItem
	for i, g := range groups {
		if i > 0 {
			items = append(items, widget.MenuSeparator())
		}
		for _, a := range g {
			items = append(items, widget.ActionItem(a.title(), boundAction{c: c, a: a, at: at}))
		}
	}
	return items
}

func (c *Client) rowMenu(list *widget.List, groups ...[]action) *widget.ContextMenu {
	list.OnPointer = func(row int, e widget.PointerEvent) bool {
		if e.Button != evdev.BTNRight {
			return false
		}
		if row < 0 {
			return true
		}
		if row != list.Selected() {
			list.Select(row)
		}
		return false
	}
	return widget.NewContextMenu(c.cfg.Font, list, c.actionItems(list, groups...)...)
}

func (cfg Config) copy(content transfer.Content) {
	if err := cfg.Host.Copy(content); err != nil {
		cfg.Log.Printf("mail: copy to the clipboard: %v", err)
		cfg.Host.Toast(locale.T().Get("mail-copy-failed"), nil)
	}
}

func (cfg Config) copyAddressItem(a mailapi.Address) widget.MenuItem {
	item := widget.ActionItem(locale.T().Get("mail-copy-address"), widget.NewAction("mail-copy-address", func() { cfg.copy(transfer.Text(a.Addr)) }))
	item.Disabled = a.Addr == ""
	return item
}

func (r *reader) addressItems(a mailapi.Address) []widget.MenuItem {
	write := widget.ActionItem(locale.T().Get("mail-write-to", i18n.Str("who", answer.DisplayName(a))), widget.NewAction("mail-write-to", func() {
		r.c.compose(NewMessage(mailto.Mail{To: []mailapi.Address{a}}))
	}))
	write.Disabled = a.Addr == ""
	return []widget.MenuItem{r.c.cfg.copyAddressItem(a), write}
}

func (r *reader) addressMenu(child widget.Widget, list []mailapi.Address) *widget.ContextMenu {
	if len(list) == 1 {
		return widget.NewContextMenu(r.c.cfg.Font, child, r.addressItems(list[0])...)
	}
	items := make([]widget.MenuItem, 0, len(list))
	for _, a := range list {
		items = append(items, widget.MenuItem{Label: answer.DisplayName(a), Items: r.addressItems(a)})
	}
	return widget.NewContextMenu(r.c.cfg.Font, child, items...)
}
