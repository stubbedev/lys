// Package idleinhibitipc is dev.stubbe.lys.IdleInhibit1: what keeps the
// running shell's session from going idle, for other processes.
package idleinhibitipc

import (
	"context"
	"fmt"
	"time"

	"github.com/stubbedev/lys/desktop/service/idleinhibit/inhibitduration"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/shellbus"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/wallclock"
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

// AppHold is one app's inhibition as the interface lists it.
type AppHold struct {
	ID          uint32
	App, Reason string
}

// Status is the inhibition at one instant. It changes when something does,
// not with the time that passes.
type Status struct {
	// Active is whether the user's inhibition is on, and Ends when it
	// ends, the zero time for one without an end or while it is off.
	Active bool
	Ends   time.Time
	// Duration is how long the user's inhibition runs unless told.
	Duration inhibitduration.Duration
	// Holds are the apps', by id.
	Holds []AppHold
}

// Indefinite reports a user's inhibition that is on and has no end.
func (s Status) Indefinite() bool { return s.Active && s.Ends.IsZero() }

// Remaining is how long the user's inhibition has left at now, rounded up
// to the second: 0 while it is off or has no end.
func (s Status) Remaining(now time.Time) time.Duration {
	if s.Ends.IsZero() {
		return 0
	}
	return wallclock.Left(s.Ends, now, time.Second)
}

// Announced is the status as the daemon publishes it.
type Announced struct {
	active   *dbusx.Published[bool, bool]
	ends     *dbusx.Published[time.Time, int64]
	duration *dbusx.Published[inhibitduration.Duration, uint32]
	holds    *dbusx.Published[[]AppHold, []AppHold]
}

// Announce is now as the daemon publishes it.
func Announce(now Status) *Announced {
	return &Announced{
		active:   dbusx.NewPublished(active, now.Active),
		ends:     dbusx.NewPublished(ends, now.Ends),
		duration: dbusx.NewPublished(duration, now.Duration),
		holds:    dbusx.NewPublished(holds, now.Holds),
	}
}

// Show publishes now, announcing what differs from before.
func (a *Announced) Show(now Status) {
	dbusx.Publish(a.active.To(now.Active), a.ends.To(now.Ends), a.duration.To(now.Duration), a.holds.To(now.Holds))
}

// Properties are the published properties of Interface.
func (a *Announced) Properties() []dbusx.PublishedProperty {
	return []dbusx.PublishedProperty{a.active, a.ends, a.duration, a.holds}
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

// Enable turns the user's inhibition on for length from now. One that is
// on already gets the new end.
func (c *Client) Enable(ctx context.Context, length inhibitduration.Duration) error {
	return c.call(ctx, "enable idle inhibition", "Enable", length.Seconds())
}

// Disable turns the user's inhibition off.
func (c *Client) Disable(ctx context.Context) error {
	return c.call(ctx, "disable idle inhibition", "Disable")
}

// SetDuration sets how long the user's inhibition runs unless told; one
// that is on starts over with it.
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
