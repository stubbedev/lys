package mailbus_test

import (
	"context"
	"testing"

	"github.com/stubbedev/lys/lib/waittest"

	"github.com/stubbedev/lys/mail/account"
	"github.com/stubbedev/lys/mail/imapsync/imaptest"
)

func BenchmarkDisplay(b *testing.B) {
	srv := imaptest.Start(b)
	imaptest.Append(b, srv.Admin(), account.Inbox, imaptest.Newsletter())
	f := startService(b, nil, srv)
	a := testAccount("work", srv)
	a.IMAP.Username = imaptest.User
	f.passwords(b, a)
	ctx := context.Background()
	if err := f.svc.Apply(ctx, []account.Account{a}); err != nil {
		b.Fatal(err)
	}
	waittest.Until(b, func() bool { return len(messageIDs(b, f, "work")) == 1 }, "the first sync")
	srv.WaitIdling(b, 1)
	id := int64(messageIDs(b, f, "work")[0])
	for b.Loop() {
		shown, err := f.client.Display(ctx, id)
		if err != nil {
			b.Fatal(err)
		}
		_ = shown.Message.Close()
	}
}
