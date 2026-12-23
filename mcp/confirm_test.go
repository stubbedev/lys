package mcp

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/portaldialogs"
	"github.com/stubbedev/lys/lib/shellbus/shellbustest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/shell/shell/dialogqueue"
)

type fakeConfirm struct {
	req   dbustest.Var[dialogqueue.ConfirmRequest]
	yes   dbustest.Var[bool]
	block chan struct{}
}

func (h *fakeConfirm) Confirm(r dialogqueue.ConfirmRequest) bool {
	h.req.Store(r)
	if h.block != nil {
		<-h.block
	}
	return h.yes.Load()
}

type fakeDecisionHost struct {
	fakeConfirm
	decision dbustest.Var[dialogqueue.Decision]
}

func (h *fakeDecisionHost) Decide(r dialogqueue.ConfirmRequest) dialogqueue.Decision {
	h.req.Store(r)
	return h.decision.Load()
}

type fakeAccess struct {
	asked  dbustest.Var[portaldialogs.AccessRequest]
	yes    dbustest.Var[bool]
	picked dbustest.Var[[]portaldialogs.Selection]
	called dbustest.Var[bool]
}

func (h *fakeAccess) Access(c portaldialogs.Caller, title, subtitle, body, grantLabel, denyLabel, icon string, choices []portaldialogs.Choice) (bool, []portaldialogs.Selection, *dbus.Error) {
	h.called.Store(true)
	h.asked.Store(portaldialogs.AccessRequest{Title: title, Subtitle: subtitle, Body: body, GrantLabel: grantLabel, DenyLabel: denyLabel, Icon: icon, Choices: choices})
	return h.yes.Load(), h.picked.Load(), nil
}

func serveAccess(t *testing.T, shell *dbus.Conn, h *fakeAccess) {
	t.Helper()
	shellbustest.Serve(t, shell, func(conn *dbus.Conn) (func(), error) {
		return dbusx.Export(conn, portaldialogs.Address.Path, dbusx.Interface{Name: portaldialogs.Interface, Methods: h})
	})
}

func serveConfirm(t *testing.T, shell *dbus.Conn, host dialogqueue.ConfirmHost) {
	t.Helper()
	shellbustest.Serve(t, shell, func(conn *dbus.Conn) (func(), error) { return dialogqueue.ServeConfirm(conn, host) })
}

func TestDBusConfirmerUsesDialogQueueFirst(t *testing.T) {
	bus := dbustest.Start(t)
	confirm := &fakeConfirm{}
	confirm.yes.Store(true)
	shell := bus.Conn(t)
	serveConfirm(t, shell, confirm)
	access := &fakeAccess{}
	serveAccess(t, shell, access)
	action := "To: a@b\nSubject: Hi\n\nHello\n\nAttachment: /tmp/a"
	decision, err := NewDBusConfirmer(bus.Conn(t)).Confirm(context.Background(), "mail.send", action)
	if err != nil || decision != DecisionAllowOnce {
		t.Fatalf("Confirm = %v, %v", decision, err)
	}
	req := confirm.req.Load()
	if req.Title != "Allow mail.send?" || req.Body != action || req.GrantLabel != "Allow" || req.DenyLabel != "Deny" {
		t.Errorf("Confirm asked %+v, want the allow dialog with the full action", req)
	}
	if access.called.Load() {
		t.Error("Confirm fell back to PortalDialogs1.Access while DialogQueue1 served it")
	}
}

func TestDBusConfirmerOffersPerChatDecisions(t *testing.T) {
	bus := dbustest.Start(t)
	host := &fakeDecisionHost{}
	host.decision.Store(dialogqueue.DecisionAllowChat)
	shell := bus.Conn(t)
	serveConfirm(t, shell, host)
	ctx := WithPolicy(context.Background(), Policy{Chat: NewChatPermissions("chat-1")})
	decision, err := NewDBusConfirmer(bus.Conn(t)).Confirm(ctx, "mail.send", "mail.send {}")
	if err != nil || decision != DecisionAllowChat {
		t.Fatalf("Confirm = %v, %v, want AllowChat", decision, err)
	}
	req := host.req.Load()
	if req.Tool != "mail.send" || req.ChatID != "chat-1" || req.AllowChatLabel != "Always for this chat" {
		t.Errorf("Decide asked %+v, want the tool and chat scope", req)
	}
}

func TestDBusConfirmerChatFallsBackToPortalChoices(t *testing.T) {
	bus := dbustest.Start(t)
	host := &fakeConfirm{}
	shell := bus.Conn(t)
	serveConfirm(t, shell, host)
	access := &fakeAccess{}
	access.yes.Store(true)
	access.picked.Store([]portaldialogs.Selection{{ID: "decision", Value: string(DecisionAllowChat)}})
	serveAccess(t, shell, access)
	ctx := WithPolicy(context.Background(), Policy{Chat: NewChatPermissions("chat-1")})
	action := "mail.send {}"
	decision, err := NewDBusConfirmer(bus.Conn(t)).Confirm(ctx, "mail.send", action)
	if err != nil || decision != DecisionAllowChat {
		t.Fatalf("Confirm = %v, %v, want AllowChat", decision, err)
	}
	if host.req.Load().Title != "" {
		t.Error("the legacy bool Confirm host was shown the chat dialog")
	}
	asked := access.asked.Load()
	if asked.Title != "Allow mail.send?" || asked.Subtitle != "mail.send" || asked.Body != action ||
		asked.GrantLabel != "Allow" || asked.DenyLabel != "Deny" {
		t.Errorf("Access asked %+v", asked)
	}
	if len(asked.Choices) != 1 || asked.Choices[0].ID != "decision" {
		t.Fatalf("Access choices = %+v, want the per-chat decision choice", asked.Choices)
	}
	var labels []string
	for _, o := range asked.Choices[0].Options {
		labels = append(labels, o.Label)
	}
	if !slices.Contains(labels, "Allow once") || !slices.Contains(labels, "Always for this chat") {
		t.Errorf("Access choice labels = %v, want Allow once and Always for this chat", labels)
	}
}

func TestDBusConfirmerChatPortalDeniesOrAllowsOnce(t *testing.T) {
	for _, tc := range []struct {
		name string
		yes  bool
		want Decision
	}{
		{"deny", false, DecisionDeny},
		{"allow once", true, DecisionAllowOnce},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bus := dbustest.Start(t)
			access := &fakeAccess{}
			access.yes.Store(tc.yes)
			serveAccess(t, bus.Conn(t), access)
			ctx := WithPolicy(context.Background(), Policy{Chat: NewChatPermissions("chat-1")})
			decision, err := NewDBusConfirmer(bus.Conn(t)).Confirm(ctx, "mail.send", "mail.send {}")
			if err != nil || decision != tc.want {
				t.Fatalf("Confirm = %v, %v, want %v", decision, err, tc.want)
			}
		})
	}
}

func TestDBusConfirmerFallsBackToPortalDialogs(t *testing.T) {
	for _, tc := range []struct {
		name  string
		serve func(t *testing.T, shell *dbus.Conn)
	}{
		{"no object", func(*testing.T, *dbus.Conn) {}},
		{"no method", func(t *testing.T, shell *dbus.Conn) {
			shellbustest.Serve(t, shell, func(conn *dbus.Conn) (func(), error) {
				return dbusx.Export(conn, dialogqueue.ConfirmAddress.Path, dbusx.Interface{Name: dialogqueue.ConfirmInterface, Methods: noConfirm{}})
			})
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bus := dbustest.Start(t)
			shell := bus.Conn(t)
			tc.serve(t, shell)
			access := &fakeAccess{}
			access.yes.Store(true)
			serveAccess(t, shell, access)
			action := "trash files: /tmp/a\n/tmp/b"
			decision, err := NewDBusConfirmer(bus.Conn(t)).Confirm(context.Background(), "files.trash", action)
			if err != nil || decision != DecisionAllowOnce {
				t.Fatalf("Confirm = %v, %v", decision, err)
			}
			if !access.called.Load() {
				t.Fatal("Confirm did not fall back to PortalDialogs1.Access")
			}
			asked := access.asked.Load()
			if asked.Title != "Allow files.trash?" || asked.Subtitle != "files.trash" || asked.Body != action ||
				asked.GrantLabel != "Allow" || asked.DenyLabel != "Deny" {
				t.Errorf("Access asked %+v, want the full action", asked)
			}
			if len(asked.Choices) != 0 {
				t.Errorf("non-chat Access choices = %+v, want none", asked.Choices)
			}
		})
	}
}

func TestDBusConfirmerTimeoutDoesNotFallBack(t *testing.T) {
	bus := dbustest.Start(t)
	block := make(chan struct{})
	confirm := &fakeConfirm{block: block}
	confirm.yes.Store(true)
	shell := bus.Conn(t)
	serveConfirm(t, shell, confirm)
	access := &fakeAccess{}
	access.yes.Store(true)
	serveAccess(t, shell, access)
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	decision, err := NewDBusConfirmer(bus.Conn(t)).Confirm(ctx, "mail.send", "send")
	close(block)
	if decision != DecisionDeny || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("timed out Confirm = %v, %v, want DeadlineExceeded", decision, err)
	}
	if access.called.Load() {
		t.Error("timed out Confirm fell back to PortalDialogs1.Access")
	}
}

type noConfirm struct{}

func (noConfirm) Other() *dbus.Error { return nil }
