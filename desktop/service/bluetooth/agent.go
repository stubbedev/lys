package bluetooth

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"
	"unicode/utf8"

	"github.com/stubbedev/lys/desktop/service/bluetooth/internal/bluez"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// agentPath is where the pairing agent lives on the bus.
const agentPath = dbus.ObjectPath("/dev/stubbe/lys/BluetoothAgent")

const agentUnregisterTimeout = 2 * time.Second

// agentCapability is the IO capability lys-shell registers: it can show a
// code and ask yes/no, and the dropdown also takes PIN/passkey entry.
const agentCapability = CapabilityDisplayYesNo

// The answers BlueZ cannot take.
var (
	ErrPinLength    = errors.New("a PIN is 1-16 characters")
	ErrPasskeyRange = errors.New("a passkey is 0-999999")
)

// PairingRequest is one agent prompt awaiting the user. The concrete types are the seven variants; the
// interface is sealed.
type PairingRequest interface {
	// DevicePath is the device the request is about.
	DevicePath() dbus.ObjectPath
	// withdrawn is what the blocked agent call gets when the user
	// dismisses the request: a rejection for the yes/no requests, a
	// cancellation for the value and display ones.
	withdrawn() agentAnswer
}

// RequestPinCode asks for a legacy PIN (answer with ProvidePin).
type RequestPinCode struct{ Device dbus.ObjectPath }

// DisplayPinCode shows a PIN to type on the remote device; nothing to
// answer.
type DisplayPinCode struct {
	Device  dbus.ObjectPath
	PinCode string
}

// RequestPasskey asks for the numeric passkey shown on the remote
// device (answer with ProvidePasskey).
type RequestPasskey struct{ Device dbus.ObjectPath }

// DisplayPasskey shows a passkey to type on the remote device, with the
// count of digits typed so far; nothing to answer.
type DisplayPasskey struct {
	Device  dbus.ObjectPath
	Passkey uint32
	Entered uint16
}

// RequestConfirmation asks whether Passkey matches the remote device's
// (answer with ProvideConfirmation).
type RequestConfirmation struct {
	Device  dbus.ObjectPath
	Passkey uint32
}

// RequestAuthorization asks to allow a just-works pairing (answer with
// ProvideAuthorization).
type RequestAuthorization struct{ Device dbus.ObjectPath }

// RequestServiceAuthorization asks to allow a profile connection
// (answer with ProvideServiceAuthorization).
type RequestServiceAuthorization struct {
	Device dbus.ObjectPath
	UUID   string
}

// DevicePath implements PairingRequest.
func (r RequestPinCode) DevicePath() dbus.ObjectPath { return r.Device }

// DevicePath implements PairingRequest.
func (r DisplayPinCode) DevicePath() dbus.ObjectPath { return r.Device }

// DevicePath implements PairingRequest.
func (r RequestPasskey) DevicePath() dbus.ObjectPath { return r.Device }

// DevicePath implements PairingRequest.
func (r DisplayPasskey) DevicePath() dbus.ObjectPath { return r.Device }

// DevicePath implements PairingRequest.
func (r RequestConfirmation) DevicePath() dbus.ObjectPath { return r.Device }

// DevicePath implements PairingRequest.
func (r RequestAuthorization) DevicePath() dbus.ObjectPath { return r.Device }

// DevicePath implements PairingRequest.
func (r RequestServiceAuthorization) DevicePath() dbus.ObjectPath { return r.Device }

func (RequestPinCode) withdrawn() agentAnswer              { return canceled() }
func (DisplayPinCode) withdrawn() agentAnswer              { return canceled() }
func (RequestPasskey) withdrawn() agentAnswer              { return canceled() }
func (DisplayPasskey) withdrawn() agentAnswer              { return canceled() }
func (RequestConfirmation) withdrawn() agentAnswer         { return rejected() }
func (RequestAuthorization) withdrawn() agentAnswer        { return rejected() }
func (RequestServiceAuthorization) withdrawn() agentAnswer { return rejected() }

// agentAnswer resolves one blocked agent call: the value BlueZ gets, or
// err when the user refused or the request went away.
type agentAnswer struct {
	pin     string
	passkey uint32
	err     *dbus.Error
}

func rejected() agentAnswer {
	return agentAnswer{err: dbus.NewError(bluez.ErrRejected, []any{"User rejected"})}
}

func canceled() agentAnswer {
	return agentAnswer{err: dbus.NewError(bluez.ErrCanceled, []any{"User cancelled"})}
}

// pending is the request on screen. answer is nil for the display
// requests, which BlueZ does not wait on; otherwise the blocked agent
// call receives exactly one agentAnswer through it (buffered).
type pending struct {
	request PairingRequest
	answer  chan agentAnswer
}

// agent is the exported org.bluez.Agent1. Each method
// runs on its own goroutine (godbus dispatches calls concurrently), so
// the prompting ones block until the UI answers.
type agent struct{ s *Service }

// Release is BlueZ unregistering the agent; nothing to clean up.
func (a *agent) Release() *dbus.Error { return nil }

// RequestPinCode waits for the user's legacy PIN.
func (a *agent) RequestPinCode(device dbus.ObjectPath) (string, *dbus.Error) {
	ans := a.s.ask(RequestPinCode{Device: device})
	return ans.pin, ans.err
}

// DisplayPinCode shows the PIN and returns at once.
func (a *agent) DisplayPinCode(device dbus.ObjectPath, pincode string) *dbus.Error {
	a.s.show(DisplayPinCode{Device: device, PinCode: pincode})
	return nil
}

// RequestPasskey waits for the user's passkey.
func (a *agent) RequestPasskey(device dbus.ObjectPath) (uint32, *dbus.Error) {
	ans := a.s.ask(RequestPasskey{Device: device})
	return ans.passkey, ans.err
}

// DisplayPasskey shows the passkey (and the typing progress) and
// returns at once.
func (a *agent) DisplayPasskey(device dbus.ObjectPath, passkey uint32, entered uint16) *dbus.Error {
	a.s.show(DisplayPasskey{Device: device, Passkey: passkey, Entered: entered})
	return nil
}

// RequestConfirmation waits for the user to confirm the passkey.
func (a *agent) RequestConfirmation(device dbus.ObjectPath, passkey uint32) *dbus.Error {
	return a.s.ask(RequestConfirmation{Device: device, Passkey: passkey}).err
}

// RequestAuthorization waits for the user to allow the pairing.
func (a *agent) RequestAuthorization(device dbus.ObjectPath) *dbus.Error {
	return a.s.ask(RequestAuthorization{Device: device}).err
}

// AuthorizeService waits for the user to allow the profile.
func (a *agent) AuthorizeService(device dbus.ObjectPath, uuid string) *dbus.Error {
	return a.s.ask(RequestServiceAuthorization{Device: device, UUID: uuid}).err
}

// Cancel is BlueZ withdrawing the request (timeout, remote abort): the
// prompt goes away and a blocked call returns Canceled.
func (a *agent) Cancel() *dbus.Error {
	log.Printf("bluetooth: pairing cancelled")
	a.s.withdraw(func(pending) agentAnswer { return canceled() })
	return nil
}

// AgentRole is how the pairing agent stands with BlueZ.
type AgentRole uint8

// The agent roles: DefaultAgent also answers what no client started
// (incoming pairing, service authorization); OwnAgent answers only the
// pairing its own connection starts; with NoAgent the service answers
// nothing, and BlueZ asks the default agent about the pairing it starts.
const (
	DefaultAgent AgentRole = iota
	OwnAgent
	NoAgent
)

func (s *Service) registerAgent(ctx context.Context) error {
	if s.role == NoAgent {
		return nil
	}
	if err := s.conn.Export(&agent{s: s}, agentPath, bluez.Agent); err != nil {
		return fmt.Errorf("bluetooth: cannot register bluetooth agent: export: %w", err)
	}
	manager := s.conn.Object(BusName, bluez.Root)
	if err := manager.CallWithContext(ctx, bluez.AgentManager+".RegisterAgent", 0, agentPath, agentCapability.String()).Err; err != nil {
		return fmt.Errorf("bluetooth: cannot register bluetooth agent: %w", err)
	}
	if s.role == OwnAgent {
		return nil
	}
	if err := manager.CallWithContext(ctx, bluez.AgentManager+".RequestDefaultAgent", 0, agentPath).Err; err != nil {
		log.Printf("bluetooth: default agent: %v", err)
	}
	return nil
}

// show puts a display request on screen; one still waiting on the user
// is cancelled, since BlueZ runs one agent request at a time.
func (s *Service) show(req PairingRequest) {
	s.setPending(&pending{request: req})
}

// ask puts a prompting request on screen and blocks until the user
// answers, cancels, or BlueZ withdraws it.
func (s *Service) ask(req PairingRequest) agentAnswer {
	p := &pending{request: req, answer: make(chan agentAnswer, 1)}
	s.setPending(p)
	return <-p.answer
}

// setPending replaces the on-screen request, cancelling the one it
// displaces.
func (s *Service) setPending(p *pending) {
	s.mu.Lock()
	old := s.pairing
	s.pairing = p
	s.mu.Unlock()
	if old != nil && old.answer != nil {
		old.answer <- canceled()
	}
	s.changed()
}

// withdraw clears the on-screen request, resolving a blocked call with
// refuse's answer.
func (s *Service) withdraw(refuse func(pending) agentAnswer) {
	s.mu.Lock()
	p := s.pairing
	s.pairing = nil
	s.mu.Unlock()
	if p == nil {
		return
	}
	if p.answer != nil {
		p.answer <- refuse(*p)
	}
	s.changed()
}

// resolve answers the pending request when match accepts it;
// anything else is NoPendingRequestError and leaves the
// request in place.
func (s *Service) resolve(requestType string, match func(PairingRequest) bool, ans agentAnswer) error {
	s.mu.Lock()
	p := s.pairing
	if p == nil || p.answer == nil || !match(p.request) {
		s.mu.Unlock()
		return &NoPendingRequestError{RequestType: requestType}
	}
	s.pairing = nil
	s.mu.Unlock()
	p.answer <- ans
	s.changed()
	return nil
}

// ProvidePin answers RequestPinCode. BlueZ takes 1-16 characters; a
// PIN outside that is an error and the request stays pending.
func (s *Service) ProvidePin(pin string) error {
	if n := utf8.RuneCountInString(pin); n < 1 || n > 16 {
		return fmt.Errorf("bluetooth: cannot provide pin: %d characters: %w", n, ErrPinLength)
	}
	return s.resolve("pin", func(r PairingRequest) bool {
		_, ok := r.(RequestPinCode)
		return ok
	}, agentAnswer{pin: pin})
}

// ProvidePasskey answers RequestPasskey; a passkey above 999999 is an
// error and the request stays pending.
func (s *Service) ProvidePasskey(passkey uint32) error {
	if passkey > 999999 {
		return fmt.Errorf("bluetooth: cannot provide passkey: %d: %w", passkey, ErrPasskeyRange)
	}
	return s.resolve("passkey", func(r PairingRequest) bool {
		_, ok := r.(RequestPasskey)
		return ok
	}, agentAnswer{passkey: passkey})
}

// ProvideConfirmation answers RequestConfirmation: false rejects.
func (s *Service) ProvideConfirmation(confirmed bool) error {
	return s.resolve("confirmation", func(r PairingRequest) bool {
		_, ok := r.(RequestConfirmation)
		return ok
	}, verdict(confirmed))
}

// ProvideAuthorization answers RequestAuthorization: false rejects.
func (s *Service) ProvideAuthorization(allowed bool) error {
	return s.resolve("authorization", func(r PairingRequest) bool {
		_, ok := r.(RequestAuthorization)
		return ok
	}, verdict(allowed))
}

// ProvideServiceAuthorization answers RequestServiceAuthorization:
// false rejects.
func (s *Service) ProvideServiceAuthorization(allowed bool) error {
	return s.resolve("service authorization", func(r PairingRequest) bool {
		_, ok := r.(RequestServiceAuthorization)
		return ok
	}, verdict(allowed))
}

// CancelPendingRequest dismisses whatever is on screen: the yes/no
// requests are rejected, the PIN/passkey entries cancelled, a display
// request just cleared.
func (s *Service) CancelPendingRequest() {
	s.withdraw(func(p pending) agentAnswer { return p.request.withdrawn() })
}

func verdict(accepted bool) agentAnswer {
	if accepted {
		return agentAnswer{}
	}
	return rejected()
}

func (s *Service) unregisterAgent() error {
	if s.role == NoAgent {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), agentUnregisterTimeout)
	defer cancel()
	var errs []error
	if err := s.conn.Object(BusName, bluez.Root).CallWithContext(ctx, bluez.AgentManager+".UnregisterAgent", 0, agentPath).Err; err != nil {
		errs = append(errs, fmt.Errorf("bluetooth: unregister agent: %w", err))
	}
	if err := s.conn.Export(nil, agentPath, bluez.Agent); err != nil {
		errs = append(errs, fmt.Errorf("bluetooth: unexport agent: %w", err))
	}
	return errors.Join(errs...)
}
