package dialogqueueipc_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/shellbus/shellbustest"
	"github.com/stubbedev/lys/shell/service/dialogqueueipc"
)

// host answers every question with its decision.
type host struct {
	asked    dbustest.Var[dialogqueueipc.Request]
	decision dbustest.Var[dialogqueueipc.Decision]
}

func (h *host) Decide(r dialogqueueipc.Request) dialogqueueipc.Decision {
	h.asked.Store(r)
	return h.decision.Load()
}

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
		if got, err := client.Decide(t.Context(), question); err != nil || got != want {
			t.Errorf("Decide = %q, %v, want %q", got, err, want)
		}
		if asked := h.asked.Load(); asked != question {
			t.Errorf("the user was asked %+v, want %+v", asked, question)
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
		got, err := dialogqueueipc.NewClient(bus.Conn(t)).Decide(t.Context(), tc.request)
		if got != dialogqueueipc.Deny || err == nil || !strings.Contains(err.Error(), "no decision") {
			t.Errorf("the answer %q in chat %q = %q, %v, want a denial and why", tc.answer, tc.request.ChatID, got, err)
		}
	}
}

func TestWithoutTheShellNothingIsAllowed(t *testing.T) {
	bus := dbustest.Start(t)
	got, err := dialogqueueipc.NewClient(bus.Conn(t)).Decide(t.Context(), question)
	if got != dialogqueueipc.Deny || !errors.Is(err, dbusx.ErrNotRunning) {
		t.Errorf("Decide = %q, %v, want a denial and that the shell is not running", got, err)
	}
}
