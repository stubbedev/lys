// Package focusipc is dev.stubbe.lys.Focus1: the running shell's Focus
// session, for another process.
package focusipc

import (
	"context"
	"sync"
	"time"

	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/shellbus"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// Interface is the Focus sessions' interface, and Profiles one of its
// properties: the names of the profiles a session is started with.
const (
	Interface = "dev.stubbe.lys.Focus1"
	Profiles  = dbusx.Plain[[]string]("Profiles")
)

// Address is where the shell serves Interface.
var Address = dbusx.Address{Name: shellbus.Name, Path: shellbus.FocusPath, Interface: Interface}

// Session is the Focus session that runs, the zero Session when none does.
type Session struct {
	Running bool
	// Profile is the name of its profile, "" for one without a name.
	Profile       string
	Started, Ends time.Time
}

// Left is how long a session that ends at ends has to run at now, rounded
// up to the minute.
func Left(ends, now time.Time) time.Duration {
	left := ends.Sub(now)
	if left <= 0 {
		return 0
	}
	return (left + time.Minute - 1).Truncate(time.Minute)
}

type sentSession struct {
	Running       bool
	Profile       string
	Started, Ends int64
}

var session = dbusx.Property[Session, sentSession]{
	Name: "Session",
	Encode: func(s Session) sentSession {
		if !s.Running {
			return sentSession{}
		}
		return sentSession{Running: true, Profile: s.Profile, Started: s.Started.Unix(), Ends: s.Ends.Unix()}
	},
	Decode: func(s sentSession) (Session, error) {
		if !s.Running {
			return Session{}, nil
		}
		return Session{Running: true, Profile: s.Profile, Started: time.Unix(s.Started, 0), Ends: time.Unix(s.Ends, 0)}, nil
	},
}

// Sessions runs the Focus sessions that are served.
type Sessions interface {
	// Start starts a session of the profile, "" for the first one, in place
	// of the one that runs. An unknown profile is dbusx.ErrNotFound, an end
	// that has passed dbusx.ErrInvalidArgs.
	Start(profile string, ends time.Time) error
	// End ends the session: false when none runs.
	End() bool
	Current() Session
	// Changes ticks when a session starts or ends; stop ends the feed.
	Changes() (ticks <-chan struct{}, stop func())
}

// Daemon is the dev.stubbe.lys.Focus1 object.
type Daemon struct {
	sessions Sessions
	profiles *dbusx.Published[[]string, []string]

	mu      sync.Mutex
	session *dbusx.Published[Session, sentSession]
}

// NewDaemon serves sessions of profiles.
func NewDaemon(sessions Sessions, profiles []string) *Daemon {
	return &Daemon{
		sessions: sessions,
		profiles: dbusx.NewPublished(Profiles, profiles),
		session:  dbusx.NewPublished(session, sessions.Current()),
	}
}

// SetProfiles replaces the names of the profiles.
func (d *Daemon) SetProfiles(names []string) { d.profiles.Set(names) }

// refresh publishes the session as it is. The lock keeps an older reading
// from being published after a newer one.
func (d *Daemon) refresh() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.session.Set(d.sessions.Current())
}

// Export serves the interface on conn until the returned func runs.
func (d *Daemon) Export(conn *dbus.Conn) (func(), error) {
	changes, stop := d.sessions.Changes()
	d.refresh()
	unexport, err := dbusx.Export(conn, Address.Path, dbusx.Interface{
		Name: Address.Interface, Methods: d, Published: []dbusx.PublishedProperty{d.session, d.profiles},
	})
	if err != nil {
		stop()
		return nil, err
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for range changes {
			d.refresh()
		}
	}()
	return func() {
		stop()
		<-done
		unexport()
	}, nil
}

// Start starts a session of a profile, "" for the first one, that ends at
// ends, in seconds since 1970.
func (d *Daemon) Start(profile string, ends int64) *dbus.Error {
	if err := d.sessions.Start(profile, time.Unix(ends, 0)); err != nil {
		return dbusx.Refuse(err)
	}
	d.refresh()
	return nil
}

// End ends the session that runs.
func (d *Daemon) End() *dbus.Error {
	if !d.sessions.End() {
		return dbusx.Refuse(dbusx.ErrNotFound.Errorf("no Focus session runs"))
	}
	d.refresh()
	return nil
}

// Client asks the running shell.
type Client struct{ remote dbusx.Remote }

// NewClient is a client on conn, a connection to the session bus.
func NewClient(conn *dbus.Conn) *Client {
	return &Client{remote: dbusx.NewRemote(conn, Address)}
}

// Session is the session that runs.
func (c *Client) Session(ctx context.Context) (Session, error) {
	return dbusx.Read(ctx, c.remote, session)
}

// Follow has handle take the session now and each time one starts or ends,
// and failed told as dbusx.Follow says.
func (c *Client) Follow(ctx context.Context, handle func(Session), failed func(error)) (*dbusx.Watch, error) {
	return dbusx.Follow(ctx, c.remote, session, handle, failed)
}

// Profiles is the names of the profiles, the one a session starts with
// first.
func (c *Client) Profiles(ctx context.Context) ([]string, error) {
	return dbusx.Read(ctx, c.remote, Profiles)
}

// Start starts a session of profile, "" for the first one, that ends at
// ends, in place of the one that runs.
func (c *Client) Start(ctx context.Context, profile string, ends time.Time) error {
	return c.remote.Call(ctx, "Start", nil, profile, ends.Unix())
}

// End ends the session that runs; dbusx.ErrNotFound when none does.
func (c *Client) End(ctx context.Context) error { return c.remote.Call(ctx, "End", nil) }
