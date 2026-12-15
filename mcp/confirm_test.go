package mcp

import (
	"context"
	"errors"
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

type fakeAccess struct {
	asked  dbustest.Var[portaldialogs.AccessRequest]
	yes    dbustest.Var[bool]
	called dbustest.Var[bool]
}

func (h *fakeAccess) Access(c portaldialogs.Caller, title, subtitle, body, grantLabel, denyLabel, icon string, choices []portaldialogs.Choice) (bool, []portaldialogs.Selection, *dbus.Error) {
	h.called.Store(true)
	h.asked.Store(portaldialogs.AccessRequest{Title: title, Subtitle: subtitle, Body: body, GrantLabel: grantLabel, DenyLabel: denyLabel, Icon: icon, Choices: choices})
	return h.yes.Load(), nil, nil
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
	ok, err := NewDBusConfirmer(bus.Conn(t)).Confirm(context.Background(), "mail.send", action)
	if err != nil || !ok {
		t.Fatalf("Confirm = %v, %v", ok, err)
	}
	req := confirm.req.Load()
	if req.Title != "Allow mail.send?" || req.Body != action || req.GrantLabel != "Allow" || req.DenyLabel != "Deny" {
		t.Errorf("Confirm asked %+v, want the allow dialog with the full action", req)
	}
	if access.called.Load() {
		t.Error("Confirm fell back to PortalDialogs1.Access while DialogQueue1 served it")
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
			ok, err := NewDBusConfirmer(bus.Conn(t)).Confirm(context.Background(), "files.trash", action)
			if err != nil || !ok {
				t.Fatalf("Confirm = %v, %v", ok, err)
			}
			if !access.called.Load() {
				t.Fatal("Confirm did not fall back to PortalDialogs1.Access")
			}
			asked := access.asked.Load()
			if asked.Title != "Allow files.trash?" || asked.Subtitle != "files.trash" || asked.Body != action ||
				asked.GrantLabel != "Allow" || asked.DenyLabel != "Deny" {
				t.Errorf("Access asked %+v, want the full action", asked)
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
	ok, err := NewDBusConfirmer(bus.Conn(t)).Confirm(ctx, "mail.send", "send")
	close(block)
	if ok || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("timed out Confirm = %v, %v, want DeadlineExceeded", ok, err)
	}
	if access.called.Load() {
		t.Error("timed out Confirm fell back to PortalDialogs1.Access")
	}
}

type noConfirm struct{}

func (noConfirm) Other() *dbus.Error { return nil }
