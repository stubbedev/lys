// XDG activation: optional xdg_activation_v1 support — the
// compositor-consented focus request. A client asks for a token
// anchored to a real user interaction (the serial of a pointer press
// or keyboard event); once the compositor issues it, the token may be
// spent to raise and focus a surface, or handed to a spawned app
// through XDG_ACTIVATION_TOKEN so the child can focus itself. The
// manager global is feature-detected: without it a token request
// reports ErrActivationUnavailable and Activate does nothing.
package wlsession

import (
	"errors"
	"fmt"
	"slices"

	"github.com/stubbedev/lys/lib/debug"
	"github.com/stubbedev/lys/lib/third_party/wayland/wl"
	"github.com/stubbedev/lys/lib/wlr"
)

// maxActivationVersion is the xdg_activation_v1 version we bind: the
// protocol stopped at version 1.
const maxActivationVersion = 1

// activationAPI is the request side of xdg_activation_v1, seen
// through the narrow interface below so tests can record the
// requests. The wire proxy satisfies it through wireActivation.
type activationAPI interface {
	GetActivationToken() activationTokenAPI
	Activate(token string, surface *wl.Surface)
}

// activationTokenAPI is the request and listener side of
// xdg_activation_token_v1. *wlr.ActivationTokenV1 satisfies it;
// tests substitute a recorder.
type activationTokenAPI interface {
	SetSerial(serial uint32, seat *wl.Seat)
	SetAppId(appID string)
	SetSurface(surface *wl.Surface)
	Commit()
	Destroy()
	AddDoneHandler(h wlr.ActivationTokenV1DoneHandler)
}

// wireActivation adapts the generated xdg-activation proxies to the
// narrow interfaces above; tests substitute recorders.
type wireActivation struct{ mgr *wlr.ActivationV1 }

// GetActivationToken implements activationAPI.
func (a wireActivation) GetActivationToken() activationTokenAPI {
	return a.mgr.GetActivationToken()
}

// Activate implements activationAPI.
func (a wireActivation) Activate(token string, surface *wl.Surface) {
	a.mgr.Activate(token, surface)
}

// ActivationAvailable reports whether the compositor advertised
// xdg_activation_v1. When false, every activation call on the session
// is a no-op.
func (s *Session) ActivationAvailable() bool { return s.activation != nil }

// bindActivation binds the optional activation global.
func (s *Session) bindActivation(ev wl.RegistryGlobalEvent) {
	ctx := s.registry.Context()
	mgr := wlr.NewActivationV1(ctx)
	s.bindGlobal(ev, maxActivationVersion, mgr)
	s.activation = wireActivation{mgr: mgr}
	debug.Log("shell", "xdg-activation-v1 bound")
}

// ErrActivationUnavailable is a token request on a compositor without
// xdg_activation_v1.
var ErrActivationUnavailable = errors.New("wlsession: the compositor offers no xdg_activation_v1")

// RequestActivationToken begins a token request anchored to the
// user-interaction serial of a pointer press or keyboard event (0
// means unanchored, which compositors may refuse to honor with
// focus). done always runs once: with the issued token - each request
// its own, so concurrent requests (a launch, an attention request)
// never trade tokens - or with ErrActivationUnavailable without the
// protocol, or the failure that ended the connection it was sent on.
func (s *Session) RequestActivationToken(surface *wl.Surface, serial uint32, done func(token string, err error)) {
	req := s.activation
	if req == nil {
		done("", ErrActivationUnavailable)
		return
	}
	tokReq := req.GetActivationToken()
	if serial != 0 && s.seat != nil {
		tokReq.SetSerial(serial, s.seat)
	}
	if surface != nil {
		tokReq.SetSurface(surface)
	}
	tok := &activationToken{sess: s, req: tokReq, done: done}
	s.activationTokens = append(s.activationTokens, tok)
	tokReq.AddDoneHandler(tok)
	tokReq.Commit()
	if err := s.SendErr(); err != nil {
		s.removeActivationToken(tok)
		tokReq.Destroy()
		done("", fmt.Errorf("wlsession: request an activation token: %w", err))
	}
}

// Activate raises and focuses surface with a token the compositor
// issued through RequestActivationToken (the one the launcher handed
// to the spawned app). No-op without the protocol.
func (s *Session) Activate(surface *wl.Surface, token string) {
	if s.activation == nil || token == "" || surface == nil {
		return
	}
	if err := wl.CheckStrings(token); err != nil {
		debug.Log("shell", "activation token no compositor issued: %v", err)
		return
	}
	s.activation.Activate(token, surface)
}

// activationToken tracks one in-flight token request.
type activationToken struct {
	sess *Session
	req  activationTokenAPI
	done func(token string, err error)
}

// HandleActivationTokenV1Done implements
// wlr.ActivationTokenV1DoneHandler: the compositor issued the token;
// hand it to the host and tear the object down.
func (t *activationToken) HandleActivationTokenV1Done(ev wlr.ActivationTokenV1DoneEvent) {
	t.sess.removeActivationToken(t)
	t.req.Destroy()
	t.done(ev.Token, nil)
}

// removeActivationToken drops a finished or failed request from the
// in-flight list.
func (s *Session) removeActivationToken(tok *activationToken) {
	for i, t := range s.activationTokens {
		if t == tok {
			s.activationTokens = slices.Delete(s.activationTokens, i, i+1)
			return
		}
	}
}
