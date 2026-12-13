// Package polkit is lys-polkit's side of polkitd's D-Bus API: the
// AuthenticationAgent interface it exports, kept registered with the
// Authority for the session across polkitd restarts.
package polkit

import (
	"context"
	"errors"
	"fmt"

	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/i18n"
	"github.com/stubbedev/lys/lib/logind"
	libpolkit "github.com/stubbedev/lys/lib/polkit"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// AgentPath is where lys-polkit exports its agent.
const AgentPath = dbus.ObjectPath("/dev/stubbe/lys/PolicyKit1/AuthenticationAgent")

// CallerSubject is the session subject polkitd attributes the calling
// process to, asking logind on system: the process's own session when
// it is in one, else its user's display session. A user service runs
// outside any session, so polkitd resolves it through the display
// session, and an agent registering for any other session is refused.
func CallerSubject(ctx context.Context, system *dbus.Conn) (libpolkit.UnixSession, error) {
	session, err := logind.NewManager(system).GetSession(ctx, logind.AutoSession)
	if err != nil {
		return libpolkit.UnixSession{}, err
	}
	id, err := session.ID(ctx)
	if err != nil {
		return libpolkit.UnixSession{}, err
	}
	return libpolkit.UnixSession{ID: id}, nil
}

// posixLocale is the locale POSIX defines when the environment names
// none.
const posixLocale = "C"

// Locale is the message locale polkitd should translate the action
// messages into: the desktop's most preferred language (i18n.Languages)
// as the environment spells it, else the POSIX locale. polkitd takes
// one locale, matches an action's xml:lang messages by it and its
// variants (de_DE.UTF-8, de_DE, de), and sets it for gettext.
func Locale(getenv func(string) string) string {
	if langs := i18n.Languages(getenv); len(langs) > 0 {
		return langs[0]
	}
	return posixLocale
}

// Registration is an agent registered with polkitd for Subject, its
// messages in Locale; Changed runs after each registration and on each
// of the Authority's Changed signals.
type Registration struct {
	Subject libpolkit.Subject
	Locale  string
	Agent   Agent
	Changed func()
}

type Agent interface {
	BeginAuthentication(actionID, message, iconName string, details map[string]string, cookie string, identities []Identity) *dbus.Error
	CancelAuthentication(cookie string) *dbus.Error
}

// Serve exports r.Agent at AgentPath and registers it for
// r.Subject, again each time org.freedesktop.PolicyKit1 gains a new
// owner, until ctx ends; then it unregisters. A registration is not
// cut short by the end of ctx, so an agent told to stop while
// registering still unregisters what polkitd registered. Any refusal,
// such as another agent already registered for the subject, ends Serve
// with polkitd's error. r.Changed runs on Serve's goroutine.
func Serve(ctx context.Context, conn *dbus.Conn, r Registration) (err error) {
	unexport, err := dbusx.Export(conn, AgentPath, dbusx.Interface{Name: libpolkit.AgentInterface, Methods: r.Agent})
	if err != nil {
		return fmt.Errorf("export polkit agent at %s: %w", AgentPath, err)
	}
	defer unexport()

	watching, stopWatching := context.WithCancel(context.WithoutCancel(ctx))
	defer stopWatching()
	events := make(chan authorityEvent, 16)
	undecoded := make(chan error, 1)
	post := func(e authorityEvent) {
		select {
		case events <- e:
		case <-watching.Done():
		}
	}
	watch, err := dbusx.WatchSignals(watching, conn, dbusx.FromOwner(libpolkit.BusName),
		func(err error) {
			select {
			case undecoded <- err:
			default:
			}
		},
		dbusx.On(libpolkit.Changed, libpolkit.AuthorityPath, func(libpolkit.AuthorityChanged, dbus.Sequence) error {
			post(authorityEvent{})
			return nil
		}),
		dbusx.OnOwnerChange(libpolkit.BusName, func(_, owner string, announced dbus.Sequence) error {
			if owner == "" {
				return nil
			}
			post(authorityEvent{appeared: true, announced: announced})
			return nil
		}))
	if err != nil {
		return err
	}
	defer func() {
		stopWatching()
		if stopErr := watch.Stop(); !errors.Is(stopErr, dbusx.ErrDisconnected) {
			err = errors.Join(err, stopErr)
		}
	}()

	authority := libpolkit.NewAuthority(conn)
	calls := context.WithoutCancel(ctx)
	registered, err := authority.RegisterAuthenticationAgent(calls, r.Subject, r.Locale, AgentPath)
	if err != nil {
		return err
	}
	r.Changed()
	for {
		select {
		case <-ctx.Done():
			return authority.UnregisterAuthenticationAgent(calls, r.Subject, AgentPath)
		case <-watch.Done():
			return errors.New("system bus connection closed")
		case err := <-undecoded:
			return fmt.Errorf("watch %s: %w", libpolkit.BusName, err)
		case e := <-events:
			if !e.appeared {
				r.Changed()
				continue
			}
			if e.announced <= registered {
				continue
			}
			if registered, err = authority.RegisterAuthenticationAgent(calls, r.Subject, r.Locale, AgentPath); err != nil {
				return err
			}
			r.Changed()
		}
	}
}

// authorityEvent is what Serve's watch saw of polkitd, in order: the
// Authority's Changed signal, or its name gaining an owner, announced
// at a sequence of the connection.
type authorityEvent struct {
	appeared  bool
	announced dbus.Sequence
}
