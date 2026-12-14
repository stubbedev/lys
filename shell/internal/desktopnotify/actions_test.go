package desktopnotify

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/service/notifications/notifymodel"
	"github.com/stubbedev/lys/lib/dbustest"

	"github.com/stubbedev/lys/shell/internal/notifytest"
	"github.com/stubbedev/lys/shell/service/notifications"
)

var yesNoActions = []Action{{Key: "deny", Label: "Deny"}, {Key: "allow", Label: "Allow"}}

var yesNoQuestion = Question{AppName: "lys-shell", Summary: "s", Body: "b", Icon: "", Actions: yesNoActions, Timeout: time.Minute}

func TestAskReportsThePressedButton(t *testing.T) {
	bus, d := notifytest.StartDaemon(t,
		notifytest.Emit("ActionInvoked", uint32(3), "deny"), // another notification's click
		notifytest.Emit("ActionInvoked", notifytest.DaemonID, "allow"),
	)
	q := yesNoQuestion
	q.Icon = "ld-bluetooth-symbolic"
	key, ok, err := NewSender(bus.Conn(t)).Ask(context.Background(), q)
	if err != nil || !ok || key != "allow" {
		t.Fatalf("Ask = %q %v %v, want allow", key, ok, err)
	}
	got := d.Last(t)
	if !slices.Equal(got.Actions, []string{"deny", "Deny", "allow", "Allow"}) {
		t.Errorf("actions on the wire = %v", got.Actions)
	}
	if got.Hints["image-path"].Value() != "ld-bluetooth-symbolic" {
		t.Errorf("hints = %v, want the icon as image-path", got.Hints)
	}
	if got.Timeout != 60000 {
		t.Errorf("timeout = %d, want 60000", got.Timeout)
	}
}

// The token the daemon minted from the press, sent right before it,
// comes with the press; a press without one has none, and another
// notification's token is not this one's.
func TestAskActivatedReportsThePressesToken(t *testing.T) {
	for name, c := range map[string]struct {
		script []notifytest.Signal
		want   Press
	}{
		"minted": {[]notifytest.Signal{notifytest.Emit("ActivationToken", uint32(3), "tok-3"), notifytest.Emit("ActivationToken", notifytest.DaemonID, "tok-9"), notifytest.Emit("ActionInvoked", notifytest.DaemonID, "allow")}, Press{Key: "allow", Token: "tok-9"}},
		"none":   {[]notifytest.Signal{notifytest.Emit("ActivationToken", uint32(3), "tok-3"), notifytest.Emit("ActionInvoked", notifytest.DaemonID, "allow")}, Press{Key: "allow"}},
		"closed": {[]notifytest.Signal{notifytest.Emit("ActivationToken", notifytest.DaemonID, "tok-9"), notifytest.Emit("NotificationClosed", notifytest.DaemonID, uint32(1))}, Press{}},
	} {
		t.Run(name, func(t *testing.T) {
			bus := dbustest.Start(t)
			(&notifytest.Daemon{Script: c.script}).Serve(t, bus)
			p, ok, err := NewSender(bus.Conn(t)).AskActivated(context.Background(), yesNoQuestion)
			if err != nil || ok != (c.want.Key != "") || p != c.want {
				t.Fatalf("AskActivated = %+v %v %v, want %+v", p, ok, err, c.want)
			}
		})
	}
}

func TestAskLeavesAZeroTimeoutToTheDaemonAndANegativeOneUp(t *testing.T) {
	for _, c := range []struct {
		timeout time.Duration
		want    int32
	}{{0, -1}, {-time.Millisecond, 0}} {
		bus, d := notifytest.StartDaemon(t, notifytest.Emit("ActionInvoked", notifytest.DaemonID, "allow"))
		q := yesNoQuestion
		q.Timeout = c.timeout
		if _, ok, err := NewSender(bus.Conn(t)).Ask(context.Background(), q); err != nil || !ok {
			t.Fatalf("timeout %v: Ask = %v %v", c.timeout, ok, err)
		}
		got := d.Last(t).Timeout
		if got != c.want {
			t.Errorf("timeout %v reached the daemon as %d, want %d", c.timeout, got, c.want)
		}
	}
}

func TestAskClosedWithoutAnAnswer(t *testing.T) {
	bus, _ := notifytest.StartDaemon(t, notifytest.Emit("NotificationClosed", notifytest.DaemonID, uint32(1)))
	key, ok, err := NewSender(bus.Conn(t)).Ask(context.Background(), yesNoQuestion)
	if err != nil || ok || key != "" {
		t.Fatalf("Ask = %q %v %v, want no answer", key, ok, err)
	}
}

// Ask leaves a notification it stopped waiting on up; AskWhile
// withdraws it, but only one the user has not answered or closed.
func TestAskWhileWithdrawsTheQuestionWithItsContext(t *testing.T) {
	t.Run("Ask leaves it up", func(t *testing.T) {
		bus, d := notifytest.StartDaemon(t)
		ctx, cancel := context.WithCancel(t.Context())
		a, err := NewSender(bus.Conn(t)).ask(ctx, yesNoQuestion)
		if err != nil {
			t.Fatalf("ask: %v", err)
		}
		cancel()
		if _, ok, err := a.answer(ctx); ok || err != nil {
			t.Fatalf("Ask = %v %v, want no answer", ok, err)
		}
		if got := d.Closes(); len(got) != 0 {
			t.Errorf("Ask withdrew %v", got)
		}
	})
	t.Run("AskWhile withdraws it", func(t *testing.T) {
		bus, d := notifytest.StartDaemon(t)
		s := NewSender(bus.Conn(t))
		ctx, cancel := context.WithCancel(t.Context())
		a, err := s.ask(ctx, yesNoQuestion)
		if err != nil {
			t.Fatalf("ask: %v", err)
		}
		cancel()
		if _, ok, err := s.answerWhile(ctx, a); ok || err != nil {
			t.Fatalf("AskWhile = %v %v, want no answer", ok, err)
		}
		if got := d.Closes(); !slices.Equal(got, []uint32{notifytest.DaemonID}) {
			t.Errorf("AskWhile withdrew %v, want its notification 9", got)
		}
	})
	t.Run("AskWhile answered", func(t *testing.T) {
		bus, d := notifytest.StartDaemon(t, notifytest.Emit("ActionInvoked", notifytest.DaemonID, "allow"))
		key, ok, err := NewSender(bus.Conn(t)).AskWhile(context.Background(), yesNoQuestion)
		if err != nil || !ok || key != "allow" {
			t.Fatalf("AskWhile = %q %v %v, want allow", key, ok, err)
		}
		if got := d.Closes(); len(got) != 0 {
			t.Errorf("an answered AskWhile withdrew %v", got)
		}
	})
	t.Run("AskWhile closed by the user", func(t *testing.T) {
		bus, d := notifytest.StartDaemon(t, notifytest.Emit("NotificationClosed", notifytest.DaemonID, uint32(2)))
		if _, ok, err := NewSender(bus.Conn(t)).AskWhile(context.Background(), yesNoQuestion); ok || err != nil {
			t.Fatalf("AskWhile = %v %v, want no answer", ok, err)
		}
		if got := d.Closes(); len(got) != 0 {
			t.Errorf("a closed AskWhile withdrew %v", got)
		}
	})
}

func TestAskWithoutADaemonErrors(t *testing.T) {
	bus := dbustest.Start(t)
	if _, _, err := NewSender(bus.Conn(t)).Ask(context.Background(), yesNoQuestion); err == nil {
		t.Error("no daemon: want an error")
	}
}

// What the daemon said before it answered Notify is about a
// notification that had the id earlier, not the one just posted.
func TestAskIgnoresWhatTheDaemonSaidBeforeItAnswered(t *testing.T) {
	bus := dbustest.Start(t)
	(&notifytest.Daemon{
		Early:  []notifytest.Signal{notifytest.Emit("ActionInvoked", notifytest.DaemonID, "allow")},
		Script: []notifytest.Signal{notifytest.Emit("NotificationClosed", notifytest.DaemonID, uint32(1))},
	}).Serve(t, bus)
	key, ok, err := NewSender(bus.Conn(t)).Ask(context.Background(), yesNoQuestion)
	if err != nil || ok || key != "" {
		t.Fatalf("Ask = %q %v %v, want no answer: the press was on the notification that had the id before", key, ok, err)
	}
}

// Only the daemon answers: a press another peer announces is not one,
// and the ask leaves no match rule on the sender's connection.
func TestAskTakesItsAnswerFromTheDaemonOnly(t *testing.T) {
	bus := dbustest.Start(t)
	(&notifytest.Daemon{
		Impostor: bus.Conn(t),
		Forged:   []notifytest.Signal{notifytest.Emit("ActionInvoked", notifytest.DaemonID, "allow")},
		Script:   []notifytest.Signal{notifytest.Emit("NotificationClosed", notifytest.DaemonID, uint32(1))},
	}).Serve(t, bus)
	conn := bus.Conn(t)
	key, ok, err := NewSender(conn).Ask(context.Background(), yesNoQuestion)
	if err != nil || ok || key != "" {
		t.Fatalf("Ask = %q %v %v, want no answer: the press came from another peer", key, ok, err)
	}
	if rules := dbustest.MatchRules(t, conn); len(rules) != 0 {
		t.Fatalf("the ask left the match rules %q", rules)
	}
}

// A signal of the daemon's that does not read as the spec's ends the
// ask with an error instead of an answer nobody gave.
func TestAskReportsASignalItCannotRead(t *testing.T) {
	bus, _ := notifytest.StartDaemon(t, notifytest.Emit("ActionInvoked", "nine", "allow"))
	if key, ok, err := NewSender(bus.Conn(t)).Ask(context.Background(), yesNoQuestion); err == nil {
		t.Fatalf("Ask = %q %v, want an error for the malformed ActionInvoked", key, ok)
	}
}

// The shell asks its own notification server on the connection that
// owns the server's name: the press the server announces there is the
// answer.
func TestAskHearsTheShellsOwnServerOnItsOwnConnection(t *testing.T) {
	bus := dbustest.Start(t)
	conn := bus.Conn(t)
	svc := notifytest.NewService(t)
	server, err := notifications.Serve(conn, svc)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := server.Release(); err != nil {
			t.Errorf("release the notification server: %v", err)
		}
	})
	q, err := NewSender(conn).ask(t.Context(), yesNoQuestion)
	if err != nil {
		t.Fatalf("ask: %v", err)
	}
	popups := svc.Popups()
	if len(popups) != 1 {
		t.Fatalf("popups once Notify answered = %d, want the question", len(popups))
	}
	svc.InvokeAction(popups[0].ID, "allow", "")
	if key, ok, err := q.answer(t.Context()); err != nil || !ok || key != "allow" {
		t.Fatalf("Ask = %q %v %v, want allow", key, ok, err)
	}
}

func TestOfferPostsTheButtonsAndReferenceWithoutWaiting(t *testing.T) {
	bus, d := notifytest.StartDaemon(t)
	q := Question{AppName: "lys-shell", Summary: "s", Ref: "lys-mail:message:7", Actions: yesNoActions}
	id, err := NewSender(bus.Conn(t)).Offer(context.Background(), q)
	if err != nil || id != notifytest.DaemonID {
		t.Fatalf("offer: id %d, %v; want 9", id, err)
	}
	got := d.Last(t)
	if want := []string{"deny", "Deny", "allow", "Allow"}; !slices.Equal(got.Actions, want) {
		t.Errorf("the daemon got the actions %q, want %q", got.Actions, want)
	}
	if ref, ok := got.Hints[notifymodel.RefHint]; !ok || ref.Value() != "lys-mail:message:7" {
		t.Errorf("the daemon got the hints %v, want %s lys-mail:message:7", got.Hints, notifymodel.RefHint)
	}
}

func TestANoticeWithoutAReferenceCarriesNoReferenceHint(t *testing.T) {
	bus, d := notifytest.StartDaemon(t)
	if _, err := NewSender(bus.Conn(t)).Offer(context.Background(), Question{AppName: "lys-shell", Summary: "s", Actions: yesNoActions}); err != nil {
		t.Fatal(err)
	}
	hints := d.Last(t).Hints
	if _, ok := hints[notifymodel.RefHint]; ok {
		t.Errorf("the daemon got the hints %v, want no %s", hints, notifymodel.RefHint)
	}
}
