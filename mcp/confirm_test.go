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

func serveAccess(t *testing.T, bus *dbustest.Bus, h *fakeAccess) {
	t.Helper()
	release, err := dbusx.Serve(bus.Conn(t), dbusx.Service{
		Name: portaldialogs.ServiceName, Path: portaldialogs.ServicePath,
		Interface: "dev.stubbe.lys.PortalDialogs1", Methods: h,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(release)
}

func TestDBusConfirmerUsesDialogQueueFirst(t *testing.T) {
	bus := dbustest.Start(t)
	confirm := &fakeConfirm{}
	confirm.yes.Store(true)
	release, err := dialogqueue.ServeConfirm(bus.Conn(t), confirm)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	access := &fakeAccess{}
	serveAccess(t, bus, access)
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
	release, err := dialogqueue.ServeConfirm(bus.Conn(t), host)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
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
	release, err := dialogqueue.ServeConfirm(bus.Conn(t), host)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	access := &fakeAccess{}
	access.yes.Store(true)
	access.picked.Store([]portaldialogs.Selection{{ID: "decision", Value: string(DecisionAllowChat)}})
	serveAccess(t, bus, access)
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
			serveAccess(t, bus, access)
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
		serve func(t *testing.T, bus *dbustest.Bus)
	}{
		{"no service", func(*testing.T, *dbustest.Bus) {}},
		{"no method", func(t *testing.T, bus *dbustest.Bus) {
			release, err := dbusx.Serve(bus.Conn(t), dbusx.Service{
				Name: dialogqueue.ConfirmServiceName, Path: dialogqueue.ConfirmServicePath,
				Interface: dialogqueue.ConfirmInterface, Methods: noConfirm{},
			})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(release)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bus := dbustest.Start(t)
			tc.serve(t, bus)
			access := &fakeAccess{}
			access.yes.Store(true)
			serveAccess(t, bus, access)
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
	release, err := dialogqueue.ServeConfirm(bus.Conn(t), confirm)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	access := &fakeAccess{}
	access.yes.Store(true)
	serveAccess(t, bus, access)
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
