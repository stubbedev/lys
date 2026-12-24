package imapsync

import (
	"context"
	"testing"

	"github.com/stubbedev/lys/mail/account"
	"github.com/stubbedev/lys/mail/imapsync/imaptest"
	"github.com/stubbedev/lys/mail/mailtest"
	"github.com/stubbedev/lys/mail/store"
)

func BenchmarkRaw(b *testing.B) {
	srv := imaptest.Start(b)
	imaptest.Append(b, srv.Admin(), account.Inbox, imaptest.Newsletter())
	f := newFixture(b, srv, testAccount(), password(mailtest.Password), fastBackoff)
	f.start(b)
	f.events.online(b)
	loc := byUID(b, f, account.Inbox)[0]
	ctx := context.Background()
	b.Run("server", func(b *testing.B) {
		for b.Loop() {
			if err := f.cache.Remove(f.engine.cached(account.Inbox), []store.UID{loc.UID}); err != nil {
				b.Fatal(err)
			}
			if _, err := f.engine.Raw(ctx, loc); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("cached", func(b *testing.B) {
		for b.Loop() {
			if _, err := f.engine.Raw(ctx, loc); err != nil {
				b.Fatal(err)
			}
		}
	})
}
