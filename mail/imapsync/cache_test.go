package imapsync

import (
	"bytes"
	"context"
	"fmt"
	"testing"

	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/mail/account"
	"github.com/stubbedev/lys/mail/imapsync/imaptest"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/mail/store"
	"github.com/stubbedev/lys/mail/third_party/goimap"
)

func (f *fixture) cachedKey(t testing.TB, loc store.Location) bool {
	t.Helper()
	return f.cache.Has(f.engine.cacheKey(f.folder(t, loc.Name), loc.UID))
}

func onlineWith(t *testing.T, srv *imaptest.Server, messages int) (*fixture, []store.Location) {
	t.Helper()
	admin := srv.Admin()
	for i := 1; i <= messages; i++ {
		imaptest.Append(t, admin, account.Inbox, imaptest.RFC822(fmt.Sprintf("m%d", i), fmt.Sprintf("%d@x", i), "", fmt.Sprintf("body %d", i)), imap.FlagSeen)
	}
	f := newFixture(t, srv, testAccount(), password(imaptest.Password), fastBackoff)
	f.start(t)
	f.events.online(t)
	return f, byUID(t, f, account.Inbox)
}

func TestACachedMessageIsServedAfterTheServerGoesAway(t *testing.T) {
	srv := imaptest.Start(t)
	f, locs := onlineWith(t, srv, 1)
	ctx := context.Background()
	first, err := f.engine.Raw(ctx, locs[0])
	if err != nil {
		t.Fatal(err)
	}
	if !f.cachedKey(t, locs[0]) {
		t.Fatal("a fetched message was not cached")
	}
	srv.SetDown(true)
	srv.Drop()
	f.events.waitFor(t, "the engine to go offline", func(ev event) bool {
		return ev.kind == "status" && ev.status.State == mailapi.StateOffline && ev.status.Err != nil
	})
	again, err := f.engine.Raw(ctx, locs[0])
	if err != nil || !bytes.Equal(again, first) {
		t.Fatalf("offline the cached message reads %q %v, want %q", again, err, first)
	}
	if err := f.cache.Remove(f.engine.cached(account.Inbox), []store.UID{locs[0].UID}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.engine.Raw(ctx, locs[0]); err == nil {
		t.Fatal("offline an uncached message was served")
	}
}

func TestAnExpungedMessageLeavesTheCache(t *testing.T) {
	srv := imaptest.Start(t)
	f, locs := onlineWith(t, srv, 3)
	ctx := context.Background()
	for _, l := range locs {
		if _, err := f.engine.Raw(ctx, l); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.engine.Delete(ctx, locs[:1]); err != nil {
		t.Fatal(err)
	}
	if f.cachedKey(t, locs[0]) {
		t.Fatal("a message deleted here is still cached")
	}
	admin := srv.Admin()
	if _, err := admin.Select(account.Inbox, nil).Wait(); err != nil {
		t.Fatal(err)
	}
	if err := admin.Store(imap.UIDSetNum(imap.UID(locs[1].UID)), &imap.StoreFlags{Op: imap.StoreFlagsAdd, Silent: true, Flags: []imap.Flag{imap.FlagDeleted}}, nil).Close(); err != nil {
		t.Fatal(err)
	}
	if err := admin.Expunge().Close(); err != nil {
		t.Fatal(err)
	}
	waittest.Until(t, func() bool { return !f.cachedKey(t, locs[1]) }, "the message expunged on the server to leave the cache")
	if !f.cachedKey(t, locs[2]) {
		t.Fatal("a message still on the server left the cache")
	}
}

func TestAUIDValidityChangeEmptiesTheFoldersCache(t *testing.T) {
	srv := imaptest.Start(t)
	f, locs := onlineWith(t, srv, 1)
	if _, err := f.engine.Raw(context.Background(), locs[0]); err != nil {
		t.Fatal(err)
	}
	old := f.engine.cacheKey(f.folder(t, account.Inbox), locs[0].UID)
	if err := srv.User().Delete(account.Inbox); err != nil {
		t.Fatal(err)
	}
	if err := srv.User().Create(account.Inbox, nil); err != nil {
		t.Fatal(err)
	}
	srv.Drop()
	f.events.online(t)
	if f.cache.Has(old) {
		t.Fatal("a message of the old UIDVALIDITY is still cached")
	}
}

func TestTheNewestUnreadInboxMessagesArePrefetchedWithinTheBudget(t *testing.T) {
	srv := imaptest.Start(t)
	admin := srv.Admin()
	imaptest.Append(t, admin, account.Inbox, imaptest.RFC822("read", "r@x", "", "read"), imap.FlagSeen)
	for i := 1; i <= 3; i++ {
		imaptest.Append(t, admin, account.Inbox, imaptest.RFC822(fmt.Sprintf("unread %d", i), fmt.Sprintf("u%d@x", i), "", "new"))
	}
	f := newFixture(t, srv, testAccount(), password(imaptest.Password), fastBackoff)
	f.engine.cfg.Prefetch = Prefetch{Messages: 2, Bytes: DefaultPrefetch.Bytes}
	f.start(t)
	f.events.online(t)
	locs := byUID(t, f, account.Inbox)
	waittest.Until(t, func() bool { return f.cachedKey(t, locs[2]) && f.cachedKey(t, locs[3]) }, "the two newest unread messages to be prefetched")
	if f.cachedKey(t, locs[0]) || f.cachedKey(t, locs[1]) {
		t.Fatal("a read message or one past the budget was prefetched")
	}
}

func TestNothingIsPrefetchedPastTheByteBudget(t *testing.T) {
	srv := imaptest.Start(t)
	imaptest.Append(t, srv.Admin(), account.Inbox, imaptest.RFC822("unread", "u@x", "", "new"))
	f := newFixture(t, srv, testAccount(), password(imaptest.Password), fastBackoff)
	f.engine.cfg.Prefetch = Prefetch{Messages: 10, Bytes: 10}
	f.start(t)
	f.events.online(t)
	srv.WaitIdling(t, 1)
	if f.cachedKey(t, byUID(t, f, account.Inbox)[0]) {
		t.Fatal("a message larger than the byte budget was prefetched")
	}
}
