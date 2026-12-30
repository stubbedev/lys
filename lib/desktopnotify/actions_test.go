package desktopnotify

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/fdnotify"
	"github.com/stubbedev/lys/lib/fdnotify/fdnotifytest"
	"github.com/stubbedev/lys/lib/icons/stock"
)

var yesNoActions = []Action{{Key: "deny", Label: "Deny"}, {Key: "allow", Label: "Allow"}}

var yesNoQuestion = Question{AppName: "Messages", Summary: "s", Body: "b", Icon: "", Actions: yesNoActions, Timeout: time.Minute}

var unanswered = Answer{ID: fdnotifytest.DaemonID}

func requireUnanswered(t *testing.T, s *Sender, why string) {
	t.Helper()
	if got, err := s.Ask(context.Background(), yesNoQuestion); err != nil || got != unanswered {
		t.Fatalf("Ask = %+v %v, want no answer: %s", got, err, why)
	}
}

func TestAskReportsThePressedButton(t *testing.T) {
	bus, d := fdnotifytest.StartDaemon(t,
		fdnotifytest.Emit("ActionInvoked", uint32(3), "deny"), // another notification's click
		fdnotifytest.Emit("ActionInvoked", fdnotifytest.DaemonID, "allow"),
	)
	q := yesNoQuestion
	q.Icon = stock.HelpAbout
	got, err := NewSender(bus.Conn(t)).Ask(context.Background(), q)
	if want := (Answer{ID: fdnotifytest.DaemonID, Pressed: true, Key: "allow"}); err != nil || got != want {
		t.Fatalf("Ask = %+v %v, want %+v", got, err, want)
	}
	posted := d.Last(t)
	if !slices.Equal(posted.Actions, []string{"deny", "Deny", "allow", "Allow"}) {
		t.Errorf("actions on the wire = %v", posted.Actions)
	}
	if posted.Hints[fdnotify.ImagePathHint].Value() != stock.HelpAbout {
		t.Errorf("hints = %v, want the icon as %s", posted.Hints, fdnotify.ImagePathHint)
	}
	if posted.Timeout != 60000 {
		t.Errorf("timeout = %d, want 60000", posted.Timeout)
	}
}

// The token the daemon minted from the press, sent right before it,
// comes with the press; a press without one has none, and another
// notification's token is not this one's.
func TestAskReportsThePressesToken(t *testing.T) {
	press, mint := fdnotifytest.Emit("ActionInvoked", fdnotifytest.DaemonID, "allow"), fdnotifytest.Emit("ActivationToken", fdnotifytest.DaemonID, "tok-9")
	others, closed := fdnotifytest.Emit("ActivationToken", uint32(3), "tok-3"), fdnotifytest.Emit("NotificationClosed", fdnotifytest.DaemonID, uint32(1))
	for name, c := range map[string]struct {
		script []fdnotifytest.Signal
		want   Answer
	}{
		"minted": {[]fdnotifytest.Signal{others, mint, press}, Answer{ID: fdnotifytest.DaemonID, Pressed: true, Key: "allow", Token: "tok-9"}},
		"none":   {[]fdnotifytest.Signal{others, press}, Answer{ID: fdnotifytest.DaemonID, Pressed: true, Key: "allow"}},
		"closed": {[]fdnotifytest.Signal{mint, closed}, Answer{ID: fdnotifytest.DaemonID}},
	} {
		t.Run(name, func(t *testing.T) {
			bus, _ := fdnotifytest.StartDaemon(t, c.script...)
			if got, err := NewSender(bus.Conn(t)).Ask(context.Background(), yesNoQuestion); err != nil || got != c.want {
				t.Fatalf("Ask = %+v %v, want %+v", got, err, c.want)
			}
		})
	}
}

func TestAskLeavesAZeroTimeoutToTheDaemonAndANegativeOneUp(t *testing.T) {
	for _, c := range []struct {
		timeout time.Duration
		want    int32
	}{{0, -1}, {-time.Millisecond, 0}} {
		bus, d := fdnotifytest.StartDaemon(t, fdnotifytest.Emit("ActionInvoked", fdnotifytest.DaemonID, "allow"))
		q := yesNoQuestion
		q.Timeout = c.timeout
		if answer, err := NewSender(bus.Conn(t)).Ask(context.Background(), q); err != nil || !answer.Pressed {
			t.Fatalf("timeout %v: Ask = %+v %v", c.timeout, answer, err)
		}
		got := d.Last(t).Timeout
		if got != c.want {
			t.Errorf("timeout %v reached the daemon as %d, want %d", c.timeout, got, c.want)
		}
	}
}

func TestAskClosedWithoutAnAnswer(t *testing.T) {
	bus, _ := fdnotifytest.StartDaemon(t, fdnotifytest.Emit("NotificationClosed", fdnotifytest.DaemonID, uint32(1)))
	requireUnanswered(t, NewSender(bus.Conn(t)), "the notification closed")
}

// Ask leaves a notification it stopped waiting on up; AskWhile
// withdraws it, but only one the user has not answered or closed.
func TestAskWhileWithdrawsTheQuestionWithItsContext(t *testing.T) {
	t.Run("Ask leaves it up", func(t *testing.T) {
		bus, d := fdnotifytest.StartDaemon(t)
		ctx, cancel := context.WithCancel(t.Context())
		a, err := NewSender(bus.Conn(t)).ask(ctx, yesNoQuestion)
		if err != nil {
			t.Fatalf("ask: %v", err)
		}
		cancel()
		if got, err := a.answer(ctx); got != unanswered || err != nil {
			t.Fatalf("Ask = %+v %v, want no answer", got, err)
		}
		if got := d.Closes(); len(got) != 0 {
			t.Errorf("Ask withdrew %v", got)
		}
	})
	t.Run("AskWhile withdraws it", func(t *testing.T) {
		bus, d := fdnotifytest.StartDaemon(t)
		s := NewSender(bus.Conn(t))
		ctx, cancel := context.WithCancel(t.Context())
		a, err := s.ask(ctx, yesNoQuestion)
		if err != nil {
			t.Fatalf("ask: %v", err)
		}
		cancel()
		if got, err := s.answerWhile(ctx, a); got != unanswered || err != nil {
			t.Fatalf("AskWhile = %+v %v, want no answer", got, err)
		}
		if got := d.Closes(); !slices.Equal(got, []uint32{fdnotifytest.DaemonID}) {
			t.Errorf("AskWhile withdrew %v, want its notification 9", got)
		}
	})
	t.Run("AskWhile answered", func(t *testing.T) {
		bus, d := fdnotifytest.StartDaemon(t, fdnotifytest.Emit("ActionInvoked", fdnotifytest.DaemonID, "allow"))
		if got, err := NewSender(bus.Conn(t)).AskWhile(context.Background(), yesNoQuestion); err != nil || got.Key != "allow" {
			t.Fatalf("AskWhile = %+v %v, want allow", got, err)
		}
		if got := d.Closes(); len(got) != 0 {
			t.Errorf("an answered AskWhile withdrew %v", got)
		}
	})
	t.Run("AskWhile closed by the user", func(t *testing.T) {
		bus, d := fdnotifytest.StartDaemon(t, fdnotifytest.Emit("NotificationClosed", fdnotifytest.DaemonID, uint32(2)))
		if got, err := NewSender(bus.Conn(t)).AskWhile(context.Background(), yesNoQuestion); got != unanswered || err != nil {
			t.Fatalf("AskWhile = %+v %v, want no answer", got, err)
		}
		if got := d.Closes(); len(got) != 0 {
			t.Errorf("a closed AskWhile withdrew %v", got)
		}
	})
}

func TestAskWithoutADaemonErrors(t *testing.T) {
	bus := dbustest.Start(t)
	if _, err := NewSender(bus.Conn(t)).Ask(context.Background(), yesNoQuestion); err == nil {
		t.Error("no daemon: want an error")
	}
}

// What the daemon said before it answered Notify is about a
// notification that had the id earlier, not the one just posted.
func TestAskIgnoresWhatTheDaemonSaidBeforeItAnswered(t *testing.T) {
	bus := dbustest.Start(t)
	(&fdnotifytest.Daemon{
		Early:  []fdnotifytest.Signal{fdnotifytest.Emit("ActionInvoked", fdnotifytest.DaemonID, "allow")},
		Script: []fdnotifytest.Signal{fdnotifytest.Emit("NotificationClosed", fdnotifytest.DaemonID, uint32(1))},
	}).Serve(t, bus)
	requireUnanswered(t, NewSender(bus.Conn(t)), "the press was on the notification that had the id before")
}

// Only the daemon answers: a press another peer announces is not one,
// and the ask leaves no match rule on the sender's connection.
func TestAskTakesItsAnswerFromTheDaemonOnly(t *testing.T) {
	bus := dbustest.Start(t)
	(&fdnotifytest.Daemon{
		Impostor: bus.Conn(t),
		Forged:   []fdnotifytest.Signal{fdnotifytest.Emit("ActionInvoked", fdnotifytest.DaemonID, "allow")},
		Script:   []fdnotifytest.Signal{fdnotifytest.Emit("NotificationClosed", fdnotifytest.DaemonID, uint32(1))},
	}).Serve(t, bus)
	conn := bus.Conn(t)
	requireUnanswered(t, NewSender(conn), "the press came from another peer")
	if rules := dbustest.MatchRules(t, conn); len(rules) != 0 {
		t.Fatalf("the ask left the match rules %q", rules)
	}
}

// A signal of the daemon's that does not read as the spec's ends the
// ask with an error instead of an answer nobody gave.
func TestAskReportsASignalItCannotRead(t *testing.T) {
	bus, _ := fdnotifytest.StartDaemon(t, fdnotifytest.Emit("ActionInvoked", "nine", "allow"))
	if got, err := NewSender(bus.Conn(t)).Ask(context.Background(), yesNoQuestion); err == nil {
		t.Fatalf("Ask = %+v, want an error for the malformed ActionInvoked", got)
	}
}

// A daemon that leaves takes the question with it: the ask ends instead
// of waiting for a press that cannot come.
func TestAskEndsWhenTheDaemonLeaves(t *testing.T) {
	bus := dbustest.Start(t)
	daemon := bus.Conn(t)
	(&fdnotifytest.Daemon{}).ServeOn(t, daemon)
	a, err := NewSender(bus.Conn(t)).ask(t.Context(), yesNoQuestion)
	if err != nil {
		t.Fatalf("ask: %v", err)
	}
	if _, err := daemon.ReleaseName(fdnotify.Interface); err != nil {
		t.Fatal(err)
	}
	if got, err := a.answer(t.Context()); got != unanswered || !errors.Is(err, dbusx.ErrNotRunning) {
		t.Fatalf("Ask = %+v %v, want %v", got, err, dbusx.ErrNotRunning)
	}
}

// lys-shell asks its own notification server on the connection that owns
// the server's name: the press announced there is the answer.
func TestAskHearsADaemonOnItsOwnConnection(t *testing.T) {
	conn := dbustest.Start(t).Conn(t)
	(&fdnotifytest.Daemon{Script: []fdnotifytest.Signal{fdnotifytest.Emit("ActionInvoked", fdnotifytest.DaemonID, "allow")}}).ServeOn(t, conn)
	if got, err := NewSender(conn).Ask(t.Context(), yesNoQuestion); err != nil || got.Key != "allow" {
		t.Fatalf("Ask = %+v %v, want allow", got, err)
	}
}

func TestTheLooksOfButtonsReachTheDaemonAsTheyAre(t *testing.T) {
	bus, d := fdnotifytest.StartDaemon(t)
	looks := map[string]fdnotify.ActionLook{"later": {Icon: "clock-symbolic", Choices: []fdnotify.Action{{Key: "later-5", Label: "In 5 minutes"}}}}
	for name, q := range map[string]Question{
		"with":    {AppName: "Calendar", Summary: "s", Actions: []Action{{Key: "later", Label: "Later"}}, Looks: looks},
		"without": {AppName: "Calendar", Summary: "s", Actions: yesNoActions},
	} {
		if _, err := NewSender(bus.Conn(t)).Offer(context.Background(), q); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		got, present, err := dbusx.Entry[map[string]fdnotify.ActionLook](d.Last(t).Hints, fdnotify.ActionLooksHint)
		if err != nil || present != (q.Looks != nil) || !reflect.DeepEqual(got, q.Looks) {
			t.Errorf("%s: the daemon got the looks %+v, %t, %v", name, got, present, err)
		}
	}
}

func TestOfferPostsTheButtonsAndReferenceWithoutWaiting(t *testing.T) {
	bus, d := fdnotifytest.StartDaemon(t)
	q := Question{AppName: "Messages", Summary: "s", Ref: "lys-mail:message:7", Actions: yesNoActions}
	id, err := NewSender(bus.Conn(t)).Offer(context.Background(), q)
	if err != nil || id != fdnotifytest.DaemonID {
		t.Fatalf("offer: id %d, %v; want 9", id, err)
	}
	got := d.Last(t)
	if want := []string{"deny", "Deny", "allow", "Allow"}; !slices.Equal(got.Actions, want) {
		t.Errorf("the daemon got the actions %q, want %q", got.Actions, want)
	}
	if ref, ok := got.Hints[fdnotify.RefHint]; !ok || ref.Value() != "lys-mail:message:7" {
		t.Errorf("the daemon got the hints %v, want %s lys-mail:message:7", got.Hints, fdnotify.RefHint)
	}
}
