package imapsync

import (
	"context"
	"testing"

	"github.com/stubbedev/lys/mail/account"
	"github.com/stubbedev/lys/mail/imapsync/imaptest"
)

func BenchmarkRaw(b *testing.B) {
	srv := imaptest.Start(b)
	imaptest.Append(b, srv.Admin(), account.Inbox, imaptest.Newsletter())
	f := newFixture(b, srv, testAccount(), password(imaptest.Password), fastBackoff)
	f.start(b)
	f.events.online(b)
	loc := byUID(b, f, account.Inbox)[0]
	ctx := context.Background()
	for b.Loop() {
		if _, err := f.engine.Raw(ctx, loc); err != nil {
			b.Fatal(err)
		}
	}
}
