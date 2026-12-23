package notifications

import (
	"context"
	"fmt"
	"log"

	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/fdnotify"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/shell/service/notificationsipc"
)

// Server serves org.freedesktop.Notifications on the session bus and
// dev.stubbe.lys.Notifications1 beside it.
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
	releaseDaemon, err := ServeDaemon(conn, svc)
	if err != nil {
		release()
		return nil, err
	}
	server.release = func() {
		releaseDaemon()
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

// ServeDaemon serves svc to other processes as
// dev.stubbe.lys.Notifications1 until release.
func ServeDaemon(conn *dbus.Conn, svc *Service) (release func(), err error) {
	return notificationsipc.NewDaemon(served{svc}).Export(conn)
}

// served is a Service as other processes are shown it.
type served struct{ *Service }

func (s served) List(before notificationsipc.Key, limit int) ([]notificationsipc.Entry, error) {
	var older *notificationsipc.Key
	if before != (notificationsipc.Key{}) {
		older = &before
	}
	page, err := s.Page(older, limit)
	if err != nil {
		return nil, err
	}
	entries := make([]notificationsipc.Entry, len(page))
	for i, n := range page {
		actions := make([]fdnotify.Action, len(n.Actions))
		for j, a := range n.Actions {
			actions[j] = fdnotify.Action{Key: a.ID, Label: a.Label}
		}
		entries[i] = notificationsipc.Entry{ID: n.ID, Arrived: n.Added, App: n.AppName, Summary: n.Summary, Body: n.Body, Actions: actions}
	}
	return entries, nil
}

func (s served) Dismiss(id uint32) error {
	if _, err := s.find(id); err != nil {
		return err
	}
	s.Close(id, Dismissed)
	return nil
}

func (s served) Clear() { s.DismissAll() }

func (s served) Invoke(ctx context.Context, id uint32, action string) error {
	n, err := s.find(id)
	if err != nil {
		return err
	}
	if _, ok := n.action(action); !ok {
		return &NoActionError{ID: id, Action: action}
	}
	reach, err := s.Reach(ctx, id)
	if err != nil {
		return err
	}
	if reach != ReachSender {
		return &SenderGoneError{ID: id, App: n.AppName}
	}
	s.InvokeAction(id, action, "")
	return nil
}

// NotFoundError is an id of no notification.
type NotFoundError struct{ ID uint32 }

func (e *NotFoundError) Error() string {
	return fmt.Sprintf("no notification %d is shown or in the history", e.ID)
}

func (e *NotFoundError) Unwrap() error { return dbusx.ErrNotFound }

// NoActionError is an action a notification does not offer.
type NoActionError struct {
	ID     uint32
	Action string
}

func (e *NoActionError) Error() string {
	return fmt.Sprintf("notification %d offers no action %q", e.ID, e.Action)
}

func (e *NoActionError) Unwrap() error { return dbusx.ErrNotFound }

// SenderGoneError is a notification whose actions reach nobody any more.
type SenderGoneError struct {
	ID  uint32
	App string
}

func (e *SenderGoneError) Error() string {
	return fmt.Sprintf("the actions of notification %d no longer reach %s", e.ID, e.App)
}

func (e *SenderGoneError) Unwrap() error { return dbusx.ErrUnavailable }
