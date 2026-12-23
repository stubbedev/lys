package idleinhibit

import (
	"context"
	"errors"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/stubbedev/lys/desktop/service/idleinhibit/inhibitduration"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/logutil"
	"github.com/stubbedev/lys/lib/shellbus"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// Interface is the idle inhibition's interface.
const Interface = "dev.stubbe.lys.IdleInhibit1"

// Address is where the shell serves Interface.
var Address = dbusx.Address{Name: shellbus.Name, Path: shellbus.IdleInhibitPath, Interface: Interface}

var (
	active   = dbusx.Plain[bool]("Active")
	ends     = dbusx.Moment("Ends")
	duration = dbusx.Property[inhibitduration.Duration, uint32]{
		Name: "Duration", Encode: inhibitduration.Duration.Seconds, Decode: inhibitduration.OfSeconds,
	}
	holds = dbusx.Plain[[]AppHold]("Holds")
)

var status = dbusx.Record[Status](func(s *Status) []dbusx.Followed {
	return []dbusx.Followed{
		dbusx.OnProperty(active, func(v bool) { s.Active = v }),
		dbusx.OnProperty(ends, func(v time.Time) { s.Ends = v }),
		dbusx.OnProperty(duration, func(v inhibitduration.Duration) { s.Duration = v }),
		dbusx.OnProperty(holds, func(v []AppHold) { s.Holds = v }),
	}
})

// Daemon is the dev.stubbe.lys.IdleInhibit1 object.
type Daemon struct {
	state *State
	conn  *dbus.Conn

	publishing sync.Mutex
	active     *dbusx.Published[bool, bool]
	ends       *dbusx.Published[time.Time, int64]
	duration   *dbusx.Published[inhibitduration.Duration, uint32]
	holds      *dbusx.Published[[]AppHold, []AppHold]
}

// NewDaemon serves state.
func NewDaemon(state *State) *Daemon {
	now := state.Status()
	return &Daemon{
		state:    state,
		active:   dbusx.NewPublished(active, now.Active),
		ends:     dbusx.NewPublished(ends, now.Ends),
		duration: dbusx.NewPublished(duration, now.Duration),
		holds:    dbusx.NewPublished(holds, now.Holds),
	}
}

func (d *Daemon) publish() {
	d.publishing.Lock()
	defer d.publishing.Unlock()
	now := d.state.Status()
	dbusx.Publish(d.active.To(now.Active), d.ends.To(now.Ends), d.duration.To(now.Duration), d.holds.To(now.Holds))
}

// Export serves the interface on conn, and
// org.freedesktop.ScreenSaver on the same holds unless another program
// owns that name, and releases the holds of every caller that leaves the
// bus; the returned release stops all of it.
func (d *Daemon) Export(conn *dbus.Conn) (func(), error) {
	d.conn = conn
	departed, err := dbusx.WatchSignals(context.Background(), conn, dbusx.FromBus(),
		logutil.Logged("idle inhibit"),
		dbusx.OnNameLost(func(name string, _ dbus.Sequence) error {
			d.state.ReleaseOwner(name)
			return nil
		}))
	if err != nil {
		return nil, fmt.Errorf("idle inhibit: %w", err)
	}
	unwatch := func() {
		if err := departed.Stop(); err != nil && !errors.Is(err, dbusx.ErrDisconnected) {
			log.Printf("idle inhibit: %v", err)
		}
	}
	release, err := d.serve(conn)
	if err != nil {
		unwatch()
		return nil, err
	}
	screenSaver, err := d.serveScreenSaver(conn)
	if err != nil {
		log.Printf("%v; apps calling org.freedesktop.ScreenSaver hold idle through its owner, not lys-shell", err)
		screenSaver = func() {}
	}
	return func() {
		screenSaver()
		release()
		unwatch()
	}, nil
}

func (d *Daemon) serve(conn *dbus.Conn) (func(), error) {
	unexport, err := dbusx.Export(conn, Address.Path, dbusx.Interface{
		Name:      Address.Interface,
		Methods:   d,
		Published: []dbusx.PublishedProperty{d.active, d.ends, d.duration, d.holds},
	})
	if err != nil {
		return nil, err
	}
	changes, stop := d.state.Changes()
	var following sync.WaitGroup
	following.Go(func() {
		for range changes {
			d.publish()
		}
	})
	d.publish()
	return func() {
		stop()
		following.Wait()
		unexport()
	}, nil
}

// Hold inhibits idle for app until Release with the returned id, or
// until the caller leaves the bus.
func (d *Daemon) Hold(app, reason string, sender dbus.Sender) (uint32, *dbus.Error) {
	pid, err := d.processOf(string(sender))
	if dbusx.Gone(err) {
		return 0, callerLeft()
	}
	if err != nil {
		log.Printf("idle inhibit: the hold of %q is not tied to its app's process: %v", app, err)
	}
	id := d.state.AddHold(Hold{Owner: string(sender), PID: pid, App: app, Reason: reason})
	var present bool
	err = d.conn.BusObject().Call("org.freedesktop.DBus.NameHasOwner", 0, string(sender)).Store(&present)
	if err == nil && !present {
		d.state.ReleaseHold(id)
		return 0, callerLeft()
	}
	d.publish()
	return id, nil
}

func callerLeft() *dbus.Error { return dbusx.Failed("the caller left the bus") }

func (d *Daemon) processOf(owner string) (int32, error) {
	var pid uint32
	if err := d.conn.BusObject().Call("org.freedesktop.DBus.GetConnectionUnixProcessID", 0, owner).Store(&pid); err != nil {
		return 0, fmt.Errorf("the process of %s: %w", owner, err)
	}
	id, err := intconv.Exact[int32](pid)
	if err != nil {
		return 0, fmt.Errorf("the process of %s: %w", owner, err)
	}
	return id, nil
}

// Release ends a hold the caller took: NotFound when id names none of its.
func (d *Daemon) Release(id uint32, sender dbus.Sender) *dbus.Error {
	if !d.state.ReleaseOwnHold(string(sender), id) {
		return dbusx.Refuse(dbusx.ErrNotFound.Errorf("the caller has no hold %d", id))
	}
	d.publish()
	return nil
}

// Enable turns the user's inhibition on for seconds from now, 0 for no
// end. One that is on already gets the new end.
func (d *Daemon) Enable(seconds uint32) *dbus.Error { return d.lasting(seconds, d.state.Enable) }

// Disable turns the user's inhibition off.
func (d *Daemon) Disable() *dbus.Error {
	d.state.Disable()
	d.publish()
	return nil
}

// SetDuration sets how long the user's inhibition runs unless told, 0 for
// no end; one that is on starts over with it.
func (d *Daemon) SetDuration(seconds uint32) *dbus.Error {
	return d.lasting(seconds, d.state.SetDuration)
}

func (d *Daemon) lasting(seconds uint32, apply func(inhibitduration.Duration)) *dbus.Error {
	length, err := inhibitduration.OfSeconds(seconds)
	if err != nil {
		return dbusx.InvalidArgs(err.Error())
	}
	apply(length)
	d.publish()
	return nil
}

// Client drives the running shell's idle inhibition.
type Client struct{ remote dbusx.Remote }

// NewClient is a client on conn, a connection to the session bus.
func NewClient(conn *dbus.Conn) *Client { return &Client{remote: dbusx.NewRemote(conn, Address)} }

// Status reads the inhibition.
func (c *Client) Status(ctx context.Context) (Status, error) { return status.Read(ctx, c.remote) }

// Follow has handle take the status now and each new one, and failed told
// as dbusx.Follow says.
func (c *Client) Follow(ctx context.Context, handle func(Status), failed func(error)) (*dbusx.Watch, error) {
	return status.Follow(ctx, c.remote, handle, failed)
}

// Enable turns the user's inhibition on; see Daemon.Enable.
func (c *Client) Enable(ctx context.Context, length inhibitduration.Duration) error {
	return c.call(ctx, "enable idle inhibition", "Enable", length.Seconds())
}

// Disable turns the user's inhibition off.
func (c *Client) Disable(ctx context.Context) error {
	return c.call(ctx, "disable idle inhibition", "Disable")
}

// SetDuration sets how long the user's inhibition runs unless told; see
// Daemon.SetDuration.
func (c *Client) SetDuration(ctx context.Context, duration inhibitduration.Duration) error {
	return c.call(ctx, "set the idle inhibition's duration", "SetDuration", duration.Seconds())
}

// Hold inhibits idle for app until Release with the returned id, or until
// the client's connection closes.
func (c *Client) Hold(ctx context.Context, app, reason string) (uint32, error) {
	id, err := dbusx.Ask[uint32](ctx, c.remote, "Hold", app, reason)
	if err != nil {
		return 0, fmt.Errorf("hold idle for %q: %w", app, err)
	}
	return id, nil
}

// Release ends a hold taken on the client's connection.
func (c *Client) Release(ctx context.Context, id uint32) error {
	return c.call(ctx, fmt.Sprintf("release the idle hold %d", id), "Release", id)
}

func (c *Client) call(ctx context.Context, what, method string, args ...any) error {
	if err := c.remote.Call(ctx, method, nil, args...); err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}
	return nil
}
