package oauth

import (
	"slices"
	"strings"

	"github.com/stubbedev/lys/mail/transport"
)

type Mechanism string

const (
	XOAuth2     Mechanism = "XOAUTH2"
	OAuthBearer Mechanism = "OAUTHBEARER"
)

type Server struct {
	Host     string
	Port     uint16
	Security transport.Security
}

type Provider struct {
	Name         string
	Title        string
	AuthURL      string
	TokenURL     string
	Scopes       []string
	Params       [][2]string
	RedirectHost string
	Mechanism    Mechanism
	IMAP         Server
	SMTP         Server
	SavesSent    bool
}

type Client struct {
	ID     string
	Secret string
}

var providers = []Provider{
	{ //nolint:gosec // Google's public endpoints; no credential is in the table
		Name:         "google",
		Title:        "Google",
		AuthURL:      "https://accounts.google.com/o/oauth2/v2/auth",
		TokenURL:     "https://oauth2.googleapis.com/token",
		Scopes:       []string{"https://mail.google.com/"},
		Params:       [][2]string{{"access_type", "offline"}, {"prompt", "consent"}},
		RedirectHost: "127.0.0.1",
		Mechanism:    OAuthBearer,
		IMAP:         Server{Host: "imap.gmail.com", Port: 993, Security: transport.TLS},
		SMTP:         Server{Host: "smtp.gmail.com", Port: 465, Security: transport.TLS},
		SavesSent:    true,
	},
	{ //nolint:gosec // Microsoft's public endpoints; no credential is in the table
		Name:     "microsoft",
		Title:    "Microsoft 365",
		AuthURL:  "https://login.microsoftonline.com/common/oauth2/v2.0/authorize",
		TokenURL: "https://login.microsoftonline.com/common/oauth2/v2.0/token",
		Scopes: []string{
			"https://outlook.office.com/IMAP.AccessAsUser.All",
			"https://outlook.office.com/SMTP.Send",
			"offline_access",
		},
		RedirectHost: "localhost",
		Mechanism:    XOAuth2,
		IMAP:         Server{Host: "outlook.office365.com", Port: 993, Security: transport.TLS},
		SMTP:         Server{Host: "smtp.office365.com", Port: 587, Security: transport.StartTLS},
	},
}

func All() []Provider { return slices.Clone(providers) }

func Lookup(name string) (Provider, bool) {
	at := slices.IndexFunc(providers, func(p Provider) bool { return p.Name == name })
	if at < 0 {
		return Provider{}, false
	}
	return providers[at], true
}

func Names() string {
	names := make([]string, len(providers))
	for i, p := range providers {
		names[i] = p.Name
	}
	return strings.Join(names, " or ")
}

func SavesSent(smtpHost string) bool {
	return slices.ContainsFunc(providers, func(p Provider) bool { return p.SavesSent && strings.EqualFold(p.SMTP.Host, smtpHost) })
}
