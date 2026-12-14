// Package userunits is the session's systemd user manager as the
// launcher lists and drives its services: which are loaded and how each
// is, and starting, stopping and restarting one.
package userunits

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/stubbedev/lys/lib/systemd1"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// servicePattern is the user units the launcher lists: services.
const servicePattern = "*.service"

// jobMode queues a start, stop or restart in place of any job pending
// on the unit, as systemctl does by default.
const jobMode = "replace"

// ActiveFailed is the ActiveState of a unit that failed.
const ActiveFailed = "failed"

// ErrUnitGone is a unit the manager no longer knows.
var ErrUnitGone = errors.New("the user service is no longer loaded")

// Unit is a user service as the manager lists it.
type Unit struct {
	Name, Description string
	// Active is its ActiveState (active, inactive, failed, ...), Sub its
	// SubState (running, exited, dead, ...).
	Active, Sub string
}

// Failed reports whether the unit failed.
func (u Unit) Failed() bool { return u.Active == ActiveFailed }

// Running reports whether the unit is up or on its way up.
func (u Unit) Running() bool { return systemd1.IsActive(u.Active) }

// Client is the user manager on a session bus.
type Client struct{ conn *dbus.Conn }

// New is the user manager on conn.
func New(conn *dbus.Conn) *Client { return &Client{conn: conn} }

func (c *Client) manager() dbus.BusObject { return systemd1.Manager(c.conn) }

// Units lists the loaded user services, failed ones first, then by name.
func (c *Client) Units(ctx context.Context) ([]Unit, error) {
	var listed []systemd1.ListedUnit
	if err := c.manager().CallWithContext(ctx, systemd1.ManagerInterface+".ListUnitsByPatterns", 0, []string{}, []string{servicePattern}).Store(&listed); err != nil {
		return nil, fmt.Errorf("list the user services: %w", err)
	}
	out := make([]Unit, 0, len(listed))
	for _, u := range listed {
		if u.Load != "loaded" {
			continue
		}
		out = append(out, Unit{Name: u.Name, Description: u.Description, Active: u.Active, Sub: u.Sub})
	}
	slices.SortFunc(out, func(a, b Unit) int {
		if a.Failed() != b.Failed() {
			if a.Failed() {
				return -1
			}
			return 1
		}
		return cmp.Compare(a.Name, b.Name)
	})
	return out, nil
}

// Start starts the unit name.
func (c *Client) Start(ctx context.Context, name string) error { return c.job(ctx, "StartUnit", name) }

// Stop stops the unit name.
func (c *Client) Stop(ctx context.Context, name string) error { return c.job(ctx, "StopUnit", name) }

// Restart restarts the unit name, starting it when it is not running.
func (c *Client) Restart(ctx context.Context, name string) error {
	return c.job(ctx, "RestartUnit", name)
}

// job queues method's job on the unit name; a unit the manager does not
// know is ErrUnitGone.
func (c *Client) job(ctx context.Context, method, name string) error {
	var job dbus.ObjectPath
	err := c.manager().CallWithContext(ctx, systemd1.ManagerInterface+"."+method, 0, name, jobMode).Store(&job)
	if reply, ok := errors.AsType[dbus.Error](err); ok && reply.Name == systemd1.ErrNoSuchUnit {
		return fmt.Errorf("%s %s: %w", method, name, errors.Join(ErrUnitGone, err))
	}
	if err != nil {
		return fmt.Errorf("%s %s: %w", method, name, err)
	}
	return nil
}
