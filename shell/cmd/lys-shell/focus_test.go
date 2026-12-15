package main

import (
	"sync"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/dbustest"

	"github.com/stubbedev/lys/shell/service/shellipc"
)

// fakeFocus is a shell's Focus session, running until ended.
type fakeFocus struct {
	mu      sync.Mutex
	running bool
	status  shellipc.FocusStatus
}

func (f *fakeFocus) End() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	ran := f.running
	f.running = false
	return ran
}

func (f *fakeFocus) Status() (shellipc.FocusStatus, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.status, f.running
}

func serveShell(t *testing.T, hooks shellipc.Hooks) {
	t.Helper()
	release, err := shellipc.Serve(dbustest.SessionConn(t), shellipc.NewState(nil), hooks)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(release)
}

func TestFocusCommands(t *testing.T) {
	dbustest.Session(t)
	runSteps(t, []step{
		{[]string{"focus", "status"}, "Error: Shell service not running. Start lys-shell shell first.\n"},
		{[]string{"focus", "end"}, "Error: Shell service not running. Start lys-shell shell first.\n"},
	})
	ends := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	serveShell(t, shellipc.Hooks{Focus: &fakeFocus{running: true, status: shellipc.FocusStatus{Profile: "Deep Work", Ends: ends, MinutesLeft: 25}}})
	runSteps(t, []step{
		{[]string{"focus", "status"}, "Focus: Deep Work (25 min left, until " + ends.Local().Format("15:04") + ")\n"},
		{[]string{"focus", "end"}, "Focus ended\n"},
		{[]string{"focus", "status"}, "Inactive\n"},
		{[]string{"focus", "end"}, "No Focus session was running\n"},
	})
}

func TestFocusCommandsWithoutFocusSessionsSaySo(t *testing.T) {
	dbustest.Session(t)
	serveShell(t, shellipc.Hooks{})
	runSteps(t, []step{
		{[]string{"focus", "status"}, "Error: Failed to get the Focus session: Focus sessions not running (they need the notification service)\n"},
		{[]string{"focus", "end"}, "Error: Failed to end the Focus session: Focus sessions not running (they need the notification service)\n"},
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
