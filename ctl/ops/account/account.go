// Package account is the operations on the accounts that Mail and the
// calendars, contacts and todos share.
package account

import (
	"cmp"
	"context"
	"net"
	"slices"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/named"
)

func Noun(c *dial.Connections) op.Noun { return noun(onAccounts1(c)) }

func noun(on op.Service[keeper]) op.Noun {
	on = op.Within(on, func(k keeper, limits op.Limits) keeper { return limited{keeper: k, limits: limits} })
	return op.Noun{
		Name:    "account",
		Area:    op.Apps,
		Summary: locale.Key("account-summary"),
		Declare: func() []op.Operation {
			return []op.Operation{list(on), show(on), add(on), remove(on), use(on), password(on), signIn(on), clients(on), setClient(on)}
		},
	}
}

// Account is an account and how each service it is used for does.
type Account struct {
	ID       accountsapi.ID         `json:"id"`
	Name     string                 `json:"name"`
	Address  string                 `json:"address"`
	Provider string                 `json:"provider"`
	Aliases  []accountsapi.Identity `json:"aliases"`
	IMAP     accountsapi.Server     `json:"imap"`
	SMTP     accountsapi.Server     `json:"smtp"`
	CalDAV   accountsapi.DAV        `json:"caldav"`
	CardDAV  accountsapi.DAV        `json:"carddav"`
	Services []accountsapi.Status   `json:"services"`
}

func describe(a accountsapi.Account, status []accountsapi.Status) Account {
	out := Account{
		ID: a.ID, Name: a.Name, Address: a.Identity.Address, Provider: a.Provider, Aliases: a.Aliases,
		IMAP: a.Mail.IMAP, SMTP: a.Mail.SMTP, CalDAV: a.CalDAV, CardDAV: a.CardDAV, Services: make([]accountsapi.Status, 0, len(a.Services)),
	}
	for _, s := range a.Services {
		if st, ok := accountsapi.StatusOf(status, a.ID, s); ok {
			out.Services = append(out.Services, st)
		}
	}
	return out
}

func (a Account) states() string {
	said := make([]string, len(a.Services))
	for i, s := range a.Services {
		said[i] = string(s.Service) + ": " + string(s.State)
	}
	return strings.Join(said, ", ")
}

func signedOut(s accountsapi.Status) bool { return s.State == accountsapi.StateSignIn }

func (a Account) tone() op.Tone {
	switch {
	case slices.ContainsFunc(a.Services, signedOut):
		return op.Warn
	case slices.ContainsFunc(a.Services, func(s accountsapi.Status) bool { return s.Error != "" }):
		return op.Bad
	default:
		return op.Good
	}
}

func (a Account) reason() string {
	at := slices.IndexFunc(a.Services, func(s accountsapi.Status) bool { return s.Error != "" })
	if at < 0 {
		return ""
	}
	return a.Services[at].Error
}

var fields = op.Fields[Account]{
	{Label: "ctl-label-account", Value: func(a Account) op.Value { return op.Text(a.Name) }},
	{Label: "ctl-label-address", Value: func(a Account) op.Value { return op.Text(a.Address) }},
	{Label: "account-label-provider", Value: func(a Account) op.Value { return op.Text(a.Provider) }},
	{Label: "account-label-services", Value: func(a Account) op.Value { return op.Text(a.states()).In(a.tone()) }},
	{Label: "ctl-label-id", Value: func(a Account) op.Value { return op.Text(a.ID).In(op.Muted) }},
	{Label: "ctl-label-error", Value: func(a Account) op.Value { return op.Text(a.reason()).In(op.Bad) }},
}

func mailServer(s accountsapi.Server) op.Value {
	return op.If(s.Host != "", op.Text(s.Address()+" "+string(s.Security)))
}

var servers = op.Fields[Account]{
	{Label: "account-label-imap", Value: func(a Account) op.Value { return mailServer(a.IMAP) }},
	{Label: "account-label-smtp", Value: func(a Account) op.Value { return mailServer(a.SMTP) }},
	{Label: "account-label-caldav", Value: func(a Account) op.Value { return op.Text(a.CalDAV.URL) }},
	{Label: "account-label-carddav", Value: func(a Account) op.Value { return op.Text(a.CardDAV.URL) }},
}

func accounts(ctx context.Context, k keeper) ([]Account, error) {
	all, err := k.Accounts(ctx)
	if err != nil {
		return nil, err
	}
	status, err := k.Status(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Account, len(all))
	for i, a := range all {
		out[i] = describe(a, status)
	}
	return out, nil
}

func called(ctx context.Context, k keeper, name string) (accountsapi.Account, error) {
	all, err := k.Accounts(ctx)
	if err != nil {
		return accountsapi.Account{}, err
	}
	if at := slices.IndexFunc(all, func(a accountsapi.Account) bool { return string(a.ID) == name }); at >= 0 {
		return all[at], nil
	}
	return named.One(named.Kind{NoneCalled: "ctl-error-no-account-called", SeveralCalled: "ctl-error-several-accounts-called"}, all, name, func(a accountsapi.Account, name string) bool {
		return strings.EqualFold(a.Name, name) || strings.EqualFold(a.Identity.Address, name)
	})
}

func described(ctx context.Context, k keeper, name string) (Account, error) {
	a, err := called(ctx, k, name)
	if err != nil {
		return Account{}, err
	}
	status, err := k.Status(ctx)
	return describe(a, status), err
}

func param(on op.Service[keeper], account *string) op.Param {
	return op.Arg("account", account, locale.Key("ctl-param-account")).Completing(named.Completing(on,
		func(ctx context.Context, k keeper) ([]accountsapi.Account, error) { return k.Accounts(ctx) },
		func(a accountsapi.Account) op.Candidate {
			return op.Candidate{Value: string(a.ID), Help: locale.Verbatim(a.Name)}
		}))
}

func list(on op.Service[keeper]) op.Operation {
	return op.New(on, op.Spec[keeper, op.None, []Account]{
		Verb: "list", Effect: op.Read,
		Summary: locale.Key("account-list"),
		Run:     func(ctx context.Context, k keeper, _ op.None) ([]Account, error) { return accounts(ctx, k) },
		View:    fields.Table(locale.Key("account-empty"), nil),
	})
}

func show(on op.Service[keeper]) op.Operation {
	return op.New(on, op.Spec[keeper, string, Account]{
		Verb: "show", Effect: op.Read,
		Summary: locale.Key("account-show"),
		Params:  func(account *string) []op.Param { return []op.Param{param(on, account)} },
		Run:     described,
		View:    slices.Concat(fields, servers).Record,
	})
}

type addParams struct {
	Address  string
	Name     string
	Person   string
	Services []accountsapi.Service
	IMAP     string
	SMTP     string
	CalDAV   string
	CardDAV  string
	Username string
	Password op.Secret
}

const passwordFlag = "password"

func add(on op.Service[keeper]) op.Operation {
	return op.New(on, op.Spec[keeper, addParams, Account]{
		Verb: "add", Effect: op.Write,
		Summary:  locale.Key("account-add"),
		Help:     locale.Key("account-add-help"),
		Examples: []op.Example{{Args: "ada@example.org --service mail --service calendar --password -", Does: locale.Key("account-add-example")}},
		Params: func(p *addParams) []op.Param {
			server := func(proto accountsapi.Protocol, into *string, help locale.Key) op.Param {
				return op.Flag(string(proto), into, locale.Say(help, locale.Str("protocol", strings.ToUpper(string(proto)))))
			}
			return []op.Param{
				op.Arg("address", &p.Address, locale.Key("account-add-address")),
				op.Flag("name", &p.Name, locale.Key("account-add-name")),
				op.Flag("person", &p.Person, locale.Key("account-add-person")),
				op.Flag("service", &p.Services, locale.Key("account-add-service")),
				server(accountsapi.IMAP, &p.IMAP, "account-add-mail-server"),
				server(accountsapi.SMTP, &p.SMTP, "account-add-mail-server"),
				server(accountsapi.CalDAV, &p.CalDAV, "account-add-dav-server"),
				server(accountsapi.CardDAV, &p.CardDAV, "account-add-dav-server"),
				op.Flag("username", &p.Username, locale.Key("account-add-username")),
				op.Flag(passwordFlag, &p.Password, locale.Key("account-param-password")),
			}
		},
		Run: runAdd,
		View: func(a Account) op.Document {
			said := locale.Key("account-added")
			if slices.ContainsFunc(a.Services, signedOut) {
				said = "account-added-sign-in"
			}
			return op.Answer(op.Text(a.ID), op.Message(said).In(op.Good))
		},
	})
}

func runAdd(ctx context.Context, k keeper, p addParams) (Account, error) {
	a, err := p.account()
	if err != nil {
		return Account{}, err
	}
	all, err := k.Accounts(ctx)
	if err != nil {
		return Account{}, err
	}
	if slices.ContainsFunc(all, func(o accountsapi.Account) bool { return o.ID == a.ID }) {
		return Account{}, op.Fail(op.Failed, "account-error-taken", named.Quoted(string(a.ID)))
	}
	a, a.Provider, err = complete(ctx, k, a)
	if err != nil {
		return Account{}, err
	}
	signingIn, err := k.OAuthClients(ctx)
	if err != nil {
		return Account{}, err
	}
	signsIn := slices.ContainsFunc(signingIn, func(c accountsapi.OAuthClient) bool { return c.Provider == a.Provider })
	switch {
	case signsIn && p.Password != "":
		a.Provider = ""
	case !signsIn && p.Password == "":
		return Account{}, op.Fail(op.Misused, "account-error-no-password", locale.Str("flag", "--"+passwordFlag))
	}
	if err := k.Save(ctx, withUsername(a, p.Username), []byte(p.Password)); err != nil {
		return Account{}, err
	}
	return described(ctx, k, string(a.ID))
}

func (p addParams) account() (accountsapi.Account, error) {
	name := cmp.Or(p.Name, p.Address)
	id, err := accountsapi.IDFor(name)
	if err != nil {
		return accountsapi.Account{}, op.Fail(op.Misused, "account-error-bad-name", named.Quoted(name))
	}
	a := accountsapi.Account{
		ID: id, Name: name, Identity: accountsapi.Identity{Name: p.Person, Address: p.Address}, Services: p.Services,
		CalDAV: accountsapi.DAV{URL: p.CalDAV}, CardDAV: accountsapi.DAV{URL: p.CardDAV},
	}
	if len(a.Services) == 0 {
		a.Services = []accountsapi.Service{accountsapi.ServiceMail}
	}
	if a.Mail.IMAP, err = serverOf(accountsapi.IMAP, p.IMAP); err != nil {
		return accountsapi.Account{}, err
	}
	a.Mail.SMTP, err = serverOf(accountsapi.SMTP, p.SMTP)
	return a, err
}

func serverOf(proto accountsapi.Protocol, address string) (accountsapi.Server, error) {
	if address == "" {
		return accountsapi.Server{}, nil
	}
	s := accountsapi.Server{Host: address, Security: accountsapi.TLS}
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		if strings.Contains(address, ":") {
			return accountsapi.Server{}, op.Fail(op.Misused, "account-error-bad-server", locale.Str("value", strconv.Quote(address)))
		}
		return s, nil
	}
	n, err := strconv.ParseUint(port, 10, 16)
	if err != nil || n == 0 || host == "" {
		return accountsapi.Server{}, op.Fail(op.Misused, "account-error-bad-server", locale.Str("value", strconv.Quote(address)))
	}
	s.Host, s.Port = host, uint16(n)
	if upgraded, ok := accountsapi.DefaultPort(proto, accountsapi.StartTLS); ok && s.Port == upgraded {
		s.Security = accountsapi.StartTLS
	}
	return s, nil
}

func served(a accountsapi.Account, p accountsapi.Protocol) bool {
	switch p {
	case accountsapi.IMAP:
		return a.Mail.IMAP.Host != ""
	case accountsapi.SMTP:
		return a.Mail.SMTP.Host != ""
	case accountsapi.CalDAV:
		return a.CalDAV.URL != ""
	case accountsapi.CardDAV:
		return a.CardDAV.URL != ""
	}
	return false
}

func lacking(a accountsapi.Account) []accountsapi.Protocol {
	var out []accountsapi.Protocol
	for _, s := range a.Services {
		for _, p := range s.Protocols() {
			if !served(a, p) && !slices.Contains(out, p) {
				out = append(out, p)
			}
		}
	}
	return out
}

// complete is a with the servers that its services lack, as its address
// tells them, and the provider of the address when it was asked for.
func complete(ctx context.Context, k keeper, a accountsapi.Account) (_ accountsapi.Account, provider string, _ error) {
	need := lacking(a)
	if len(need) == 0 {
		return a, "", nil
	}
	found, err := k.Discover(ctx, a.Identity.Address)
	if err != nil {
		return a, "", err
	}
	for _, p := range need {
		if slices.Contains(found.Missing, p) {
			return a, "", notFound(p, a.Identity.Address, found.Tried)
		}
		switch p {
		case accountsapi.IMAP:
			a.Mail.IMAP = found.IMAP
		case accountsapi.SMTP:
			a.Mail.SMTP = found.SMTP
		case accountsapi.CalDAV:
			a.CalDAV = found.CalDAV
		case accountsapi.CardDAV:
			a.CardDAV = found.CardDAV
		}
	}
	return a, found.Provider, nil
}

func withUsername(a accountsapi.Account, username string) accountsapi.Account {
	if username == "" {
		return a
	}
	for _, p := range accountsapi.Protocols() {
		if !served(a, p) {
			continue
		}
		switch p {
		case accountsapi.IMAP:
			a.Mail.IMAP.Username = username
		case accountsapi.SMTP:
			a.Mail.SMTP.Username = username
		case accountsapi.CalDAV:
			a.CalDAV.Username = username
		case accountsapi.CardDAV:
			a.CardDAV.Username = username
		}
	}
	return a
}

func notFound(p accountsapi.Protocol, address string, tried []accountsapi.Attempt) error {
	said := []locale.Arg{locale.Str("protocol", strings.ToUpper(string(p))), locale.Str("address", address), locale.Str("flag", "--"+string(p))}
	return locale.Wrap(accountsapi.NotFound(tried), "account-error-no-server", said...)
}

type Removed struct {
	Account accountsapi.ID `json:"account"`
}

func remove(on op.Service[keeper]) op.Operation {
	return op.New(on, op.Spec[keeper, string, Removed]{
		Verb: "remove", Effect: op.Destructive,
		Summary: locale.Key("account-remove"),
		Params:  func(account *string) []op.Param { return []op.Param{param(on, account)} },
		Confirm: func(account string) locale.Text { return locale.Say("account-remove-confirm", named.Quoted(account)) },
		Run: func(ctx context.Context, k keeper, name string) (Removed, error) {
			a, err := called(ctx, k, name)
			if err != nil {
				return Removed{}, err
			}
			return Removed{Account: a.ID}, k.Remove(ctx, a.ID)
		},
		View: func(r Removed) op.Document {
			return op.Answer(op.Text(r.Account), op.Message(locale.Key("account-removed")))
		},
	})
}

type useParams struct {
	Account string
	Service accountsapi.Service
	State   op.Switch
}

func use(on op.Service[keeper]) op.Operation {
	return op.New(on, op.Spec[keeper, useParams, Account]{
		Verb: "use", Effect: op.Write,
		Summary: locale.Key("account-use"),
		Help:    locale.Key("account-use-help"),
		Params: func(p *useParams) []op.Param {
			return []op.Param{
				param(on, &p.Account),
				op.Arg("service", &p.Service, locale.Key("account-param-service")),
				op.Arg("state", &p.State, locale.Key("account-use-state")),
			}
		},
		Run: func(ctx context.Context, k keeper, p useParams) (Account, error) {
			a, err := called(ctx, k, p.Account)
			if err != nil {
				return Account{}, err
			}
			used := a.Uses(p.Service)
			if used == (p.State == op.On) && p.State != op.Toggle {
				return described(ctx, k, string(a.ID))
			}
			next := a
			if used {
				next.Services = slices.DeleteFunc(slices.Clone(next.Services), func(s accountsapi.Service) bool { return s == p.Service })
			} else {
				next.Services = append(slices.Clone(next.Services), p.Service)
				if next, _, err = complete(ctx, k, next); err != nil {
					return Account{}, err
				}
			}
			if err := k.Save(ctx, next, nil); err != nil {
				return Account{}, err
			}
			return described(ctx, k, string(a.ID))
		},
		View: fields.Record,
	})
}

type passwordParams struct {
	Account  string
	Password op.Secret
	Service  accountsapi.Service
}

type Kept struct {
	Account accountsapi.ID      `json:"account"`
	Service accountsapi.Service `json:"service,omitzero"`
}

func password(on op.Service[keeper]) op.Operation {
	return op.New(on, op.Spec[keeper, passwordParams, Kept]{
		Verb: passwordFlag, Effect: op.Write, WaitsForUser: true,
		Summary: locale.Key("account-password"),
		Params: func(p *passwordParams) []op.Param {
			return []op.Param{
				param(on, &p.Account),
				op.Arg(passwordFlag, &p.Password, locale.Key("account-param-password")),
				op.Flag("service", &p.Service, locale.Key("account-password-service")),
			}
		},
		Run: func(ctx context.Context, k keeper, p passwordParams) (Kept, error) {
			a, err := called(ctx, k, p.Account)
			if err != nil {
				return Kept{}, err
			}
			return Kept{Account: a.ID, Service: p.Service}, k.SetPassword(ctx, a.ID, p.Service, []byte(p.Password))
		},
		View: func(k Kept) op.Document {
			return op.Answer(op.Text(k.Account), op.Message(locale.Key("account-password-kept")).In(op.Good))
		},
	})
}

type SigningIn struct {
	Account accountsapi.ID `json:"account"`
	Address string         `json:"address"`
}

func signIn(on op.Service[keeper]) op.Operation {
	return op.New(on, op.Spec[keeper, string, SigningIn]{
		Verb: "sign-in", Effect: op.Write,
		Summary: locale.Key("account-sign-in"),
		Help:    locale.Key("account-sign-in-help"),
		Params:  func(account *string) []op.Param { return []op.Param{param(on, account)} },
		Run: func(ctx context.Context, k keeper, name string) (SigningIn, error) {
			a, err := called(ctx, k, name)
			if err != nil {
				return SigningIn{}, err
			}
			page, err := k.SignIn(ctx, a.ID)
			return SigningIn{Account: a.ID, Address: page}, err
		},
		View: func(s SigningIn) op.Document { return op.Answer(op.Text(s.Address)) },
	})
}

var clientFields = op.Fields[accountsapi.OAuthClient]{
	{Label: "account-label-provider", Value: func(c accountsapi.OAuthClient) op.Value { return op.Text(c.Provider) }},
	{Label: "account-label-client", Value: func(c accountsapi.OAuthClient) op.Value { return op.Text(c.ID) }},
	{Label: "account-label-guide", Value: func(c accountsapi.OAuthClient) op.Value { return op.Text(c.Guide).In(op.Muted) }},
}

func clients(on op.Service[keeper]) op.Operation {
	return op.New(on, op.Spec[keeper, op.None, []accountsapi.OAuthClient]{
		Verb: "clients", Effect: op.Read,
		Summary: locale.Key("account-clients"),
		Run: func(ctx context.Context, k keeper, _ op.None) ([]accountsapi.OAuthClient, error) {
			return k.OAuthClients(ctx)
		},
		View: clientFields.Table(locale.Key("account-clients-empty"), nil),
	})
}

type clientParams struct {
	Provider string
	ID       string
	Secret   op.Secret
}

type Client struct {
	Provider string `json:"provider"`
	ID       string `json:"id"`
}

func setClient(on op.Service[keeper]) op.Operation {
	return op.New(on, op.Spec[keeper, clientParams, Client]{
		Verb: "set-client", Effect: op.Write,
		Summary: locale.Key("account-set-client"),
		Help:    locale.Key("account-set-client-help"),
		Params: func(p *clientParams) []op.Param {
			return []op.Param{
				op.Arg("provider", &p.Provider, locale.Key("account-set-client-provider")).Completing(named.Completing(on,
					func(ctx context.Context, k keeper) ([]accountsapi.OAuthClient, error) { return k.OAuthClients(ctx) },
					func(c accountsapi.OAuthClient) op.Candidate {
						return op.Candidate{Value: c.Provider, Help: locale.Verbatim(c.Title)}
					})),
				op.Arg("id", &p.ID, locale.Key("account-set-client-id")),
				op.Flag("secret", &p.Secret, locale.Key("account-set-client-secret")),
			}
		},
		Run: func(ctx context.Context, k keeper, p clientParams) (Client, error) {
			return Client{Provider: p.Provider, ID: p.ID}, k.SetOAuthClient(ctx, p.Provider, p.ID, string(p.Secret))
		},
		View: func(c Client) op.Document { return op.Answer(op.Text(c.Provider), op.Text(c.ID)) },
	})
}
