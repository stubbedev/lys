package account

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net"
	"net/mail"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/stubbedev/lys/lib/atomicfile"
	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/xdg"
	"go.yaml.in/yaml/v3"

	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/mail/oauth"
	"github.com/stubbedev/lys/mail/security"
)

const (
	App      = "lys-mail"
	FileName = "accounts.yaml"
)

type ID string

var idPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)

func ParseID(s string) (ID, error) {
	if !idPattern.MatchString(s) {
		return "", fmt.Errorf("account id %q: want lower-case letters, digits and dashes, starting with a letter or digit, at most 63", s)
	}
	return ID(s), nil
}

type Protocol string

const (
	IMAP Protocol = "imap"
	SMTP Protocol = "smtp"
)

type Server struct {
	Host     string
	Port     uint16
	Security security.Security
	Username string
}

func (s Server) Address() string { return net.JoinHostPort(s.Host, strconv.Itoa(int(s.Port))) }

type Identity struct {
	Name      string
	Address   string
	Signature string
}

const (
	MaxSignature = 4 << 10
	MaxAliases   = 50
)

const (
	Inbox               = mailapi.Inbox
	DefaultInitialFetch = 500
	MaxInitialFetch     = 50_000
	DefaultPoll         = 15 * time.Minute
	MinPoll             = time.Minute
)

type OAuth struct {
	Provider oauth.Provider
	Client   oauth.Client
}

type Account struct {
	ID           ID
	Name         string
	Identity     Identity
	Aliases      []Identity
	OAuth        *OAuth
	IMAP         Server
	SMTP         Server
	Watch        []string
	Hide         []string
	Archive      string
	Trash        string
	Sent         string
	Drafts       string
	InitialFetch int
	Poll         time.Duration
}

func (a Account) Equal(b Account) bool { return reflect.DeepEqual(a, b) }

func (a Account) Watches(folder string) bool { return slices.Contains(a.Watch, folder) }

func (a Account) Hides(folder string) bool { return slices.Contains(a.Hide, folder) }

func (a Account) Identities() []Identity { return append([]Identity{a.Identity}, a.Aliases...) }

func (a Account) IdentityOf(address string) (Identity, bool) {
	for _, id := range a.Identities() {
		if strings.EqualFold(id.Address, address) {
			return id, true
		}
	}
	return Identity{}, false
}

func (a Account) ServerSavesSent() bool { return oauth.SavesSent(a.SMTP.Host) }

type Config struct {
	OAuthClients map[string]oauth.Client
	Accounts     []Account
}

type rawServer struct {
	Host     string `yaml:"host"`
	Port     int    `yaml:"port,omitempty"`
	Security string `yaml:"security,omitempty"`
	Username string `yaml:"username,omitempty"`
}

type rawIdentity struct {
	Name      string `yaml:"name,omitempty"`
	Address   string `yaml:"address"`
	Signature string `yaml:"signature,omitempty"`
}

type rawAccount struct {
	ID           string        `yaml:"id"`
	Name         string        `yaml:"name,omitempty"`
	Identity     rawIdentity   `yaml:"identity"`
	Aliases      []rawIdentity `yaml:"aliases,omitempty"`
	OAuth        string        `yaml:"oauth,omitempty"`
	IMAP         rawServer     `yaml:"imap"`
	SMTP         rawServer     `yaml:"smtp"`
	Watch        []string      `yaml:"watch,omitempty"`
	Hide         []string      `yaml:"hide,omitempty"`
	Archive      string        `yaml:"archive,omitempty"`
	Trash        string        `yaml:"trash,omitempty"`
	Sent         string        `yaml:"sent,omitempty"`
	Drafts       string        `yaml:"drafts,omitempty"`
	InitialFetch *int          `yaml:"initial-fetch,omitempty"`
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

var defaultPorts = map[Protocol]map[security.Security]uint16{
	IMAP: {security.TLS: 993, security.StartTLS: 143},
	SMTP: {security.TLS: 465, security.StartTLS: 587},
}

func parseServer(p Protocol, r rawServer, username string) (Server, error) {
	if r.Host == "" || strings.ContainsFunc(r.Host, func(c rune) bool { return c <= ' ' || c == '/' || c == 0x7f }) {
		return Server{}, fmt.Errorf("%s host %q: want a host name or address", p, r.Host)
	}
	sec := security.Security(r.Security)
	if r.Security == "" {
		sec = security.TLS
	}
	ports, ok := defaultPorts[p][sec]
	if !ok {
		return Server{}, fmt.Errorf("%s security %q: want %s", p, r.Security, security.Names())
	}
	port := ports
	if r.Port != 0 {
		exact, err := intconv.Exact[uint16](r.Port)
		if err != nil || exact == 0 {
			return Server{}, fmt.Errorf("%s port %d: want 1 to 65535", p, r.Port)
		}
		port = exact
	}
	if r.Username != "" {
		username = r.Username
	}
	return Server{Host: r.Host, Port: port, Security: sec, Username: username}, nil
}

func folderName(what, name string) error {
	if name == "" || strings.ContainsAny(name, "\r\n\x00") {
		return fmt.Errorf("%s folder %q: want a folder name", what, name)
	}
	return nil
}

func DefaultServer(p oauth.Provider, proto Protocol) (Server, error) {
	var s oauth.Server
	switch proto {
	case IMAP:
		s = p.IMAP
	case SMTP:
		s = p.SMTP
	}
	if s.Host == "" {
		return Server{}, fmt.Errorf("the %s provider has no %s server to default to", p.Name, proto)
	}
	return Server{Host: s.Host, Port: s.Port, Security: s.Security}, nil
}

func providerServer(p oauth.Provider, proto Protocol, r rawServer) (rawServer, error) {
	if r.Host != "" {
		return r, nil
	}
	d, err := DefaultServer(p, proto)
	if err != nil {
		return rawServer{}, err
	}
	return rawServer{Host: d.Host, Port: int(d.Port), Security: string(d.Security), Username: r.Username}, nil
}

func parseOAuth(name string, clients map[string]oauth.Client) (*OAuth, error) {
	p, ok := oauth.Lookup(name)
	if !ok {
		return nil, fmt.Errorf("oauth %q: want %s", name, oauth.Names())
	}
	c, ok := clients[name]
	if !ok {
		return nil, fmt.Errorf("oauth %s: %w: set oauth-clients.%s.client-id to the OAuth client registered with %s for lys-mail", name, ErrNoClient, name, p.Title)
	}
	return &OAuth{Provider: p, Client: c}, nil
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

func parseIdentity(what string, r rawIdentity) (Identity, error) {
	addr, err := mail.ParseAddress(r.Address)
	if err != nil || addr.Name != "" {
		return Identity{}, fmt.Errorf("%s address %q: want a bare address", what, r.Address)
	}
	if strings.ContainsFunc(r.Name, unicode.IsControl) {
		return Identity{}, fmt.Errorf("%s %s: the name %q holds a control character", what, addr.Address, r.Name)
	}
	if err := signature(r.Signature); err != nil {
		return Identity{}, fmt.Errorf("%s %s: %w", what, addr.Address, err)
	}
	return Identity{Name: r.Name, Address: addr.Address, Signature: r.Signature}, nil
}

func parseAliases(primary Identity, raw []rawIdentity) ([]Identity, error) {
	if len(raw) > MaxAliases {
		return nil, fmt.Errorf("%d aliases: want at most %d", len(raw), MaxAliases)
	}
	if len(raw) == 0 {
		return nil, nil
	}
	out := make([]Identity, 0, len(raw))
	for _, r := range raw {
		alias, err := parseIdentity("alias", r)
		if err != nil {
			return nil, err
		}
		if slices.ContainsFunc(append([]Identity{primary}, out...), func(o Identity) bool { return strings.EqualFold(o.Address, alias.Address) }) {
			return nil, fmt.Errorf("alias %s: the address is the account's already", alias.Address)
		}
		out = append(out, alias)
	}
	return out, nil
}

func parseAccount(r rawAccount, clients map[string]oauth.Client) (Account, error) {
	id, err := ParseID(r.ID)
	if err != nil {
		return Account{}, err
	}
	identity, err := parseIdentity("identity", r.Identity)
	if err != nil {
		return Account{}, fmt.Errorf("account %s: %w", id, err)
	}
	a := Account{ID: id, Name: r.Name, Identity: identity, Archive: r.Archive, Trash: r.Trash, Sent: r.Sent, Drafts: r.Drafts}
	if a.Aliases, err = parseAliases(identity, r.Aliases); err != nil {
		return Account{}, fmt.Errorf("account %s: %w", id, err)
	}
	if a.Name == "" {
		a.Name = string(id)
	}
	if r.OAuth != "" {
		if a.OAuth, err = parseOAuth(r.OAuth, clients); err != nil {
			return Account{}, fmt.Errorf("account %s: %w", id, err)
		}
		if r.IMAP, err = providerServer(a.OAuth.Provider, IMAP, r.IMAP); err != nil {
			return Account{}, fmt.Errorf("account %s: %w", id, err)
		}
		if r.SMTP, err = providerServer(a.OAuth.Provider, SMTP, r.SMTP); err != nil {
			return Account{}, fmt.Errorf("account %s: %w", id, err)
		}
	}
	if a.IMAP, err = parseServer(IMAP, r.IMAP, identity.Address); err != nil {
		return Account{}, fmt.Errorf("account %s: %w", id, err)
	}
	if a.SMTP, err = parseServer(SMTP, r.SMTP, identity.Address); err != nil {
		return Account{}, fmt.Errorf("account %s: %w", id, err)
	}
	a.Watch = []string{Inbox}
	for _, w := range r.Watch {
		if err := folderName("watched", w); err != nil {
			return Account{}, fmt.Errorf("account %s: %w", id, err)
		}
		if strings.EqualFold(w, Inbox) {
			continue
		}
		if slices.Contains(a.Watch, w) {
			return Account{}, fmt.Errorf("account %s: the folder %q is watched twice", id, w)
		}
		a.Watch = append(a.Watch, w)
	}
	for _, h := range r.Hide {
		if err := folderName("hidden", h); err != nil {
			return Account{}, fmt.Errorf("account %s: %w", id, err)
		}
		if strings.EqualFold(h, Inbox) {
			return Account{}, fmt.Errorf("account %s: the inbox cannot be hidden", id)
		}
		if slices.Contains(a.Hide, h) {
			return Account{}, fmt.Errorf("account %s: the folder %q is hidden twice", id, h)
		}
		a.Hide = append(a.Hide, h)
	}
	for _, f := range [...]struct{ what, name string }{{"archive", r.Archive}, {"trash", r.Trash}, {"sent", r.Sent}, {"drafts", r.Drafts}} {
		if f.name != "" {
			if err := folderName(f.what, f.name); err != nil {
				return Account{}, fmt.Errorf("account %s: %w", id, err)
			}
		}
	}
	a.InitialFetch = DefaultInitialFetch
	if r.InitialFetch != nil {
		if *r.InitialFetch < 1 || *r.InitialFetch > MaxInitialFetch {
			return Account{}, fmt.Errorf("account %s: initial-fetch %d: want 1 to %d", id, *r.InitialFetch, MaxInitialFetch)
		}
		a.InitialFetch = *r.InitialFetch
	}
	a.Poll = DefaultPoll
	if r.Poll != "" {
		d, err := time.ParseDuration(r.Poll)
		if err != nil || d < MinPoll {
			return Account{}, fmt.Errorf("account %s: poll %q: want a duration of at least %v", id, r.Poll, MinPoll)
		}
		a.Poll = d
	}
	return a, nil
}

var ErrNoClient = errors.New("no OAuth client id; lys has none registered")

func parseClients(raw map[string]rawClient) (map[string]oauth.Client, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	clients := make(map[string]oauth.Client, len(raw))
	for _, name := range slices.Sorted(maps.Keys(raw)) {
		if _, ok := oauth.Lookup(name); !ok {
			return nil, fmt.Errorf("oauth-clients: %q: want %s", name, oauth.Names())
		}
		c := raw[name]
		if strings.TrimSpace(c.ID) == "" || c.ID != strings.TrimSpace(c.ID) {
			return nil, fmt.Errorf("oauth-clients: %s: %w: set its client-id", name, ErrNoClient)
		}
		clients[name] = oauth.Client{ID: c.ID, Secret: c.Secret}
	}
	return clients, nil
}

var errNoAccountList = errors.New("no accounts list: write accounts: [] for no accounts")

func Parse(data []byte) (Config, error) {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	var raw rawConfig
	if err := dec.Decode(&raw); err != nil && !errors.Is(err, io.EOF) {
		return Config{}, fmt.Errorf("read the accounts: %w", err)
	}
	if raw.Accounts == nil {
		return Config{}, errNoAccountList
	}
	clients, err := parseClients(raw.OAuthClients)
	if err != nil {
		return Config{}, err
	}
	cfg := Config{OAuthClients: clients, Accounts: make([]Account, 0, len(*raw.Accounts))}
	for i, r := range *raw.Accounts {
		a, err := parseAccount(r, clients)
		if err != nil {
			return Config{}, fmt.Errorf("account %d: %w", i+1, err)
		}
		if slices.ContainsFunc(cfg.Accounts, func(o Account) bool { return o.ID == a.ID }) {
			return Config{}, fmt.Errorf("account %d: the id %s is taken by another account", i+1, a.ID)
		}
		cfg.Accounts = append(cfg.Accounts, a)
	}
	return cfg, nil
}

func rawServerOf(s Server) rawServer {
	return rawServer{Host: s.Host, Port: int(s.Port), Security: string(s.Security), Username: s.Username}
}

func rawIdentities(list []Identity) []rawIdentity {
	if len(list) == 0 {
		return nil
	}
	out := make([]rawIdentity, len(list))
	for i, id := range list {
		out[i] = rawIdentity(id)
	}
	return out
}

func rawAccountOf(a Account) rawAccount {
	var provider string
	if a.OAuth != nil {
		provider = a.OAuth.Provider.Name
	}
	r := rawAccount{
		OAuth: provider,
		ID:    string(a.ID), Name: a.Name, Identity: rawIdentity(a.Identity), Aliases: rawIdentities(a.Aliases),
		IMAP: rawServerOf(a.IMAP), SMTP: rawServerOf(a.SMTP), Archive: a.Archive, Trash: a.Trash, Sent: a.Sent, Drafts: a.Drafts,
		Watch: slices.DeleteFunc(slices.Clone(a.Watch), func(w string) bool { return strings.EqualFold(w, Inbox) }),
		Hide:  a.Hide,
	}
	if a.InitialFetch != 0 {
		r.InitialFetch = &a.InitialFetch
	}
	if a.Poll != 0 {
		r.Poll = a.Poll.String()
	}
	return r
}

func rawClientsOf(clients map[string]oauth.Client) map[string]rawClient {
	if len(clients) == 0 {
		return nil
	}
	out := make(map[string]rawClient, len(clients))
	for name, c := range clients {
		out[name] = rawClient(c)
	}
	return out
}

func Encode(cfg Config) ([]byte, error) {
	accounts := make([]rawAccount, len(cfg.Accounts))
	for i, a := range cfg.Accounts {
		accounts[i] = rawAccountOf(a)
	}
	raw := rawConfig{OAuthClients: rawClientsOf(cfg.OAuthClients), Accounts: &accounts}
	data, err := yaml.Marshal(raw)
	if err != nil {
		return nil, fmt.Errorf("write the accounts: %w", err)
	}
	parsed, err := Parse(data)
	if err != nil {
		return nil, err
	}
	for i, a := range parsed.Accounts {
		accounts[i] = rawAccountOf(a)
	}
	if data, err = yaml.Marshal(raw); err != nil {
		return nil, fmt.Errorf("write the accounts: %w", err)
	}
	return data, nil
}

func Save(path string, cfg Config) error {
	data, err := Encode(cfg)
	if err != nil {
		return err
	}
	if info, err := os.Lstat(path); err == nil && info.Mode()&fs.ModeSymlink != 0 {
		return fmt.Errorf("write %s: %w; change the accounts where it is made", path, ErrLinked)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	if err := atomicfile.WriteFile(path, data, 0o600); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}

var ErrLinked = errors.New("the accounts file is a link")

func Path(env xdg.Env) (string, error) {
	dir, ok := env.ConfigDir(App)
	if !ok {
		return "", errors.New("neither XDG_CONFIG_HOME nor HOME is an absolute path")
	}
	return filepath.Join(dir, FileName), nil
}

func Load(path string) (Config, error) {
	data, err := os.ReadFile(path) //nolint:gosec // the user's own accounts file
	if errors.Is(err, os.ErrNotExist) {
		return Config{}, nil
	}
	if err != nil {
		return Config{}, fmt.Errorf("read %s: %w", path, err)
	}
	cfg, err := Parse(data)
	if err != nil {
		return Config{}, fmt.Errorf("%s: %w", path, err)
	}
	return cfg, nil
}

const Schema = "dev.stubbe.lys.Mail.Password"

func Attributes(id ID, p Protocol) map[string]string {
	return map[string]string{"xdg:schema": Schema, "account": string(id), "protocol": string(p)}
}

type Keyring interface {
	Lookup(ctx context.Context, attrs map[string]string) (value []byte, found bool, err error)
}

var ErrNoPassword = errors.New("no password in the Secret Service")

func Password(ctx context.Context, k Keyring, id ID, p Protocol) ([]byte, error) {
	value, found, err := k.Lookup(ctx, Attributes(id, p))
	if err != nil {
		return nil, fmt.Errorf("account %s: read the %s password: %w", id, p, err)
	}
	if !found {
		return nil, fmt.Errorf("account %s: the %s password: %w (store one under %s account=%s protocol=%s)", id, p, ErrNoPassword, Schema, id, p)
	}
	return value, nil
}
