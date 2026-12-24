package settings

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/mail/account"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/mail/oauth"
	"github.com/stubbedev/lys/mail/security"
	"github.com/stubbedev/lys/secrets/client"
)

const (
	mailNoName     = formProblem("settings-mail-server-no-name")
	mailTaken      = formProblem("settings-mail-server-taken")
	mailBadPort    = formProblem("settings-mail-server-bad-port")
	mailNoPassword = formProblem("settings-mail-server-no-password")
	mailNoServer   = formProblem("settings-mail-server-no-host")
)

var mailProtocols = [...]account.Protocol{account.IMAP, account.SMTP}

type mailControl interface {
	read() (account.Config, error)
	save(ctx context.Context, cfg account.Config, id account.ID, password []byte) error
	remove(ctx context.Context, cfg account.Config, id account.ID) error
	folders(ctx context.Context) ([]string, error)
	signIn(ctx context.Context, id account.ID) (string, error)
}

type mailServerInput struct {
	host     string
	port     string
	security security.Security
}

type mailAccountInput struct {
	name, identityName, address, username string
	provider                              string
	imap, smtp                            mailServerInput
	password                              []byte
}

func mailAccountID(name string) (account.ID, formProblem) {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(strings.TrimSpace(name)) {
		switch {
		case r >= 'a' && r <= 'z' || r >= '0' && r <= '9':
			if dash && b.Len() > 0 {
				b.WriteByte('-')
			}
			b.WriteRune(r)
			dash = false
		default:
			dash = true
		}
	}
	id, err := account.ParseID(b.String()[:min(b.Len(), 63)])
	if err != nil {
		return "", mailNoName
	}
	return id, ""
}

func (in mailServerInput) server(username string, oauth *account.OAuth, proto account.Protocol) (account.Server, formProblem) {
	host := strings.TrimSpace(in.host)
	if host == "" && oauth != nil {
		s, err := account.DefaultServer(oauth.Provider, proto)
		if err != nil {
			return account.Server{}, mailNoServer
		}
		s.Username = username
		return s, ""
	}
	if host == "" {
		return account.Server{}, mailNoServer
	}
	s := account.Server{Host: host, Security: in.security, Username: username}
	if port := strings.TrimSpace(in.port); port != "" {
		n, err := strconv.ParseUint(port, 10, 16)
		if err != nil || n == 0 {
			return account.Server{}, mailBadPort
		}
		s.Port = uint16(n)
	}
	return s, ""
}

func (in mailAccountInput) oauth(cfg account.Config) *account.OAuth {
	p, ok := oauth.Lookup(in.provider)
	if !ok {
		return nil
	}
	return &account.OAuth{Provider: p, Client: cfg.OAuthClients[p.Name]}
}

func (in mailAccountInput) account(cfg account.Config, id account.ID) (account.Account, formProblem) {
	name := strings.TrimSpace(in.name)
	if name == "" {
		return account.Account{}, mailNoName
	}
	signIn := in.oauth(cfg)
	username := strings.TrimSpace(in.username)
	imap, problem := in.imap.server(username, signIn, account.IMAP)
	if problem != "" {
		return account.Account{}, problem
	}
	smtp, problem := in.smtp.server(username, signIn, account.SMTP)
	if problem != "" {
		return account.Account{}, problem
	}
	return account.Account{
		ID: id, Name: name, OAuth: signIn, IMAP: imap, SMTP: smtp,
		Identity: account.Identity{Name: strings.TrimSpace(in.identityName), Address: strings.TrimSpace(in.address)},
	}, ""
}

func mailAccountIndex(cfg account.Config, id account.ID) int {
	return slices.IndexFunc(cfg.Accounts, func(a account.Account) bool { return a.ID == id })
}

func addMailAccount(cfg account.Config, in mailAccountInput) (account.Config, account.ID, formProblem) {
	id, problem := mailAccountID(in.name)
	if problem != "" {
		return cfg, "", problem
	}
	if mailAccountIndex(cfg, id) >= 0 {
		return cfg, "", mailTaken
	}
	if len(in.password) == 0 && in.provider == "" {
		return cfg, "", mailNoPassword
	}
	a, problem := in.account(cfg, id)
	if problem != "" {
		return cfg, "", problem
	}
	return account.Config{OAuthClients: cfg.OAuthClients, Accounts: append(slices.Clone(cfg.Accounts), a)}, id, ""
}

func editMailAccount(cfg account.Config, id account.ID, in mailAccountInput) (account.Config, formProblem) {
	at := mailAccountIndex(cfg, id)
	if at < 0 {
		return cfg, mailTaken
	}
	a, problem := in.account(cfg, id)
	if problem != "" {
		return cfg, problem
	}
	old := cfg.Accounts[at]
	a.Watch, a.Hide, a.Archive, a.Trash, a.InitialFetch, a.Poll = old.Watch, old.Hide, old.Archive, old.Trash, old.InitialFetch, old.Poll
	out := account.Config{OAuthClients: cfg.OAuthClients, Accounts: slices.Clone(cfg.Accounts)}
	out.Accounts[at] = a
	return out, ""
}

func dropMailAccount(cfg account.Config, id account.ID) account.Config {
	return account.Config{OAuthClients: cfg.OAuthClients, Accounts: slices.DeleteFunc(slices.Clone(cfg.Accounts), func(a account.Account) bool { return a.ID == id })}
}

type mailKeyring interface {
	Store(ctx context.Context, label string, attrs map[string]string, value []byte) error
	Delete(ctx context.Context, attrs map[string]string) error
}

type mailService interface {
	Accounts(ctx context.Context) ([]mailapi.Account, error)
	Folders(ctx context.Context, account string) ([]mailapi.Folder, error)
	Sync(ctx context.Context, account string) error
	SignIn(ctx context.Context, account string) (string, error)
}

type mailFiles struct {
	path    string
	keyring mailKeyring
	service mailService
}

func (m mailFiles) read() (account.Config, error) { return account.Load(m.path) }

func (m mailFiles) changes(cfg account.Config) (bool, error) {
	next, err := account.Encode(cfg)
	if err != nil {
		return false, err
	}
	current, err := os.ReadFile(m.path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return false, fmt.Errorf("read %s: %w", m.path, err)
	}
	return !bytes.Equal(current, next), nil
}

func (m mailFiles) save(ctx context.Context, cfg account.Config, id account.ID, password []byte) error {
	changed, err := m.changes(cfg)
	if err != nil {
		return err
	}
	if len(password) > 0 {
		for _, p := range mailProtocols {
			if err := m.keyring.Store(ctx, fmt.Sprintf("lys-mail %s %s", id, p), account.Attributes(id, p), password); err != nil {
				return fmt.Errorf("account %s: store the %s password: %w", id, p, err)
			}
		}
	}
	if !changed {
		return m.service.Sync(ctx, string(id))
	}
	return account.Save(m.path, cfg)
}

func (m mailFiles) remove(ctx context.Context, cfg account.Config, id account.ID) error {
	if err := account.Save(m.path, dropMailAccount(cfg, id)); err != nil {
		return err
	}
	for _, p := range mailProtocols {
		if err := m.keyring.Delete(ctx, account.Attributes(id, p)); err != nil {
			return fmt.Errorf("account %s: forget the %s password: %w", id, p, err)
		}
	}
	if at := mailAccountIndex(cfg, id); at >= 0 && cfg.Accounts[at].OAuth != nil {
		p := cfg.Accounts[at].OAuth.Provider
		if err := m.keyring.Delete(ctx, oauth.Attributes(string(id), p)); err != nil {
			return fmt.Errorf("account %s: forget the %s sign-in: %w", id, p.Name, err)
		}
	}
	return nil
}

func (m mailFiles) signIn(ctx context.Context, id account.ID) (string, error) {
	return m.service.SignIn(ctx, string(id))
}

func (m mailFiles) folders(ctx context.Context) ([]string, error) {
	listed, err := m.service.Accounts(ctx)
	if err != nil {
		return nil, err
	}
	names := []string{mailapi.Inbox}
	for _, a := range listed {
		folders, err := m.service.Folders(ctx, a.ID)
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
	path, err := account.Path(xdg.OS)
	if err != nil {
		return nil, nil, err
	}
	conn, err := dbusx.DialSession(context.Background(), dbusx.AnswerTimeout)
	if err != nil {
		return nil, nil, fmt.Errorf("connect to the session bus: %w", err)
	}
	return mailFiles{path: path, keyring: client.NewKeychain(conn), service: mailapi.NewClient(conn)}, func() { _ = conn.Close() }, nil
}
