// Package accountsfile is the accounts file: ~/.config/lys/accounts.yaml,
// which lys-accounts alone reads and writes.
package accountsfile

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/mail"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/accounts/provider"
	"github.com/stubbedev/lys/lib/intconv"
)

const (
	MaxSignature = 4 << 10
	MaxAliases   = 50
)

const (
	DefaultInitialFetch = 500
	MaxInitialFetch     = 50_000
	DefaultPoll         = 15 * time.Minute
	MinPoll             = time.Minute
)

// Config is what the file holds.
type Config struct {
	OAuthClients map[string]provider.Client
	Accounts     []accountsapi.Account
}

type rawServer struct {
	Host     string `yaml:"host,omitempty"`
	Port     int    `yaml:"port,omitempty"`
	Security string `yaml:"security,omitempty"`
	Username string `yaml:"username,omitempty"`
}

type rawIdentity struct {
	Name      string `yaml:"name,omitempty"`
	Address   string `yaml:"address"`
	Signature string `yaml:"signature,omitempty"`
}

type rawDAV struct {
	URL      string `yaml:"url,omitempty"`
	Username string `yaml:"username,omitempty"`
}

type rawAccount struct {
	ID           string        `yaml:"id"`
	Name         string        `yaml:"name,omitempty"`
	Identity     rawIdentity   `yaml:"identity"`
	Aliases      []rawIdentity `yaml:"aliases,omitempty"`
	Provider     string        `yaml:"provider,omitempty"`
	OAuth        string        `yaml:"oauth,omitempty"`
	Services     *[]string     `yaml:"services,omitempty"`
	IMAP         rawServer     `yaml:"imap,omitempty"`
	SMTP         rawServer     `yaml:"smtp,omitempty"`
	CalDAV       rawDAV        `yaml:"caldav,omitempty"`
	CardDAV      rawDAV        `yaml:"carddav,omitempty"`
	Watch        []string      `yaml:"watch,omitempty"`
	Hide         []string      `yaml:"hide,omitempty"`
	Archive      string        `yaml:"archive,omitempty"`
	Trash        string        `yaml:"trash,omitempty"`
	Sent         string        `yaml:"sent,omitempty"`
	Drafts       string        `yaml:"drafts,omitempty"`
	InitialFetch *uint32       `yaml:"initial-fetch,omitempty"`
	Poll         string        `yaml:"poll,omitempty"`
}

type rawClient struct {
	ID     string `yaml:"client-id"`
	Secret string `yaml:"client-secret,omitempty"`
}

type rawConfig struct {
	OAuthClients map[string]rawClient `yaml:"oauth-clients,omitempty"`
	Accounts     *[]rawAccount        `yaml:"accounts"`
}

func parseServer(p accountsapi.Protocol, r rawServer, username string) (accountsapi.Server, error) {
	if r.Host == "" || strings.ContainsFunc(r.Host, func(c rune) bool { return c <= ' ' || c == '/' || c == 0x7f }) {
		return accountsapi.Server{}, fmt.Errorf("%s host %q: want a host name or address", p, r.Host)
	}
	sec := accountsapi.Security(r.Security)
	if r.Security == "" {
		sec = accountsapi.TLS
	}
	port, ok := accountsapi.DefaultPort(p, sec)
	if !ok {
		return accountsapi.Server{}, fmt.Errorf("%s security %q: want %s", p, r.Security, accountsapi.SecurityNames())
	}
	if r.Port != 0 {
		exact, err := intconv.Exact[uint16](r.Port)
		if err != nil || exact == 0 {
			return accountsapi.Server{}, fmt.Errorf("%s port %d: want 1 to 65535", p, r.Port)
		}
		port = exact
	}
	if r.Username != "" {
		username = r.Username
	}
	return accountsapi.Server{Host: r.Host, Port: port, Security: sec, Username: username}, nil
}

func folderName(what, name string) error {
	if name == "" || strings.ContainsAny(name, "\r\n\x00") {
		return fmt.Errorf("%s folder %q: want a folder name", what, name)
	}
	return nil
}

func signature(s string) error {
	if len(s) > MaxSignature || !utf8.ValidString(s) {
		return fmt.Errorf("a signature of %d bytes: want text of at most %d", len(s), MaxSignature)
	}
	if strings.ContainsFunc(s, func(r rune) bool { return unicode.IsControl(r) && r != '\n' && r != '\t' }) {
		return errors.New("the signature holds a control character")
	}
	return nil
}

func parseIdentity(what string, r rawIdentity) (accountsapi.Identity, error) {
	addr, err := mail.ParseAddress(r.Address)
	if err != nil || addr.Name != "" {
		return accountsapi.Identity{}, fmt.Errorf("%s address %q: want a bare address", what, r.Address)
	}
	if strings.ContainsFunc(r.Name, unicode.IsControl) {
		return accountsapi.Identity{}, fmt.Errorf("%s %s: the name %q holds a control character", what, addr.Address, r.Name)
	}
	if err := signature(r.Signature); err != nil {
		return accountsapi.Identity{}, fmt.Errorf("%s %s: %w", what, addr.Address, err)
	}
	return accountsapi.Identity{Name: r.Name, Address: addr.Address, Signature: r.Signature}, nil
}

func parseAliases(primary accountsapi.Identity, raw []rawIdentity) ([]accountsapi.Identity, error) {
	if len(raw) > MaxAliases {
		return nil, fmt.Errorf("%d aliases: want at most %d", len(raw), MaxAliases)
	}
	if len(raw) == 0 {
		return nil, nil
	}
	out := make([]accountsapi.Identity, 0, len(raw))
	for _, r := range raw {
		alias, err := parseIdentity("alias", r)
		if err != nil {
			return nil, err
		}
		if slices.ContainsFunc(append([]accountsapi.Identity{primary}, out...), func(o accountsapi.Identity) bool { return strings.EqualFold(o.Address, alias.Address) }) {
			return nil, fmt.Errorf("alias %s: the address is the account's already", alias.Address)
		}
		out = append(out, alias)
	}
	return out, nil
}

func parseDAV(p accountsapi.Protocol, r rawDAV, username string) (accountsapi.DAV, error) {
	u, err := url.Parse(r.URL)
	if err != nil || u.Host == "" || u.User != nil || u.Scheme != "https" && (u.Scheme != "http" || !loopback(u.Hostname())) {
		return accountsapi.DAV{}, fmt.Errorf("%s url %q: want an https address", p, r.URL)
	}
	if r.Username != "" {
		username = r.Username
	}
	return accountsapi.DAV{URL: r.URL, Username: username}, nil
}

func loopback(host string) bool {
	addr, err := netip.ParseAddr(host)
	return host == "localhost" || err == nil && addr.IsLoopback()
}

func parseServices(raw *[]string) ([]accountsapi.Service, error) {
	if raw == nil {
		return []accountsapi.Service{accountsapi.ServiceMail}, nil
	}
	in := map[accountsapi.Service]bool{}
	for _, r := range *raw {
		s, err := accountsapi.ParseService(r)
		if err != nil {
			return nil, err
		}
		if in[s] {
			return nil, fmt.Errorf("the service %s is there twice", s)
		}
		in[s] = true
	}
	return slices.DeleteFunc(accountsapi.Services(), func(s accountsapi.Service) bool { return !in[s] }), nil
}

func parseProvider(table provider.Table, r rawAccount) (provider.Provider, error) {
	name, from := r.Provider, table
	if r.OAuth != "" {
		if r.Provider != "" {
			return provider.Provider{}, errors.New("both provider and oauth: oauth is the former name of provider")
		}
		name, from = r.OAuth, table.SigningIn()
	}
	if name == "" {
		return provider.Provider{}, nil
	}
	p, ok := from.Lookup(name)
	if !ok {
		return provider.Provider{}, fmt.Errorf("provider %q: want %s", name, from.Names())
	}
	return p, nil
}

func parseServers(p provider.Provider, r rawAccount, a *accountsapi.Account) error {
	address := a.Identity.Address
	for _, s := range [...]struct {
		proto accountsapi.Protocol
		raw   rawServer
		to    *accountsapi.Server
	}{{accountsapi.IMAP, r.IMAP, &a.Mail.IMAP}, {accountsapi.SMTP, r.SMTP, &a.Mail.SMTP}} {
		if s.raw.Host == "" {
			known := rawServerOf(p.Server(s.proto))
			known.Username = s.raw.Username
			if known.Host != "" {
				s.raw = known
			}
		}
		if s.raw == (rawServer{}) && !a.Uses(accountsapi.ServiceMail) {
			continue
		}
		var err error
		if *s.to, err = parseServer(s.proto, s.raw, address); err != nil {
			return err
		}
	}
	for _, d := range [...]struct {
		proto accountsapi.Protocol
		raw   rawDAV
		to    *accountsapi.DAV
	}{{accountsapi.CalDAV, r.CalDAV, &a.CalDAV}, {accountsapi.CardDAV, r.CardDAV, &a.CardDAV}} {
		if d.raw.URL == "" {
			d.raw.URL = p.DAV(d.proto)
		}
		if d.raw == (rawDAV{}) {
			continue
		}
		var err error
		if *d.to, err = parseDAV(d.proto, d.raw, address); err != nil {
			return err
		}
	}
	for _, s := range a.Services {
		if !p.Offers(s) && !serves(*a, s) {
			return fmt.Errorf("nothing to use it for %s with: give the server", s)
		}
	}
	return nil
}

func serves(a accountsapi.Account, s accountsapi.Service) bool {
	switch s {
	case accountsapi.ServiceMail:
		return a.Mail.IMAP.Host != "" && a.Mail.SMTP.Host != ""
	case accountsapi.ServiceContacts:
		return a.CardDAV.URL != ""
	default:
		return a.CalDAV.URL != ""
	}
}

func parseWatch(raw []string) ([]string, error) {
	watch := []string{accountsapi.Inbox}
	for _, w := range raw {
		if err := folderName("watched", w); err != nil {
			return nil, err
		}
		if strings.EqualFold(w, accountsapi.Inbox) {
			continue
		}
		if slices.Contains(watch, w) {
			return nil, fmt.Errorf("the folder %q is watched twice", w)
		}
		watch = append(watch, w)
	}
	return watch, nil
}

func parseHide(raw []string) ([]string, error) {
	var hide []string
	for _, h := range raw {
		if err := folderName("hidden", h); err != nil {
			return nil, err
		}
		if strings.EqualFold(h, accountsapi.Inbox) {
			return nil, errors.New("the inbox cannot be hidden")
		}
		if slices.Contains(hide, h) {
			return nil, fmt.Errorf("the folder %q is hidden twice", h)
		}
		hide = append(hide, h)
	}
	return hide, nil
}

func parseMail(r rawAccount) (accountsapi.MailSettings, error) {
	m := accountsapi.MailSettings{Archive: r.Archive, Trash: r.Trash, Sent: r.Sent, Drafts: r.Drafts, InitialFetch: DefaultInitialFetch, Poll: DefaultPoll}
	var err error
	if m.Watch, err = parseWatch(r.Watch); err != nil {
		return m, err
	}
	if m.Hide, err = parseHide(r.Hide); err != nil {
		return m, err
	}
	for _, f := range [...]struct{ what, name string }{{"archive", r.Archive}, {"trash", r.Trash}, {"sent", r.Sent}, {"drafts", r.Drafts}} {
		if f.name != "" {
			if err := folderName(f.what, f.name); err != nil {
				return m, err
			}
		}
	}
	if r.InitialFetch != nil {
		if *r.InitialFetch < 1 || *r.InitialFetch > MaxInitialFetch {
			return m, fmt.Errorf("initial-fetch %d: want 1 to %d", *r.InitialFetch, MaxInitialFetch)
		}
		m.InitialFetch = *r.InitialFetch
	}
	if r.Poll != "" {
		if m.Poll, err = time.ParseDuration(r.Poll); err != nil || m.Poll < MinPoll {
			return m, fmt.Errorf("poll %q: want a duration of at least %v", r.Poll, MinPoll)
		}
	}
	return m, nil
}

func parseAccount(table provider.Table, r rawAccount) (accountsapi.Account, error) {
	id, err := accountsapi.ParseID(r.ID)
	if err != nil {
		return accountsapi.Account{}, err
	}
	a, err := parseSettings(table, r)
	if err != nil {
		return accountsapi.Account{}, fmt.Errorf("account %s: %w", id, err)
	}
	a.ID = id
	if a.Name == "" {
		a.Name = string(id)
	}
	return a, nil
}

func parseSettings(table provider.Table, r rawAccount) (accountsapi.Account, error) {
	p, err := parseProvider(table, r)
	if err != nil {
		return accountsapi.Account{}, err
	}
	a := accountsapi.Account{Name: r.Name, Provider: p.Name}
	if a.Identity, err = parseIdentity("identity", r.Identity); err != nil {
		return accountsapi.Account{}, err
	}
	if a.Aliases, err = parseAliases(a.Identity, r.Aliases); err != nil {
		return accountsapi.Account{}, err
	}
	if a.Services, err = parseServices(r.Services); err != nil {
		return accountsapi.Account{}, err
	}
	if a.Mail, err = parseMail(r); err != nil {
		return accountsapi.Account{}, err
	}
	return a, parseServers(p, r, &a)
}

func parseClients(table provider.Table, raw map[string]rawClient) (map[string]provider.Client, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	clients := make(map[string]provider.Client, len(raw))
	signingIn := table.SigningIn()
	for _, name := range slices.Sorted(maps.Keys(raw)) {
		if _, ok := signingIn.Lookup(name); !ok {
			return nil, fmt.Errorf("oauth-clients: %q: want %s", name, signingIn.Names())
		}
		c := raw[name]
		if strings.TrimSpace(c.ID) == "" || c.ID != strings.TrimSpace(c.ID) {
			return nil, fmt.Errorf("oauth-clients: %s: client-id %q: want the id of the client registered there", name, c.ID)
		}
		clients[name] = provider.Client{ID: c.ID, Secret: c.Secret}
	}
	return clients, nil
}

var errNoAccountList = errors.New("no accounts list: write accounts: [] for no accounts")

// Parse reads the file. It is also how Mail alone wrote it, before the
// accounts were anyone else's: an account without services is used for mail,
// and oauth names its provider.
func Parse(table provider.Table, data []byte) (Config, error) {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	var raw rawConfig
	if err := dec.Decode(&raw); err != nil && !errors.Is(err, io.EOF) {
		return Config{}, fmt.Errorf("read the accounts: %w", err)
	}
	if raw.Accounts == nil {
		return Config{}, errNoAccountList
	}
	clients, err := parseClients(table, raw.OAuthClients)
	if err != nil {
		return Config{}, err
	}
	cfg := Config{OAuthClients: clients, Accounts: make([]accountsapi.Account, 0, len(*raw.Accounts))}
	for i, r := range *raw.Accounts {
		a, err := parseAccount(table, r)
		if err != nil {
			return Config{}, fmt.Errorf("account %d: %w", i+1, err)
		}
		if slices.ContainsFunc(cfg.Accounts, func(o accountsapi.Account) bool { return o.ID == a.ID }) {
			return Config{}, fmt.Errorf("account %d: the id %s is taken by another account", i+1, a.ID)
		}
		cfg.Accounts = append(cfg.Accounts, a)
	}
	return cfg, nil
}

func rawServerOf(s accountsapi.Server) rawServer {
	return rawServer{Host: s.Host, Port: int(s.Port), Security: string(s.Security), Username: s.Username}
}

func rawIdentities(list []accountsapi.Identity) []rawIdentity {
	if len(list) == 0 {
		return nil
	}
	out := make([]rawIdentity, len(list))
	for i, id := range list {
		out[i] = rawIdentity(id)
	}
	return out
}

func rawAccountOf(table provider.Table, a accountsapi.Account) rawAccount {
	p, _ := table.Lookup(a.Provider)
	services := make([]string, len(a.Services))
	for i, s := range a.Services {
		services[i] = string(s)
	}
	r := rawAccount{
		ID: string(a.ID), Name: a.Name, Provider: a.Provider, Services: &services,
		Identity: rawIdentity(a.Identity), Aliases: rawIdentities(a.Aliases),
		IMAP: givenServer(p.Server(accountsapi.IMAP), a.Mail.IMAP, a.Identity.Address), SMTP: givenServer(p.Server(accountsapi.SMTP), a.Mail.SMTP, a.Identity.Address),
		CalDAV: givenDAV(p.CalDAV, a.CalDAV, a.Identity.Address), CardDAV: givenDAV(p.CardDAV, a.CardDAV, a.Identity.Address),
		Archive: a.Mail.Archive, Trash: a.Mail.Trash, Sent: a.Mail.Sent, Drafts: a.Mail.Drafts,
		Watch: slices.DeleteFunc(slices.Clone(a.Mail.Watch), func(w string) bool { return strings.EqualFold(w, accountsapi.Inbox) }),
		Hide:  a.Mail.Hide,
	}
	if a.Mail.InitialFetch != 0 {
		r.InitialFetch = &a.Mail.InitialFetch
	}
	if a.Mail.Poll != 0 {
		r.Poll = a.Mail.Poll.String()
	}
	return r
}

func givenServer(known, s accountsapi.Server, address string) rawServer {
	if s.Username == address {
		s.Username = ""
	}
	if s.Host == known.Host && s.Port == known.Port && s.Security == known.Security {
		return rawServer{Username: s.Username}
	}
	return rawServerOf(s)
}

func givenDAV(known string, d accountsapi.DAV, address string) rawDAV {
	if d.Username == address {
		d.Username = ""
	}
	if d.URL == known {
		d.URL = ""
	}
	return rawDAV(d)
}

func rawClientsOf(clients map[string]provider.Client) map[string]rawClient {
	if len(clients) == 0 {
		return nil
	}
	out := make(map[string]rawClient, len(clients))
	for name, c := range clients {
		out[name] = rawClient(c)
	}
	return out
}

// Encode writes what Parse reads, without what the provider or the address
// say already.
func Encode(table provider.Table, cfg Config) ([]byte, error) {
	accounts := make([]rawAccount, len(cfg.Accounts))
	for i, a := range cfg.Accounts {
		accounts[i] = rawAccountOf(table, a)
	}
	raw := rawConfig{OAuthClients: rawClientsOf(cfg.OAuthClients), Accounts: &accounts}
	data, err := yaml.Marshal(raw)
	if err != nil {
		return nil, fmt.Errorf("write the accounts: %w", err)
	}
	parsed, err := Parse(table, data)
	if err != nil {
		return nil, err
	}
	for i, a := range parsed.Accounts {
		accounts[i] = rawAccountOf(table, a)
	}
	if data, err = yaml.Marshal(raw); err != nil {
		return nil, fmt.Errorf("write the accounts: %w", err)
	}
	return data, nil
}
