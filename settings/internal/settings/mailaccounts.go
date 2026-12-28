package settings

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/accounts/provider"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/mail/mailapi"
)

const (
	mailNoName     = formProblem("settings-mail-server-no-name")
	mailTaken      = formProblem("settings-mail-server-taken")
	mailBadPort    = formProblem("settings-mail-server-bad-port")
	mailNoPassword = formProblem("settings-mail-server-no-password")
	mailNoServer   = formProblem("settings-mail-server-no-host")
)

type mailControl interface {
	accountKeeper
	folders(ctx context.Context) ([]string, error)
	drop(ctx context.Context, a accountsapi.Account) error
}

type mailServerInput struct {
	host     string
	port     string
	security accountsapi.Security
}

type mailAccountInput struct {
	name, identityName, address, username string
	provider                              string
	imap, smtp                            mailServerInput
	password                              []byte
}

func (in mailServerInput) blank() bool { return strings.TrimSpace(in.host) == "" }

func (in mailServerInput) server(username string, known accountsapi.Server) (accountsapi.Server, formProblem) {
	if in.blank() {
		if known.Host == "" {
			return accountsapi.Server{}, mailNoServer
		}
		known.Username = username
		return known, ""
	}
	s := accountsapi.Server{Host: strings.TrimSpace(in.host), Security: in.security, Username: username}
	if port := strings.TrimSpace(in.port); port != "" {
		n, err := strconv.ParseUint(port, 10, 16)
		if err != nil || n == 0 {
			return accountsapi.Server{}, mailBadPort
		}
		s.Port = uint16(n)
	}
	return s, ""
}

// unknown reports whether the servers have to be looked for.
func (in mailAccountInput) unknown() bool {
	return (in.imap.blank() || in.smtp.blank()) && provider.Known.SignsIn(in.provider) == nil
}

// with is in with what was found, but for a provider that is signed in to
// when a password was typed for it.
func (in mailAccountInput) with(found accountsapi.Found) mailAccountInput {
	if len(in.password) == 0 || provider.Known.SignsIn(found.Provider) == nil {
		in.provider = found.Provider
	}
	if in.imap.blank() && strings.TrimSpace(in.username) == "" && found.IMAP.Username != strings.TrimSpace(in.address) {
		in.username = found.IMAP.Username
	}
	in.imap, in.smtp = in.imap.or(found.IMAP), in.smtp.or(found.SMTP)
	return in
}

func (in mailServerInput) or(found accountsapi.Server) mailServerInput {
	if !in.blank() || found.Host == "" {
		return in
	}
	return mailServerInput{host: found.Host, port: strconv.Itoa(int(found.Port)), security: found.Security}
}

// on is a with what the form holds: everything it has no field for stays.
func (in mailAccountInput) on(a accountsapi.Account) (accountsapi.Account, formProblem) {
	name := strings.TrimSpace(in.name)
	if name == "" {
		return a, mailNoName
	}
	signedIn := provider.Known.SignsIn(a.Provider) != nil
	signsIn := provider.Known.SignsIn(in.provider) != nil
	if signedIn && !signsIn && len(in.password) == 0 {
		return a, mailNoPassword
	}
	if signedIn || signsIn || a.Provider == "" {
		a.Provider = in.provider
	}
	p, _ := provider.Known.Lookup(in.provider)
	username := strings.TrimSpace(in.username)
	outgoing := username
	if a.Mail.SMTP.Username != a.Mail.IMAP.Username {
		outgoing = a.Mail.SMTP.Username
	}
	imap, problem := in.imap.server(username, p.IMAP)
	if problem != "" {
		return a, problem
	}
	smtp, problem := in.smtp.server(outgoing, p.SMTP)
	if problem != "" {
		return a, problem
	}
	a.Name, a.Mail.IMAP, a.Mail.SMTP = name, imap, smtp
	a.Identity.Name, a.Identity.Address = strings.TrimSpace(in.identityName), strings.TrimSpace(in.address)
	return a, ""
}

func (in mailAccountInput) added(all []accountsapi.Account) (accountsapi.Account, formProblem) {
	id, err := accountsapi.IDFor(in.name)
	if err != nil {
		return accountsapi.Account{}, mailNoName
	}
	if slices.ContainsFunc(all, func(a accountsapi.Account) bool { return a.ID == id }) {
		return accountsapi.Account{}, mailTaken
	}
	if len(in.password) == 0 && provider.Known.SignsIn(in.provider) == nil {
		return accountsapi.Account{}, mailNoPassword
	}
	return in.on(accountsapi.Account{ID: id, Services: []accountsapi.Service{accountsapi.ServiceMail}})
}

type accountKeeper interface {
	Accounts(ctx context.Context) ([]accountsapi.Account, error)
	Discover(ctx context.Context, address string) (accountsapi.Found, error)
	Save(ctx context.Context, a accountsapi.Account, password []byte) error
	Remove(ctx context.Context, id accountsapi.ID) error
	SignIn(ctx context.Context, id accountsapi.ID) (string, error)
}

type mailFolders interface {
	Accounts(ctx context.Context) ([]mailapi.Account, error)
	Folders(ctx context.Context, account string) ([]mailapi.Folder, error)
}

type mailServices struct {
	accountKeeper
	mail mailFolders
}

// drop takes mail from an account that is used for something else too, and
// forgets any other.
func (m mailServices) drop(ctx context.Context, a accountsapi.Account) error {
	left := slices.DeleteFunc(slices.Clone(a.Services), func(s accountsapi.Service) bool { return s == accountsapi.ServiceMail })
	if len(left) == 0 {
		return m.Remove(ctx, a.ID)
	}
	a.Services = left
	return m.Save(ctx, a, nil)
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
	return mailServices{accountKeeper: accountsapi.NewClient(conn), mail: mailapi.NewClient(conn)}, func() { _ = conn.Close() }, nil
}
