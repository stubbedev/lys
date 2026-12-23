package notifications

import (
	"context"
	"fmt"
	"log"
	"sync/atomic"
	"time"

	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/fdnotify"
	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/logutil"
	"github.com/stubbedev/lys/lib/shellbus"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// Server serves org.freedesktop.Notifications on the session bus and
// lys-shell's dev.stubbe.lys.Notifications1 extension beside it.
type Server struct {
	svc     *Service
	release func()
}

// Serve exports both objects on conn and takes the specification's name;
// Release drops them. A name already owned is dbusx.ErrNameTaken and
// leaves nothing exported.
func Serve(conn *dbus.Conn, svc *Service) (*Server, error) {
	svc.SetEmitter(func(signal string, args ...any) {
		if err := conn.Emit(fdnotify.Path, signal, args...); err != nil {
			log.Printf("notifications: emit %s: %v", signal, err)
		}
	})
	svc.SetPresence(func(ctx context.Context, name string) (bool, error) {
		var present bool
		if err := conn.BusObject().CallWithContext(ctx, busNameHasOwner, 0, name).Store(&present); err != nil {
			return false, fmt.Errorf("NameHasOwner %s: %w", name, err)
		}
		return present, nil
	})
	server := &Server{svc: svc}
	release, err := dbusx.Serve(conn, dbusx.Service{Name: fdnotify.Interface, Path: fdnotify.Path, Interface: fdnotify.Interface, Methods: server})
	if err != nil {
		return nil, fmt.Errorf("notifications: serve %s: %w", fdnotify.Interface, err)
	}
	releaseExts, err := ServeLysShell(conn, svc)
	if err != nil {
		release()
		return nil, err
	}
	server.release = func() {
		releaseExts()
		release()
	}
	return server, nil
}

// Release drops the name and unexports the objects.
func (s *Server) Release() error {
	s.release()
	return nil
}

// busNameHasOwner is the bus's own method answering whether a name has
// an owner.
const busNameHasOwner = "org.freedesktop.DBus.NameHasOwner"

// Notify handles the spec's Notify call; sender is the caller's unique
// name, which the bus fills in and the signature leaves out.
func (s *Server) Notify(sender dbus.Sender, appName string, replacesID uint32, appIcon, summary, body string, actions []string, hints map[string]dbus.Variant, expireTimeout int32) (uint32, *dbus.Error) {
	return s.svc.Receive(Request{
		AppName: appName, ReplacesID: replacesID, AppIcon: appIcon, Summary: summary, Body: body,
		Actions: actions, Hints: hints, ExpireTimeout: expireTimeout, Sender: string(sender),
	}), nil
}

// CloseNotification handles the spec's CloseNotification call; an
// unknown id is not an error (the spec leaves it to the server).
func (s *Server) CloseNotification(id uint32) *dbus.Error {
	s.svc.Close(id, ClosedCall)
	return nil
}

// GetCapabilities handles the spec's GetCapabilities call.
func (s *Server) GetCapabilities() ([]string, *dbus.Error) {
	return Capabilities, nil
}

// GetServerInformation handles the spec's information call.
func (s *Server) GetServerInformation() (string, string, string, string, *dbus.Error) {
	return ServerName, ServerVendor, ServerVersion, SpecVersion, nil
}

// LysShellInterface is lys-shell's control extension, which `lys-shell
// notify` drives.
const LysShellInterface = "dev.stubbe.lys.Notifications1"

// LysShellAddress is where the shell serves LysShellInterface.
var LysShellAddress = dbusx.Address{Name: shellbus.Name, Path: shellbus.NotificationsPath, Interface: LysShellInterface}

// The properties of LysShellInterface.
const (
	Count         = dbusx.Plain[uint32]("Count")
	PopupCount    = dbusx.Plain[uint32]("PopupCount")
	PopupDuration = dbusx.Plain[uint32]("PopupDuration")
	Dnd           = dbusx.Plain[bool]("Dnd")
)

// Why do-not-disturb is as it is, and until when: the zero time for no
// end.
var (
	DndReason = dbusx.Property[FocusReason, string]{Name: "DndReason", Encode: FocusReason.String, Decode: ParseFocusReason}
	DndUntil  = dbusx.Property[time.Time, int64]{Name: "DndUntil", Encode: unixOrZero, Decode: timeOrZero}
)

// defaultPopupDuration is how long a popup shows, in milliseconds, until configured.
const defaultPopupDuration = 5000

// lysShellDaemon is the dev.stubbe.lys.Notifications1 object (LysShellDaemon).
type lysShellDaemon struct {
	svc           *Service
	popupDuration atomic.Uint32
}

// DismissAll empties the history.
func (d *lysShellDaemon) DismissAll() *dbus.Error {
	d.svc.DismissAll()
	return nil
}

// Dismiss removes one notification as dismissed by the user.
func (d *lysShellDaemon) Dismiss(id uint32) *dbus.Error {
	d.svc.Close(id, Dismissed)
	return nil
}

// SetDnd sets do-not-disturb.
func (d *lysShellDaemon) SetDnd(enabled bool) *dbus.Error {
	d.svc.SetDND(enabled)
	return nil
}

// SetDndUntil turns do-not-disturb on until a Unix time in seconds.
func (d *lysShellDaemon) SetDndUntil(until int64) *dbus.Error {
	if err := d.svc.SetDNDUntil(time.Unix(until, 0)); err != nil {
		return dbusx.InvalidArgs(err.Error())
	}
	return nil
}

// ToggleDnd flips do-not-disturb.
func (d *lysShellDaemon) ToggleDnd() *dbus.Error {
	d.svc.ToggleDND()
	return nil
}

// SetPopupDuration stores the popup duration the property reports.
func (d *lysShellDaemon) SetPopupDuration(ms uint32) *dbus.Error {
	d.popupDuration.Store(ms)
	return nil
}

// ListRow is one List row: (id, arrival in Unix milliseconds, app,
// summary, body). The last row's (Stamp, ID) is the next page's cursor.
type ListRow struct {
	ID      uint32
	Stamp   int64
	App     string
	Summary string
	Body    string
}

// List is the history's first page, newest first: up to limit rows,
// fewer at the end of the history.
func (d *lysShellDaemon) List(limit uint32) ([]ListRow, *dbus.Error) {
	return d.page(nil, limit)
}

// ListBefore is the page after the row (stamp, id): up to limit rows
// strictly older, newest first.
func (d *lysShellDaemon) ListBefore(stamp int64, id, limit uint32) ([]ListRow, *dbus.Error) {
	return d.page(&Key{Stamp: stamp, ID: id}, limit)
}

func (d *lysShellDaemon) page(before *Key, limit uint32) ([]ListRow, *dbus.Error) {
	notifs, err := d.svc.Page(before, intconv.Clamp[int](limit))
	if err != nil {
		return nil, dbus.MakeFailedError(err)
	}
	rows := make([]ListRow, 0, len(notifs))
	for _, n := range notifs {
		rows = append(rows, ListRow{n.ID, n.Key().Stamp, n.AppName, n.Summary, n.Body})
	}
	return rows, nil
}

// ServeLysShell exports dev.stubbe.lys.Notifications1 over svc, and
// announces Dnd, DndReason and DndUntil in a PropertiesChanged whenever
// do-not-disturb changes, until the returned release.
func ServeLysShell(conn *dbus.Conn, svc *Service) (func(), error) {
	return serveLysShell(conn, svc, lysShellInterface(svc))
}

func focusProperties(f Focus) map[string]any {
	return map[string]any{
		string(Dnd):    f.On,
		DndReason.Name: DndReason.Encode(f.Reason),
		DndUntil.Name:  DndUntil.Encode(f.Until),
	}
}

func lysShellInterface(svc *Service) dbusx.Interface {
	d := &lysShellDaemon{svc: svc}
	d.popupDuration.Store(defaultPopupDuration)
	properties := dbusx.Getters{
		string(PopupDuration): func() any { return d.popupDuration.Load() },
		string(Count):         func() any { return intconv.Clamp[uint32](svc.Count()) },
		string(PopupCount):    func() any { return intconv.Clamp[uint32](len(svc.Popups())) },
	}
	for name := range focusProperties(Focus{}) {
		properties[name] = func() any { return focusProperties(svc.Focus())[name] }
	}
	return dbusx.Interface{
		Name:       LysShellAddress.Interface,
		Methods:    d,
		Properties: properties,
	}
}

func serveLysShell(conn *dbus.Conn, svc *Service, iface dbusx.Interface) (func(), error) {
	changes := dbusx.OrderPropertyChanges(conn, logutil.Logged("notifications"))
	events, stop := svc.Subscribe()
	unexport, err := dbusx.Export(conn, LysShellAddress.Path, iface)
	if err != nil {
		stop()
		return nil, err
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for ev := range events {
			if ev.Kind != EventDnd {
				continue
			}
			changes.Announce(LysShellAddress.Path, LysShellAddress.Interface, func() map[string]any { return focusProperties(svc.Focus()) })
		}
	}()
	return func() {
		stop()
		<-done
		unexport()
	}, nil
}

func unixOrZero(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.Unix()
}

func timeOrZero(seconds int64) (time.Time, error) {
	if seconds == 0 {
		return time.Time{}, nil
	}
	return time.Unix(seconds, 0), nil
}
