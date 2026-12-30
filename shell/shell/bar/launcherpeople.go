package bar

import (
	"context"

	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/contacts/personcard"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/mail/mailto"
	"github.com/stubbedev/lys/shell/service/launcher/search"
	"github.com/stubbedev/lys/shell/service/mail"
	"github.com/stubbedev/lys/shell/shell/launcher"
)

// launcherPeople are the cards over the people the launcher finds, whose
// contacts open in window; nil without lys-contacts.
func launcherPeople(ctx ModuleContext, window personcard.Window) *launcher.People {
	if ctx.Contacts == nil {
		return nil
	}
	turn := func(call func(context.Context, string) error) {
		ctx.raise("contacts", func(error) string { return personcard.Unanswered() }, call)
	}
	p := &launcher.People{
		Book: ctx.Contacts,
		Open: func(id contactsapi.CardID) {
			turn(func(ctx context.Context, token string) error { return window.Open(ctx, id, token) })
		},
		New: func(who contactsapi.Mailbox) {
			turn(func(ctx context.Context, token string) error { return window.New(ctx, who, token) })
		},
	}
	if box := ctx.Mailbox; box != nil {
		p.Write = func(who contactsapi.Mailbox) {
			to := mail.NewMessage{To: []string{mailto.Format([]mailapi.Address{{Name: who.Name, Addr: who.Address}})}}
			ctx.raise("mail", search.MailFailure, func(ctx context.Context, token string) error { return box.bus.Compose(ctx, to, token) })
		}
	}
	return p
}

// personWindows has a person come to the front in Contacts.
type personWindows struct {
	window personcard.Window
	token  tokenMinter
}

// ShowPerson implements search.PersonWindows.
func (w personWindows) ShowPerson(ctx context.Context, id contactsapi.CardID) error {
	token, err := w.token(ctx)
	if err != nil {
		return err
	}
	return w.window.Open(ctx, id, token)
}
