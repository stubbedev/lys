package mailbus_test

import (
	"context"
	"testing"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/mail/imapsync/imaptest"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/mail/mailtest"
)

func BenchmarkDisplayOfACachedMessageWithoutTheServer(b *testing.B) {
	srv := imaptest.Start(b)
	imaptest.Append(b, srv.Admin(), mailapi.Inbox, imaptest.Newsletter())
	f := startService(b, nil, srv)
	a := testAccount("work", srv)
	a.Mail.IMAP.Username = mailtest.User
	f.passwords(b, a)
	ctx := context.Background()
	if err := f.svc.Apply(ctx, []accountsapi.Account{a}); err != nil {
		b.Fatal(err)
	}
	waittest.Until(b, func() bool { return len(messageIDs(b, f, "work")) == 1 }, "the first sync")
	srv.WaitIdling(b, 1)
	id := int64(messageIDs(b, f, "work")[0])
	display := func() {
		shown, err := f.client.Display(ctx, id)
		if err != nil {
			b.Fatal(err)
		}
		_ = shown.Message.Close()
	}
	display()
	srv.SetDown(true)
	srv.Drop()
	waittest.Until(b, func() bool {
		listed, err := f.client.Accounts(ctx)
		return err == nil && len(listed) == 1 && listed[0].State != mailapi.StateOnline
	}, "the account to lose its server")
	for b.Loop() {
		display()
	}
}
