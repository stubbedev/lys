// Package accountsapi is the accounts of the session as lys-accounts serves
// them: what an account is, how each of its services does, and the client
// every program that needs one asks through.
package accountsapi

import (
	"fmt"
	"net"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/stubbedev/lys/lib/dbusx"
)

const (
	Program = "lys-accounts"

	Interface = "dev.stubbe.lys.Accounts1"
)

var ServiceAddress = dbusx.Address{Name: Interface, Path: "/dev/stubbe/lys/Accounts", Interface: Interface, Activatable: true}

// ID names an account: in the file, on the bus, in the keyring and in the
// stores of the services.
type ID string

const maxID = 63

var idPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)

// Pattern is what an id matches.
func (ID) Pattern() string { return idPattern.String() }

func ParseID(s string) (ID, error) {
	if !idPattern.MatchString(s) {
		return "", fmt.Errorf("account id %q: want lower-case letters, digits and dashes, starting with a letter or digit, at most %d", s, maxID)
	}
	return ID(s), nil
}

// IDFor is the id of an account called name: its words in lower case, joined
// by dashes.
func IDFor(name string) (ID, error) {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(strings.TrimSpace(name)) {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') {
			dash = true
			continue
		}
		if dash && b.Len() > 0 {
			b.WriteByte('-')
		}
		b.WriteRune(r)
		dash = false
	}
	return ParseID(b.String()[:min(b.Len(), maxID)])
}

// Service is what an account is used for.
type Service string

const (
	ServiceMail     Service = "mail"
	ServiceCalendar Service = "calendar"
	ServiceContacts Service = "contacts"
	ServiceTodos    Service = "todos"
)

func Services() []Service {
	return []Service{ServiceMail, ServiceCalendar, ServiceContacts, ServiceTodos}
}

// Values are the services by name.
func (Service) Values() []string { return names(Services()) }

func ParseService(s string) (Service, error) {
	if !slices.Contains(Services(), Service(s)) {
		return "", fmt.Errorf("service %q: want %s", s, strings.Join(names(Services()), ", "))
	}
	return Service(s), nil
}

func names[T ~string](all []T) []string {
	out := make([]string, len(all))
	for i, v := range all {
		out[i] = string(v)
	}
	return out
}

// Protocol is how a program speaks to one of an account's servers.
type Protocol string

const (
	IMAP    Protocol = "imap"
	SMTP    Protocol = "smtp"
	CalDAV  Protocol = "caldav"
	CardDAV Protocol = "carddav"
)

func Protocols() []Protocol { return []Protocol{IMAP, SMTP, CalDAV, CardDAV} }

func ParseProtocol(s string) (Protocol, error) {
	if !slices.Contains(Protocols(), Protocol(s)) {
		return "", fmt.Errorf("protocol %q: want %s", s, strings.Join(names(Protocols()), ", "))
	}
	return Protocol(s), nil
}

// Service is the service whose own password p logs in with. Todos are kept
// on the calendars' server.
func (p Protocol) Service() Service {
	switch p {
	case CalDAV:
		return ServiceCalendar
	case CardDAV:
		return ServiceContacts
	default:
		return ServiceMail
	}
}

// Protocols are what s is done over.
func (s Service) Protocols() []Protocol {
	switch s {
	case ServiceMail:
		return []Protocol{IMAP, SMTP}
	case ServiceContacts:
		return []Protocol{CardDAV}
	default:
		return []Protocol{CalDAV}
	}
}

// Server is one mail server; no host is no server.
type Server struct {
	Host     string   `json:"host"`
	Port     uint16   `json:"port"`
	Security Security `json:"security"`
	Username string   `json:"username"`
}

func (s Server) Address() string { return net.JoinHostPort(s.Host, strconv.Itoa(int(s.Port))) }

// DAV is where a CalDAV or CardDAV client begins; no URL is no server.
type DAV struct {
	URL      string `json:"url"`
	Username string `json:"username"`
}

type Identity struct {
	Name      string `json:"name"`
	Address   string `json:"address"`
	Signature string `json:"signature"`
}

// Inbox is the name every IMAP server gives the folder new mail comes to.
const Inbox = "INBOX"

// MailSettings is what Mail needs of an account.
type MailSettings struct {
	IMAP         Server        `json:"imap"`
	SMTP         Server        `json:"smtp"`
	Watch        []string      `json:"watch"`
	Hide         []string      `json:"hide"`
	Archive      string        `json:"archive"`
	Trash        string        `json:"trash"`
	Sent         string        `json:"sent"`
	Drafts       string        `json:"drafts"`
	InitialFetch uint32        `json:"initial_fetch"`
	Poll         time.Duration `json:"poll"`
}

func (m MailSettings) Watches(folder string) bool { return slices.Contains(m.Watch, folder) }

func (m MailSettings) Hides(folder string) bool { return slices.Contains(m.Hide, folder) }

// Account is one person's account with one provider. Provider names an entry
// of the provider table, or is empty for servers of its own.
type Account struct {
	ID       ID           `json:"id"`
	Name     string       `json:"name"`
	Provider string       `json:"provider"`
	Identity Identity     `json:"identity"`
	Aliases  []Identity   `json:"aliases"`
	Services []Service    `json:"services"`
	Mail     MailSettings `json:"mail"`
	CalDAV   DAV          `json:"caldav"`
	CardDAV  DAV          `json:"carddav"`
}

func (a Account) Equal(b Account) bool { return reflect.DeepEqual(a, b) }

func (a Account) Uses(s Service) bool { return slices.Contains(a.Services, s) }

func (a Account) Identities() []Identity { return append([]Identity{a.Identity}, a.Aliases...) }

func (a Account) IdentityOf(address string) (Identity, bool) {
	for _, id := range a.Identities() {
		if strings.EqualFold(id.Address, address) {
			return id, true
		}
	}
	return Identity{}, false
}

// Using is the accounts used for s.
func Using(all []Account, s Service) []Account {
	return slices.DeleteFunc(slices.Clone(all), func(a Account) bool { return !a.Uses(s) })
}

// State is how a service of an account does.
type State string

const (
	StateOffline   State = "offline"
	StateSyncing   State = "syncing"
	StateConnected State = "connected"
	StateSignIn    State = "sign-in"
)

func States() []State { return []State{StateOffline, StateSyncing, StateConnected, StateSignIn} }

func ParseState(s string) (State, error) {
	if !slices.Contains(States(), State(s)) {
		return "", fmt.Errorf("state %q: want %s", s, strings.Join(names(States()), ", "))
	}
	return State(s), nil
}

// Status is the state of one service of one account, with the reason in
// words when there is one.
type Status struct {
	Account ID      `json:"account"`
	Service Service `json:"service"`
	State   State   `json:"state"`
	Error   string  `json:"error"`
	// Synced is when the service last had all there was, in Unix seconds, 0
	// for never.
	Synced int64 `json:"synced"`
}

// StatusOf is the one of a service of an account among all.
func StatusOf(all []Status, id ID, s Service) (Status, bool) {
	at := slices.IndexFunc(all, func(st Status) bool { return st.Account == id && st.Service == s })
	if at < 0 {
		return Status{}, false
	}
	return all[at], true
}

// Token is an access token and the second, in Unix time, that it ends at.
type Token struct {
	Access string
	Expiry int64
}

// OAuthClient is the client the accounts of a provider sign in through: its
// id, "" until the user gave one, and the page on getting one. The secret is
// never read back.
type OAuthClient struct {
	Provider string `json:"provider"`
	Title    string `json:"title"`
	Guide    string `json:"guide"`
	ID       string `json:"id"`
}

// Attempt is one place an account's servers were looked for. Error says why
// it could not be; without one and not Found, nothing was there.
type Attempt struct {
	Where string `json:"where"`
	Found bool   `json:"found"`
	Error string `json:"error"`
}

// String is the attempt as one is told why nothing was found.
func (a Attempt) String() string {
	switch {
	case a.Error != "":
		return a.Where + ": " + a.Error
	case a.Found:
		return a.Where + ": found"
	default:
		return a.Where + ": nothing there"
	}
}

// NotFound is why a server was not found: what was tried, a line for each.
type NotFound []Attempt

func (n NotFound) Error() string {
	said := make([]string, len(n))
	for i, a := range n {
		said[i] = a.String()
	}
	return strings.Join(said, "\n")
}

// Found is what is known of an account from its address alone. Missing are
// the protocols whose server has to be asked for.
type Found struct {
	Provider string     `json:"provider"`
	IMAP     Server     `json:"imap"`
	SMTP     Server     `json:"smtp"`
	CalDAV   DAV        `json:"caldav"`
	CardDAV  DAV        `json:"carddav"`
	Missing  []Protocol `json:"missing"`
	Tried    []Attempt  `json:"tried"`
}

const errorPrefix = Interface + ".Error."

var (
	ErrNoSuchAccount = dbusx.NewNamedError(errorPrefix+"NoSuchAccount", "no such account")
	ErrBadAddress    = dbusx.NewNamedError(errorPrefix+"BadAddress", "not a mail address")
	ErrLinked        = dbusx.NewNamedError(errorPrefix+"Linked", "the accounts file is a link")
	ErrBadFile       = dbusx.NewNamedError(errorPrefix+"BadFile", "the accounts file has a mistake")
	ErrNoFile        = dbusx.NewNamedError(errorPrefix+"NoFile", "there is no accounts file")
	ErrNoClient      = dbusx.NewNamedError(errorPrefix+"NoClient", "no OAuth client id; lys has none registered")
	ErrNoPassword    = dbusx.NewNamedError(errorPrefix+"NoPassword", "no password in the Secret Service")
	ErrSignIn        = dbusx.NewNamedError(errorPrefix+"SignIn", "the account needs to sign in")
	ErrRefused       = dbusx.NewNamedError(errorPrefix+"Refused", "the accounts are not for this program")
	ErrNotAllowed    = dbusx.NewNamedError(errorPrefix+"NotAllowed", "the sign-in does not allow this service")
)

type StatusEvent struct {
	Status []Status `dbus:"status"`
}

type CredentialsEvent struct {
	Account ID `dbus:"account"`
}

// SyncEvent asks the programs that run the services of an account to sync it
// now.
type SyncEvent struct {
	Account ID `dbus:"account"`
}

var (
	AccountsChanged    = dbusx.NewSignal[struct{}](Interface, "AccountsChanged")
	StatusChanged      = dbusx.NewSignal[StatusEvent](Interface, "StatusChanged")
	CredentialsChanged = dbusx.NewSignal[CredentialsEvent](Interface, "CredentialsChanged")
	SyncAsked          = dbusx.NewSignal[SyncEvent](Interface, "SyncAsked")
)
