package idleinhibit

import (
	"context"
	"errors"
	"fmt"
	"log"
	"sync"

	"github.com/stubbedev/lys/desktop/service/idleinhibit/inhibitduration"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/logutil"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/shell/service/idleinhibitipc"
)

// Daemon is the dev.stubbe.lys.IdleInhibit1 object.
type Daemon struct {
	state *State
	conn  *dbus.Conn

	publishing sync.Mutex
	announced  *idleinhibitipc.Announced
}

// NewDaemon serves state.
func NewDaemon(state *State) *Daemon {
	return &Daemon{state: state, announced: idleinhibitipc.Announce(state.Status())}
}

func (d *Daemon) publish() {
	d.publishing.Lock()
	defer d.publishing.Unlock()
	d.announced.Show(d.state.Status())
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
	unexport, err := dbusx.Export(conn, idleinhibitipc.Address.Path, dbusx.Interface{
		Name:      idleinhibitipc.Address.Interface,
		Methods:   d,
		Published: d.announced.Properties(),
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
