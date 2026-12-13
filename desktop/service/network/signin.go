package network

import (
	"context"

	"github.com/stubbedev/lys/desktop/service/network/openconnect"
	"github.com/stubbedev/lys/desktop/service/network/secrets"
)

// SignIn is the agent's seam to the native openconnect sign-ins: an
// openconnect VPN's secrets are the result of a sign-in, not something
// a person can type, so the agent performs it rather than putting an
// un-fillable box on screen. Which profiles are openconnect ones, and
// which of those lys-shell signs into, package openconnect says
// (ProfileFrom, IsSupported); this is only what reaches gateways and
// keeps state. The real one is an *openconnect.Signer; tests
// substitute a fake. A nil SignIn leaves every openconnect request to
// another agent (NoSecrets).
type SignIn interface {
	// Authenticate signs in and returns the plugin's secrets.
	Authenticate(ctx context.Context, r openconnect.Request, prompter secrets.Prompter) (map[string]string, error)
	// Forget drops whatever is cached for a deleted profile.
	Forget(uuid string)
	// DeliverSSOCallback hands a globalprotectcallback: URI to a
	// waiting browser sign-in, reporting whether one was waiting.
	DeliverSSOCallback(uri string) bool
}
