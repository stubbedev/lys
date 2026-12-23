package notificationsipc

import (
	"context"
	"log"
	"maps"
	"time"

	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/logutil"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// Notifications is what is served.
type Notifications interface {
	// List is up to limit entries older than before, the zero Key for the
	// newest ones, newest first.
	List(before Key, limit int) ([]Entry, error)
	Status() Status
	Dismiss(id uint32) error
	Clear()
	Invoke(ctx context.Context, id uint32, action string) error
	SetDND(on bool)
	ToggleDND() bool
	// SetDNDUntil fails for a time that has passed.
	SetDNDUntil(until time.Time) error
	// HistoryChanges ticks after every change of the history, and
	// StatusChanges after every change of Status; stop ends either.
	HistoryChanges() (ticks <-chan struct{}, stop func())
	StatusChanges() (ticks <-chan struct{}, stop func())
}

// invokeTimeout bounds the question whether the app is still there.
const invokeTimeout = 5 * time.Second

// Daemon is the dev.stubbe.lys.Notifications1 object.
type Daemon struct{ notifications Notifications }

// NewDaemon serves notifications.
func NewDaemon(notifications Notifications) *Daemon { return &Daemon{notifications} }

// Export serves the interface on conn and announces its changes until
// the returned func runs.
func (d *Daemon) Export(conn *dbus.Conn) (func(), error) { return d.export(conn, d.served()) }

func (d *Daemon) served() dbusx.Interface {
	getters := dbusx.Getters{}
	for name := range (Status{}).properties() {
		getters[name] = func() any { return d.notifications.Status().properties()[name] }
	}
	return dbusx.Interface{Name: Address.Interface, Methods: d, Properties: getters, Signals: []dbusx.SignalDecl{Changed}}
}

func (d *Daemon) export(conn *dbus.Conn, served dbusx.Interface) (func(), error) {
	status, stopStatus := d.notifications.StatusChanges()
	history, stopHistory := d.notifications.HistoryChanges()
	stop := func() {
		stopStatus()
		stopHistory()
	}
	announced := d.notifications.Status().properties()
	unexport, err := dbusx.Export(conn, Address.Path, served)
	if err != nil {
		stop()
		return nil, err
	}
	properties := dbusx.OrderPropertyChanges(conn, logutil.Logged("notifications"))
	quit, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		for {
			select {
			case <-quit:
				return
			case <-status:
				properties.Announce(Address.Path, Address.Interface, func() map[string]any {
					now := d.notifications.Status().properties()
					changed := maps.Clone(now)
					maps.DeleteFunc(changed, func(name string, value any) bool { return announced[name] == value })
					announced = now
					return changed
				})
			case <-history:
				if err := Changed.Emit(conn, Address.Path, struct{}{}); err != nil {
					log.Printf("notifications: %v", err)
				}
			}
		}
	}()
	return func() {
		close(quit)
		<-done
		stop()
		unexport()
	}, nil
}

// List is up to limit entries strictly older than the one that arrived at
// before, in Unix milliseconds, with the id beforeID; newest first, and
// from the newest for (0, 0).
func (d *Daemon) List(before int64, beforeID, limit uint32) ([]sent, *dbus.Error) {
	page := intconv.Clamp[int](limit)
	if err := CheckPage(page); err != nil {
		return nil, dbusx.InvalidArgs(err.Error())
	}
	entries, err := d.notifications.List(Key{Stamp: before, ID: beforeID}, page)
	if err != nil {
		return nil, dbusx.Refuse(err)
	}
	rows := make([]sent, len(entries))
	for i, e := range entries {
		rows[i] = sent{ID: e.ID, Stamp: e.Arrived.UnixMilli(), App: e.App, Summary: e.Summary, Body: e.Body, Actions: e.Actions}
	}
	return rows, nil
}

// Dismiss closes one notification as its user does.
func (d *Daemon) Dismiss(id uint32) *dbus.Error { return dbusx.Refuse(d.notifications.Dismiss(id)) }

// Clear closes every notification and empties the history.
func (d *Daemon) Clear() *dbus.Error {
	d.notifications.Clear()
	return nil
}

// Invoke picks an action of a notification.
func (d *Daemon) Invoke(id uint32, action string) *dbus.Error {
	ctx, cancel := context.WithTimeout(context.Background(), invokeTimeout)
	defer cancel()
	return dbusx.Refuse(d.notifications.Invoke(ctx, id, action))
}

// SetDnd turns do-not-disturb on or off.
func (d *Daemon) SetDnd(on bool) *dbus.Error {
	d.notifications.SetDND(on)
	return nil
}

// ToggleDnd turns do-not-disturb to the other state and returns that.
func (d *Daemon) ToggleDnd() (bool, *dbus.Error) { return d.notifications.ToggleDND(), nil }

// SetDndUntil turns do-not-disturb on until a Unix time in seconds.
func (d *Daemon) SetDndUntil(until int64) *dbus.Error {
	if err := d.notifications.SetDNDUntil(time.Unix(until, 0)); err != nil {
		return dbusx.InvalidArgs(err.Error())
	}
	return nil
}
