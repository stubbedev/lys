package notification

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"iter"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/ctl/identity"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/lib/desktopnotify"
	"github.com/stubbedev/lys/lib/fdnotify"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/testhome"
	"github.com/stubbedev/lys/shell/service/notificationsipc"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

func TestImportingCostsNothing(t *testing.T) { testbuild.RequireNoInit(t) }

// noon is the time of the fake, a quarter to one in the afternoon.
func noon() time.Time { return time.Date(2026, 3, 4, 12, 45, 0, 0, time.Local) }

// fakeNotifications remembers a mail and a chat, of which the mail is
// newer. It keeps the calls that change something.
type fakeNotifications struct {
	entries []notificationsipc.Entry
	status  notificationsipc.Status
	// follows is what Follow yields.
	follows []notificationsipc.Status
	answer  desktopnotify.Answer
	// overtime keeps a question unanswered until its context ends.
	overtime bool
	failure  error
	asked    int
	calls    []string
}

func newFakeNotifications() *fakeNotifications {
	return &fakeNotifications{
		entries: []notificationsipc.Entry{
			{ID: 12, Arrived: noon(), App: "Mail", Summary: "Ada", Body: "Lunch?", Actions: []fdnotify.Action{{Key: "default", Label: "Open"}, {Key: "archive", Label: "Archive"}}},
			{ID: 7, Arrived: noon().Add(-time.Hour), App: "Chat", Summary: "Bo"},
		},
		status: notificationsipc.Status{Count: 2, Popups: 1, Focus: notificationsipc.Focus{On: true, Reason: notificationsipc.FocusUntil, Until: noon().Add(time.Hour)}},
		answer: desktopnotify.Answer{ID: 30, Pressed: true, Key: "yes"},
	}
}

func (f *fakeNotifications) call(args ...any) error {
	f.calls = append(f.calls, fmt.Sprint(args...))
	return f.failure
}

func (f *fakeNotifications) History(_ context.Context, page int) iter.Seq2[notificationsipc.Entry, error] {
	f.asked = page
	return f.each(f.entries)
}

func (f *fakeNotifications) each(entries []notificationsipc.Entry) iter.Seq2[notificationsipc.Entry, error] {
	return func(yield func(notificationsipc.Entry, error) bool) {
		if f.failure != nil {
			yield(notificationsipc.Entry{}, f.failure)
			return
		}
		for _, e := range entries {
			if !yield(e, nil) {
				return
			}
		}
	}
}

func (f *fakeNotifications) Incoming(context.Context) iter.Seq2[notificationsipc.Entry, error] {
	oldest := slices.Clone(f.entries)
	slices.Reverse(oldest)
	return f.each(oldest)
}

func (f *fakeNotifications) Status(context.Context) (notificationsipc.Status, error) {
	return f.status, f.failure
}

func (f *fakeNotifications) Follow(context.Context) iter.Seq2[notificationsipc.Status, error] {
	return func(yield func(notificationsipc.Status, error) bool) {
		for _, status := range f.follows {
			if !yield(status, nil) {
				return
			}
		}
		if f.failure != nil {
			yield(notificationsipc.Status{}, f.failure)
		}
	}
}

func (f *fakeNotifications) Dismiss(_ context.Context, id uint32) error {
	return f.call("dismiss ", id)
}
func (f *fakeNotifications) Clear(context.Context) error { return f.call("clear") }

func (f *fakeNotifications) Invoke(_ context.Context, id uint32, action string) error {
	return f.call("invoke ", id, " "+action)
}

func (f *fakeNotifications) SetDnd(_ context.Context, on bool) error { return f.call("dnd ", on) }

func (f *fakeNotifications) ToggleDnd(context.Context) (bool, error) {
	return !f.status.Focus.On, f.call("toggle")
}

func (f *fakeNotifications) SetDndUntil(_ context.Context, until time.Time) error {
	return f.call("until ", until.Format(time.DateTime))
}

func (f *fakeNotifications) Offer(_ context.Context, q desktopnotify.Question) (uint32, error) {
	return 30, f.call(fmt.Sprintf("offer %+v", q))
}

func (f *fakeNotifications) AskWhile(ctx context.Context, q desktopnotify.Question) (desktopnotify.Answer, error) {
	err := f.call(fmt.Sprintf("ask %+v", q))
	if f.overtime {
		<-ctx.Done()
	}
	return f.answer, err
}

func (*fakeNotifications) Now() time.Time { return noon() }

func (f *fakeNotifications) run(args ...string) clitest.Outcome {
	return clitest.Run(noun(clitest.Service[notifications](f)), append([]string{"notification"}, args...)...)
}

func done(out string) clitest.Outcome { return clitest.Outcome{Out: out} }

func failed(status int, verb, why string) clitest.Outcome {
	return clitest.Outcome{Status: status, Err: "lysctl notification " + verb + ": " + why + "\n"}
}

func misused(verb, why string) clitest.Outcome {
	return failed(2, verb, why+"\nRun 'lysctl notification "+verb+" --help' for how to use it.")
}

const statusText = "Notifications\t2\nOn screen\t1\nDo not disturb\ton\nBecause\tuntil\nUntil\t2026-03-04 13:45\n"

func question(call string, q desktopnotify.Question) string { return fmt.Sprintf("%s %+v", call, q) }

func TestCommands(t *testing.T) {
	image, err := filepath.Abs("./shot.png")
	if err != nil {
		t.Fatal(err)
	}
	stamp := noon().Format(time.RFC3339)
	mail := `{"id":12,"arrived":"` + stamp + `","app":"Mail","summary":"Ada","body":"Lunch?","actions":[{"key":"default","label":"Open"},{"key":"archive","label":"Archive"}]}`
	yesNo := []desktopnotify.Action{{Key: "yes", Label: "Restart now"}, {Key: "Later", Label: "Later"}}
	for _, tc := range []struct {
		args  []string
		want  clitest.Outcome
		calls []string
	}{
		{[]string{"list"}, done("12\t2026-03-04 12:45\tMail\tAda\n7\t2026-03-04 11:45\tChat\tBo\n"), nil},
		{[]string{"list", "-n", "1"}, done("12\t2026-03-04 12:45\tMail\tAda\n"), nil},
		{[]string{"list", "-n", "1", "--json"}, done("[" + mail + "]\n"), nil},
		{[]string{"list", "--match", "ADA"}, done("12\t2026-03-04 12:45\tMail\tAda\n"), nil},
		{[]string{"list", "-n", "1", "-m", "chat"}, done("7\t2026-03-04 11:45\tChat\tBo\n"), nil},
		{[]string{"list", "--match", "nobody"}, clitest.Outcome{Err: "There are no notifications.\n"}, nil},
		{[]string{"list", "--limit", "0"}, clitest.Outcome{Err: "There are no notifications.\n"}, nil},
		{[]string{"show", "12"}, done("ID\t12\nArrived\t2026-03-04 12:45\nApp\tMail\nSummary\tAda\nBody\tLunch?\nActions\tdefault (Open), archive (Archive)\n"), nil},
		{[]string{"show", "12", "--json"}, done(mail + "\n"), nil},
		{[]string{"show", "8"}, failed(1, "show", "the fake service: there is no notification 8"), nil},
		{[]string{"status"}, done(statusText), nil},
		{[]string{"status", "--json"}, done(`{"count":2,"popups":1,"dnd":true,"until":"` + noon().Add(time.Hour).Format(time.RFC3339) + `","reason":"until"}` + "\n"), nil},

		{[]string{"invoke", "12", "archive"}, done(""), []string{"invoke 12 archive"}},
		{[]string{"dismiss", "12", "7"}, done(""), []string{"dismiss 12", "dismiss 7"}},
		{[]string{"clear", "--yes"}, done(""), []string{"clear"}},

		{[]string{"dnd"}, done("on\tuntil\t2026-03-04 13:45\n"), nil},
		{[]string{"dnd", "on"}, done("on\n"), []string{"dnd true"}},
		{[]string{"dnd", "off", "--json"}, done(`{"dnd":false,"until":null}` + "\n"), []string{"dnd false"}},
		{[]string{"dnd", "toggle"}, done("off\n"), []string{"toggle"}},
		{[]string{"dnd", "--until", "17:30"}, done("on\tuntil\t2026-03-04 17:30\n"), []string{"until 2026-03-04 17:30:00"}},
		{[]string{"dnd", "on", "-u", "45m"}, done("on\tuntil\t2026-03-04 13:30\n"), []string{"until 2026-03-04 13:30:00"}},
		{[]string{"dnd", "--until", "12:00"}, done("on\tuntil\t2026-03-05 12:00\n"), []string{"until 2026-03-05 12:00:00"}},

		{[]string{"create", "Backup done"}, done("30\n"), []string{question("offer", desktopnotify.Question{AppName: identity.Name, Summary: "Backup done"})}},
		{
			[]string{"create", "Full", "The disk", "--app", "df", "-i", symbolic.HardDrive, "-u", "critical", "-t", "90s", "--json"},
			done(`{"id":30}` + "\n"),
			[]string{question("offer", desktopnotify.Question{AppName: "df", Summary: "Full", Body: "The disk", Icon: symbolic.HardDrive, Urgency: fdnotify.UrgencyCritical, Timeout: 90 * time.Second})},
		},
		{
			[]string{"create", "Shot", "--icon", "./shot.png", "--urgency", "low"},
			done("30\n"),
			[]string{question("offer", desktopnotify.Question{AppName: identity.Name, Summary: "Shot", Icon: image, Urgency: fdnotify.UrgencyLow})},
		},
		{
			[]string{"ask", "Restart?", "--action", "yes=Restart now", "--action", "Later"},
			done("yes\n"),
			[]string{question("ask", desktopnotify.Question{AppName: identity.Name, Summary: "Restart?", Actions: yesNo, Timeout: -1})},
		},
		{
			[]string{"ask", "Restart?", "Now", "--action", "yes=Restart now", "--action", "Later", "-t", "1h", "--json"},
			done(`{"id":30,"action":"yes"}` + "\n"),
			[]string{question("ask", desktopnotify.Question{AppName: identity.Name, Summary: "Restart?", Body: "Now", Actions: yesNo, Timeout: time.Hour})},
		},
	} {
		t.Run(fmt.Sprint(tc.args), func(t *testing.T) {
			fake := newFakeNotifications()
			if got := fake.run(tc.args...); got != tc.want {
				t.Errorf("got %+v, want %+v", got, tc.want)
			}
			if !slices.Equal(fake.calls, tc.calls) {
				t.Errorf("called %q, want %q", fake.calls, tc.calls)
			}
		})
	}
}

func TestAMalformedArgumentReachesNoNotification(t *testing.T) {
	const notATime = `until "soon": want a time of day as HH:MM or a duration such as 30m or 1h`
	for _, tc := range []struct {
		args []string
		want clitest.Outcome
	}{
		{[]string{"dnd", "off", "--until", "1h"}, misused("dnd", "a time to end at turns do-not-disturb on, which goes with no other state than on")},
		{[]string{"dnd", "toggle", "--until", "1h"}, misused("dnd", "a time to end at turns do-not-disturb on, which goes with no other state than on")},
		{[]string{"dnd", "--until", "soon"}, misused("dnd", notATime)},
		{[]string{"create", "Hi", "--timeout", "0s"}, misused("create", "the timeout 0s is not longer than nothing")},
		{[]string{"ask", "Hi", "--action", "Yes", "--timeout", "-1s"}, misused("ask", "the timeout -1s is not longer than nothing")},
		{[]string{"ask", "Hi"}, misused("ask", "it needs an action, which is a button to press")},
	} {
		fake := newFakeNotifications()
		if got := fake.run(tc.args...); got != tc.want || len(fake.calls) != 0 {
			t.Errorf("%q: %+v and called %q, want %+v and no call", tc.args, got, fake.calls, tc.want)
		}
	}
	for _, args := range [][]string{
		{"show"},
		{"show", "-1"},
		{"show", "ada"},
		{"list", "--limit", "all"},
		{"invoke", "12"},
		{"dismiss"},
		{"dismiss", "12", "ada"},
		{"dnd", "maybe"},
		{"create"},
		{"create", "Hi", "--urgency", "high"},
		{"create", "Hi", "--timeout", "soon"},
		{"ask", "Hi", "--action", "=Yes"},
		{"ask", "Hi", "--action", "yes="},
	} {
		fake := newFakeNotifications()
		if got := fake.run(args...); got.Status != 2 || got.Out != "" || len(fake.calls) != 0 {
			t.Errorf("%q: %+v and called %q, want status 2 and no call", args, got, fake.calls)
		}
	}
}

func TestAScriptClearsOnlyWithAYes(t *testing.T) {
	fake := newFakeNotifications()
	if got := fake.run("clear"); got.Status != 2 || len(fake.calls) != 0 {
		t.Errorf("%+v and called %q, want status 2 and no call", got, fake.calls)
	}
}

func TestEveryCommandReportsAFailure(t *testing.T) {
	for _, args := range [][]string{
		{"list"},
		{"show", "12"},
		{"status"},
		{"create", "Hi"},
		{"ask", "Hi", "--action", "Yes"},
		{"invoke", "12", "default"},
		{"dismiss", "12"},
		{"clear", "--yes"},
		{"dnd"},
		{"dnd", "on"},
		{"dnd", "toggle"},
		{"dnd", "--until", "1h"},
		{"watch"},
		{"incoming"},
	} {
		fake := newFakeNotifications()
		fake.failure = errors.New("no notifications")
		if got, want := fake.run(args...), failed(1, args[0], "the fake service: no notifications"); got != want {
			t.Errorf("%q: got %+v, want %+v", args, got, want)
		}
	}
}

func TestDismissGoesOnAfterOneThatIsGone(t *testing.T) {
	fake := newFakeNotifications()
	fake.failure = errors.New("gone")
	if got, want := fake.run("dismiss", "12", "7"), failed(1, "dismiss", "the fake service: gone\ngone"); got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
	if want := []string{"dismiss 12", "dismiss 7"}; !slices.Equal(fake.calls, want) {
		t.Errorf("called %q, want %q", fake.calls, want)
	}
}

func TestAQuestionWithoutAnAnswerIsRefused(t *testing.T) {
	const nobody = "the fake service: nobody pressed a button of the notification"
	closed := newFakeNotifications()
	closed.answer = desktopnotify.Answer{ID: 30}
	if got, want := closed.run("ask", "Hi", "--action", "Yes"), failed(4, "ask", nobody); got != want {
		t.Errorf("closed: got %+v, want %+v", got, want)
	}
	late := newFakeNotifications()
	late.answer, late.overtime = desktopnotify.Answer{ID: 30}, true
	if got, want := late.run("ask", "Hi", "--action", "Yes", "--timeout", "1ns"), failed(4, "ask", nobody); got != want {
		t.Errorf("not answered in time: got %+v, want %+v", got, want)
	}
}

func TestAListAsksForNoMoreThanItShows(t *testing.T) {
	for limit, want := range map[string]int{"3": 3, "100000": notificationsipc.MaxPage} {
		fake := newFakeNotifications()
		if got := fake.run("list", "--limit", limit); got.Status != 0 || fake.asked != want {
			t.Errorf("--limit %s asked for pages of %d (%+v), want %d", limit, fake.asked, got, want)
		}
	}
}

func TestANotificationAndItsActionsAreCompleted(t *testing.T) {
	const ids = "12\tMail: Ada\n7\tChat: Bo\n:4\n"
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"show", ""}, ids},
		{[]string{"dismiss", "7", ""}, ids},
		{[]string{"invoke", ""}, ids},
		{[]string{"invoke", "12", ""}, "default\tOpen\narchive\tArchive\n:4\n"},
		{[]string{"invoke", "7", ""}, ":4\n"},
	} {
		got := clitest.Run(noun(clitest.Service[notifications](newFakeNotifications())), append([]string{"__complete", "notification"}, tc.args...)...)
		if got.Out != tc.want {
			t.Errorf("%q: got %q, want %q", tc.args, got.Out, tc.want)
		}
	}
}

func TestAWatchPrintsOnlyChanges(t *testing.T) {
	fake := newFakeNotifications()
	fake.follows = []notificationsipc.Status{fake.status, fake.status, {}}
	if got, want := fake.run("watch"), done(statusText+"Notifications\t0\nOn screen\t0\nDo not disturb\toff\nBecause\toff\nUntil\t\n"); got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestIncomingPrintsTheNotificationsAsTheyArrive(t *testing.T) {
	if got, want := newFakeNotifications().run("incoming"), done("7\tChat\tBo\n12\tMail\tAda\tLunch?\n"); got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestOnATerminal(t *testing.T) {
	for _, args := range [][]string{{"list"}, {"show", "12"}, {"status"}, {"dnd"}, {"incoming"}} {
		got := clitest.Terminal.Run(noun(clitest.Service[notifications](newFakeNotifications())), append([]string{"notification"}, args...)...)
		clitest.Golden(t, args[0]+".golden", got.Out)
	}
}

func TestANotificationComesFromWhoeverSendsIt(t *testing.T) {
	for _, tc := range []struct {
		ctx  context.Context
		app  string
		want string
	}{
		{t.Context(), "", identity.Name},
		{op.ForClient(t.Context(), "Codex"), "", "Codex"},
		{op.ForClient(t.Context(), "Codex"), "df", "df"},
	} {
		for _, send := range []struct{ verb, call string }{{"create", "offer"}, {"ask", "ask"}} {
			fake := newFakeNotifications()
			for _, operation := range noun(clitest.Service[notifications](fake)).Operations() {
				if operation.Verb != send.verb {
					continue
				}
				arguments := map[string]any{"summary": "Done"}
				want := desktopnotify.Question{AppName: tc.want, Summary: "Done"}
				if send.verb == "ask" {
					arguments["action"], want.Actions, want.Timeout = []string{"Yes"}, []desktopnotify.Action{{Key: "Yes", Label: "Yes"}}, -1
				}
				if tc.app != "" {
					arguments["app"] = tc.app
				}
				raw, err := json.Marshal(arguments)
				if err != nil {
					t.Fatal(err)
				}
				call := operation.Call()
				if err := call.Decode(raw); err != nil {
					t.Fatal(err)
				}
				if _, err := call.Run(tc.ctx); err != nil {
					t.Fatal(err)
				}
				if calls := []string{question(send.call, want)}; !slices.Equal(fake.calls, calls) {
					t.Errorf("%s of %q called %q, want %q", send.verb, tc.app, fake.calls, calls)
				}
			}
		}
	}
}
