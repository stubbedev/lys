package agentsapi

import (
	"context"
	"time"

	"github.com/stubbedev/lys/desktop/config"
)

// SignInKind is a way to give a provider access.
type SignInKind string

// The ways. A provider without any is asked as it is.
const (
	// SignInKey is an API key, which SaveProvider keeps.
	SignInKey SignInKind = "key"
	// SignInKeyMaybe is an API key that the provider may do without.
	SignInKeyMaybe SignInKind = "key-maybe"
	// SignInDevice is a code that the user enters on a page (StartSignIn).
	SignInDevice SignInKind = "device"
	// SignInCopilot is a sign-in to GitHub Copilot that another program left on
	// this machine (ImportCopilot).
	SignInCopilot SignInKind = "copilot"
	// SignInElsewhere is what the user signed in with in another program, as the
	// command line of Google Cloud. Nothing is to be done here.
	SignInElsewhere SignInKind = "elsewhere"
)

// ProviderState is whether a provider can be asked, as far as that is known
// without asking it.
type ProviderState string

// The states of a provider.
const (
	ProviderReady ProviderState = "ready"
	// ProviderSignedOut is one without the key or the sign-in that it needs.
	ProviderSignedOut ProviderState = "signed-out"
	// ProviderFaulty is one whose settings cannot be used.
	ProviderFaulty ProviderState = "faulty"
)

// ReadyProvider is a provider that lys knows, for the user to set up.
type ReadyProvider struct {
	// ID is what it is called when the user calls it nothing else.
	ID   string `json:"id"`
	Name string `json:"name"`
	// Settings are what it is set up with. A part of its address that the user
	// fills in is written as ${NAME}.
	Settings config.LauncherAIProvider `json:"settings"`
	// Fields are the keys of the settings that the user has to fill in.
	Fields []string `json:"fields,omitempty"`
	// Headers are those that lys sends it by itself, none of them a secret.
	Headers map[string]string `json:"headers,omitempty"`
	SignIns []SignInKind      `json:"signIns,omitempty"`
	// Models are those it has, the best first, whose Ref names it by its ID.
	Models []Model `json:"models,omitempty"`
}

// Provider is a provider that the user has set up.
type Provider struct {
	ID string `json:"id"`
	// Name is that of the ReadyProvider at its address, else its ID.
	Name  string        `json:"name"`
	State ProviderState `json:"state"`
	// Problem is why it is ProviderFaulty, why whether it is signed in cannot be
	// told, or why it did not list its models, "" for none.
	Problem string `json:"problem,omitempty"`
	// SignIns are the ways to give it access, and SignedIn the one that was
	// used, "" for none.
	SignIns  []SignInKind `json:"signIns,omitempty"`
	SignedIn SignInKind   `json:"signedIn,omitempty"`
	// Default is the one that is asked when none is named.
	Default bool    `json:"default,omitempty"`
	Models  []Model `json:"models,omitempty"`
}

// MaskedHeader stands for the value of a header that holds a secret. Saved, it
// leaves the header as it is.
const MaskedHeader = config.MaskedSecret

// ProviderSettings are the settings of a provider. A header whose value is not
// the name of a variable alone has MaskedHeader for it, and of the key or the
// sign-in only Provider.SignedIn tells.
type ProviderSettings struct {
	Provider Provider                  `json:"provider"`
	Settings config.LauncherAIProvider `json:"settings"`
}

// SaveProvider sets up a provider, or changes one.
type SaveProvider struct {
	ID       string                    `json:"id"`
	Settings config.LauncherAIProvider `json:"settings"`
	// Fields are the keys of the settings to save, as base-url, and the others
	// stay as they are. None is all of them.
	Fields []string `json:"fields,omitempty"`
	// Key is the API key to keep in the Secret Service, nil to leave the one that
	// is there, and "" to forget it and any sign-in.
	Key *Password `json:"key,omitempty"`
}

// TestedProvider is what a provider answered to a test.
type TestedProvider struct {
	// Models are those it lists.
	Models []Model `json:"models,omitempty"`
}

// StartSignIn begins to sign in to a provider.
type StartSignIn struct {
	Provider string `json:"provider"`
	// Settings are those of a provider that is not set up yet, nil for one that
	// is.
	Settings *config.LauncherAIProvider `json:"settings,omitempty"`
}

// SignInID names a sign-in that was begun.
type SignInID string

// SignIn is a sign-in that waits for the user to enter Code at Address.
type SignIn struct {
	ID      SignInID  `json:"id"`
	Code    string    `json:"code"`
	Address string    `json:"address"`
	Expires time.Time `json:"expires"`
}

// ProvidersChanged is that a provider or its models are not as they were, or
// that it was signed in to or out of. AllSessions alone tells of it.
type ProvidersChanged struct{}

const eventProvidersChanged = "providers-changed"

// EventKind implements What.
func (ProvidersChanged) EventKind() string { return eventProvidersChanged }

// Providers sets up the AI providers of the user, which the launcher asks too.
// Keys and sign-ins are kept in the Secret Service, and no answer or error holds
// one.
type Providers interface {
	// ReadyProviders are those that lys knows, by their names.
	ReadyProviders(ctx context.Context, req None) ([]ReadyProvider, error)
	// ConfiguredProviders are those that the user has set up, by their IDs.
	ConfiguredProviders(ctx context.Context, req None) ([]Provider, error)
	// ProviderSettings are those of the provider with id.
	ProviderSettings(ctx context.Context, id string) (ProviderSettings, error)
	// SaveProvider is refused with CodeInvalid, and nothing is saved, when the
	// settings cannot be used.
	SaveProvider(ctx context.Context, req SaveProvider) (ProviderSettings, error)
	// RemoveProvider forgets its settings, its key and its sign-in.
	RemoveProvider(ctx context.Context, id string) (None, error)
	// TestProvider asks the provider as it would be with req, of which it saves
	// nothing. A key or a sign-in that is refused is CodeSignIn, any other
	// failure CodeModel.
	TestProvider(ctx context.Context, req SaveProvider) (TestedProvider, error)
	// StartSignIn begins a SignInDevice.
	StartSignIn(ctx context.Context, req StartSignIn) (SignIn, error)
	// AwaitSignIn returns once the user has signed in, and what that brought is
	// kept. It is CodeSignIn when they refused or were too late. A sign-in goes
	// on only while somebody awaits it, and can be awaited again.
	AwaitSignIn(ctx context.Context, id SignInID) (None, error)
	// ImportCopilot signs the provider with id in as another program of this
	// machine is to GitHub Copilot, and is CodeNotFound when none is.
	ImportCopilot(ctx context.Context, id string) (None, error)
}
