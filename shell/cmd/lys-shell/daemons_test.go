package main

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/fakeclock"
	"github.com/stubbedev/lys/desktop/service/idleinhibit/inhibitduration"
	"github.com/stubbedev/lys/desktop/service/notifications/notifypolicy"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/shellbus/shellbustest"
	"github.com/stubbedev/lys/shell/internal/notifytest"
	"github.com/stubbedev/lys/shell/service/idleinhibit"
	"github.com/stubbedev/lys/shell/service/idleinhibitipc"
	"github.com/stubbedev/lys/shell/service/notifications"
	"github.com/stubbedev/lys/shell/service/notificationsipc"
	"github.com/stubbedev/lys/shell/service/recorder"
	"github.com/stubbedev/lys/shell/service/recorder/recordertest"
)

type step struct {
	args []string
	want string
}

// runSteps runs each command and checks stdout (code 0) or, for a
// want starting with "Error: ", stderr (code 1).
func runSteps(t *testing.T, steps []step) {
	t.Helper()
	for _, s := range steps {
		stdout, stderr, code := runCaptured(t, false, s.args...)
		got, wantCode := stdout, 0
		if strings.HasPrefix(s.want, "Error: ") {
			got, wantCode = stderr, 1
		}
		if code != wantCode || got != s.want {
			t.Errorf("%v: code %d stdout %q stderr %q\nwant %q", s.args, code, stdout, stderr, s.want)
		}
	}
}

func idleMinutes(t *testing.T, minutes int64) inhibitduration.Duration {
	t.Helper()
	d, err := inhibitduration.OfMinutes(minutes)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func serveIdle(t *testing.T, duration inhibitduration.Duration) *idleinhibit.State {
	t.Helper()
	state := idleinhibit.NewState(fakeclock.At(time.Now()), duration)
	shellbustest.Serve(t, dbustest.SessionConn(t), idleinhibit.NewDaemon(state).Export)
	return state
}

func TestIdleCommands(t *testing.T) {
	dbustest.Session(t)
	runSteps(t, []step{{[]string{"idle", "status"}, "Error: IdleInhibit service not running. Start lys-shell shell first.\n"}})
	state := serveIdle(t, idleMinutes(t, 30))
	runSteps(t, []step{
		{[]string{"idle", "status"}, "Inactive (duration: 30 min)\n"},
		{[]string{"idle", "remaining", "+5"}, "Error: Failed to adjust remaining: idle inhibit is not active\n"},
		{[]string{"idle", "remaining", "5"}, "Error: Failed to set remaining: idle inhibit is not active\n"},
		{[]string{"idle", "on"}, "Enabled for 30 minutes\n"},
		{[]string{"idle", "on", "45"}, "Enabled for 45 minutes\n"},
		{[]string{"idle", "remaining", "10"}, "Set remaining to 10 minutes\n"},
	})
	set := state.Status().Ends
	runSteps(t, []step{{[]string{"idle", "remaining", "-4"}, "Subtracted 4 minutes from remaining\n"}})
	if ends := state.Status().Ends; ends.IsZero() || ends.After(set.Add(-4*time.Minute)) {
		t.Errorf("four minutes less moved the end from %v to %v", set, ends)
	}
	runSteps(t, []step{
		{[]string{"idle", "remaining", "+90"}, "Set remaining to the duration, 45 minutes\n"},
		{[]string{"idle", "duration", "+15"}, "Added 15 minutes to duration\n"},
		{[]string{"idle", "duration", "-10"}, "Subtracted 10 minutes from duration\n"},
		{[]string{"idle", "duration", "x"}, "Error: parse duration minutes \"x\": strconv.ParseUint: parsing \"x\": invalid syntax\n"},
		{[]string{"idle", "duration", "+x"}, "Error: parse duration delta \"+x\": strconv.ParseInt: parsing \"+x\": invalid syntax\n"},
		{[]string{"idle", "toggle"}, "Disabled\n"},
		{[]string{"idle", "status"}, "Inactive (duration: 50 min)\n"},
		{[]string{"idle", "toggle"}, "Enabled for 50 minutes\n"},
		{[]string{"idle", "remaining", "-60"}, "Disabled\n"},
		{[]string{"idle", "toggle", "-i"}, "Enabled (indefinite)\n"},
		{[]string{"idle", "status"}, "Active (indefinite)\n"},
		{[]string{"idle", "remaining", "5"}, "Error: Failed to set remaining: cannot set timer in indefinite mode\n"},
		{[]string{"idle", "remaining", "+5"}, "Error: Failed to adjust remaining: cannot adjust timer in indefinite mode\n"},
		{[]string{"idle", "off"}, "Disabled\n"},
		{[]string{"idle", "duration", "-60"}, "Subtracted 60 minutes from duration\n"},
		{[]string{"idle", "status"}, "Inactive (duration: indefinite)\n"},
		{[]string{"idle", "on"}, "Enabled (indefinite)\n"},
		{[]string{"idle", "on", "20", "-i"}, "Enabled (indefinite)\n"},
	})
	if got := state.Status(); !got.Indefinite() || got.Duration != idleMinutes(t, 20) {
		t.Errorf("on 20 -i left %+v, want no end and a duration of 20 minutes", got)
	}
}

// The CLI runs the longest duration there is, and refuses anything longer,
// which leaves the inhibition as it was.
func TestIdleDurationLimit(t *testing.T) {
	dbustest.Session(t)
	state := serveIdle(t, inhibitduration.Duration{})
	runSteps(t, []step{{[]string{"idle", "on", "71582788"}, "Enabled for 71582788 minutes\n"}})
	longest := state.Status()
	runSteps(t, []step{
		{[]string{"idle", "on", "71582789"}, "Error: Failed to set duration: idle inhibit duration out of range: 71582789 minutes, valid 0-71582788\n"},
		{[]string{"idle", "duration", "4294967295"}, "Error: Failed to set duration: idle inhibit duration out of range: 4294967295 minutes, valid 0-71582788\n"},
		{[]string{"idle", "duration", "+1"}, "Error: Failed to adjust duration: idle inhibit duration out of range: 71582789 minutes, valid 0-71582788\n"},
	})
	if got := state.Status(); got.Duration != longest.Duration || !got.Ends.Equal(longest.Ends) {
		t.Errorf("the refusals left %+v, want %+v", got, longest)
	}
}

func TestIdleStatusLineSaysWhatIsLeft(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	ends := now.Add(10 * time.Minute)
	for want, status := range map[string]idleinhibitipc.Status{
		"Inactive (duration: 45 min)":                           {Duration: idleMinutes(t, 45)},
		"Active (indefinite)":                                   {Active: true, Duration: idleMinutes(t, 45)},
		"Active (10:00 remaining, 45 min duration)":             {Active: true, Ends: ends, Duration: idleMinutes(t, 45)},
		"Active (10:00 remaining, indefinite duration)":         {Active: true, Ends: ends},
		"Active (71582788:00 remaining, 71582788 min duration)": {Active: true, Ends: now.Add(idleMinutes(t, 71582788).Length()), Duration: idleMinutes(t, 71582788)},
	} {
		if got := idleStatusLine(status, now); got != want {
			t.Errorf("%+v reads %q, want %q", status, got, want)
		}
	}
}

func TestRemainingIsReckonedFromTheEndAndBoundByTheDuration(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	for name, tc := range map[string]struct {
		change         minuteChange
		left           time.Duration
		duration, want int64
		capped, over   bool
	}{
		"add":                           {change: minuteChange{relative: true, minutes: 5}, left: 10 * time.Minute, duration: 30, want: 15 * 60},
		"subtract part of a minute":     {change: minuteChange{relative: true, minutes: -4}, left: 599 * time.Second, duration: 30, want: 359},
		"subtract it all":               {change: minuteChange{relative: true, minutes: -10}, left: 10 * time.Minute, duration: 30, over: true},
		"set":                           {change: minuteChange{minutes: 20}, left: time.Minute, duration: 30, want: 20 * 60},
		"set none":                      {change: minuteChange{minutes: 0}, left: time.Minute, duration: 30, over: true},
		"add past the duration":         {change: minuteChange{relative: true, minutes: 25}, left: 10 * time.Minute, duration: 30, want: 30 * 60, capped: true},
		"set past the duration":         {change: minuteChange{minutes: 31}, left: 10 * time.Minute, duration: 30, want: 30 * 60, capped: true},
		"add to one started for longer": {change: minuteChange{relative: true, minutes: 5}, left: time.Hour, duration: 30, want: 65 * 60},
		"no duration to bound it":       {change: minuteChange{minutes: 90}, left: time.Minute, want: 90 * 60},
	} {
		got, err := tc.change.remaining(idleinhibitipc.Status{Active: true, Ends: now.Add(tc.left), Duration: idleMinutes(t, tc.duration)}, now)
		if err != nil || int64(got.length.Seconds()) != tc.want || got.capped != tc.capped || got.over != tc.over {
			t.Errorf("%s: %+v, %v; want %d s, capped %v, over %v", name, got, err, tc.want, tc.capped, tc.over)
		}
	}
	endless := idleinhibitipc.Status{Active: true, Ends: now.Add(time.Minute)}
	if _, err := (minuteChange{minutes: 1<<32 - 1}).remaining(endless, now); !errors.Is(err, inhibitduration.ErrDurationRange) {
		t.Errorf("past the longest: %v, want %v", err, inhibitduration.ErrDurationRange)
	}
}

func TestNotifyCommands(t *testing.T) {
	dbustest.Session(t)
	runSteps(t, []step{{[]string{"notify", "list"}, "Error: Notification service not running. Start lys-shell shell first.\n"}})
	svc := notifytest.NewService(t)
	serveNotifications(t, svc)
	runSteps(t, []step{{[]string{"notify", "list"}, "No notifications\n"}})
	id := svc.Receive(notifications.Request{AppName: "mail", Summary: "New message", Body: "Hello there", ExpireTimeout: -1})
	svc.Receive(notifications.Request{AppName: "chat", Summary: "Ping", ExpireTimeout: -1})
	runSteps(t, []step{
		{[]string{"notify", "list"}, "Notifications:\n  [2] chat: Ping\n  [1] mail: New message\n      Hello there\n"},
		{[]string{"notify", "status"}, "Notifications: 2\nActive popups: 2\nDo Not Disturb: disabled\n"},
		{[]string{"notify", "dnd"}, "Do Not Disturb: enabled\n"},
		{[]string{"notify", "dismiss", "1"}, "Dismissed notification 1\n"},
		{[]string{"notify", "dismiss", "1"}, "Error: Failed to dismiss notification: no notification 1 is shown or in the history\n"},
		{[]string{"notify", "dismiss-all"}, "Dismissed all notifications\n"},
		{[]string{"notify", "status"}, "Notifications: 0\nActive popups: 0\nDo Not Disturb: enabled\n"},
	})
	if id != 1 {
		t.Errorf("first id = %d", id)
	}
}

func serveNotifications(t *testing.T, svc *notifications.Service) {
	t.Helper()
	conn := dbustest.SessionConn(t)
	server, err := notifications.Serve(conn, svc)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Release() })
	shellbustest.Own(t, conn)
}

// TestNotifyListPagesTheWholeHistory pins `notify list` past one D-Bus
// page: every notification once, newest first.
func TestNotifyListPagesTheWholeHistory(t *testing.T) {
	dbustest.Session(t)
	svc := notifytest.NewService(t)
	memory, err := notifypolicy.NewMemoryLimit(notifypolicy.MaxHistoryMemory)
	if err != nil {
		t.Fatal(err)
	}
	svc.SetHistoryLimits(memory, notifypolicy.DefaultStoredLimit())
	serveNotifications(t, svc)
	const sent = 2 * notificationsipc.MaxPage
	for i := 1; i <= sent; i++ {
		svc.Receive(notifications.Request{AppName: "app", Summary: "s" + strconv.Itoa(i)})
	}
	var want strings.Builder
	want.WriteString("Notifications:\n")
	for i := sent; i >= 1; i-- {
		fmt.Fprintf(&want, "  [%d] app: s%d\n", i, i)
	}
	runSteps(t, []step{{[]string{"notify", "list"}, want.String()}})
}

func TestRecorderCommands(t *testing.T) {
	dbustest.Session(t)
	runSteps(t, []step{{[]string{"recorder", "status"}, "Error: Recorder service not running. Start lys-shell shell first.\n"}})
	cfg := config.Defaults().Recorder
	cfg.OutputDirectory, cfg.StartDelayMs = t.TempDir(), 0
	state := recorder.NewState(&recordertest.Engine{WriteOutput: true}, func() config.RecorderConfig { return cfg }, recorder.Hooks{}, time.Now)
	shellbustest.Serve(t, dbustest.SessionConn(t), recorder.NewDaemon(state).Export)
	runSteps(t, []step{
		{[]string{"recorder", "status"}, "Idle\n"},
		{[]string{"recorder", "stop"}, "Error: Failed to stop recording: recorder: nothing is recording\n"},
		{[]string{"recorder", "start"}, "Recording started\n"},
		{[]string{"recorder", "start"}, "Error: Failed to start recording: recorder: a recording is already running\n"},
	})
	stdout, _, _ := runCaptured(t, false, "recorder", "status")
	if !strings.HasPrefix(stdout, "Recording (0:0") || !strings.Contains(stdout, " -> ") {
		t.Errorf("status while recording: %q", stdout)
	}
	runSteps(t, []step{{[]string{"recorder", "pause"}, "Paused\n"}})
	if stdout, _, _ := runCaptured(t, false, "recorder", "status"); !strings.HasPrefix(stdout, "Paused (") {
		t.Errorf("status while paused: %q", stdout)
	}
	runSteps(t, []step{
		{[]string{"recorder", "resume"}, "Resumed\n"},
		{[]string{"recorder", "toggle"}, "Recording stopped\n"},
		{[]string{"recorder", "status"}, "Idle\n"},
		{[]string{"recorder", "toggle"}, "Recording started\n"},
		{[]string{"recorder", "stop"}, "Recording stopped\n"},
		{[]string{"recorder", "replay", "save"}, "Error: Failed to save the instant replay: recorder: the instant replay is not armed\n"},
	})
}

func TestNotifyDndUntil(t *testing.T) {
	dbustest.Session(t)
	svc := notifytest.NewService(t)
	serveNotifications(t, svc)
	runSteps(t, []step{
		{[]string{"notify", "dnd", "--until", "soon"}, "Error: until \"soon\": want a time of day as HH:MM or a duration such as 30m or 1h\n"},
		{[]string{"notify", "dnd", "--until", "23:59"}, "Do Not Disturb: enabled until 23:59\n"},
	})
	if f := svc.Focus(); !f.On || f.Reason != notificationsipc.FocusUntil || f.Until.Format("15:04") != "23:59" {
		t.Errorf("focus after --until = %+v", f)
	}
}
