// Package notificationsipc is dev.stubbe.lys.Notifications1: the history,
// the popups and the do-not-disturb of the running shell, for another
// process (`lysctl notification`). An app sends its notifications to
// org.freedesktop.Notifications (lib/fdnotify), which the shell serves
// beside it.
package notificationsipc

import (
	"cmp"
	"context"
	"fmt"
	"iter"
	"time"

	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/fdnotify"
	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/shellbus"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// Interface is the notification service's interface.
const Interface = "dev.stubbe.lys.Notifications1"

// Address is where the shell serves Interface.
var Address = dbusx.Address{Name: shellbus.Name, Path: shellbus.NotificationsPath, Interface: Interface}

// The properties.
const (
	Count      = dbusx.Plain[uint32]("Count")
	PopupCount = dbusx.Plain[uint32]("PopupCount")
	Dnd        = dbusx.Plain[bool]("Dnd")
)

// Why do-not-disturb is as it is, and until when: the zero time for no
// end.
var (
	DndReason = dbusx.Property[FocusReason, string]{Name: "DndReason", Encode: FocusReason.String, Decode: ParseFocusReason}
	DndUntil  = dbusx.Property[time.Time, int64]{Name: "DndUntil", Encode: unixOrZero, Decode: timeOrZero}
)

// Changed is emitted when the history changed: what Count cannot tell,
// since a notification may take the place of another.
var Changed = dbusx.NewSignal[struct{}](Interface, "Changed")

// MaxPage is the most notifications one page returns.
const MaxPage = 500

// CheckPage refuses a page size outside [1, MaxPage].
func CheckPage(limit int) error {
	if limit < 1 || limit > MaxPage {
		return fmt.Errorf("notification page of %d: valid 1-%d", limit, MaxPage)
	}
	return nil
}

// Key orders the history: arrival in Unix milliseconds, then id. The
// service stamps every notification after the one before, so a Key names
// one notification: a replacement, which keeps its id, takes a new one,
// and a notification read again from the store keeps its own. The zero
// Key is none.
type Key struct {
	Stamp int64
	ID    uint32
}

// Compare orders keys oldest first.
func (k Key) Compare(o Key) int {
	return cmp.Or(cmp.Compare(k.Stamp, o.Stamp), cmp.Compare(k.ID, o.ID))
}

// Entry is one notification of the history.
type Entry struct {
	ID      uint32
	Arrived time.Time
	App     string
	Summary string
	Body    string
	Actions []fdnotify.Action
}

// Key is the entry's place in the history.
func (e Entry) Key() Key { return Key{Stamp: e.Arrived.UnixMilli(), ID: e.ID} }

// sent is an Entry on the bus. Its stamp is in milliseconds because it
// orders the pages.
type sent struct {
	ID                 uint32
	Stamp              int64
	App, Summary, Body string
	Actions            []fdnotify.Action
}

// Status is how much there is to see, and do-not-disturb.
type Status struct {
	// Count is the size of the history.
	Count  uint32
	Popups uint32
	Focus  Focus
}

func (s Status) properties() map[string]any {
	return map[string]any{
		string(Count):      s.Count,
		string(PopupCount): s.Popups,
		string(Dnd):        s.Focus.On,
		DndReason.Name:     DndReason.Encode(s.Focus.Reason),
		DndUntil.Name:      DndUntil.Encode(s.Focus.Until),
	}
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

// Client asks the running shell.
type Client struct {
	conn   *dbus.Conn
	remote dbusx.Remote
}

// NewClient is a client on conn, a connection to the session bus.
func NewClient(conn *dbus.Conn) *Client {
	return &Client{conn: conn, remote: dbusx.NewRemote(conn, Address)}
}

// List is the page of up to limit entries older than before, newest
// first; the zero Key starts at the newest. A short page is the end of
// the history.
func (c *Client) List(ctx context.Context, before Key, limit int) ([]Entry, error) {
	rows, err := dbusx.Ask[[]sent](ctx, c.remote, "List", before.Stamp, before.ID, intconv.Clamp[uint32](limit))
	if err != nil {
		return nil, fmt.Errorf("list the notifications: %w", err)
	}
	entries := make([]Entry, len(rows))
	for i, r := range rows {
		entries[i] = Entry{ID: r.ID, Arrived: time.UnixMilli(r.Stamp), App: r.App, Summary: r.Summary, Body: r.Body, Actions: r.Actions}
	}
	return entries, nil
}

// History is the whole history, newest first, asked for in pages of page
// entries as it is ranged over. An error ends it.
func (c *Client) History(ctx context.Context, page int) iter.Seq2[Entry, error] {
	return func(yield func(Entry, error) bool) {
		var before Key
		for {
			entries, err := c.List(ctx, before, page)
			if err != nil {
				yield(Entry{}, err)
				return
			}
			for _, e := range entries {
				if !yield(e, nil) {
					return
				}
			}
			if len(entries) < page {
				return
			}
			before = entries[len(entries)-1].Key()
		}
	}
}

// Changes ticks after every change of the history, and when the shell
// came or left, until ctx or stop ends it.
func (c *Client) Changes(ctx context.Context) (<-chan struct{}, func() error, error) {
	return dbusx.Ticks(ctx, c.conn, dbusx.FromOwner(Address.Name), "notifications", func(tick func()) []dbusx.Route {
		return []dbusx.Route{
			dbusx.On(Changed, Address.Path, func(struct{}, dbus.Sequence) error {
				tick()
				return nil
			}),
			dbusx.OnOwnerChange(Address.Name, func(_, _ string, _ dbus.Sequence) error {
				tick()
				return nil
			}),
		}
	})
}

func (s *Status) followed() []dbusx.Followed {
	return []dbusx.Followed{
		dbusx.OnProperty(Count, func(n uint32) { s.Count = n }),
		dbusx.OnProperty(PopupCount, func(n uint32) { s.Popups = n }),
		dbusx.OnProperty(Dnd, func(on bool) { s.Focus.On = on }),
		dbusx.OnProperty(DndReason, func(reason FocusReason) { s.Focus.Reason = reason }),
		dbusx.OnProperty(DndUntil, func(until time.Time) { s.Focus.Until = until }),
	}
}

// Status is the state now.
func (c *Client) Status(ctx context.Context) (Status, error) {
	var status Status
	if err := dbusx.ReadAll(ctx, c.remote, status.followed()...); err != nil {
		return Status{}, fmt.Errorf("read the state of the notifications: %w", err)
	}
	return status, nil
}

// Follow has handle take the state now and after each change, as
// dbusx.Follow does.
func (c *Client) Follow(ctx context.Context, handle func(Status), failed func(error)) (*dbusx.Watch, error) {
	status := new(Status)
	return dbusx.FollowAll(ctx, c.remote, failed, append(status.followed(), dbusx.Settled(func() { handle(*status) }))...)
}

// Dismiss closes one notification: its popup, and its entry in the
// history. One that is in neither is dbusx.ErrNotFound.
func (c *Client) Dismiss(ctx context.Context, id uint32) error {
	return c.change(ctx, fmt.Sprintf("dismiss notification %d", id), "Dismiss", id)
}

// Clear closes every notification and empties the history.
func (c *Client) Clear(ctx context.Context) error {
	return c.change(ctx, "clear the notifications", "Clear")
}

// Invoke tells the app that sent a notification that one of its actions
// was picked. A notification or an action that is not there is
// dbusx.ErrNotFound, and one whose app has left dbusx.ErrUnavailable.
func (c *Client) Invoke(ctx context.Context, id uint32, action string) error {
	return c.change(ctx, fmt.Sprintf("invoke the action %q of notification %d", action, id), "Invoke", id, action)
}

// SetDnd turns do-not-disturb on or off.
func (c *Client) SetDnd(ctx context.Context, on bool) error {
	return c.change(ctx, "set do-not-disturb", "SetDnd", on)
}

// ToggleDnd turns do-not-disturb to the other state, which it returns.
func (c *Client) ToggleDnd(ctx context.Context) (bool, error) {
	on, err := dbusx.Ask[bool](ctx, c.remote, "ToggleDnd")
	if err != nil {
		return false, fmt.Errorf("toggle do-not-disturb: %w", err)
	}
	return on, nil
}

// SetDndUntil turns do-not-disturb on until a time, to the second. One
// that has passed is dbusx.ErrInvalidArgs.
func (c *Client) SetDndUntil(ctx context.Context, until time.Time) error {
	return c.change(ctx, "set do-not-disturb until "+until.Format(time.RFC3339), "SetDndUntil", until.Unix())
}

func (c *Client) change(ctx context.Context, attempt, method string, args ...any) error {
	if err := c.remote.Call(ctx, method, nil, args...); err != nil {
		return fmt.Errorf("%s: %w", attempt, err)
	}
	return nil
}
