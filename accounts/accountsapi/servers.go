package accountsapi

import (
	"errors"
	"fmt"
	"net"
	"net/mail"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/lib/urischeme"
)

// ParseAddress is the mail address that s is, without a name to it.
func ParseAddress(s string) (string, error) {
	a, err := mail.ParseAddress(s)
	if err != nil || a.Name != "" {
		return "", fmt.Errorf("%q: want a bare address", s)
	}
	return a.Address, nil
}

// ErrNoServer is a text that names no server.
var ErrNoServer = errors.New("not the address of a server")

// ParseServer is the mail server for p that text names, as HOST or HOST:PORT. It
// is spoken to over TLS but on the port of STARTTLS.
func ParseServer(p Protocol, text string) (Server, error) {
	s := Server{Host: text, Security: TLS}
	if host, port, err := net.SplitHostPort(text); err == nil {
		n, err := strconv.ParseUint(port, 10, 16)
		if err != nil || n == 0 {
			return Server{}, fmt.Errorf("%q: %w", text, ErrNoServer)
		}
		s.Host, s.Port = host, uint16(n)
	}
	if s.Host == "" || strings.ContainsAny(s.Host, ":/ ") {
		return Server{}, fmt.Errorf("%q: %w", text, ErrNoServer)
	}
	if upgraded, ok := DefaultPort(p, StartTLS); ok && s.Port == upgraded {
		s.Security = StartTLS
	}
	return s, nil
}

// ParseDAV is the CalDAV or CardDAV server that text names, as a host or as an
// https address. path is where on a host it is, unless that is not known.
func ParseDAV(text, path string) (DAV, error) {
	at := text
	if !strings.Contains(at, "://") {
		at = urischeme.HTTPS + at
	}
	u, err := url.Parse(at)
	if err != nil || u.Host == "" || !strings.HasPrefix(at, urischeme.HTTPS) {
		return DAV{}, fmt.Errorf("%q: %w", text, ErrNoServer)
	}
	if path != "" && (u.Path == "" || u.Path == "/") {
		u.Path = path
	}
	return DAV{URL: u.String()}, nil
}

// Serves reports whether the account has a server for p.
func (a Account) Serves(p Protocol) bool {
	switch p {
	case IMAP:
		return a.Mail.IMAP.Host != ""
	case SMTP:
		return a.Mail.SMTP.Host != ""
	case CalDAV:
		return a.CalDAV.URL != ""
	case CardDAV:
		return a.CardDAV.URL != ""
	}
	return false
}

// Lacking are the protocols that the services of the account are done over and
// it has no server for.
func (a Account) Lacking() []Protocol {
	var out []Protocol
	for _, s := range a.Services {
		for _, p := range s.Protocols() {
			if !a.Serves(p) && !slices.Contains(out, p) {
				out = append(out, p)
			}
		}
	}
	return out
}

// Served is the account with the servers of f for protocols.
func (a Account) Served(f Found, protocols []Protocol) Account {
	for _, p := range protocols {
		switch p {
		case IMAP:
			a.Mail.IMAP = f.IMAP
		case SMTP:
			a.Mail.SMTP = f.SMTP
		case CalDAV:
			a.CalDAV = f.CalDAV
		case CardDAV:
			a.CardDAV = f.CardDAV
		}
	}
	return a
}

// Called is the account with username as its name on every server it has.
func (a Account) Called(username string) Account {
	if a.Serves(IMAP) {
		a.Mail.IMAP.Username = username
	}
	if a.Serves(SMTP) {
		a.Mail.SMTP.Username = username
	}
	if a.Serves(CalDAV) {
		a.CalDAV.Username = username
	}
	if a.Serves(CardDAV) {
		a.CardDAV.Username = username
	}
	return a
}

// Turned is the account used for s, or not. The services keep their order.
func (a Account) Turned(s Service, on bool) Account {
	a.Services = slices.DeleteFunc(Services(), func(o Service) bool {
		if o == s {
			return !on
		}
		return !a.Uses(o)
	})
	return a
}
