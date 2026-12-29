package client

import (
	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/mail/answer"
	"github.com/stubbedev/lys/mail/internal/client/locale"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/mail/mailto"
	"github.com/stubbedev/lys/ui/transfer"
	"github.com/stubbedev/lys/ui/widget"
)

// copy puts content on the clipboard, and reports whether it is there.
func (cfg Config) copy(content transfer.Content) bool {
	err := cfg.Host.Copy(content)
	if err != nil {
		cfg.Log.Printf("mail: copy to the clipboard: %v", err)
		cfg.Host.Toast(locale.T().Get("mail-copy-failed"), nil)
	}
	return err == nil
}

func (cfg Config) copyAddressItem(a mailapi.Address) widget.MenuItem {
	item := widget.ActionItem(locale.T().Get("mail-copy-address"), widget.NewAction("mail-copy-address", func() { cfg.copy(transfer.Text(a.Addr)) }))
	item.Disabled = a.Addr == ""
	return item
}

func (c *Client) writeTo(a mailapi.Address) {
	c.compose(NewMessage(mailto.Mail{To: []mailapi.Address{a}}))
}

func (r *reader) addressItems(a mailapi.Address) []widget.MenuItem {
	write := widget.ActionItem(locale.T().Get("mail-write-to", i18n.Str("who", answer.DisplayName(a))), widget.NewAction("mail-write-to", func() {
		r.c.writeTo(a)
	}))
	write.Disabled = a.Addr == ""
	return []widget.MenuItem{r.c.cfg.copyAddressItem(a), write}
}

// people is child, which names list, with the card of those over it and a menu
// of what there is to do with their addresses.
func (r *reader) people(child widget.Widget, list []mailapi.Address) *widget.ContextMenu {
	who := make([]contactsapi.Mailbox, len(list))
	for i, a := range list {
		who[i] = contactsapi.Mailbox{Name: a.Name, Address: a.Addr}
	}
	return r.addressMenu(r.c.cards.Over(child, who...), list)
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
