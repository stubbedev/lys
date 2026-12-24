package imaptest

import (
	"context"
	"testing"

	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/mail/mailtest"
	"github.com/stubbedev/lys/mail/third_party/goimap"
	"github.com/stubbedev/lys/mail/third_party/goimap/imapclient"
)

func selected(t *testing.T, srv *Server, expunged chan<- uint32) *imapclient.Client {
	t.Helper()
	c, _, err := srv.Dial(context.Background(), &imapclient.Options{
		UnilateralDataHandler: &imapclient.UnilateralDataHandler{Expunge: func(n uint32) { expunged <- n }},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	if err := c.Login(mailtest.User, mailtest.Password).Wait(); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Select(mailapi.Inbox, nil).Wait(); err != nil {
		t.Fatal(err)
	}
	return c
}

func expungeFirst(t *testing.T, admin *imapclient.Client) {
	t.Helper()
	if _, err := admin.Select(mailapi.Inbox, nil).Wait(); err != nil {
		t.Fatal(err)
	}
	if err := admin.Store(imap.SeqSetNum(1), &imap.StoreFlags{Op: imap.StoreFlagsAdd, Silent: true, Flags: []imap.Flag{imap.FlagDeleted}}, nil).Close(); err != nil {
		t.Fatal(err)
	}
	if err := admin.Expunge().Close(); err != nil {
		t.Fatal(err)
	}
}

func idle(t *testing.T, c *imapclient.Client) {
	t.Helper()
	cmd, err := c.Idle()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Close() })
}

func TestAnExpungeQueuedBeforeIdleIsSentWhenIdleStarts(t *testing.T) {
	srv := Start(t)
	admin := srv.Admin()
	Append(t, admin, mailapi.Inbox, RFC822("first", "1@x", "", "one"))
	Append(t, admin, mailapi.Inbox, RFC822("second", "2@x", "", "two"))
	expunged := make(chan uint32, 1)
	c := selected(t, srv, expunged)
	expungeFirst(t, admin)
	idle(t, c)
	if n := waittest.For(t, expunged, "the expunge queued before IDLE"); n != 1 {
		t.Fatalf("the expunge names message %d, want 1", n)
	}
}

func TestAnExpungeDuringIdleIsSent(t *testing.T) {
	srv := Start(t)
	admin := srv.Admin()
	Append(t, admin, mailapi.Inbox, RFC822("first", "1@x", "", "one"))
	expunged := make(chan uint32, 1)
	c := selected(t, srv, expunged)
	idle(t, c)
	srv.WaitIdling(t, 1)
	expungeFirst(t, admin)
	if n := waittest.For(t, expunged, "the expunge made during IDLE"); n != 1 {
		t.Fatalf("the expunge names message %d, want 1", n)
	}
}
