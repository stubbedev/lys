// Package provider is the table of the account providers lys knows: whose
// addresses are theirs, where their servers are and how one signs in.
package provider

import (
	"slices"
	"strings"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
)

// Mechanism is how a mail server takes an access token.
type Mechanism string

const (
	XOAuth2     Mechanism = "XOAUTH2"
	OAuthBearer Mechanism = "OAUTHBEARER"
)

// Grant is what a service needs to be allowed. An access token is good for
// one audience; a provider whose tokens are good for all of its scopes has
// the empty one alone. An audience that is an address is the beginning of its
// scopes, which the provider may leave out where it names what was allowed.
type Grant struct {
	Audience string
	Scopes   []string
}

// OAuth is how one signs in to a provider in a browser.
type OAuth struct {
	AuthURL      string
	TokenURL     string
	Params       [][2]string
	RedirectHost string
	Mechanism    Mechanism
	Grants       map[accountsapi.Service]Grant
	// Always is asked for with every audience and names nothing that is
	// allowed.
	Always []string
}

// Provider is one of the table. Its zero servers are ones it does not have.
type Provider struct {
	Name  string
	Title string
	// Logo names its icon, "" for one that has none.
	Logo string
	// Domains are the domains of its own addresses, and Exchangers what the
	// names of its mail exchangers end in, for the addresses of others that it
	// hosts.
	Domains    []string
	Exchangers []string
	// OAuth is nil for one that is logged in to with a password.
	OAuth     *OAuth
	IMAP      accountsapi.Server
	SMTP      accountsapi.Server
	CalDAV    string
	CardDAV   string
	SavesSent bool
	// DAVPath is where the calendars and contacts are on a server of the
	// user's own.
	DAVPath string
	// Guide is a page on getting the client id or the password it wants.
	Guide string
}

// Client is an OAuth client the user registered with a provider.
type Client struct {
	ID     string
	Secret string
}

// Offers reports whether an account of p can be used for s without a server
// being named.
func (p Provider) Offers(s accountsapi.Service) bool {
	if p.OAuth != nil {
		_, ok := p.OAuth.Grants[s]
		return ok
	}
	switch s {
	case accountsapi.ServiceMail:
		return p.IMAP.Host != "" && p.SMTP.Host != ""
	case accountsapi.ServiceContacts:
		return p.CardDAV != ""
	default:
		return p.CalDAV != ""
	}
}

// DAV is where p's calendars or contacts are, "" when it has none there.
func (p Provider) DAV(proto accountsapi.Protocol) string {
	if proto == accountsapi.CardDAV {
		return p.CardDAV
	}
	return p.CalDAV
}

// Server is p's mail server for proto, without a host when it has none.
func (p Provider) Server(proto accountsapi.Protocol) accountsapi.Server {
	switch proto {
	case accountsapi.IMAP:
		return p.IMAP
	case accountsapi.SMTP:
		return p.SMTP
	default:
		return accountsapi.Server{}
	}
}

func tls(host string, port uint16) accountsapi.Server {
	return accountsapi.Server{Host: host, Port: port, Security: accountsapi.TLS}
}

func startTLS(host string, port uint16) accountsapi.Server {
	return accountsapi.Server{Host: host, Port: port, Security: accountsapi.StartTLS}
}

const (
	graph   = "https://graph.microsoft.com/"
	outlook = "https://outlook.office.com/"

	signInGuide = "https://stubbedev.github.io/lys/accounts/#signing-in-with-google-or-microsoft-365"
)

// Table is providers in the order they are offered.
type Table []Provider

// The providers that keep some of what an account has behind an interface of
// their own.
const (
	Google    = "google"
	Microsoft = "microsoft"
)

// Known is every provider lys knows.
var Known = Table{
	{
		Name:       Google,
		Title:      "Google",
		Logo:       symbolic.LogoGoogle,
		Domains:    []string{"gmail.com", "googlemail.com"},
		Exchangers: []string{"google.com", "googlemail.com"},
		OAuth: &OAuth{ //nolint:gosec // Google's public endpoints; no credential is in the table
			AuthURL:      "https://accounts.google.com/o/oauth2/v2/auth",
			TokenURL:     "https://oauth2.googleapis.com/token",
			Params:       [][2]string{{"access_type", "offline"}, {"prompt", "consent"}},
			RedirectHost: "127.0.0.1",
			Mechanism:    OAuthBearer,
			Grants: map[accountsapi.Service]Grant{
				accountsapi.ServiceMail:     {Scopes: []string{"https://mail.google.com/"}},
				accountsapi.ServiceCalendar: {Scopes: []string{"https://www.googleapis.com/auth/calendar"}},
				accountsapi.ServiceContacts: {Scopes: []string{"https://www.googleapis.com/auth/carddav"}},
				accountsapi.ServiceTodos:    {Scopes: []string{"https://www.googleapis.com/auth/tasks"}},
			},
		},
		IMAP:      tls("imap.gmail.com", 993),
		SMTP:      tls("smtp.gmail.com", 465),
		CalDAV:    "https://apidata.googleusercontent.com/caldav/v2/",
		CardDAV:   "https://www.googleapis.com/.well-known/carddav",
		SavesSent: true,
		Guide:     signInGuide,
	},
	{
		Name:       Microsoft,
		Title:      "Microsoft 365",
		Logo:       symbolic.LogoMicrosoft,
		Domains:    []string{"outlook.com", "hotmail.com", "live.com", "msn.com"},
		Exchangers: []string{"mail.protection.outlook.com", "mx.microsoft"},
		OAuth: &OAuth{ //nolint:gosec // Microsoft's public endpoints; no credential is in the table
			AuthURL:      "https://login.microsoftonline.com/common/oauth2/v2.0/authorize",
			TokenURL:     "https://login.microsoftonline.com/common/oauth2/v2.0/token",
			RedirectHost: "localhost",
			Mechanism:    XOAuth2,
			Grants: map[accountsapi.Service]Grant{
				accountsapi.ServiceMail:     {Audience: outlook, Scopes: []string{outlook + "IMAP.AccessAsUser.All", outlook + "SMTP.Send"}},
				accountsapi.ServiceCalendar: {Audience: graph, Scopes: []string{graph + "Calendars.ReadWrite"}},
				accountsapi.ServiceContacts: {Audience: graph, Scopes: []string{graph + "Contacts.ReadWrite"}},
				accountsapi.ServiceTodos:    {Audience: graph, Scopes: []string{graph + "Tasks.ReadWrite"}},
			},
			Always: []string{"offline_access"},
		},
		IMAP:  tls("outlook.office365.com", 993),
		SMTP:  startTLS("smtp.office365.com", 587),
		Guide: signInGuide,
	},
	{
		Name:       "icloud",
		Title:      "iCloud",
		Logo:       symbolic.LogoIcloud,
		Domains:    []string{"icloud.com", "me.com", "mac.com"},
		Exchangers: []string{"mail.icloud.com"},
		IMAP:       tls("imap.mail.me.com", 993),
		SMTP:       startTLS("smtp.mail.me.com", 587),
		CalDAV:     "https://caldav.icloud.com/",
		CardDAV:    "https://contacts.icloud.com/",
		Guide:      "https://support.apple.com/102654",
	},
	{
		Name:       "fastmail",
		Title:      "Fastmail",
		Logo:       symbolic.LysFastmail,
		Domains:    []string{"fastmail.com", "fastmail.fm", "fastmail.net", "fastmail.org"},
		Exchangers: []string{"messagingengine.com"},
		IMAP:       tls("imap.fastmail.com", 993),
		SMTP:       tls("smtp.fastmail.com", 465),
		CalDAV:     "https://caldav.fastmail.com/",
		CardDAV:    "https://carddav.fastmail.com/",
		Guide:      "https://www.fastmail.help/hc/en-us/articles/360058752854",
	},
	{
		Name:    "nextcloud",
		Title:   "Nextcloud",
		Logo:    symbolic.LogoNextcloud,
		DAVPath: "/remote.php/dav/",
		Guide:   "https://docs.nextcloud.com/server/latest/user_manual/en/session_management.html",
	},
	{
		Name:       "yahoo",
		Title:      "Yahoo",
		Logo:       symbolic.LogoYahoo,
		Domains:    []string{"yahoo.com", "ymail.com", "rocketmail.com", "yahoo.co.uk", "yahoo.de", "yahoo.es", "yahoo.fr", "yahoo.it"},
		Exchangers: []string{"yahoodns.net"},
		IMAP:       tls("imap.mail.yahoo.com", 993),
		SMTP:       tls("smtp.mail.yahoo.com", 465),
		CalDAV:     "https://caldav.calendar.yahoo.com/",
		CardDAV:    "https://carddav.address.yahoo.com/",
		Guide:      "https://help.yahoo.com/kb/SLN15241.html",
	},
	{
		Name:    "gmx",
		Title:   "GMX",
		Logo:    symbolic.LogoGmx,
		Domains: []string{"gmx.net", "gmx.de", "gmx.at", "gmx.ch"},
		IMAP:    tls("imap.gmx.net", 993),
		SMTP:    tls("mail.gmx.net", 465),
		CalDAV:  "https://caldav.gmx.net/",
		CardDAV: "https://carddav.gmx.net/",
	},
	{
		Name:    "webde",
		Title:   "WEB.DE",
		Logo:    symbolic.LogoWebdotde,
		Domains: []string{"web.de"},
		IMAP:    tls("imap.web.de", 993),
		SMTP:    startTLS("smtp.web.de", 587),
		CalDAV:  "https://caldav.web.de/",
		CardDAV: "https://carddav.web.de/",
	},
	{
		Name:       "mailbox",
		Title:      "mailbox.org",
		Logo:       symbolic.LogoMailbox,
		Domains:    []string{"mailbox.org"},
		Exchangers: []string{"mailbox.org"},
		IMAP:       tls("imap.mailbox.org", 993),
		SMTP:       tls("smtp.mailbox.org", 465),
		CalDAV:     "https://dav.mailbox.org/caldav/",
		CardDAV:    "https://dav.mailbox.org/carddav/",
	},
	{
		Name:    "posteo",
		Title:   "Posteo",
		Domains: []string{"posteo.de", "posteo.net", "posteo.eu", "posteo.org"},
		IMAP:    tls("posteo.de", 993),
		SMTP:    tls("posteo.de", 465),
		CalDAV:  "https://posteo.de:8443/",
		CardDAV: "https://posteo.de:8443/",
	},
}

func (t Table) first(is func(Provider) bool) (Provider, bool) {
	at := slices.IndexFunc(t, is)
	if at < 0 {
		return Provider{}, false
	}
	return t[at], true
}

func (t Table) Lookup(name string) (Provider, bool) {
	return t.first(func(p Provider) bool { return p.Name == name })
}

// Names is every name.
func (t Table) Names() []string {
	names := make([]string, len(t))
	for i, p := range t {
		names[i] = p.Name
	}
	return names
}

// NameList is every name, as an error lists them.
func (t Table) NameList() string { return strings.Join(t.Names(), ", ") }

// SigningIn is the providers one signs in to in a browser.
func (t Table) SigningIn() Table {
	return slices.DeleteFunc(slices.Clone(t), func(p Provider) bool { return p.OAuth == nil })
}

// OfDomain is the provider whose own addresses are at domain.
func (t Table) OfDomain(domain string) (Provider, bool) {
	return t.first(func(p Provider) bool {
		return slices.ContainsFunc(p.Domains, func(d string) bool { return strings.EqualFold(d, domain) })
	})
}

// OfExchanger is the provider that takes the mail sent to host.
func (t Table) OfExchanger(host string) (Provider, bool) {
	host = "." + strings.ToLower(strings.TrimSuffix(host, "."))
	return t.first(func(p Provider) bool {
		return slices.ContainsFunc(p.Exchangers, func(e string) bool { return strings.HasSuffix(host, "."+e) })
	})
}

// OfIMAP is the provider whose IMAP server is host.
func (t Table) OfIMAP(host string) (Provider, bool) {
	return t.first(func(p Provider) bool { return host != "" && strings.EqualFold(p.IMAP.Host, host) })
}

// SignsIn is how accounts of the provider called name sign in, nil for a
// password.
func (t Table) SignsIn(name string) *OAuth {
	p, _ := t.Lookup(name)
	return p.OAuth
}

// SavesSent reports whether a message sent through smtpHost is in the Sent
// folder without being put there.
func (t Table) SavesSent(smtpHost string) bool {
	_, ok := t.first(func(p Provider) bool { return p.SavesSent && strings.EqualFold(p.SMTP.Host, smtpHost) })
	return ok
}
