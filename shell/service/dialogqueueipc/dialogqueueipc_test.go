package dialogqueueipc_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/portaldialogs"
	"github.com/stubbedev/lys/lib/shellbus/shellbustest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/shell/service/dialogqueueipc"
)

// host answers every question with its decision.
type host struct {
	asked    dbustest.Var[dialogqueueipc.Request]
	asker    dbustest.Var[string]
	decision dbustest.Var[dialogqueueipc.Decision]
}

func (h *host) Decide(_ context.Context, c portaldialogs.Caller, r dialogqueueipc.Request) dialogqueueipc.Decision {
	h.asked.Store(r)
	h.asker.Store(c.AppID)
	return h.decision.Load()
}

const asker = "claude-code"

var question = dialogqueueipc.Request{
	Title: "Allow mail.send?", Body: "To: a@b\nSubject: Hi\n\nHello", GrantLabel: "Allow", DenyLabel: "Deny",
	Tool: "mail.send", ChatID: "chat-1", AllowChatLabel: "Always for this chat",
}

func TestEveryAnswerReachesTheCaller(t *testing.T) {
	bus := dbustest.Start(t)
	h := &host{}
	shellbustest.Serve(t, bus.Conn(t), dialogqueueipc.NewDaemon(h).Export)
	client := dialogqueueipc.NewClient(bus.Conn(t))
	for _, want := range []dialogqueueipc.Decision{dialogqueueipc.AllowOnce, dialogqueueipc.AllowChat, dialogqueueipc.Deny} {
		h.decision.Store(want)
		if got, err := client.Decide(t.Context(), asker, question); err != nil || got != want {
			t.Errorf("Decide = %q, %v, want %q", got, err, want)
		}
		if asked := h.asked.Load(); asked != question {
			t.Errorf("the user was asked %+v, want %+v", asked, question)
		}
		if got := h.asker.Load(); got != asker {
			t.Errorf("%q asks, want %q", got, asker)
		}
	}
}

func TestAnAnswerThatThereIsNotIsAnError(t *testing.T) {
	bus := dbustest.Start(t)
	h := &host{}
	shellbustest.Serve(t, bus.Conn(t), dialogqueueipc.NewDaemon(h).Export)
	outsideAChat := question
	outsideAChat.ChatID = ""
	for _, tc := range []struct {
		request dialogqueueipc.Request
		answer  dialogqueueipc.Decision
	}{{question, ""}, {question, "maybe"}, {outsideAChat, dialogqueueipc.AllowChat}} {
		h.decision.Store(tc.answer)
		got, err := dialogqueueipc.NewClient(bus.Conn(t)).Decide(t.Context(), asker, tc.request)
		if got != dialogqueueipc.Deny || err == nil || !strings.Contains(err.Error(), "no decision") {
			t.Errorf("the answer %q in chat %q = %q, %v, want a denial and why", tc.answer, tc.request.ChatID, got, err)
		}
	}
}

func TestWithoutTheShellNothingIsAllowed(t *testing.T) {
	bus := dbustest.Start(t)
	got, err := dialogqueueipc.NewClient(bus.Conn(t)).Decide(t.Context(), asker, question)
	if got != dialogqueueipc.Deny || !errors.Is(err, dbusx.ErrNotRunning) {
		t.Errorf("Decide = %q, %v, want a denial and that the shell is not running", got, err)
	}
}

// patient is a user who answers nothing: a question ends only by being
// taken back.
type patient struct {
	asked chan portaldialogs.Caller
	ended chan portaldialogs.Caller
}

func (p patient) Decide(ctx context.Context, c portaldialogs.Caller, _ dialogqueueipc.Request) dialogqueueipc.Decision {
	p.asked <- c
	<-ctx.Done()
	p.ended <- c
	return dialogqueueipc.Deny
}

func servePatient(t *testing.T, bus *dbustest.Bus) patient {
	t.Helper()
	p := patient{asked: make(chan portaldialogs.Caller, 2), ended: make(chan portaldialogs.Caller, 2)}
	shellbustest.Serve(t, bus.Conn(t), dialogqueueipc.NewDaemon(p).Export)
	return p
}

func TestAQuestionGivenUpOnIsTakenBack(t *testing.T) {
	bus := dbustest.Start(t)
	user := servePatient(t, bus)
	ctx, giveUp := context.WithCancel(t.Context())
	defer giveUp()
	answer := make(chan error, 1)
	go func() {
		_, err := dialogqueueipc.NewClient(bus.Conn(t)).Decide(ctx, asker, question)
		answer <- err
	}()
	asked := waittest.For(t, user.asked, "the question")
	giveUp()
	if err := waittest.For(t, answer, "the call to end"); !errors.Is(err, context.Canceled) {
		t.Errorf("Decide = %v, want that it was given up on", err)
	}
	if ended := waittest.For(t, user.ended, "the question to be taken back"); ended != asked {
		t.Errorf("%+v was taken back, want %+v", ended, asked)
	}
}

func TestAQuestionWhoseCallerLeavesTheBusIsTakenBack(t *testing.T) {
	bus := dbustest.Start(t)
	user := servePatient(t, bus)
	leaving, err := dbus.Connect(bus.Address)
	if err != nil {
		t.Fatal(err)
	}
	go func() { _, _ = dialogqueueipc.NewClient(leaving).Decide(t.Context(), asker, question) }()
	asked := waittest.For(t, user.asked, "the question")
	if err := leaving.Close(); err != nil {
		t.Fatal(err)
	}
	if ended := waittest.For(t, user.ended, "the question to be taken back"); ended != asked {
		t.Errorf("%+v was taken back, want %+v", ended, asked)
	}
}

func TestAnothersQuestionIsNotDismissed(t *testing.T) {
	bus := dbustest.Start(t)
	user := servePatient(t, bus)
	conn, other := bus.Conn(t), bus.Conn(t)
	ask := func(conn *dbus.Conn) {
		_ = dbusx.NewRemote(conn, dialogqueueipc.Address).Call(t.Context(), "Decide", nil, portaldialogs.Caller{Handle: "/same"}, question)
	}
	dismiss := func(conn *dbus.Conn, handle string) {
		t.Helper()
		if err := dbusx.NewRemote(conn, dialogqueueipc.Address).Call(t.Context(), "Dismiss", nil, handle); err != nil {
			t.Fatal(err)
		}
	}
	go ask(conn)
	first := waittest.For(t, user.asked, "the first question")
	dismiss(other, first.Handle)
	dismiss(other, "/other")
	go ask(other)
	second := waittest.For(t, user.asked, "the second question")
	if first.Handle == second.Handle {
		t.Errorf("both questions have the handle %q", first.Handle)
	}
	dismiss(other, "/same")
	if ended := waittest.For(t, user.ended, "a question to be taken back"); ended != second {
		t.Errorf("%+v was taken back, want %+v", ended, second)
	}
	dismiss(other, "/same")
	dismiss(conn, "/same")
	if ended := waittest.For(t, user.ended, "the first question to be taken back"); ended != first {
		t.Errorf("%+v was taken back, want %+v", ended, first)
	}
}
