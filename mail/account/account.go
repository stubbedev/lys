package account

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/mail"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/xdg"
	"go.yaml.in/yaml/v3"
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

type Security string

const (
	TLS      Security = "tls"
	StartTLS Security = "starttls"
)

type Protocol string

const (
	IMAP Protocol = "imap"
	SMTP Protocol = "smtp"
)

type Server struct {
	Host     string
	Port     uint16
	Security Security
	Username string
}

func (s Server) Address() string { return net.JoinHostPort(s.Host, strconv.Itoa(int(s.Port))) }

type Identity struct {
	Name    string
	Address string
}

const (
	Inbox               = "INBOX"
	DefaultInitialFetch = 500
	MaxInitialFetch     = 50_000
	DefaultPoll         = 15 * time.Minute
	MinPoll             = time.Minute
)

type Account struct {
	ID           ID
	Name         string
	Identity     Identity
	IMAP         Server
	SMTP         Server
	Watch        []string
	Archive      string
	Trash        string
	InitialFetch int
	Poll         time.Duration
}

type Config struct {
	Accounts []Account
}

type rawServer struct {
	Host     string `yaml:"host"`
	Port     int    `yaml:"port"`
	Security string `yaml:"security"`
	Username string `yaml:"username"`
}

type rawAccount struct {
	ID       string `yaml:"id"`
	Name     string `yaml:"name"`
	Identity struct {
		Name    string `yaml:"name"`
		Address string `yaml:"address"`
	} `yaml:"identity"`
	IMAP         rawServer `yaml:"imap"`
	SMTP         rawServer `yaml:"smtp"`
	Watch        []string  `yaml:"watch"`
	Archive      string    `yaml:"archive"`
	Trash        string    `yaml:"trash"`
	InitialFetch *int      `yaml:"initial-fetch"`
	Poll         string    `yaml:"poll"`
}

type rawConfig struct {
	Accounts []rawAccount `yaml:"accounts"`
}

var defaultPorts = map[Protocol]map[Security]uint16{
	IMAP: {TLS: 993, StartTLS: 143},
	SMTP: {TLS: 465, StartTLS: 587},
}

func parseServer(p Protocol, r rawServer, username string) (Server, error) {
	if r.Host == "" || strings.ContainsFunc(r.Host, func(c rune) bool { return c <= ' ' || c == '/' || c == 0x7f }) {
		return Server{}, fmt.Errorf("%s host %q: want a host name or address", p, r.Host)
	}
	sec := Security(r.Security)
	if r.Security == "" {
		sec = TLS
	}
	ports, ok := defaultPorts[p][sec]
	if !ok {
		return Server{}, fmt.Errorf("%s security %q: want tls or starttls", p, r.Security)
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

func parseAccount(r rawAccount) (Account, error) {
	id, err := ParseID(r.ID)
	if err != nil {
		return Account{}, err
	}
	addr, err := mail.ParseAddress(r.Identity.Address)
	if err != nil || addr.Name != "" {
		return Account{}, fmt.Errorf("account %s: identity address %q: want a bare address", id, r.Identity.Address)
	}
	a := Account{ID: id, Name: r.Name, Identity: Identity{Name: r.Identity.Name, Address: addr.Address}, Archive: r.Archive, Trash: r.Trash}
	if a.Name == "" {
		a.Name = string(id)
	}
	if a.IMAP, err = parseServer(IMAP, r.IMAP, addr.Address); err != nil {
		return Account{}, fmt.Errorf("account %s: %w", id, err)
	}
	if a.SMTP, err = parseServer(SMTP, r.SMTP, addr.Address); err != nil {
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
	for _, f := range [...]struct{ what, name string }{{"archive", r.Archive}, {"trash", r.Trash}} {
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

func Parse(data []byte) (Config, error) {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	var raw rawConfig
	if err := dec.Decode(&raw); err != nil && !errors.Is(err, io.EOF) {
		return Config{}, fmt.Errorf("read the accounts: %w", err)
	}
	cfg := Config{Accounts: make([]Account, 0, len(raw.Accounts))}
	for i, r := range raw.Accounts {
		a, err := parseAccount(r)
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
