package mcp

import (
	"context"
	"errors"
	"testing"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/portaldialogs"
	"github.com/stubbedev/lys/lib/shellbus/shellbustest"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/shell/service/dialogqueueipc"
)

// askedUser is the shell's user, who answers every question with a decision.
type askedUser struct {
	asked    chan dialogqueueipc.Request
	asker    dbustest.Var[string]
	decision dbustest.Var[dialogqueueipc.Decision]
	// absent is a user who answers nothing.
	absent bool
}

func (u *askedUser) Decide(ctx context.Context, c portaldialogs.Caller, r dialogqueueipc.Request) dialogqueueipc.Decision {
	u.asker.Store(c.AppID)
	u.asked <- r
	if u.absent {
		<-ctx.Done()
	}
	return u.decision.Load()
}

func serveUser(t *testing.T, bus *dbustest.Bus, u *askedUser) *askedUser {
	t.Helper()
	u.asked = make(chan dialogqueueipc.Request, 1)
	shellbustest.Serve(t, bus.Conn(t), dialogqueueipc.NewDaemon(u).Export)
	return u
}

func inChat(ctx context.Context, id string) context.Context {
	return WithPolicy(ctx, Policy{Chat: NewChatPermissions(id)})
}

func TestTheShellsAnswerIsTheDecision(t *testing.T) {
	bus := dbustest.Start(t)
	user := serveUser(t, bus, &askedUser{})
	confirmer := NewDBusConfirmer(bus.Conn(t))
	const action = "To: a@b\nSubject: Hi\n\nHello\n\nAttachment: /tmp/a"
	for _, tc := range []struct {
		chat    string
		answers []dialogqueueipc.Decision
	}{
		{"", []dialogqueueipc.Decision{dialogqueueipc.AllowOnce, dialogqueueipc.Deny}},
		{"chat-1", []dialogqueueipc.Decision{dialogqueueipc.AllowOnce, dialogqueueipc.AllowChat, dialogqueueipc.Deny}},
	} {
		ctx := WithPolicy(t.Context(), Policy{Client: "claude-code"})
		if tc.chat != "" {
			ctx = WithPolicy(t.Context(), Policy{Client: "claude-code", Chat: NewChatPermissions(tc.chat)})
		}
		want := dialogqueueipc.Request{
			Title: "Allow mail.send?", Body: action, GrantLabel: "Allow", DenyLabel: "Deny",
			Tool: "mail.send", ChatID: tc.chat, AllowChatLabel: "Always for this chat",
		}
		for _, answer := range tc.answers {
			user.decision.Store(answer)
			if got, err := confirmer.Confirm(ctx, "mail.send", action); err != nil || got != answer {
				t.Errorf("in chat %q the answer %q = %q, %v", tc.chat, answer, got, err)
			}
			if asked := waittest.For(t, user.asked, "the user to be asked"); asked != want {
				t.Errorf("in chat %q the user was asked %+v, want %+v", tc.chat, asked, want)
			}
			if asker := user.asker.Load(); asker != "claude-code" {
				t.Errorf("in chat %q %q asks, want the client", tc.chat, asker)
			}
		}
	}
}

func TestAnAnswerThatIsNoDecisionDenies(t *testing.T) {
	bus := dbustest.Start(t)
	serveUser(t, bus, &askedUser{}).decision.Store("maybe")
	if got, err := NewDBusConfirmer(bus.Conn(t)).Confirm(t.Context(), "mail.send", "send"); got != dialogqueueipc.Deny || err == nil {
		t.Errorf("Confirm = %q, %v, want a denial with an error", got, err)
	}
}

func TestWithoutTheShellEveryToolIsDenied(t *testing.T) {
	bus := dbustest.Start(t)
	for _, ctx := range []context.Context{t.Context(), inChat(t.Context(), "chat-1")} {
		if got, err := NewDBusConfirmer(bus.Conn(t)).Confirm(ctx, "mail.send", "send"); got != dialogqueueipc.Deny || !errors.Is(err, dbusx.ErrNotRunning) {
			t.Errorf("without the shell Confirm = %q, %v, want a denial with an error", got, err)
		}
	}
}

func TestAQuestionGivenUpOnDenies(t *testing.T) {
	bus := dbustest.Start(t)
	user := serveUser(t, bus, &askedUser{absent: true})
	user.decision.Store(dialogqueueipc.AllowOnce)
	ctx, giveUp := context.WithCancel(t.Context())
	go func() {
		<-user.asked
		giveUp()
	}()
	if got, err := NewDBusConfirmer(bus.Conn(t)).Confirm(ctx, "mail.send", "send"); got != dialogqueueipc.Deny || !errors.Is(err, context.Canceled) {
		t.Errorf("Confirm = %q, %v, want a denial and that it was given up", got, err)
	}
}
