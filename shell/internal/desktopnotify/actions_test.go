package desktopnotify

import (
	"context"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/service/notifications/notifymodel"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/fdnotify"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"

	"github.com/stubbedev/lys/shell/internal/notifytest"
	"github.com/stubbedev/lys/shell/service/notifications"
)

// askDaemon answers Notify with id 9 and then plays its script of
// signals, as a user clicking (or ignoring) the buttons would.
type askDaemon struct {
	conn   *dbus.Conn
	script [][]any // each: signal member, then its body
	// early is played before Notify is answered: what the daemon said
	// of a notification that had the id before this one.
	early [][]any
	// forged is played by impostor, another peer, ahead of the script.
	forged   [][]any
	impostor *dbus.Conn

	mu      sync.Mutex
	actions []string
	hints   map[string]dbus.Variant
	timeout int32
	closed  []uint32
}

func (d *askDaemon) CloseNotification(id uint32) *dbus.Error {
	d.mu.Lock()
	d.closed = append(d.closed, id)
	d.mu.Unlock()
	return nil
}

func (d *askDaemon) closes() []uint32 {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.Clone(d.closed)
}

func (d *askDaemon) Notify(_ string, _ uint32, _, _, _ string, actions []string, hints map[string]dbus.Variant, timeout int32) (uint32, *dbus.Error) {
	d.mu.Lock()
	d.actions, d.hints, d.timeout = actions, hints, timeout
	d.mu.Unlock()
	for _, sig := range d.early {
		_ = d.conn.Emit(fdnotify.Path, fdnotify.Interface+"."+sig[0].(string), sig[1:]...)
	}
	go func() {
		time.Sleep(20 * time.Millisecond)
		for _, sig := range d.forged {
			_ = d.impostor.Emit(fdnotify.Path, fdnotify.Interface+"."+sig[0].(string), sig[1:]...)
		}
		if d.impostor != nil {
			_ = d.impostor.BusObject().Call("org.freedesktop.DBus.GetId", 0).Err
		}
		for _, sig := range d.script {
			_ = d.conn.Emit(fdnotify.Path, fdnotify.Interface+"."+sig[0].(string), sig[1:]...)
		}
	}()
	return 9, nil
}

func startAskDaemon(t *testing.T, script ...[]any) (*dbustest.Bus, *askDaemon) {
	t.Helper()
	bus := dbustest.Start(t)
	d := &askDaemon{script: script}
	serveAskDaemon(t, bus, d)
	return bus, d
}

// serveAskDaemon puts d, set up as the test wants it, on bus as the
// notification daemon.
func serveAskDaemon(t *testing.T, bus *dbustest.Bus, d *askDaemon) {
	t.Helper()
	conn := bus.Conn(t)
	d.conn = conn
	if err := conn.Export(d, fdnotify.Path, fdnotify.Interface); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.RequestName(fdnotify.Interface, dbus.NameFlagDoNotQueue); err != nil {
		t.Fatal(err)
	}
}

var yesNoActions = []Action{{Key: "deny", Label: "Deny"}, {Key: "allow", Label: "Allow"}}

func TestAskReportsThePressedButton(t *testing.T) {
	bus, d := startAskDaemon(t,
		[]any{"ActionInvoked", uint32(3), "deny"}, // another notification's click
		[]any{"ActionInvoked", uint32(9), "allow"},
	)
	key, ok, err := NewSender(bus.Conn(t)).Ask(context.Background(), Question{AppName: "lys-shell", Summary: "s", Body: "b", Icon: "ld-bluetooth-symbolic", Actions: yesNoActions, Timeout: time.Minute})
	if err != nil || !ok || key != "allow" {
		t.Fatalf("Ask = %q %v %v, want allow", key, ok, err)
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if !slices.Equal(d.actions, []string{"deny", "Deny", "allow", "Allow"}) {
		t.Errorf("actions on the wire = %v", d.actions)
	}
	if d.hints["image-path"].Value() != "ld-bluetooth-symbolic" {
		t.Errorf("hints = %v, want the icon as image-path", d.hints)
	}
	if d.timeout != 60000 {
		t.Errorf("timeout = %d, want 60000", d.timeout)
	}
}

// The token the daemon minted from the press, sent right before it,
// comes with the press; a press without one has none, and another
// notification's token is not this one's.
func TestAskActivatedReportsThePressesToken(t *testing.T) {
	for name, c := range map[string]struct {
		script [][]any
		want   Press
	}{
		"minted": {[][]any{{"ActivationToken", uint32(3), "tok-3"}, {"ActivationToken", uint32(9), "tok-9"}, {"ActionInvoked", uint32(9), "allow"}}, Press{Key: "allow", Token: "tok-9"}},
		"none":   {[][]any{{"ActivationToken", uint32(3), "tok-3"}, {"ActionInvoked", uint32(9), "allow"}}, Press{Key: "allow"}},
		"closed": {[][]any{{"ActivationToken", uint32(9), "tok-9"}, {"NotificationClosed", uint32(9), uint32(1)}}, Press{}},
	} {
		t.Run(name, func(t *testing.T) {
			bus := dbustest.Start(t)
			serveAskDaemon(t, bus, &askDaemon{script: c.script})
			p, ok, err := NewSender(bus.Conn(t)).AskActivated(context.Background(), Question{AppName: "lys-shell", Summary: "s", Body: "b", Icon: "", Actions: yesNoActions, Timeout: time.Minute})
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
		bus, d := startAskDaemon(t, []any{"ActionInvoked", uint32(9), "allow"})
		if _, ok, err := NewSender(bus.Conn(t)).Ask(context.Background(), Question{AppName: "lys-shell", Summary: "s", Body: "b", Icon: "", Actions: yesNoActions, Timeout: c.timeout}); err != nil || !ok {
			t.Fatalf("timeout %v: Ask = %v %v", c.timeout, ok, err)
		}
		d.mu.Lock()
		got := d.timeout
		d.mu.Unlock()
		if got != c.want {
			t.Errorf("timeout %v reached the daemon as %d, want %d", c.timeout, got, c.want)
		}
	}
}

func TestAskClosedWithoutAnAnswer(t *testing.T) {
	bus, _ := startAskDaemon(t, []any{"NotificationClosed", uint32(9), uint32(1)})
	key, ok, err := NewSender(bus.Conn(t)).Ask(context.Background(), Question{AppName: "lys-shell", Summary: "s", Body: "b", Icon: "", Actions: yesNoActions, Timeout: time.Minute})
	if err != nil || ok || key != "" {
		t.Fatalf("Ask = %q %v %v, want no answer", key, ok, err)
	}
}

func TestAskGivesUpWithTheContext(t *testing.T) {
	bus, _ := startAskDaemon(t)
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if _, ok, err := NewSender(bus.Conn(t)).Ask(ctx, Question{AppName: "lys-shell", Summary: "s", Body: "b", Icon: "", Actions: yesNoActions, Timeout: time.Minute}); ok || err != nil {
		t.Fatalf("Ask = %v %v, want no answer on timeout", ok, err)
	}
}

// Ask leaves a notification it stopped waiting on up; AskWhile
// withdraws it, but only one the user has not answered or closed.
func TestAskWhileWithdrawsTheQuestionWithItsContext(t *testing.T) {
	t.Run("Ask leaves it up", func(t *testing.T) {
		bus, d := startAskDaemon(t)
		ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
		defer cancel()
		if _, ok, err := NewSender(bus.Conn(t)).Ask(ctx, Question{AppName: "lys-shell", Summary: "s", Body: "b", Icon: "", Actions: yesNoActions, Timeout: time.Minute}); ok || err != nil {
			t.Fatalf("Ask = %v %v, want no answer", ok, err)
		}
		if got := d.closes(); len(got) != 0 {
			t.Errorf("Ask withdrew %v", got)
		}
	})
	t.Run("AskWhile withdraws it", func(t *testing.T) {
		bus, d := startAskDaemon(t)
		ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
		defer cancel()
		if _, ok, err := NewSender(bus.Conn(t)).AskWhile(ctx, Question{AppName: "lys-shell", Summary: "s", Body: "b", Icon: "", Actions: yesNoActions, Timeout: time.Minute}); ok || err != nil {
			t.Fatalf("AskWhile = %v %v, want no answer", ok, err)
		}
		if got := d.closes(); !slices.Equal(got, []uint32{9}) {
			t.Errorf("AskWhile withdrew %v, want its notification 9", got)
		}
	})
	t.Run("AskWhile answered", func(t *testing.T) {
		bus, d := startAskDaemon(t, []any{"ActionInvoked", uint32(9), "allow"})
		key, ok, err := NewSender(bus.Conn(t)).AskWhile(context.Background(), Question{AppName: "lys-shell", Summary: "s", Body: "b", Icon: "", Actions: yesNoActions, Timeout: time.Minute})
		if err != nil || !ok || key != "allow" {
			t.Fatalf("AskWhile = %q %v %v, want allow", key, ok, err)
		}
		if got := d.closes(); len(got) != 0 {
			t.Errorf("an answered AskWhile withdrew %v", got)
		}
	})
	t.Run("AskWhile closed by the user", func(t *testing.T) {
		bus, d := startAskDaemon(t, []any{"NotificationClosed", uint32(9), uint32(2)})
		if _, ok, err := NewSender(bus.Conn(t)).AskWhile(context.Background(), Question{AppName: "lys-shell", Summary: "s", Body: "b", Icon: "", Actions: yesNoActions, Timeout: time.Minute}); ok || err != nil {
			t.Fatalf("AskWhile = %v %v, want no answer", ok, err)
		}
		if got := d.closes(); len(got) != 0 {
			t.Errorf("a closed AskWhile withdrew %v", got)
		}
	})
}

func TestAskWithoutADaemonErrors(t *testing.T) {
	bus := dbustest.Start(t)
	if _, _, err := NewSender(bus.Conn(t)).Ask(context.Background(), Question{AppName: "lys-shell", Summary: "s", Body: "b", Icon: "", Actions: yesNoActions, Timeout: time.Minute}); err == nil {
		t.Error("no daemon: want an error")
	}
}

// What the daemon said before it answered Notify is about a
// notification that had the id earlier, not the one just posted.
func TestAskIgnoresWhatTheDaemonSaidBeforeItAnswered(t *testing.T) {
	bus := dbustest.Start(t)
	serveAskDaemon(t, bus, &askDaemon{
		early:  [][]any{{"ActionInvoked", uint32(9), "allow"}},
		script: [][]any{{"NotificationClosed", uint32(9), uint32(1)}},
	})
	key, ok, err := NewSender(bus.Conn(t)).Ask(context.Background(), Question{AppName: "lys-shell", Summary: "s", Body: "b", Icon: "", Actions: yesNoActions, Timeout: time.Minute})
	if err != nil || ok || key != "" {
		t.Fatalf("Ask = %q %v %v, want no answer: the press was on the notification that had the id before", key, ok, err)
	}
}

// Only the daemon answers: a press another peer announces is not one,
// and the ask leaves no match rule on the sender's connection.
func TestAskTakesItsAnswerFromTheDaemonOnly(t *testing.T) {
	bus := dbustest.Start(t)
	serveAskDaemon(t, bus, &askDaemon{
		impostor: bus.Conn(t),
		forged:   [][]any{{"ActionInvoked", uint32(9), "allow"}},
		script:   [][]any{{"NotificationClosed", uint32(9), uint32(1)}},
	})
	conn := bus.Conn(t)
	key, ok, err := NewSender(conn).Ask(context.Background(), Question{AppName: "lys-shell", Summary: "s", Body: "b", Icon: "", Actions: yesNoActions, Timeout: time.Minute})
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
	bus, _ := startAskDaemon(t, []any{"ActionInvoked", "nine", "allow"})
	if key, ok, err := NewSender(bus.Conn(t)).Ask(context.Background(), Question{AppName: "lys-shell", Summary: "s", Body: "b", Icon: "", Actions: yesNoActions, Timeout: time.Minute}); err == nil {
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
	q, err := NewSender(conn).ask(t.Context(), Question{AppName: "lys-shell", Summary: "s", Body: "b", Actions: yesNoActions, Timeout: time.Minute})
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
	bus, d := startAskDaemon(t)
	q := Question{AppName: "lys-shell", Summary: "s", Ref: "lys-mail:message:7", Actions: yesNoActions}
	id, err := NewSender(bus.Conn(t)).Offer(context.Background(), q)
	if err != nil || id != 9 {
		t.Fatalf("offer: id %d, %v; want 9", id, err)
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if want := []string{"deny", "Deny", "allow", "Allow"}; !slices.Equal(d.actions, want) {
		t.Errorf("the daemon got the actions %q, want %q", d.actions, want)
	}
	if got, ok := d.hints[notifymodel.RefHint]; !ok || got.Value() != "lys-mail:message:7" {
		t.Errorf("the daemon got the hints %v, want %s lys-mail:message:7", d.hints, notifymodel.RefHint)
	}
}

func TestANoticeWithoutAReferenceCarriesNoReferenceHint(t *testing.T) {
	bus, d := startAskDaemon(t)
	if _, err := NewSender(bus.Conn(t)).Offer(context.Background(), Question{AppName: "lys-shell", Summary: "s", Actions: yesNoActions}); err != nil {
		t.Fatal(err)
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if _, ok := d.hints[notifymodel.RefHint]; ok {
		t.Errorf("the daemon got the hints %v, want no %s", d.hints, notifymodel.RefHint)
	}
}
