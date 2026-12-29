package settings

import (
	"context"
	"fmt"
	"slices"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/mail/mailapi"
)

// mailControl is the accounts and the folders that settings about mail name.
type mailControl interface {
	Accounts(ctx context.Context) ([]accountsapi.Account, error)
	folders(ctx context.Context) ([]string, error)
}

type mailFolders interface {
	Accounts(ctx context.Context) ([]mailapi.Account, error)
	Folders(ctx context.Context, account string) ([]mailapi.Folder, error)
}

type mailServices struct {
	accountsapi.Client
	mail mailFolders
}

func (m mailServices) folders(ctx context.Context) ([]string, error) {
	listed, err := m.mail.Accounts(ctx)
	if err != nil {
		return nil, err
	}
	names := []string{mailapi.Inbox}
	for _, a := range listed {
		folders, err := m.mail.Folders(ctx, a.ID)
		if err != nil {
			return nil, err
		}
		for _, f := range folders {
			if !slices.Contains(names, f.Name) {
				names = append(names, f.Name)
			}
		}
	}
	slices.Sort(names[1:])
	return names, nil
}

func openMailAccounts() (mailControl, func(), error) {
	conn, err := dbusx.DialSession(context.Background(), dbusx.AnswerTimeout)
	if err != nil {
		return nil, nil, fmt.Errorf("connect to the session bus: %w", err)
	}
	return mailServices{Client: accountsapi.NewClient(conn), mail: mailapi.NewClient(conn)}, func() { _ = conn.Close() }, nil
}

func withMail[T any](k *kit, use func(context.Context, mailControl) (T, error)) (T, error) {
	var zero T
	ctl, closeControl, err := k.mailAccounts()
	if err != nil {
		return zero, err
	}
	defer closeControl()
	ctx, cancel := context.WithTimeout(context.Background(), dbusx.AnswerTimeout)
	defer cancel()
	return use(ctx, ctl)
}

var mailFolderChips = nameChipsSpec{
	offered: func(k *kit) func() offeredNames {
		return func() offeredNames {
			names, err := withMail(k, func(ctx context.Context, c mailControl) ([]string, error) {
				return c.folders(ctx)
			})
			return offeredNames{names: names, err: err}
		}
	},
	placeholder: "settings-mail-folder-placeholder",
	addKey:      "settings-mail-folder-add",
	problem:     mailFolderProblem,
}

func mailFolderProblem(name string, listed []string) string {
	switch {
	case name == "":
		return "settings-folder-name-empty"
	case slices.Contains(listed, name):
		return "settings-mail-folder-listed"
	}
	return ""
}
