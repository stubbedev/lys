// Package announce tells the user in a notification that an account has to
// sign in again, and takes them there from its button.
package announce

import (
	"context"
	"fmt"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/accounts/internal/locale"
	"github.com/stubbedev/lys/accounts/provider"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/settingspage"
	"github.com/stubbedev/lys/lib/desktopnotify"
)

const (
	icon  = "dialog-password"
	press = string(accountsapi.StateSignIn)
)

// Asker puts a question to the user, and withdraws it when ctx ends.
type Asker interface {
	AskWhile(ctx context.Context, q desktopnotify.Question) (desktopnotify.Answer, error)
}

// Announcer is an accountsbus.Announcer. Begin is the page a new sign-in of an
// account is done on, Open opens it and Run starts a program; both take the
// activation token of the button.
type Announcer struct {
	Table provider.Table
	Ask   Asker
	Begin func(ctx context.Context, id accountsapi.ID) (page string, err error)
	Open  func(uri, token string) error
	Run   func(argv []string, token string) error
}

func (n Announcer) SignInEnded(ctx context.Context, a accountsapi.Account) error {
	t := locale.T()
	p, _ := n.Table.Lookup(a.Provider)
	body, button := t.Get("accounts-ended-password"), t.Get("accounts-enter-password")
	if p.OAuth != nil {
		body, button = t.Get("accounts-ended-sign-in", i18n.Str("provider", p.Title)), t.Get("accounts-sign-in")
	}
	answer, err := n.Ask.AskWhile(ctx, desktopnotify.Question{
		AppName: t.Get("accounts-title"), DesktopEntry: settingspage.AppID, Summary: t.Get("accounts-ended", i18n.Str("account", a.Name)), Body: body, Icon: icon,
		Actions: []desktopnotify.Action{{Key: press, Label: button}},
		Timeout: -1,
	})
	if err != nil || answer.Key != press {
		return err
	}
	if p.OAuth == nil {
		return n.Run(settingspage.Setting{Path: settingspage.AccountsPath}.Argv(), answer.Token)
	}
	page, err := n.Begin(ctx, a.ID)
	if err != nil {
		return fmt.Errorf("sign in from the notification: %w", err)
	}
	return n.Open(page, answer.Token)
}
