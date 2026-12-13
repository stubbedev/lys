package mailbus_test

import (
	"context"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/dbusx"

	"github.com/stubbedev/lys/mail/account"
	"github.com/stubbedev/lys/mail/body"
	"github.com/stubbedev/lys/mail/imapsync"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/mail/store"
)

type remoteFake struct{}

func (remoteFake) Fetch(_ context.Context, urls []string) ([]body.Resource, error) {
	var out []body.Resource
	var errs []string
	for _, u := range urls {
		if !strings.HasSuffix(u, ".png") {
			errs = append(errs, "fetch "+u+": 404 Not Found")
			continue
		}
		out = append(out, body.Resource{URL: u, Type: "image/png", Data: []byte("\x89PNG\r\n\x1a\n")})
	}
	if len(errs) > 0 {
		return out, fmt.Errorf("%s", strings.Join(errs, "; "))
	}
	return out, nil
}

func subjects(list []mailapi.Summary) []string {
	out := make([]string, len(list))
	for i, m := range list {
		out[i] = m.Subject
	}
	return out
}

func TestPagesOfAFolderAndOfEveryInboxFollowTheirCursor(t *testing.T) {
	f := newFixture(t)
	c := mailapi.NewClient(f.client)
	ctx := context.Background()
	first, err := c.Page(ctx, "work", account.Inbox, mailapi.Cursor{}, 3)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"subject 4", "subject 3", "subject 2"}; !slices.Equal(subjects(first), want) {
		t.Fatalf("first page %v, want %v", subjects(first), want)
	}
	rest, err := c.Page(ctx, "work", account.Inbox, mailapi.After(first[2]), 3)
	if err != nil || !slices.Equal(subjects(rest), []string{"subject 1"}) {
		t.Fatalf("second page %v %v", subjects(rest), err)
	}
	all, err := c.Inboxes(ctx, mailapi.Cursor{}, 10)
	if err != nil || !slices.Equal(subjects(all), []string{"subject 4", "subject 3", "subject 2", "subject 1"}) {
		t.Fatalf("every inbox %v %v", subjects(all), err)
	}
	after, err := c.Inboxes(ctx, mailapi.After(all[1]), 10)
	if err != nil || !slices.Equal(subjects(after), []string{"subject 2", "subject 1"}) {
		t.Fatalf("every inbox after the second %v %v", subjects(after), err)
	}
	thread, err := c.Thread(ctx, first[0].Thread, 10)
	if err != nil || !slices.Equal(subjects(thread), []string{"subject 4"}) {
		t.Fatalf("thread %v %v", subjects(thread), err)
	}
	env, err := c.Envelope(ctx, first[0].ID)
	if err != nil || env.Subject != "subject 4" || env.Account != "work" {
		t.Fatalf("envelope %+v %v", env, err)
	}
	for name, call := range map[string]func() error{
		"no limit":       func() error { _, err := c.Page(ctx, "work", account.Inbox, mailapi.Cursor{}, 0); return err },
		"too many":       func() error { _, err := c.Inboxes(ctx, mailapi.Cursor{}, store.MaxPage+1); return err },
		"unknown folder": func() error { _, err := c.Page(ctx, "work", "Nope", mailapi.Cursor{}, 5); return err },
		"bad cursor":     func() error { _, err := c.Inboxes(ctx, mailapi.Cursor{ID: -1}, 5); return err },
		"thread limit":   func() error { _, err := c.Thread(ctx, 1, 0); return err },
	} {
		if err := call(); errorName(err) != dbusx.ErrInvalidArgs {
			t.Errorf("%s: %v, want InvalidArgs", name, err)
		}
	}
	if _, err := c.Page(ctx, "home", account.Inbox, mailapi.Cursor{}, 5); errorName(err) != mailapi.ErrNoSuchAccount || !strings.Contains(err.Error(), "account home") {
		t.Fatalf("a page of an unknown account: %v", err)
	}
	if _, err := c.Envelope(ctx, 9999); errorName(err) != mailapi.ErrNoSuchMessage {
		t.Fatalf("an unknown envelope: %v", err)
	}
}

const remoteMail = "From: Grace <grace@navy.example>\r\nSubject: news\r\n" +
	"Content-Type: multipart/mixed; boundary=m\r\n\r\n" +
	"--m\r\nContent-Type: text/html\r\n\r\n" +
	`<p onclick="x()">news</p><img src="https://pics.example/a.png"><img src="https://pics.example/b.gif"><script>x()</script>` + "\r\n" +
	"--m\r\nContent-Type: application/pdf\r\nContent-Disposition: attachment; filename=r.pdf\r\n" +
	"Content-Transfer-Encoding: base64\r\n\r\nJVBERi0xLjQK\r\n--m--\r\n"

func readAll(t *testing.T, f *os.File) string {
	t.Helper()
	defer func() { _ = f.Close() }()
	b, err := io.ReadAll(f)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Write([]byte("x")); err == nil {
		t.Error("the file handed over can be written")
	}
	return string(b)
}

func TestDisplayHandsOverTheSanitisedMessageAndFetchesRemoteContentOnRequest(t *testing.T) {
	f := newFixture(t)
	c := mailapi.NewClient(f.client)
	ctx := context.Background()
	f.engine.set([]byte(remoteMail), nil)
	blocked, err := c.Display(ctx, int64(f.ids[0]), false)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"https://pics.example/a.png", "https://pics.example/b.gif"}; !slices.Equal(blocked.Remote, want) {
		t.Errorf("blocked %v, want %v", blocked.Remote, want)
	}
	if want := []mailapi.Attachment{{Part: "2", Type: "application/pdf", Name: "r.pdf", Size: 9}}; !slices.Equal(blocked.Attachments, want) {
		t.Errorf("attachments %+v, want %+v", blocked.Attachments, want)
	}
	msg := readAll(t, blocked.Message)
	if !strings.Contains(msg, "Subject: news") || strings.Contains(msg, "pics.example") || !strings.Contains(msg, "multipart/related") {
		t.Errorf("the message shown:\n%s", msg)
	}
	allowed, err := c.Display(ctx, int64(f.ids[0]), true)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"https://pics.example/b.gif"}; !slices.Equal(allowed.Remote, want) {
		t.Errorf("still blocked once allowed %v, want %v", allowed.Remote, want)
	}
	if msg := readAll(t, allowed.Message); !strings.Contains(msg, "Content-ID: <remote-1@lys.invalid>") {
		t.Errorf("the message shown with its remote content:\n%s", msg)
	}
	f.engine.set(nil, fmt.Errorf("account work: read: %w", imapsync.ErrOffline))
	if _, err := c.Display(ctx, int64(f.ids[0]), false); errorName(err) != mailapi.ErrOffline {
		t.Fatalf("a message shown while offline: %v", err)
	}
	if _, err := c.Display(ctx, 9999, false); errorName(err) != mailapi.ErrNoSuchMessage {
		t.Fatalf("an unknown message shown: %v", err)
	}
}

func TestAttachmentHandsOverThePartsBytes(t *testing.T) {
	f := newFixture(t)
	c := mailapi.NewClient(f.client)
	ctx := context.Background()
	f.engine.set([]byte(remoteMail), nil)
	file, err := c.Attachment(ctx, int64(f.ids[0]), "2")
	if err != nil {
		t.Fatal(err)
	}
	if got := readAll(t, file); got != "%PDF-1.4\n" {
		t.Fatalf("attachment %q", got)
	}
	if _, err := c.Attachment(ctx, int64(f.ids[0]), "9"); errorName(err) != dbusx.ErrInvalidArgs || !strings.Contains(err.Error(), "no such part") {
		t.Fatalf("a missing part: %v", err)
	}
	calls, _ := f.engine.recorded()
	if _, err := c.Attachment(ctx, int64(f.ids[0]), "../x"); errorName(err) != dbusx.ErrInvalidArgs {
		t.Fatalf("a part that is no part's name: %v", err)
	}
	if after, _ := f.engine.recorded(); len(after) != len(calls) {
		t.Fatal("a part that is no part's name fetched the message")
	}
}
