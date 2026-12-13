package imapsync

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"
	"github.com/stubbedev/lys/lib/waittest"

	"github.com/stubbedev/lys/mail/account"
	"github.com/stubbedev/lys/mail/body"
	"github.com/stubbedev/lys/mail/store"
)

const (
	user     = "ada@example.org"
	password = "correct horse"
)

type server struct {
	t      *testing.T
	user   *imapmemserver.User
	ln     net.Listener
	mu     sync.Mutex
	conns  []net.Conn
	down   bool
	dials  int
	idling map[*watchedConn]bool
	served int
}

type watchedConn struct {
	net.Conn
	s *server
	n int
}

func (c *watchedConn) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	line := string(p[:n])
	c.s.mu.Lock()
	switch {
	case strings.HasSuffix(line, " IDLE\r\n"):
		c.s.idling[c] = true
	case line == "DONE\r\n":
		delete(c.s.idling, c)
	}
	c.s.mu.Unlock()
	return n, err
}

func (c *watchedConn) Close() error {
	c.s.mu.Lock()
	delete(c.s.idling, c)
	c.s.mu.Unlock()
	return c.Conn.Close()
}

type watchingListener struct {
	net.Listener
	s *server
}

func (l watchingListener) Accept() (net.Conn, error) {
	c, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}
	l.s.mu.Lock()
	defer l.s.mu.Unlock()
	l.s.served++
	return &watchedConn{Conn: c, s: l.s, n: l.s.served}, nil
}

func (s *server) waitIdling(t *testing.T, n int) { s.waitIdlingSince(t, n, 0) }

func (s *server) accepted() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.served
}

func (s *server) waitIdlingSince(t *testing.T, n, since int) {
	t.Helper()
	waittest.Until(t, func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		idle := 0
		for c := range s.idling {
			if c.n > since {
				idle++
			}
		}
		return idle >= n
	}, fmt.Sprintf("%d connections to idle", n))
}

func startServer(t *testing.T, folders ...string) *server {
	t.Helper()
	mem := imapmemserver.New()
	u := imapmemserver.NewUser(user, password)
	mem.AddUser(u)
	for _, f := range append([]string{account.Inbox}, folders...) {
		if err := u.Create(f, nil); err != nil {
			t.Fatal(err)
		}
	}
	srv := imapserver.New(&imapserver.Options{
		NewSession: func(*imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
			return mem.NewSession(), nil, nil
		},
		Caps:         imap.CapSet{imap.CapIMAP4rev1: {}, imap.CapUIDPlus: {}, imap.CapMove: {}},
		InsecureAuth: true,
		Logger:       log.New(io.Discard, "", 0),
	})
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s := &server{t: t, user: u, ln: ln, idling: map[*watchedConn]bool{}}
	go func() { _ = srv.Serve(watchingListener{Listener: ln, s: s}) }()
	t.Cleanup(func() { _ = srv.Close() })
	return s
}

func (s *server) dial(_ context.Context, opts *imapclient.Options) (*imapclient.Client, error) {
	s.mu.Lock()
	s.dials++
	down := s.down
	s.mu.Unlock()
	if down {
		return nil, errors.New("connection refused")
	}
	c, err := net.Dial("tcp", s.ln.Addr().String())
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.conns = append(s.conns, c)
	s.mu.Unlock()
	return imapclient.New(c, opts), nil
}

func (s *server) dialCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.dials
}

func (s *server) setDown(down bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.down = down
}

func (s *server) drop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, c := range s.conns {
		_ = c.Close()
	}
	s.conns = nil
}

func (s *server) dropFirst() {
	s.mu.Lock()
	defer s.mu.Unlock()
	_ = s.conns[0].Close()
	s.conns = s.conns[1:]
}

func (s *server) admin() *imapclient.Client {
	s.t.Helper()
	c, err := imapclient.DialInsecure(s.ln.Addr().String(), nil)
	if err != nil {
		s.t.Fatal(err)
	}
	s.t.Cleanup(func() { _ = c.Close() })
	if err := c.Login(user, password).Wait(); err != nil {
		s.t.Fatal(err)
	}
	return c
}

var sent atomic.Int64

func rfc822(subject, id, refs, text string) []byte {
	var b strings.Builder
	date := time.Date(2026, 3, 2, 10, 0, 0, 0, time.UTC).Add(time.Duration(sent.Add(1)) * time.Minute)
	fmt.Fprintf(&b, "From: Grace <grace@navy.example>\r\nTo: Ada <ada@example.org>\r\nSubject: %s\r\nMessage-ID: <%s>\r\n", subject, id)
	fmt.Fprintf(&b, "Date: %s\r\n", date.Format(time.RFC1123Z))
	if refs != "" {
		fmt.Fprintf(&b, "References: %s\r\nIn-Reply-To: %s\r\n", refs, refs)
	}
	fmt.Fprintf(&b, "Content-Type: text/plain; charset=utf-8\r\n\r\n%s\r\n", text)
	return []byte(b.String())
}

func appendTo(t *testing.T, c *imapclient.Client, folder string, raw []byte, flags ...imap.Flag) {
	t.Helper()
	cmd := c.Append(folder, int64(len(raw)), &imap.AppendOptions{Flags: flags})
	if _, err := cmd.Write(raw); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := cmd.Wait(); err != nil {
		t.Fatal(err)
	}
}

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

func (r *recorder) waitFor(t *testing.T, what string, match func(event) bool) []event {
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

func (r *recorder) online(t *testing.T) {
	t.Helper()
	r.waitFor(t, "the account to come online", func(ev event) bool { return ev.kind == "status" && ev.status.State == StateOnline })
}

type excerpter struct{}

func (excerpter) Excerpts(_ context.Context, raws [][]byte) ([]string, error) {
	out := make([]string, len(raws))
	for i, r := range raws {
		out[i] = body.Excerpt(r)
	}
	return out, nil
}

type fixture struct {
	srv    *server
	store  *store.Store
	events *recorder
	engine *Engine
	cancel context.CancelFunc
	done   chan struct{}
}

func testAccount() account.Account {
	return account.Account{
		ID: "work", Name: "Work", Identity: account.Identity{Address: user},
		IMAP:  account.Server{Host: "127.0.0.1", Port: 993, Security: account.TLS, Username: user},
		Watch: []string{account.Inbox}, Archive: "Archive", Trash: "Trash",
		InitialFetch: 10, Poll: time.Hour,
	}
}

func newFixture(t *testing.T, srv *server, a account.Account, secret string, backoff Backoff) *fixture {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "mail.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	f := &fixture{srv: srv, store: st, events: newRecorder()}
	f.engine, err = New(context.Background(), Config{
		Account: a, Dial: srv.dial, Store: st, Excerpts: excerpter{}, Events: f.events,
		Password:    func(context.Context) ([]byte, error) { return []byte(secret), nil },
		Backoff:     backoff,
		IdleRefresh: time.Minute,
		Log:         log.New(io.Discard, "", 0),
	})
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *fixture) start(t *testing.T) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	f.cancel, f.done = cancel, make(chan struct{})
	go func() {
		f.engine.Run(ctx)
		close(f.done)
	}()
	t.Cleanup(f.stop(t))
}

func (f *fixture) stop(t *testing.T) func() {
	return func() {
		f.cancel()
		waittest.For(t, f.done, "the engine to stop")
	}
}

var fastBackoff = Backoff{Initial: time.Millisecond, Max: 4 * time.Millisecond, Attempts: 3}

func (f *fixture) folder(t *testing.T, name string) store.Folder {
	t.Helper()
	got, err := f.store.FolderByName(context.Background(), f.engine.AccountID(), name)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func (f *fixture) subjects(t *testing.T, name string) []string {
	t.Helper()
	page, err := f.store.Page(context.Background(), f.folder(t, name).ID, nil, store.MaxPage)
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
	srv := startServer(t, "Archive", "Trash")
	admin := srv.admin()
	for i := 1; i <= 30; i++ {
		var flags []imap.Flag
		if i > 3 {
			flags = []imap.Flag{imap.FlagSeen}
		}
		appendTo(t, admin, account.Inbox, rfc822(fmt.Sprintf("inbox %02d", i), fmt.Sprintf("m%d@x", i), "", fmt.Sprintf("text of %d", i)), flags...)
	}
	appendTo(t, admin, "Archive", rfc822("archived", "a@x", "<m30@x>", "old"), imap.FlagSeen)
	f := newFixture(t, srv, testAccount(), password, fastBackoff)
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
	if inbox.Unread != 3 || inbox.Role != store.RoleInbox || inbox.State.UIDValidity == 0 || inbox.State.UIDNext != 31 {
		t.Fatalf("inbox %+v", inbox)
	}
	if f.folder(t, "Archive").Role != store.RoleArchive || f.folder(t, "Trash").Role != store.RoleTrash {
		t.Fatal("the configured archive and trash have no roles")
	}
	unread, err := f.store.NewestUnread(context.Background(), inbox.ID, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(unread) != 3 || unread[0].From != (store.Address{Name: "Grace", Addr: "grace@navy.example"}) || unread[0].Snippet != "text of 3" {
		t.Fatalf("newest unread %+v", unread)
	}
	found, err := f.store.Search(context.Background(), "text 22", 0, 10)
	if err != nil || len(found) != 1 || found[0].Subject != "inbox 22" {
		t.Fatalf("search for a message's text: %+v %v", found, err)
	}
}

func TestFirstSyncWithAWrongPasswordStopsAndNamesTheAccount(t *testing.T) {
	srv := startServer(t)
	appendTo(t, srv.admin(), account.Inbox, rfc822("hello", "h@x", "", "x"))
	f := newFixture(t, srv, testAccount(), "wrong", fastBackoff)
	f.start(t)
	evs := f.events.waitFor(t, "the account to fail", func(ev event) bool { return ev.kind == "status" && ev.status.State == StateFailed })
	err := evs[len(evs)-1].status.Err
	if !errors.Is(err, ErrAuth) || !strings.Contains(err.Error(), "account work") || !strings.Contains(err.Error(), "log in as "+user) {
		t.Fatalf("a refused login: %v", err)
	}
	if n := srv.dialCount(); n != 1 {
		t.Fatalf("a refused login was retried: %d dials", n)
	}
	if got := f.engine.Status(); got.State != StateFailed {
		t.Fatalf("status %+v", got)
	}
	if err := f.engine.SetSeen(context.Background(), nil, true); !errors.Is(err, ErrOffline) || !errors.Is(err, ErrAuth) {
		t.Fatalf("an operation on a failed account: %v", err)
	}
}

func TestIdleDeliversNewMailInWatchedFoldersOnly(t *testing.T) {
	srv := startServer(t, "Lists", "Archive")
	a := testAccount()
	a.Watch = []string{account.Inbox, "Lists"}
	f := newFixture(t, srv, a, password, fastBackoff)
	f.start(t)
	f.events.online(t)
	srv.waitIdling(t, 2)
	admin := srv.admin()
	appendTo(t, admin, "Archive", rfc822("polled", "p@x", "", "not watched"))
	appendTo(t, admin, "Lists", rfc822("list mail", "l@x", "", "watched list"))
	evs := f.events.waitFor(t, "new mail in Lists", func(ev event) bool { return ev.kind == "new" && ev.folder == "Lists" })
	appendTo(t, admin, account.Inbox, rfc822("fresh", "f@x", "", "brand new"))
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
	srv := startServer(t)
	admin := srv.admin()
	appendTo(t, admin, account.Inbox, rfc822("one", "1@x", "", "a"))
	appendTo(t, admin, account.Inbox, rfc822("two", "2@x", "", "b"))
	f := newFixture(t, srv, testAccount(), password, fastBackoff)
	f.start(t)
	f.events.online(t)
	srv.waitIdling(t, 1)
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
	if got := uidFlags(t, admin, account.Inbox)[2]; !slices.Contains(got, imap.FlagSeen) {
		t.Fatalf("the server's flags of uid 2 after marking it read here: %v", got)
	}
	if got := f.folder(t, account.Inbox).Unread; got != 0 {
		t.Fatalf("unread %d after reading both", got)
	}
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

func byUID(t *testing.T, f *fixture, folder string) []store.Location {
	t.Helper()
	locs, err := f.store.Locate(context.Background(), idsOf(t, f, folder))
	if err != nil {
		t.Fatal(err)
	}
	slices.SortFunc(locs, func(a, b store.Location) int { return int(a.UID) - int(b.UID) })
	return locs
}

func idsOf(t *testing.T, f *fixture, folder string) []store.MessageID {
	t.Helper()
	page, err := f.store.Page(context.Background(), f.folder(t, folder).ID, nil, store.MaxPage)
	if err != nil {
		t.Fatal(err)
	}
	ids := make([]store.MessageID, len(page))
	for i, m := range page {
		ids[i] = m.ID
	}
	slices.Sort(ids)
	return ids
}

func TestAUIDValidityChangeFetchesTheFolderAgain(t *testing.T) {
	srv := startServer(t)
	admin := srv.admin()
	appendTo(t, admin, account.Inbox, rfc822("before", "b@x", "", "x"))
	f := newFixture(t, srv, testAccount(), password, fastBackoff)
	f.start(t)
	f.events.online(t)
	kept := idsOf(t, f, account.Inbox)
	old := f.folder(t, account.Inbox).State.UIDValidity

	srv.drop()
	f.events.online(t)
	if got := idsOf(t, f, account.Inbox); !slices.Equal(got, kept) {
		t.Fatalf("a reconnect with the same UIDVALIDITY fetched again: %v, had %v", got, kept)
	}

	if err := srv.user.Delete(account.Inbox); err != nil {
		t.Fatal(err)
	}
	if err := srv.user.Create(account.Inbox, nil); err != nil {
		t.Fatal(err)
	}
	appendTo(t, admin, account.Inbox, rfc822("after one", "a1@x", "", "y"))
	appendTo(t, admin, account.Inbox, rfc822("after two", "a2@x", "", "z"))
	srv.drop()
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
	srv := startServer(t)
	appendTo(t, srv.admin(), account.Inbox, rfc822("hello", "h@x", "", "x"))
	f := newFixture(t, srv, testAccount(), password, Backoff{Initial: time.Millisecond, Max: 2 * time.Millisecond, Attempts: 5})
	f.start(t)
	f.events.online(t)
	before := srv.dialCount()
	srv.setDown(true)
	srv.drop()
	offline := 0
	f.events.waitFor(t, "two failed reconnects", func(ev event) bool {
		if ev.kind == "status" && ev.status.State == StateOffline && ev.status.Err != nil {
			offline++
		}
		return offline == 3
	})
	srv.setDown(false)
	f.events.online(t)
	if n := srv.dialCount() - before; n != 3 {
		t.Fatalf("%d dials to get back, want two refused and one that connects", n)
	}
	if got := f.subjects(t, account.Inbox); !slices.Equal(got, []string{"hello"}) {
		t.Fatalf("after reconnecting the inbox holds %q", got)
	}
}

func TestLosingTheMainConnectionClosesTheWatchersAndReconnects(t *testing.T) {
	srv := startServer(t, "Lists")
	a := testAccount()
	a.Watch = []string{account.Inbox, "Lists"}
	f := newFixture(t, srv, a, password, fastBackoff)
	f.start(t)
	f.events.online(t)
	srv.waitIdling(t, 2)
	before, since := srv.dialCount(), srv.accepted()
	srv.dropFirst()
	f.events.online(t)
	srv.waitIdlingSince(t, 2, since)
	if n := srv.dialCount() - before; n != 2 {
		t.Fatalf("%d dials after losing the main connection, want the main one and the watcher's again", n)
	}
	appendTo(t, srv.admin(), "Lists", rfc822("after", "after@x", "", "still watched"))
	f.events.waitFor(t, "new mail in Lists after the reconnect", func(ev event) bool { return ev.kind == "new" && ev.folder == "Lists" })
}

func TestReconnectingGivesUpAfterItsAttemptsUntilKicked(t *testing.T) {
	srv := startServer(t)
	f := newFixture(t, srv, testAccount(), password, fastBackoff)
	srv.setDown(true)
	f.start(t)
	evs := f.events.waitFor(t, "the engine to give up", func(ev event) bool { return ev.kind == "status" && ev.status.State == StateFailed })
	err := evs[len(evs)-1].status.Err
	if !errors.Is(err, ErrGaveUp) || !strings.Contains(err.Error(), "account work: connect") {
		t.Fatalf("giving up: %v", err)
	}
	if n := srv.dialCount(); n != fastBackoff.Attempts+1 {
		t.Fatalf("%d dials before giving up, want %d", n, fastBackoff.Attempts+1)
	}
	srv.setDown(false)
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
	srv := startServer(t, "Archive", "Trash")
	admin := srv.admin()
	for i := 1; i <= 3; i++ {
		appendTo(t, admin, account.Inbox, rfc822(fmt.Sprintf("m%d", i), fmt.Sprintf("%d@x", i), "", fmt.Sprintf("body %d", i)))
	}
	f := newFixture(t, srv, testAccount(), password, fastBackoff)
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
	srv := startServer(t)
	appendTo(t, srv.admin(), account.Inbox, rfc822("m", "m@x", "", "x"))
	a := testAccount()
	a.Archive = ""
	f := newFixture(t, srv, a, password, fastBackoff)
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
		Account: testAccount(), Dial: (&server{}).dial, Store: st, Excerpts: excerpter{}, Events: newRecorder(),
		Password: func(context.Context) ([]byte, error) { return nil, nil }, Backoff: fastBackoff, IdleRefresh: time.Minute,
		Log: log.New(io.Discard, "", 0),
	}
	if _, err := New(context.Background(), good); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*Config){
		"no dialer":    func(c *Config) { c.Dial = nil },
		"no attempts":  func(c *Config) { c.Backoff.Attempts = 0 },
		"cap below":    func(c *Config) { c.Backoff.Max = 0 },
		"no refresh":   func(c *Config) { c.IdleRefresh = 0 },
		"no excerpter": func(c *Config) { c.Excerpts = nil },
	} {
		c := good
		change(&c)
		if _, err := New(context.Background(), c); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
