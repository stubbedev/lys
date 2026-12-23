// Package mail is the operations on the mail of the user's accounts.
package mail

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/named"
	"github.com/stubbedev/lys/mail/mailapi"
)

func Noun(c *dial.Connections) op.Noun { return noun(onMail1(c), onMailClient1(c)) }

func noun(on op.Service[mailbox], shown op.Service[window]) op.Noun {
	on = op.Within(on, func(m mailbox, limits op.Limits) mailbox { return limited{mail: m, limits: limits} })
	shown = op.Within(shown, func(w window, _ op.Limits) window { return limitedWindow{window: w, on: on} })
	return op.Noun{
		Name:    "mail",
		Area:    op.Apps,
		Summary: "The mail of the accounts: reading, filing and sending it",
		Declare: func() []op.Operation {
			return []op.Operation{
				accounts(on), folders(on), identities(on), sync(on),
				signIn(on), watch(on), watchUnread(on),
				list(on), search(on), thread(on), show(on), envelope(on), display(on), raw(on), attachment(on), save(on),
				mark(on), archive(on), trash(on), junk(on), move(on), remove(on),
				send(on), sendReply(on), sendForward(on),
				drafts(on), draft(on), saveDraft(on),
				compose(shown), open(on, shown), reply(on, shown), forward(on, shown),
			}
		},
	}
}

func stateOf(a mailapi.Account) op.Value {
	state := op.Text(a.State)
	switch a.State {
	case mailapi.StateOnline:
		return state.In(op.Good)
	case mailapi.StateFailed:
		return state.In(op.Bad)
	case mailapi.StateSignIn:
		return state.In(op.Warn)
	default:
		return state
	}
}

var accountFields = op.Fields[mailapi.Account]{
	{Label: "Account", Value: func(a mailapi.Account) op.Value { return op.Text(a.Name) }},
	{Label: "Address", Value: func(a mailapi.Account) op.Value { return op.Text(a.Address) }},
	{Label: "State", Value: stateOf},
	{Label: "Id", Value: func(a mailapi.Account) op.Value { return op.Text(a.ID).In(op.Muted) }},
	{Label: "Error", Value: func(a mailapi.Account) op.Value { return op.Text(a.Error).In(op.Bad) }},
}

func accounts(on op.Service[mailbox]) op.Operation {
	return op.New(on, op.Spec[mailbox, op.None, []mailapi.Account]{
		Verb: "accounts", Effect: op.Read,
		Summary: "List the accounts and how they are connected",
		Run:     func(ctx context.Context, m mailbox, _ op.None) ([]mailapi.Account, error) { return m.Accounts(ctx) },
		View:    accountFields.Table("No mail account is set up.", nil),
	})
}

const accountHelp = "The name, the address or the id of an account"

func accountParam(on op.Service[mailbox], param op.Param) op.Param {
	return param.Completing(named.Completing(on,
		func(ctx context.Context, m mailbox) ([]mailapi.Account, error) { return m.Accounts(ctx) },
		func(a mailapi.Account) op.Candidate { return op.Candidate{Value: a.ID, Help: a.Name} }))
}

func accountsCalled(ctx context.Context, m mailbox, name string) ([]mailapi.Account, error) {
	all, err := m.Accounts(ctx)
	if err != nil || name == "" {
		return all, err
	}
	if i := slices.IndexFunc(all, func(a mailapi.Account) bool { return a.ID == name }); i >= 0 {
		return all[i : i+1], nil
	}
	one, err := named.One(named.Kind{Word: "account", Key: "id"}, all, name, func(a mailapi.Account, name string) bool {
		return strings.EqualFold(a.Name, name) || strings.EqualFold(a.Address, name)
	})
	if err != nil {
		return nil, err
	}
	return []mailapi.Account{one}, nil
}

func accountCalled(ctx context.Context, m mailbox, name string) (mailapi.Account, error) {
	found, err := accountsCalled(ctx, m, name)
	switch {
	case err != nil:
		return mailapi.Account{}, err
	case len(found) == 0:
		return mailapi.Account{}, op.Errorf(op.Failed, "no mail account is set up")
	case len(found) > 1:
		return mailapi.Account{}, op.Errorf(op.Misused, "there are %d accounts; name the one that is meant", len(found))
	}
	return found[0], nil
}

type Folder struct {
	Account string `json:"account"`
	mailapi.Folder
}

var folderFields = op.Fields[Folder]{
	{Label: "Folder", Value: func(f Folder) op.Value { return op.Text(f.Name) }},
	{Label: "Unread", Value: func(f Folder) op.Value { return op.Count(f.Unread) }},
	{Label: "Role", Value: func(f Folder) op.Value { return op.Text(f.Role).In(op.Muted) }},
	{Label: "Account", Value: func(f Folder) op.Value { return op.Text(f.Account).In(op.Muted) }},
}

func folders(on op.Service[mailbox]) op.Operation {
	return op.New(on, op.Spec[mailbox, string, []Folder]{
		Verb: "folders", Effect: op.Read,
		Summary: "List the folders and how many unread messages each holds",
		Params: func(account *string) []op.Param {
			return []op.Param{accountParam(on, op.OptionalArg("account", account, accountHelp+", every account unless given"))}
		},
		Run:  foldersOf,
		View: folderFields.Table("There are no folders.", nil),
	})
}

func foldersOf(ctx context.Context, m mailbox, account string) ([]Folder, error) {
	of, err := accountsCalled(ctx, m, account)
	if err != nil {
		return nil, err
	}
	var all []Folder
	for _, a := range of {
		held, err := m.Folders(ctx, a.ID)
		if err != nil {
			return nil, err
		}
		for _, f := range held {
			all = append(all, Folder{Account: a.ID, Folder: f})
		}
	}
	return all, nil
}

func folderCalled(ctx context.Context, m mailbox, account mailapi.Account, name string) (mailapi.Folder, error) {
	held, err := m.Folders(ctx, account.ID)
	if err != nil {
		return mailapi.Folder{}, err
	}
	for _, called := range []func(mailapi.Folder) bool{
		func(f mailapi.Folder) bool { return f.Name == name },
		func(f mailapi.Folder) bool { return strings.EqualFold(string(f.Role), name) },
		func(f mailapi.Folder) bool { return strings.EqualFold(f.Name, name) },
	} {
		if i := slices.IndexFunc(held, called); i >= 0 {
			return held[i], nil
		}
	}
	return mailapi.Folder{}, fmt.Errorf("account %s has no folder called %q", account.ID, name)
}

func folderParam(on op.Service[mailbox], param op.Param, account *string) op.Param {
	return param.Completing(named.Completing(on,
		func(ctx context.Context, m mailbox) ([]Folder, error) { return foldersOf(ctx, m, *account) },
		func(f Folder) op.Candidate { return op.Candidate{Value: f.Name, Help: f.Account} }))
}

var identityFields = op.Fields[mailapi.Identity]{
	{Label: "Address", Value: func(i mailapi.Identity) op.Value { return op.Text(i.Address) }},
	{Label: "Name", Value: func(i mailapi.Identity) op.Value { return op.Text(i.Name) }},
	{Label: "Account", Value: func(i mailapi.Identity) op.Value { return op.Text(i.Account).In(op.Muted) }},
}

func identities(on op.Service[mailbox]) op.Operation {
	return op.New(on, op.Spec[mailbox, op.None, []mailapi.Identity]{
		Verb: "identities", Effect: op.Read,
		Summary: "List the addresses that mail is sent from",
		Run:     func(ctx context.Context, m mailbox, _ op.None) ([]mailapi.Identity, error) { return m.Identities(ctx) },
		View:    identityFields.Table("No account sends mail.", nil),
	})
}

type Synced struct {
	Accounts []string `json:"accounts"`
}

func sync(on op.Service[mailbox]) op.Operation {
	return op.New(on, op.Spec[mailbox, string, Synced]{
		Verb: "sync", Effect: op.Write,
		Summary: "Look for new mail now",
		Help:    "It returns once the accounts have begun to look, not once the mail is there.",
		Params: func(account *string) []op.Param {
			return []op.Param{accountParam(on, op.OptionalArg("account", account, accountHelp+", every account unless given"))}
		},
		Run: func(ctx context.Context, m mailbox, account string) (Synced, error) {
			of, err := accountsCalled(ctx, m, account)
			if err != nil {
				return Synced{}, err
			}
			var synced Synced
			for _, a := range of {
				if err := m.Sync(ctx, a.ID); err != nil {
					return Synced{}, err
				}
				synced.Accounts = append(synced.Accounts, a.ID)
			}
			return synced, nil
		},
		View: func(s Synced) op.Document {
			if len(s.Accounts) == 0 {
				return op.Answer(op.Text("No mail account is set up.").In(op.Muted))
			}
			return op.Answer(op.Text(strings.Join(s.Accounts, ", ")), op.Text("looking for new mail"))
		},
	})
}

type SigningIn struct {
	Account string `json:"account"`
	Address string `json:"address"`
}

func signIn(on op.Service[mailbox]) op.Operation {
	return op.New(on, op.Spec[mailbox, string, SigningIn]{
		Verb: "sign-in", Effect: op.Write,
		Summary: "Begin to sign in to an account in a browser",
		Help:    "It prints the address of the page to sign in on. The account connects once that is done there; accounts shows its state.",
		Params: func(account *string) []op.Param {
			return []op.Param{accountParam(on, op.Arg("account", account, accountHelp))}
		},
		Run: func(ctx context.Context, m mailbox, name string) (SigningIn, error) {
			account, err := accountCalled(ctx, m, name)
			if err != nil {
				return SigningIn{}, err
			}
			address, err := m.SignIn(ctx, account.ID)
			return SigningIn{Account: account.ID, Address: address}, err
		},
		View: func(s SigningIn) op.Document { return op.Answer(op.Text(s.Address)) },
	})
}
