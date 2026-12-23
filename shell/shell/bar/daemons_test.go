package bar

import (
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/fakeclock"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/shellbus/shellbustest"
	"github.com/stubbedev/lys/shell/service/calendar"
	"github.com/stubbedev/lys/shell/service/calendaripc"
)

func TestTheCalendarsAreServedToCommands(t *testing.T) {
	store := calendar.NewStore(fakeclock.New(), time.UTC)
	t.Cleanup(store.Close)
	if err := store.Configure([]calendar.Source{{Dir: t.TempDir()}}); err != nil {
		t.Fatal(err)
	}
	bus := dbustest.Start(t)
	client := calendaripc.NewClient(bus.Conn(t))
	if _, err := client.Calendars(t.Context()); err == nil {
		t.Error("calendars are served before the shell serves them")
	}
	conn := bus.Conn(t)
	shellbustest.Own(t, conn)
	stop := serveCLIDaemons(conn, ModuleContext{Calendar: store}, nil, nil)
	if calendars, err := client.Calendars(t.Context()); err != nil || len(calendars) != 1 {
		t.Errorf("calendars %+v, %v", calendars, err)
	}
	stop()
	if _, err := client.Calendars(t.Context()); err == nil {
		t.Error("calendars are served after the stop")
	}
}
