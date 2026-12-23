package mail

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/mail/mailapi"
)

type fakeClient struct {
	mu   sync.Mutex
	seen []string
}

func (c *fakeClient) note(s string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.seen = append(c.seen, s)
}

func (c *fakeClient) answer(method string, id int64, token string) *dbus.Error {
	if id != 7 {
		return dbusx.Refuse(fmt.Errorf("message %d: %w", id, mailapi.ErrNoSuchMessage))
	}
	c.note(fmt.Sprintf("%s %d %s", method, id, token))
	return nil
}

func (c *fakeClient) Reply(id int64, token string) *dbus.Error { return c.answer("Reply", id, token) }

func (c *fakeClient) ReplyAll(id int64, token string) *dbus.Error {
	return c.answer("ReplyAll", id, token)
}

func (c *fakeClient) Forward(id int64, token string) *dbus.Error {
	return c.answer("Forward", id, token)
}

func (c *fakeClient) Compose(to []string, body string, files []mailapi.File, token string) *dbus.Error {
	got, err := mailapi.Receive(files)
	if err != nil {
		return dbus.MakeFailedError(err)
	}
	defer got.Close()
	names := make([]string, len(files))
	for i, f := range got {
		data, err := io.ReadAll(f)
		if err != nil {
			return dbus.MakeFailedError(err)
		}
		names[i] = files[i].Name + "=" + string(data)
	}
	c.note(fmt.Sprintf("Compose %v %q %v %s", to, body, names, token))
	return nil
}

func TestTheBusAnswersAndSendsFilesThroughTheClient(t *testing.T) {
	bus := dbustest.Start(t)
	served := bus.Conn(t)
	c := &fakeClient{}
	if err := served.Export(c, mailapi.AppAddress.Path, mailapi.AppInterface); err != nil {
		t.Fatal(err)
	}
	if _, err := served.RequestName(mailapi.AppAddress.Name, dbus.NameFlagDoNotQueue); err != nil {
		t.Fatal(err)
	}
	b := NewBus(bus.Conn(t))
	ctx := context.Background()
	for _, how := range mailapi.Answers {
		if err := b.Answer(ctx, how, 7, "tok"); err != nil {
			t.Fatal(err)
		}
		if err := b.Answer(ctx, how, 8, ""); !errors.Is(err, ErrMessageGone) {
			t.Fatalf("%s a message gone: %v", how.Method(), err)
		}
	}
	path := filepath.Join(t.TempDir(), "plan.txt")
	if err := os.WriteFile(path, []byte("the plan"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := b.Compose(ctx, NewMessage{To: []string{"ada@example.org"}, Body: "read this", Paths: []string{path}}, "tok"); err != nil {
		t.Fatal(err)
	}
	if err := b.Compose(ctx, NewMessage{Paths: []string{filepath.Join(t.TempDir(), "gone")}}, ""); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("sending a file that is gone: %v", err)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	want := []string{"Reply 7 tok", "ReplyAll 7 tok", "Forward 7 tok", `Compose [ada@example.org] "read this" [plan.txt=the plan] tok`}
	if !slices.Equal(c.seen, want) {
		t.Fatalf("the client saw %q, want %q", c.seen, want)
	}
}

func TestTheBusSaysWhenNeitherLysMailNorTheClientIsThere(t *testing.T) {
	b := NewBus(dbustest.Start(t).Conn(t))
	ctx := context.Background()
	if _, err := b.Search(ctx, "lunch", 5); !errors.Is(err, ErrNoMail) {
		t.Errorf("search without lys-mail: %v", err)
	}
	if _, err := b.Unread(ctx, 5); !errors.Is(err, ErrNoMail) {
		t.Errorf("unread without lys-mail: %v", err)
	}
	if err := b.Answer(ctx, mailapi.AnswerReply, 7, ""); !errors.Is(err, ErrNoClient) {
		t.Errorf("reply without a client: %v", err)
	}
	if err := b.Compose(ctx, NewMessage{To: []string{"a@example.org"}}, ""); !errors.Is(err, ErrNoClient) || !strings.Contains(err.Error(), mailapi.AppAddress.Name) {
		t.Errorf("compose without a client: %v", err)
	}
}

func TestUnreadListsEveryAccountsNewestUnreadInbox(t *testing.T) {
	bus := dbustest.Start(t)
	serveMail1(t, bus.Conn(t))
	got, err := NewBus(bus.Conn(t)).Unread(context.Background(), 4)
	if err != nil || len(got) != 1 || got[0].ID != 7 || got[0].Subject != mailapi.Inbox || got[0].Snippet != "4" {
		t.Fatalf("unread %+v: %v", got, err)
	}
}
