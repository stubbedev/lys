package main

import (
	"errors"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/shellbus/shellbustest"
	"github.com/stubbedev/lys/shell/service/focusipc"
)

// fakeFocus runs session until it is ended.
type fakeFocus struct {
	session *dbustest.Var[focusipc.Session]
}

func (f fakeFocus) Start(string, time.Time) error { return errors.New("no command starts a session") }

func (f fakeFocus) End() bool {
	ran := f.Current().Running
	f.session.Store(focusipc.Session{})
	return ran
}

func (f fakeFocus) Current() focusipc.Session { return f.session.Load() }

func (f fakeFocus) Changes() (<-chan struct{}, func()) {
	changes := make(chan struct{})
	return changes, func() { close(changes) }
}

func TestFocusCommands(t *testing.T) {
	dbustest.Session(t)
	runSteps(t, []step{
		{[]string{"focus", "status"}, "Error: Focus service not running. Start lys-shell shell first.\n"},
		{[]string{"focus", "end"}, "Error: Focus service not running. Start lys-shell shell first.\n"},
	})
	conn := dbustest.SessionConn(t)
	shellbustest.Own(t, conn)
	runSteps(t, []step{
		{[]string{"focus", "status"}, "Error: Focus service not available: the running lys-shell does not serve it.\n"},
		{[]string{"focus", "end"}, "Error: Focus service not available: the running lys-shell does not serve it.\n"},
	})
	ends := time.Now().Add(25*time.Hour - 30*time.Second).Truncate(time.Second)
	var session dbustest.Var[focusipc.Session]
	session.Store(focusipc.Session{Running: true, Profile: "Deep Work", Ends: ends})
	shellbustest.Serve(t, conn, focusipc.NewDaemon(fakeFocus{&session}, []string{"Deep Work"}).Export)
	runSteps(t, []step{
		{[]string{"focus", "status"}, "Focus: Deep Work (1500 min left, until " + ends.Local().Format("15:04") + ")\n"},
		{[]string{"focus", "end"}, "Focus ended\n"},
		{[]string{"focus", "status"}, "Inactive\n"},
		{[]string{"focus", "end"}, "No Focus session was running\n"},
	})
}

func TestAFocusSessionWithoutAProfileIsCalledFocus(t *testing.T) {
	ends := time.Date(2026, 12, 15, 9, 30, 0, 0, time.UTC)
	if got, want := focusStatusLine("", ends, 1), "Focus (1 min left, until 09:30)"; got != want {
		t.Errorf("a session of no profile reads %q, want %q", got, want)
	}
	if got, want := focusStatusLine("Meetings", ends, 45), "Focus: Meetings (45 min left, until 09:30)"; got != want {
		t.Errorf("a session of Meetings reads %q, want %q", got, want)
	}
}
