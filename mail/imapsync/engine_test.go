package imapsync

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/mail/account"
	"github.com/stubbedev/lys/mail/body"
	"github.com/stubbedev/lys/mail/envelope"
	"github.com/stubbedev/lys/mail/imapsync/greeting"
	"github.com/stubbedev/lys/mail/imapsync/imaptest"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/mail/mailtest"
	"github.com/stubbedev/lys/mail/rawcache"
	"github.com/stubbedev/lys/mail/security"
	"github.com/stubbedev/lys/mail/store"
	"github.com/stubbedev/lys/mail/store/sqlcount"
	"github.com/stubbedev/lys/mail/third_party/goimap"
	"github.com/stubbedev/lys/mail/third_party/goimap/imapclient"
)

type event struct {
	kind   string
	folder string
	unread uint32
	msgs   []store.Summary
	status Status
}

type recorder struct{ ch chan event }

func newRecorder() *recorder { return &recorder{ch: make(chan event, 4096)} }

func (r *recorder) Status(_ account.ID, s Status) { r.ch <- event{kind: "status", status: s} }

func (r *recorder) Counts(_ account.ID, folder string, unread uint32) {
	r.ch <- event{kind: "counts", folder: folder, unread: unread}
}

func (r *recorder) NewMail(_ account.ID, folder string, msgs []store.Summary) {
	r.ch <- event{kind: "new", folder: folder, msgs: msgs}
}

func (r *recorder) waitFor(t testing.TB, what string, match func(event) bool) []event {
	t.Helper()
	var seen []event
	for {
		ev := waittest.For(t, r.ch, what)
		seen = append(seen, ev)
		if match(ev) {
			return seen
		}
	}
}

func (r *recorder) online(t testing.TB) {
	t.Helper()
	r.waitFor(t, "the account to come online", func(ev event) bool { return ev.kind == "status" && ev.status.State == mailapi.StateOnline })
}

type excerpter struct{}

func (excerpter) Excerpts(_ context.Context, raws []body.Message) ([]string, error) {
	out := make([]string, len(raws))
	for i, r := range raws {
		out[i] = body.Excerpt(r.Whole())
	}
	return out, nil
}

type fixture struct {
	srv    *imaptest.Server
	path   string
	store  *store.Store
	sql    *sqlcount.Counter
	cache  *rawcache.Cache
	events *recorder
	engine *Engine
	cancel context.CancelFunc
	done   chan struct{}
}

func testAccount() account.Account {
	return account.Account{
		ID: "work", Name: "Work", Identity: account.Identity{Address: mailtest.User},
		IMAP:  account.Server{Host: "127.0.0.1", Port: 993, Security: security.TLS, Username: mailtest.User},
		Watch: []string{account.Inbox}, Archive: "Archive", Trash: "Trash",
		InitialFetch: 10, Poll: time.Hour,
	}
}

func password(secret string) Credentials {
	return Password(func(context.Context) ([]byte, error) { return []byte(secret), nil })
}

func newFixture(t testing.TB, srv *imaptest.Server, a account.Account, creds Credentials, backoff Backoff) *fixture {
	t.Helper()
	return newFixtureOn(t, filepath.Join(t.TempDir(), "mail.db"), srv, a, creds, backoff)
}

func newFixtureOn(t testing.TB, path string, srv *imaptest.Server, a account.Account, creds Credentials, backoff Backoff) *fixture {
	t.Helper()
	driver, counter := sqlcount.Register()
	st, err := store.OpenDriver(driver, path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	f := &fixture{srv: srv, path: path, store: st, sql: counter, cache: newCache(t), events: newRecorder()}
	f.engine, err = New(context.Background(), Config{
		Account: a, Dial: srv.Dial, Store: st, Excerpts: excerpter{}, Cache: f.cache, Events: f.events,
		Credentials: creds,
		Backoff:     backoff,
		IdleRefresh: time.Minute,
		Log:         log.New(io.Discard, "", 0),
	})
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func newCache(t testing.TB) *rawcache.Cache {
	t.Helper()
	c, err := rawcache.Open(t.TempDir(), rawcache.DefaultLimit, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func (f *fixture) start(t testing.TB) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	f.cancel, f.done = cancel, make(chan struct{})
	go func() {
		f.engine.Run(ctx)
		close(f.done)
	}()
	t.Cleanup(f.stop(t))
}

func (f *fixture) stop(t testing.TB) func() {
	return func() {
		f.cancel()
		waittest.For(t, f.done, "the engine to stop")
	}
}

var fastBackoff = Backoff{Initial: time.Millisecond, Max: 4 * time.Millisecond, Attempts: 3}

func (f *fixture) folder(t testing.TB, name string) store.Folder {
	t.Helper()
	got, err := f.store.FolderByName(context.Background(), f.engine.AccountID(), name)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func (f *fixture) subjects(t testing.TB, name string) []string {
	t.Helper()
	page, err := f.store.Page(context.Background(), f.folder(t, name).ID, store.Filter{}, nil, store.MaxPage)
	if err != nil {
		t.Fatal(err)
	}
	out := make([]string, len(page))
	for i, m := range page {
		out[i] = m.Subject
	}
	slices.Sort(out)
	return out
}

func names(prefix string, from, to int) []string {
	var out []string
	for i := from; i <= to; i++ {
		out = append(out, fmt.Sprintf("%s %02d", prefix, i))
	}
	slices.Sort(out)
	return out
}

func TestFirstSyncFetchesTheNewestEnvelopesAndEveryUnreadOne(t *testing.T) {
	srv := imaptest.Start(t, "Archive", "Trash")
	admin := srv.Admin()
	for i := 1; i <= 30; i++ {
		var flags []imap.Flag
		if i > 3 {
			flags = []imap.Flag{imap.FlagSeen}
		}
		imaptest.Append(t, admin, account.Inbox, imaptest.RFC822(fmt.Sprintf("inbox %02d", i), fmt.Sprintf("m%d@x", i), "", fmt.Sprintf("text of %d", i)), flags...)
	}
	imaptest.Append(t, admin, "Archive", imaptest.RFC822("archived", "a@x", "<m30@x>", "old"), imap.FlagSeen)
	f := newFixture(t, srv, testAccount(), password(mailtest.Password), fastBackoff)
	f.start(t)
	f.events.online(t)
	want := append(names("inbox", 1, 3), names("inbox", 21, 30)...)
	slices.Sort(want)
	if got := f.subjects(t, account.Inbox); !slices.Equal(got, want) {
		t.Fatalf("inbox holds %q, want the newest ten and the three unread %q", got, want)
	}
	if got := f.subjects(t, "Archive"); !slices.Equal(got, []string{"archived"}) {
		t.Fatalf("archive holds %q", got)
	}
	inbox := f.folder(t, account.Inbox)
	if inbox.Unread != 3 || inbox.Role != mailapi.RoleInbox || inbox.State.UIDValidity == 0 || inbox.State.UIDNext != 31 {
		t.Fatalf("inbox %+v", inbox)
	}
	if f.folder(t, "Archive").Role != mailapi.RoleArchive || f.folder(t, "Trash").Role != mailapi.RoleTrash {
		t.Fatal("the configured archive and trash have no roles")
	}
	unread, err := f.store.Page(context.Background(), inbox.ID, store.Filter{Read: mailapi.ReadUnread}, nil, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(unread) != 3 || unread[0].From != (envelope.Address{Name: "Grace", Addr: "grace@navy.example"}) || unread[0].Snippet != "text of 3" {
		t.Fatalf("newest unread %+v", unread)
	}
	found, err := f.store.Search(context.Background(), "text 22", store.Filter{}, 0, 10)
	if err != nil || len(found) != 1 || found[0].Subject != "inbox 22" {
		t.Fatalf("search for a message's text: %+v %v", found, err)
	}
}

func TestFirstSyncWithAWrongPasswordStopsAndNamesTheAccount(t *testing.T) {
	srv := imaptest.Start(t)
	imaptest.Append(t, srv.Admin(), account.Inbox, imaptest.RFC822("hello", "h@x", "", "x"))
	f := newFixture(t, srv, testAccount(), password("wrong"), fastBackoff)
	f.start(t)
	evs := f.events.waitFor(t, "the account to fail", func(ev event) bool { return ev.kind == "status" && ev.status.State == mailapi.StateFailed })
	err := evs[len(evs)-1].status.Err
	if !errors.Is(err, ErrAuth) || !strings.Contains(err.Error(), "account work") || !strings.Contains(err.Error(), "log in as "+mailtest.User) {
		t.Fatalf("a refused login: %v", err)
	}
	if n := srv.DialCount(); n != 1 {
		t.Fatalf("a refused login was retried: %d dials", n)
	}
	if got := f.engine.Status(); got.State != mailapi.StateFailed {
		t.Fatalf("status %+v", got)
	}
	if err := f.engine.Delete(context.Background(), nil); !errors.Is(err, ErrOffline) || !errors.Is(err, ErrAuth) {
		t.Fatalf("an operation on a failed account: %v", err)
	}
}

func TestIdleDeliversNewMailInWatchedFoldersOnly(t *testing.T) {
	srv := imaptest.Start(t, "Lists", "Archive")
	a := testAccount()
	a.Watch = []string{account.Inbox, "Lists"}
	f := newFixture(t, srv, a, password(mailtest.Password), fastBackoff)
	f.start(t)
	f.events.online(t)
	srv.WaitIdling(t, 2)
	admin := srv.Admin()
	imaptest.Append(t, admin, "Archive", imaptest.RFC822("polled", "p@x", "", "not watched"))
	imaptest.Append(t, admin, "Lists", imaptest.RFC822("list mail", "l@x", "", "watched list"))
	evs := f.events.waitFor(t, "new mail in Lists", func(ev event) bool { return ev.kind == "new" && ev.folder == "Lists" })
	imaptest.Append(t, admin, account.Inbox, imaptest.RFC822("fresh", "f@x", "", "brand new"))
	evs = append(evs, f.events.waitFor(t, "new mail in the inbox", func(ev event) bool { return ev.kind == "new" && ev.folder == account.Inbox })...)
	last := evs[len(evs)-1]
	if len(last.msgs) != 1 || last.msgs[0].Subject != "fresh" || last.msgs[0].Snippet != "brand new" || last.msgs[0].ID == 0 {
		t.Fatalf("new mail %+v", last.msgs)
	}
	for _, ev := range evs {
		if ev.folder == "Archive" && (ev.kind == "new" || ev.kind == "counts" && ev.unread > 0) {
			t.Fatalf("mail in a folder nobody watches was announced: %+v", ev)
		}
	}
	if got := f.subjects(t, "Archive"); len(got) != 0 {
		t.Fatalf("the polled folder picked up %q without a poll", got)
	}
	f.engine.Kick()
	f.events.waitFor(t, "the poll to count the archive", func(ev event) bool { return ev.kind == "counts" && ev.folder == "Archive" && ev.unread == 1 })
	if got := f.subjects(t, "Archive"); !slices.Equal(got, []string{"polled"}) {
		t.Fatalf("after a poll the archive holds %q", got)
	}
}

func TestAPollFindsTheFoldersMadeAndDeletedElsewhere(t *testing.T) {
	srv := imaptest.Start(t, "Old", "Lists")
	a := testAccount()
	a.Watch = []string{account.Inbox, "Lists"}
	f := newFixture(t, srv, a, password(mailtest.Password), fastBackoff)
	f.start(t)
	f.events.online(t)
	srv.WaitIdling(t, 2)
	admin := srv.Admin()
	if err := errors.Join(admin.Create("Trash", nil).Wait(), admin.Delete("Old").Wait()); err != nil {
		t.Fatal(err)
	}
	imaptest.Append(t, admin, "Trash", imaptest.RFC822("thrown", "t@x", "", "away"))
	f.engine.Kick()
	f.events.online(t)
	folders, err := f.store.Folders(t.Context(), f.engine.AccountID())
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, folder := range folders {
		names = append(names, folder.Name)
	}
	slices.Sort(names)
	if want := []string{account.Inbox, "Lists", "Trash"}; !slices.Equal(names, want) {
		t.Errorf("after a poll the folders are %q, want %q", names, want)
	}
	if got := f.subjects(t, "Trash"); !slices.Equal(got, []string{"thrown"}) {
		t.Errorf("the new folder holds %q", got)
	}
}

func TestAHiddenFolderIsSyncedWhenWatchedYetNeverAnnounced(t *testing.T) {
	srv := imaptest.Start(t, "Lists", "Archive")
	a := testAccount()
	a.Watch = []string{account.Inbox, "Lists"}
	a.Hide = []string{"Lists", "Archive"}
	f := newFixture(t, srv, a, password(mailtest.Password), fastBackoff)
	f.start(t)
	f.events.online(t)
	srv.WaitIdling(t, 2)
	if _, err := f.store.FolderByName(context.Background(), f.engine.AccountID(), "Archive"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("a hidden folder nobody watches was stored: %v", err)
	}
	admin := srv.Admin()
	imaptest.Append(t, admin, "Lists", imaptest.RFC822("list mail", "l@x", "", "watched list"))
	waittest.Until(t, func() bool { return len(f.subjects(t, "Lists")) == 1 }, "the hidden watched folder to sync its mail")
	imaptest.Append(t, admin, account.Inbox, imaptest.RFC822("fresh", "f@x", "", "brand new"))
	evs := f.events.waitFor(t, "new mail in the inbox", func(ev event) bool { return ev.kind == "new" && ev.folder == account.Inbox })
	for _, ev := range evs {
		if ev.folder == "Lists" {
			t.Fatalf("a hidden folder was announced: %+v", ev)
		}
	}
}

func uidFlags(t *testing.T, c *imapclient.Client, folder string) map[imap.UID][]imap.Flag {
	t.Helper()
	if _, err := c.Select(folder, nil).Wait(); err != nil {
		t.Fatal(err)
	}
	bufs, err := c.Fetch(imap.SeqSet{{Start: 1, Stop: 0}}, &imap.FetchOptions{UID: true, Flags: true}).Collect()
	if err != nil {
		t.Fatal(err)
	}
	out := make(map[imap.UID][]imap.Flag, len(bufs))
	for _, b := range bufs {
		out[b.UID] = b.Flags
	}
	return out
}

func TestFlagChangesFlowBothWays(t *testing.T) {
	srv := imaptest.Start(t)
	admin := srv.Admin()
	imaptest.Append(t, admin, account.Inbox, imaptest.RFC822("one", "1@x", "", "a"))
	imaptest.Append(t, admin, account.Inbox, imaptest.RFC822("two", "2@x", "", "b"))
	f := newFixture(t, srv, testAccount(), password(mailtest.Password), fastBackoff)
	f.start(t)
	f.events.online(t)
	srv.WaitIdling(t, 1)
	if _, err := admin.Select(account.Inbox, nil).Wait(); err != nil {
		t.Fatal(err)
	}
	if err := admin.Store(imap.UIDSetNum(1), &imap.StoreFlags{Op: imap.StoreFlagsAdd, Flags: []imap.Flag{imap.FlagSeen}}, nil).Close(); err != nil {
		t.Fatal(err)
	}
	f.events.waitFor(t, "the server's read flag to arrive", func(ev event) bool { return ev.kind == "counts" && ev.unread == 1 })
	locs := byUID(t, f, account.Inbox)
	if !locs[0].Flags.Seen() || locs[1].Flags.Seen() {
		t.Fatalf("stored flags after the server read uid 1: %+v", locs)
	}
	if err := f.engine.SetSeen(context.Background(), locs[1:], true); err != nil {
		t.Fatal(err)
	}
	if got := f.folder(t, account.Inbox).Unread; got != 0 {
		t.Fatalf("unread %d after reading both", got)
	}
	serverHas(t, admin, account.Inbox, 2, imap.FlagSeen, true)
	foreign := locs[0]
	foreign.Account++
	foreign.Flags = 0
	if err := f.engine.SetSeen(context.Background(), []store.Location{foreign}, false); !errors.Is(err, ErrForeign) {
		t.Fatalf("marking another account's message: %v", err)
	}
	if got := uidFlags(t, admin, account.Inbox)[1]; !slices.Contains(got, imap.FlagSeen) {
		t.Fatalf("a refused change reached the server: %v", got)
	}
}

func serverHas(t *testing.T, admin *imapclient.Client, folder string, uid imap.UID, flag imap.Flag, want bool) {
	t.Helper()
	waittest.UntilShowing(t, func() bool { return slices.Contains(uidFlags(t, admin, folder)[uid], flag) == want },
		fmt.Sprintf("the server's uid %d in %s to have %s %v", uid, folder, flag, want),
		func() string { return fmt.Sprint(uidFlags(t, admin, folder)[uid]) })
}

func TestAFlagChangedOfflineIsKeptAndReachesTheServerOnceBack(t *testing.T) {
	srv := imaptest.Start(t)
	admin := srv.Admin()
	imaptest.Append(t, admin, account.Inbox, imaptest.RFC822("one", "1@x", "", "a"))
	imaptest.Append(t, admin, account.Inbox, imaptest.RFC822("two", "2@x", "", "b"))
	f := newFixture(t, srv, testAccount(), password(mailtest.Password), Backoff{Initial: time.Millisecond, Max: 2 * time.Millisecond, Attempts: 2})
	f.start(t)
	f.events.online(t)
	srv.SetDown(true)
	srv.Drop()
	f.events.waitFor(t, "the account to give up", func(ev event) bool { return ev.kind == "status" && ev.status.State == mailapi.StateFailed })
	ctx := context.Background()
	locs := byUID(t, f, account.Inbox)
	if err := f.engine.SetSeen(ctx, locs[:1], true); err != nil {
		t.Fatalf("marking read offline: %v", err)
	}
	if err := f.engine.SetFlagged(ctx, locs[1:], true); err != nil {
		t.Fatalf("flagging offline: %v", err)
	}
	f.events.waitFor(t, "the unread count of the change made offline", func(ev event) bool { return ev.kind == "counts" && ev.unread == 1 })
	if got := uidFlags(t, admin, account.Inbox); slices.Contains(got[1], imap.FlagSeen) || slices.Contains(got[2], imap.FlagFlagged) {
		t.Fatalf("an offline change reached the server: %v", got)
	}
	srv.SetDown(false)
	f.engine.Kick()
	f.events.online(t)
	serverHas(t, admin, account.Inbox, 1, imap.FlagSeen, true)
	serverHas(t, admin, account.Inbox, 2, imap.FlagFlagged, true)
	if got := byUID(t, f, account.Inbox); !got[0].Flags.Seen() || got[1].Flags&store.FlagFlagged == 0 {
		t.Fatalf("the sync after reconnecting undid the offline change: %+v", got)
	}
	if pending, err := f.store.Pending(ctx, f.engine.AccountID()); err != nil || len(pending) != 0 {
		t.Fatalf("changes still waiting after the server took them: %+v %v", pending, err)
	}
}

func TestAFlagChangeTheServerRefusesTurnsBackToTheServersFlags(t *testing.T) {
	srv := imaptest.Start(t)
	admin := srv.Admin()
	imaptest.Append(t, admin, account.Inbox, imaptest.RFC822("one", "1@x", "", "a"))
	f := newFixture(t, srv, testAccount(), password(mailtest.Password), fastBackoff)
	f.start(t)
	f.events.online(t)
	srv.RefuseStores(true)
	if err := f.engine.SetSeen(context.Background(), byUID(t, f, account.Inbox), true); err != nil {
		t.Fatal(err)
	}
	f.events.waitFor(t, "the unread count to come back", func(ev event) bool { return ev.kind == "counts" && ev.unread == 1 })
	if got := byUID(t, f, account.Inbox)[0].Flags; got.Seen() {
		t.Fatalf("the store keeps a change the server refused: %b", got)
	}
	if got := uidFlags(t, admin, account.Inbox)[1]; slices.Contains(got, imap.FlagSeen) {
		t.Fatalf("the server's flags %v", got)
	}
	srv.RefuseStores(false)
	if err := f.engine.SetSeen(context.Background(), byUID(t, f, account.Inbox), true); err != nil {
		t.Fatal(err)
	}
	serverHas(t, admin, account.Inbox, 1, imap.FlagSeen, true)
}

func byUID(t testing.TB, f *fixture, folder string) []store.Location {
	t.Helper()
	locs, err := f.store.Locate(context.Background(), idsOf(t, f, folder))
	if err != nil {
		t.Fatal(err)
	}
	slices.SortFunc(locs, func(a, b store.Location) int { return int(a.UID) - int(b.UID) })
	return locs
}

func pageOf(t testing.TB, f *fixture, folder string) []store.Summary {
	t.Helper()
	page, err := f.store.Page(context.Background(), f.folder(t, folder).ID, store.Filter{}, nil, store.MaxPage)
	if err != nil {
		t.Fatal(err)
	}
	return page
}

func idsOf(t testing.TB, f *fixture, folder string) []store.MessageID {
	t.Helper()
	page := pageOf(t, f, folder)
	ids := make([]store.MessageID, len(page))
	for i, m := range page {
		ids[i] = m.ID
	}
	slices.Sort(ids)
	return ids
}

func TestAUIDValidityChangeFetchesTheFolderAgain(t *testing.T) {
	srv := imaptest.Start(t)
	admin := srv.Admin()
	imaptest.Append(t, admin, account.Inbox, imaptest.RFC822("before", "b@x", "", "x"))
	f := newFixture(t, srv, testAccount(), password(mailtest.Password), fastBackoff)
	f.start(t)
	f.events.online(t)
	kept := idsOf(t, f, account.Inbox)
	old := f.folder(t, account.Inbox).State.UIDValidity

	srv.Drop()
	f.events.online(t)
	if got := idsOf(t, f, account.Inbox); !slices.Equal(got, kept) {
		t.Fatalf("a reconnect with the same UIDVALIDITY fetched again: %v, had %v", got, kept)
	}

	if err := srv.User().Delete(account.Inbox); err != nil {
		t.Fatal(err)
	}
	if err := srv.User().Create(account.Inbox, nil); err != nil {
		t.Fatal(err)
	}
	imaptest.Append(t, admin, account.Inbox, imaptest.RFC822("after one", "a1@x", "", "y"))
	imaptest.Append(t, admin, account.Inbox, imaptest.RFC822("after two", "a2@x", "", "z"))
	srv.Drop()
	f.events.online(t)
	if got := f.subjects(t, account.Inbox); !slices.Equal(got, []string{"after one", "after two"}) {
		t.Fatalf("after the reset the inbox holds %q", got)
	}
	inbox := f.folder(t, account.Inbox)
	if inbox.State.UIDValidity == old || inbox.Unread != 2 {
		t.Fatalf("inbox after the reset %+v", inbox)
	}
	for _, id := range kept {
		if _, err := f.store.Message(context.Background(), id); !errors.Is(err, store.ErrNotFound) {
			t.Fatalf("message %d of the old UIDVALIDITY survived: %v", id, err)
		}
	}
}

func TestAConnectionLossReconnectsWithBackoff(t *testing.T) {
	srv := imaptest.Start(t)
	imaptest.Append(t, srv.Admin(), account.Inbox, imaptest.RFC822("hello", "h@x", "", "x"))
	f := newFixture(t, srv, testAccount(), password(mailtest.Password), Backoff{Initial: time.Millisecond, Max: 2 * time.Millisecond, Attempts: 5})
	f.start(t)
	f.events.online(t)
	before := srv.DialCount()
	srv.SetDown(true)
	srv.Drop()
	offline := 0
	f.events.waitFor(t, "two failed reconnects", func(ev event) bool {
		if ev.kind == "status" && ev.status.State == mailapi.StateOffline && ev.status.Err != nil {
			offline++
		}
		return offline == 3
	})
	srv.SetDown(false)
	f.events.online(t)
	if n := srv.DialCount() - before; n != 3 {
		t.Fatalf("%d dials to get back, want two refused and one that connects", n)
	}
	if got := f.subjects(t, account.Inbox); !slices.Equal(got, []string{"hello"}) {
		t.Fatalf("after reconnecting the inbox holds %q", got)
	}
}

func TestLosingTheMainConnectionClosesTheWatchersAndReconnects(t *testing.T) {
	srv := imaptest.Start(t, "Lists")
	a := testAccount()
	a.Watch = []string{account.Inbox, "Lists"}
	f := newFixture(t, srv, a, password(mailtest.Password), fastBackoff)
	f.start(t)
	f.events.online(t)
	srv.WaitIdling(t, 2)
	before, since := srv.DialCount(), srv.Accepted()
	srv.DropFirst()
	f.events.online(t)
	srv.WaitIdlingSince(t, 2, since)
	if n := srv.DialCount() - before; n != 2 {
		t.Fatalf("%d dials after losing the main connection, want the main one and the watcher's again", n)
	}
	imaptest.Append(t, srv.Admin(), "Lists", imaptest.RFC822("after", "after@x", "", "still watched"))
	f.events.waitFor(t, "new mail in Lists after the reconnect", func(ev event) bool { return ev.kind == "new" && ev.folder == "Lists" })
}

func TestReconnectingGivesUpAfterItsAttemptsUntilKicked(t *testing.T) {
	srv := imaptest.Start(t)
	f := newFixture(t, srv, testAccount(), password(mailtest.Password), fastBackoff)
	srv.SetDown(true)
	f.start(t)
	evs := f.events.waitFor(t, "the engine to give up", func(ev event) bool { return ev.kind == "status" && ev.status.State == mailapi.StateFailed })
	err := evs[len(evs)-1].status.Err
	if !errors.Is(err, ErrGaveUp) || !strings.Contains(err.Error(), "account work: connect") {
		t.Fatalf("giving up: %v", err)
	}
	if n := srv.DialCount(); n != fastBackoff.Attempts+1 {
		t.Fatalf("%d dials before giving up, want %d", n, fastBackoff.Attempts+1)
	}
	srv.SetDown(false)
	f.engine.Kick()
	f.events.online(t)
}

func TestBackoffDoublesUpToItsCap(t *testing.T) {
	b := Backoff{Initial: time.Second, Max: 5 * time.Second, Attempts: 10}
	var got []time.Duration
	for a := 1; a <= 5; a++ {
		got = append(got, b.Delay(a))
	}
	if want := []time.Duration{time.Second, 2 * time.Second, 4 * time.Second, 5 * time.Second, 5 * time.Second}; !slices.Equal(got, want) {
		t.Fatalf("delays %v, want %v", got, want)
	}
}

func TestArchiveDeleteAndRawActOnTheServer(t *testing.T) {
	srv := imaptest.Start(t, "Archive", "Trash")
	admin := srv.Admin()
	for i := 1; i <= 3; i++ {
		imaptest.Append(t, admin, account.Inbox, imaptest.RFC822(fmt.Sprintf("m%d", i), fmt.Sprintf("%d@x", i), "", fmt.Sprintf("body %d", i)))
	}
	f := newFixture(t, srv, testAccount(), password(mailtest.Password), fastBackoff)
	f.start(t)
	f.events.online(t)
	ctx := context.Background()
	locs := byUID(t, f, account.Inbox)
	raw, err := f.engine.Raw(ctx, locs[0])
	if err != nil || !bytes.Contains(raw, []byte("body 1")) || !bytes.HasPrefix(raw, []byte("From: Grace")) {
		t.Fatalf("raw message %q %v", raw, err)
	}
	if err := f.engine.Archive(ctx, locs[:1]); err != nil {
		t.Fatal(err)
	}
	if err := f.engine.Delete(ctx, locs[1:2]); err != nil {
		t.Fatal(err)
	}
	if got := len(uidFlags(t, admin, account.Inbox)); got != 1 {
		t.Fatalf("the server's inbox holds %d messages after archiving and deleting", got)
	}
	if len(uidFlags(t, admin, "Archive")) != 1 || len(uidFlags(t, admin, "Trash")) != 1 {
		t.Fatal("the archived and deleted messages are not in the archive and the trash")
	}
	if got := f.subjects(t, account.Inbox); !slices.Equal(got, []string{"m3"}) {
		t.Fatalf("the stored inbox holds %q", got)
	}
	f.engine.Kick()
	f.events.waitFor(t, "the poll to fetch the trash", func(ev event) bool { return ev.kind == "counts" && ev.folder == "Trash" })
	if err := f.engine.Delete(ctx, byUID(t, f, "Trash")); err != nil {
		t.Fatal(err)
	}
	if got := len(uidFlags(t, admin, "Trash")); got != 0 {
		t.Fatalf("deleting from the trash left %d messages on the server", got)
	}
}

func TestArchiveNeedsAnArchiveFolder(t *testing.T) {
	srv := imaptest.Start(t)
	imaptest.Append(t, srv.Admin(), account.Inbox, imaptest.RFC822("m", "m@x", "", "x"))
	a := testAccount()
	a.Archive = ""
	f := newFixture(t, srv, a, password(mailtest.Password), fastBackoff)
	f.start(t)
	f.events.online(t)
	if err := f.engine.Archive(context.Background(), byUID(t, f, account.Inbox)); !errors.Is(err, ErrNoRole) || !strings.Contains(err.Error(), "account work") {
		t.Fatalf("archiving without an archive folder: %v", err)
	}
}

func TestNewRefusesAnIncompleteConfig(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "mail.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	good := Config{
		Account: testAccount(), Dial: func(context.Context, *imapclient.Options) (*imapclient.Client, *greeting.Conn, error) {
			return nil, nil, nil
		}, Store: st, Excerpts: excerpter{}, Cache: newCache(t), Events: newRecorder(),
		Credentials: Password(func(context.Context) ([]byte, error) { return nil, nil }), Backoff: fastBackoff, IdleRefresh: time.Minute,
		Log: log.New(io.Discard, "", 0),
	}
	if _, err := New(context.Background(), good); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*Config){
		"no dialer":      func(c *Config) { c.Dial = nil },
		"no attempts":    func(c *Config) { c.Backoff.Attempts = 0 },
		"cap below":      func(c *Config) { c.Backoff.Max = 0 },
		"no refresh":     func(c *Config) { c.IdleRefresh = 0 },
		"no excerpter":   func(c *Config) { c.Excerpts = nil },
		"no cache":       func(c *Config) { c.Cache = nil },
		"prefetch below": func(c *Config) { c.Prefetch.Messages = -1 },
		"prefetch past":  func(c *Config) { c.Prefetch.Messages = store.MaxPage + 1 },
		"prefetch bytes": func(c *Config) { c.Prefetch.Bytes = -1 },
		"no credentials": func(c *Config) { c.Credentials = nil },
		"no poll":        func(c *Config) { c.Account.Poll = 0 },
		"no fetch":       func(c *Config) { c.Account.InitialFetch = 0 },
	} {
		c := good
		change(&c)
		if _, err := New(context.Background(), c); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestAnOperationOnAStoppedEngineFailsAtOnce(t *testing.T) {
	srv := imaptest.Start(t)
	f := newFixture(t, srv, testAccount(), password(mailtest.Password), fastBackoff)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	f.engine.Run(ctx)
	f.engine.status.Store(&Status{State: mailapi.StateOnline})
	done := make(chan error, 1)
	go func() { done <- f.engine.Delete(context.Background(), nil) }()
	if err := waittest.For(t, done, "an operation on a stopped engine"); !errors.Is(err, ErrOffline) || !strings.Contains(err.Error(), "account work") {
		t.Fatalf("an operation on a stopped engine: %v", err)
	}
}

func multipart(subject, id, kind string, parts ...string) []byte {
	var b strings.Builder
	fmt.Fprintf(&b, "From: Grace <grace@navy.example>\r\nTo: Ada <ada@example.org>\r\nSubject: %s\r\nMessage-ID: <%s>\r\n", subject, id)
	fmt.Fprintf(&b, "Date: Mon, 02 Mar 2026 10:00:00 +0000\r\nMIME-Version: 1.0\r\nContent-Type: multipart/%s; boundary=b\r\n\r\n", kind)
	for _, p := range parts {
		fmt.Fprintf(&b, "--b\r\n%s\r\n", p)
	}
	b.WriteString("--b--\r\n")
	return []byte(b.String())
}

func TestASyncedMessageSaysWhetherItCarriesFiles(t *testing.T) {
	const text = "Content-Type: text/plain; charset=utf-8\r\n\r\nthe text"
	srv := imaptest.Start(t)
	admin := srv.Admin()
	carries := map[string]bool{
		"plain":       false,
		"alternative": false,
		"inline":      false,
		"attached":    true,
		"unnamed pdf": true,
	}
	imaptest.Append(t, admin, account.Inbox, imaptest.RFC822("plain", "p@x", "", "just text"))
	imaptest.Append(t, admin, account.Inbox, multipart("alternative", "alt@x", "alternative", text, "Content-Type: text/html; charset=utf-8\r\n\r\n<p>the text</p>"))
	imaptest.Append(t, admin, account.Inbox, multipart("inline", "in@x", "related", "Content-Type: text/html\r\n\r\n<img src=\"cid:logo@x\">", "Content-Type: image/png\r\nContent-ID: <logo@x>\r\nContent-Disposition: inline\r\n\r\npng"))
	imaptest.Append(t, admin, account.Inbox, multipart("attached", "att@x", "mixed", text, "Content-Type: text/plain\r\nContent-Disposition: attachment; filename=notes.txt\r\n\r\nnotes"))
	imaptest.Append(t, admin, account.Inbox, multipart("unnamed pdf", "pdf@x", "mixed", text, "Content-Type: application/pdf\r\n\r\n%PDF-1.4"))
	f := newFixture(t, srv, testAccount(), password(mailtest.Password), fastBackoff)
	f.start(t)
	f.events.online(t)
	page, err := f.store.Page(context.Background(), f.folder(t, account.Inbox).ID, store.Filter{}, nil, store.MaxPage)
	if err != nil {
		t.Fatal(err)
	}
	if len(page) != len(carries) {
		t.Fatalf("the inbox holds %d messages, want %d", len(page), len(carries))
	}
	for _, m := range page {
		if want := carries[m.Subject]; m.Attachments != want {
			t.Errorf("%q carries files: %v, want %v", m.Subject, m.Attachments, want)
		}
	}
}
