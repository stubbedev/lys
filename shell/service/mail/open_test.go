package mail

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/service/notifications/notifymodel"
	"github.com/stubbedev/lys/lib/logtest"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/mail/mailapi"
)

func arrive(b *fakeBackend) {
	b.send(Arrived{Account: "work", Folder: mailapi.Inbox, Messages: []mailapi.Summary{
		message(3, 100, "Alice", "Lunch"),
		{ID: 4, Thread: 40, Date: 200, FromAddr: "bob@example.org", Subject: "Build"},
	}})
}

func (f *fakeBackend) acts() (opened []string, marked, archived [][]int64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.opened), slices.Clone(f.marked), slices.Clone(f.archived)
}

func TestClickingANewMailNotificationOpensItsMessageWithTheToken(t *testing.T) {
	b := twoAccounts()
	notifier := &fakeNotifier{presses: map[string]press{"Alice": {"default", "tok-1"}}}
	startService(t, notifyConfig(), b, notifier)
	arrive(b)
	waittest.Until(t, func() bool { opened, _, _ := b.acts(); return len(opened) > 0 }, "the open")
	waittest.Until(t, func() bool { return len(notifier.all()) == 2 }, "both notifications answered")
	opened, marked, archived := b.acts()
	if !slices.Equal(opened, []string{"3 tok-1"}) {
		t.Errorf("opened %v, want message 3 alone, raised with the press's token", opened)
	}
	if len(marked) != 0 || len(archived) != 0 {
		t.Errorf("a click marked %v read and archived %v", marked, archived)
	}
}

func TestANotificationClosedUntouchedDoesNothing(t *testing.T) {
	b := twoAccounts()
	notifier := &fakeNotifier{}
	svc, _ := startService(t, notifyConfig(), b, notifier)
	arrive(b)
	waittest.Until(t, func() bool { return len(notifier.all()) == 2 }, "both notifications answered")
	b.send(CountsChanged{Account: "work", Folder: mailapi.Inbox, Unread: 4})
	waittest.Until(t, func() bool { return counted(svc)["work"] == 4 }, "the marker count")
	if opened, marked, archived := b.acts(); len(opened)+len(marked)+len(archived) != 0 {
		t.Errorf("closed notifications opened %v, marked %v, archived %v", opened, marked, archived)
	}
}

func TestNotificationActionsMarkReadAndArchiveThroughLysMail(t *testing.T) {
	b := twoAccounts()
	notifier := &fakeNotifier{presses: map[string]press{
		"Alice":           {"mark-read", ""},
		"bob@example.org": {"archive", "unused"},
	}}
	startService(t, notifyConfig(), b, notifier)
	arrive(b)
	waittest.Until(t, func() bool { _, m, a := b.acts(); return len(m) == 1 && len(a) == 1 }, "both actions")
	opened, marked, archived := b.acts()
	if !slices.Equal(marked[0], []int64{3}) || !slices.Equal(archived[0], []int64{4}) || len(opened) != 0 {
		t.Errorf("marked %v, archived %v, opened %v; want message 3 read and message 4 archived", marked, archived, opened)
	}
}

func TestANotificationThatCannotOpenIsLogged(t *testing.T) {
	cases := map[string]error{
		"the message is gone":         fmt.Errorf("%w: dev.stubbe.lys.Mail1.Error.NoSuchMessage", ErrMessageGone),
		"the client is not installed": fmt.Errorf("%w: org.freedesktop.DBus.Error.ServiceUnknown", ErrNoClient),
	}
	for name, refusal := range cases {
		t.Run(name, func(t *testing.T) {
			logged := logtest.Capture(t)
			b := twoAccounts()
			b.openErr = refusal
			notifier := &fakeNotifier{presses: map[string]press{"Alice": {"default", ""}}}
			startService(t, notifyConfig(), b, notifier)
			arrive(b)
			want := "mail: the notification lys-mail:message:3: open message 3: " + refusal.Error()
			waittest.Until(t, func() bool { return strings.Contains(logged.String(), want) }, "the logged failure")
		})
	}
}

func TestOpenNamesTheMessageAndKeepsWhyItFailed(t *testing.T) {
	b := twoAccounts()
	svc := New(notifyConfig(), b, nil, nil)
	ctx := context.Background()
	if err := svc.Open(ctx, 7, "tok"); err != nil {
		t.Fatal(err)
	}
	b.openErr = fmt.Errorf("%w: no message 8", ErrMessageGone)
	if err := svc.Open(ctx, 8, ""); !errors.Is(err, ErrMessageGone) || !strings.Contains(err.Error(), "open message 8") {
		t.Errorf("open a gone message = %v, want ErrMessageGone naming it", err)
	}
	if opened, _, _ := b.acts(); !slices.Equal(opened, []string{"7 tok", "8 "}) {
		t.Errorf("opened %v", opened)
	}
}

func TestQuickLookOnANotificationShowsItsBurstInTheNotificationsOrder(t *testing.T) {
	b := twoAccounts()
	notifier := &fakeNotifier{presses: map[string]press{"bob@example.org": {notifymodel.LookActionID, ""}}}
	looked := make(chan string, 1)
	svc := New(notifyConfig(), b, notifier, nil)
	notifier.answerTo(svc)
	svc.LookWith(func(burst []mailapi.Summary, at int) {
		ids := make([]int64, len(burst))
		for i, m := range burst {
			ids[i] = m.ID
		}
		looked <- fmt.Sprintf("%v at %d", ids, at)
	})
	run(t, svc)
	arrive(b)
	if got := waittest.For(t, looked, "the Quick Look"); got != "[4 3] at 0" {
		t.Fatalf("looked %s, want the burst newest first at message 4", got)
	}
	for _, n := range notifier.all() {
		if !n.Lookable {
			t.Fatalf("notification %q offers no Quick Look", n.Summary)
		}
	}
	opened, marked, archived := b.acts()
	if len(opened)+len(marked)+len(archived) != 0 {
		t.Fatalf("a Quick Look opened %v, marked %v, archived %v", opened, marked, archived)
	}
}

func TestWithoutQuickLookANotificationOffersNone(t *testing.T) {
	b := twoAccounts()
	notifier := &fakeNotifier{}
	startService(t, notifyConfig(), b, notifier)
	arrive(b)
	waittest.Until(t, func() bool { return len(notifier.all()) == 2 }, "both notifications")
	for _, n := range notifier.all() {
		if n.Lookable {
			t.Fatalf("notification %q offers Quick Look with none to show it", n.Summary)
		}
	}
}

// lookedAt is svc's Quick Look, reporting the messages and the one at.
func lookedAt(svc *Service) <-chan string {
	looked := make(chan string, 1)
	svc.LookWith(func(burst []mailapi.Summary, at int) {
		ids := make([]string, len(burst))
		for i, m := range burst {
			ids[i] = fmt.Sprintf("%d %s", m.ID, m.Subject)
		}
		looked <- fmt.Sprintf("%v at %d", ids, at)
	})
	return looked
}

func TestAPressOnANotificationFromBeforeARestartIsAnswered(t *testing.T) {
	b := twoAccounts()
	b.envelopes = map[int64]mailapi.Envelope{7: {ID: 7, Subject: "Lunch", From: mailapi.Address{Name: "Alice"}}}
	svc := New(notifyConfig(), b, nil, nil)
	looked := lookedAt(svc)
	svc.Pressed(refOf(7), notifymodel.LookActionID, "")
	if got := waittest.For(t, looked, "the Quick Look"); got != "[7 Lunch] at 0" {
		t.Errorf("looked %s, want message 7 alone, as lys-mail tells of it", got)
	}
	svc.Pressed(refOf(7), notifymodel.DefaultActionID, "tok")
	svc.Pressed(refOf(8), "archive", "")
	waittest.Until(t, func() bool { o, _, a := b.acts(); return len(o) == 1 && len(a) == 1 }, "the open and the archive")
	if opened, _, archived := b.acts(); !slices.Equal(opened, []string{"7 tok"}) || !slices.Equal(archived[0], []int64{8}) {
		t.Errorf("opened %v, archived %v; want message 7 opened and message 8 archived", opened, archived)
	}
}

func TestQuickLookOnANotificationOfAForgottenBurstShowsItsMessageAlone(t *testing.T) {
	b := twoAccounts()
	b.envelopes = map[int64]mailapi.Envelope{1: {ID: 1, Subject: "first"}}
	notifier := &fakeNotifier{}
	svc, _ := startService(t, notifyConfig(), b, notifier)
	looked := lookedAt(svc)
	for i := range int64(burstMemory + 1) {
		b.send(Arrived{Account: "work", Folder: mailapi.Inbox, Messages: []mailapi.Summary{message(2*i+1, 1, "s", "first"), message(2*i+2, 2, "s", "second")}})
	}
	waittest.Until(t, func() bool { return len(notifier.all()) == 2*(burstMemory+1) }, "every burst's notifications")
	svc.Pressed(refOf(1), notifymodel.LookActionID, "")
	if got := waittest.For(t, looked, "the forgotten burst's Quick Look"); got != "[1 first] at 0" {
		t.Errorf("looked %s, want message 1 alone", got)
	}
	last := int64(2*burstMemory + 1)
	svc.Pressed(refOf(last), notifymodel.LookActionID, "")
	if got, want := waittest.For(t, looked, "the remembered burst's Quick Look"), fmt.Sprintf("[%d second %d first] at 1", last+1, last); got != want {
		t.Errorf("looked %s, want %s", got, want)
	}
}

func TestAPressNoMailNotificationOffersIsLoggedAndDoesNothing(t *testing.T) {
	cases := map[string]struct{ ref, key, want string }{
		"another sender's reference": {"lys-files:copy:3", "default", `"lys-files:copy:3" names no mail message`},
		"an action not offered":      {refOf(3), "delete", `no mail notification offers the action: "delete"`},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			logged := logtest.Capture(t)
			b := twoAccounts()
			svc := New(notifyConfig(), b, nil, nil)
			svc.Pressed(c.ref, c.key, "")
			waittest.Until(t, func() bool { return strings.Contains(logged.String(), c.want) }, "the logged refusal")
			if opened, marked, archived := b.acts(); len(opened)+len(marked)+len(archived) != 0 {
				t.Errorf("opened %v, marked %v, archived %v", opened, marked, archived)
			}
		})
	}
}
