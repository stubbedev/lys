package accountsfile

import (
	"math"
	"time"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/accounts/provider"
)

// port is where a server listens.
type port int

func (port) Bounds() (least, greatest int) { return 1, math.MaxUint16 }

// fetchCount is how many messages of a folder the first sync gets.
type fetchCount int

func (fetchCount) Bounds() (least, greatest int) { return 1, MaxInitialFetch }
func (fetchCount) Default() any                  { return DefaultInitialFetch }

// pollMinutes is the whole minutes between two looks at a folder.
type pollMinutes int

func (pollMinutes) Bounds() (least, greatest int) { return 1, int(minutesOf(MaxPoll)) }
func (pollMinutes) Default() any                  { return int(minutesOf(DefaultPoll)) }

// minutesOf is d in minutes, rounded up.
func minutesOf(d time.Duration) pollMinutes {
	return pollMinutes((d + time.Minute - 1) / time.Minute)
}

// providerName is the name of a provider lys knows.
type providerName string

func (providerName) Values() []string { return provider.Known.Names() }

// signInName is the name of a provider one signs in to in a browser.
type signInName string

func (signInName) Values() []string { return provider.Known.SigningIn().Names() }

type rawServer struct {
	Host     string               `yaml:"host,omitempty" doc:"The server's name or address; the provider's when left out."`
	Port     port                 `yaml:"port,omitempty" doc:"The usual port of the server and its security when left out."`
	Security accountsapi.Security `yaml:"security,omitempty" doc:"How the connection is encrypted, tls when left out."`
	Username string               `yaml:"username,omitempty" doc:"The name to log in with; the identity's address when left out."`
}

type rawIdentity struct {
	Name      string `yaml:"name,omitempty" doc:"The name messages are from."`
	Address   string `yaml:"address" doc:"The address messages are from."`
	Signature string `yaml:"signature,omitempty" doc:"The text under each message."`
}

type rawDAV struct {
	URL      string `yaml:"url,omitempty" doc:"An https address; the provider's when left out."`
	Username string `yaml:"username,omitempty" doc:"The name to log in with; the identity's address when left out."`
}

type rawAccount struct {
	ID           accountsapi.ID         `yaml:"id" doc:"What the account is known by, unlike that of any other."`
	Name         string                 `yaml:"name,omitempty" doc:"The name shown; the id when left out."`
	Identity     rawIdentity            `yaml:"identity" doc:"Who you are."`
	Aliases      []rawIdentity          `yaml:"aliases,omitempty" doc:"Other addresses you send as."`
	Provider     providerName           `yaml:"provider,omitempty" doc:"Whose servers the account is on."`
	Services     *[]accountsapi.Service `yaml:"services,omitempty" doc:"What the account is used for, mail when left out."`
	IMAP         rawServer              `yaml:"imap,omitempty" doc:"The server mail is read from."`
	SMTP         rawServer              `yaml:"smtp,omitempty" doc:"The server mail is sent through."`
	CalDAV       rawDAV                 `yaml:"caldav,omitempty" doc:"The server of the calendars and todos."`
	CardDAV      rawDAV                 `yaml:"carddav,omitempty" doc:"The server of the contacts."`
	Watch        []string               `yaml:"watch,omitempty" doc:"Folders synced at once, as the inbox is."`
	Hide         []string               `yaml:"hide,omitempty" doc:"Folders that are not shown, counted or synced."`
	Archive      string                 `yaml:"archive,omitempty" doc:"The folder Archive moves a message to; the server's when left out."`
	Trash        string                 `yaml:"trash,omitempty" doc:"The folder of deleted messages; the server's when left out."`
	Sent         string                 `yaml:"sent,omitempty" doc:"The folder of sent messages; the server's when left out."`
	Drafts       string                 `yaml:"drafts,omitempty" doc:"The folder of drafts; the server's when left out."`
	InitialFetch *fetchCount            `yaml:"initial-fetch,omitempty" doc:"The newest messages of each folder that the first sync gets."`
	PollMinutes  *pollMinutes           `yaml:"poll-minutes,omitempty" doc:"The minutes between two syncs of the folders that are not watched."`
}

type rawClient struct {
	ID     string `yaml:"client-id" doc:"The id of the client you registered with the provider."`
	Secret string `yaml:"client-secret,omitempty" doc:"The secret the provider gave it, if any."`
}

type rawConfig struct {
	OAuthClients map[signInName]rawClient `yaml:"oauth-clients,omitempty" doc:"Your own OAuth client at each provider you sign in to in a browser."`
	Accounts     *[]rawAccount            `yaml:"accounts" doc:"Your accounts; the first one is what new messages are from."`
}
