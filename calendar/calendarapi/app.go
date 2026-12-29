package calendarapi

import (
	"context"
	"fmt"

	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

const (
	// AppID is the Calendar window's, as its desktop file is named.
	AppID        = "dev.stubbe.lys.calendar"
	AppInterface = "dev.stubbe.lys.CalendarClient1"
)

var AppAddress = dbusx.Address{Name: AppInterface, Path: "/dev/stubbe/lys/CalendarClient", Interface: AppInterface, Activatable: true}

// Draft is an event to be written: Words are read as those the user types are,
// and Start and End, none for the next hour, are its time until they say
// another.
type Draft struct {
	Words      string
	Start, End Moment
	People     []Person
}

// App asks the Calendar window, which the first call starts. A token is an
// activation token, "" for none, which has the window come to the front.
type App struct{ remote dbusx.Remote }

func NewApp(conn *dbus.Conn) App { return App{remote: dbusx.NewRemote(conn, AppAddress)} }

func (a App) tell(ctx context.Context, what, method string, args ...any) error {
	if err := a.remote.Call(ctx, method, nil, args...); err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}
	return nil
}

// OpenDay shows the day of a moment, today for none.
func (a App) OpenDay(ctx context.Context, day Moment, token string) error {
	return a.tell(ctx, "show a day", "OpenDay", day, token)
}

// OpenEvent shows the event of k.
func (a App) OpenEvent(ctx context.Context, k Key, token string) error {
	return a.tell(ctx, "show an event", "OpenEvent", k, token)
}

// OpenTodo shows the todo of k.
func (a App) OpenTodo(ctx context.Context, k Key, token string) error {
	return a.tell(ctx, "show a todo", "OpenTodo", k, token)
}

// NewEvent begins an event, which the user adds.
func (a App) NewEvent(ctx context.Context, d Draft, token string) error {
	return a.tell(ctx, "begin an event", "NewEvent", d, token)
}
