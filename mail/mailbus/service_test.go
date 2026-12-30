package mailbus_test

import (
	"context"
	stdxml "encoding/xml"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/lib/buildtest"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/testhome"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/third_party/godbus/introspect"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/mail/body"
	"github.com/stubbedev/lys/mail/body/bodytest"
	"github.com/stubbedev/lys/mail/envelope"
	"github.com/stubbedev/lys/mail/imapsync"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/mail/mailbus"
	"github.com/stubbedev/lys/mail/rawcache"
	"github.com/stubbedev/lys/mail/store"
)

var helperPath string

func TestMain(m *testing.M) {
	os.Exit(testhome.Main(func() int {
		dir, err := buildtest.Hold(body.Program + "-bus-test")
		if err == nil {
			err = dir.Build("./mail/cmd/" + body.Program)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		helperPath = filepath.Join(dir.Path(), body.Program)
		return m.Run()
	}))
}

func newCache(t testing.TB) *rawcache.Cache {
	t.Helper()
	c, err := rawcache.Open(t.TempDir(), rawcache.DefaultLimit, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

type call struct {
	op   string
	uids []store.UID
	seen bool
}

type engine struct {
	id     store.AccountID
	mu     sync.Mutex
	calls  []call
	status imapsync.Status
	raw    []byte
	err    error
	kicked int
}

func (e *engine) AccountID() store.AccountID { return e.id }

func (e *engine) Run(ctx context.Context) { <-ctx.Done() }

func (e *engine) Status() imapsync.Status {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.status
}

func (e *engine) set(raw []byte, err error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.raw, e.err = raw, err
}

func (e *engine) recorded() ([]call, int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return slices.Clone(e.calls), e.kicked
}

func (e *engine) Kick() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.kicked++
}

func (e *engine) record(op string, locs []store.Location, seen bool) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.err != nil {
		return e.err
	}
	c := call{op: op, seen: seen}
	for _, l := range locs {
		c.uids = append(c.uids, l.UID)
	}
	slices.Sort(c.uids)
	e.calls = append(e.calls, c)
	return nil
}

func (e *engine) SetSeen(_ context.Context, locs []store.Location, seen bool) error {
	return e.record("seen", locs, seen)
}

func (e *engine) SetFlagged(_ context.Context, locs []store.Location, flagged bool) error {
	return e.record("flagged", locs, flagged)
}

func (e *engine) Move(_ context.Context, locs []store.Location, to imapsync.Destination) ([]imapsync.Moved, error) {
	if err := e.record("move "+to.String(), locs, false); err != nil {
		return nil, err
	}
	out := make([]imapsync.Moved, len(locs))
	for i, l := range locs {
		out[i] = imapsync.Moved{ID: l.ID + 100, From: l.Name}
	}
	return out, nil
}

func (e *engine) Archive(_ context.Context, locs []store.Location) error {
	return e.record("archive", locs, false)
}

func (e *engine) Delete(_ context.Context, locs []store.Location) error {
	return e.record("delete", locs, false)
}

func (e *engine) Header(ctx context.Context, loc store.Location) ([]byte, error) {
	return e.Raw(ctx, loc)
}

func (e *engine) SetAnswered(_ context.Context, locs []store.Location) error {
	return e.record("answered", locs, false)
}

func (e *engine) Append(_ context.Context, role mailapi.Role, _ []byte, _ store.Flags) (store.MessageID, error) {
	return 0, e.record("append "+string(role), nil, false)
}

func (e *engine) Expunge(_ context.Context, locs []store.Location) error {
	return e.record("expunge", locs, false)
}

func (e *engine) Raw(_ context.Context, loc store.Location) ([]byte, error) {
	if err := e.record("raw", []store.Location{loc}, false); err != nil {
		return nil, err
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.raw, nil
}

type fixture struct {
	client *dbus.Conn
	remote dbusx.Remote
	svc    *mailbus.Service
	store  *store.Store
	engine *engine
	ids    []store.MessageID
	inbox  store.Folder
	logs   *logBuffer
}

var when = time.Date(2026, 3, 2, 9, 0, 0, 0, time.UTC)

func newFixture(t *testing.T) *fixture {
	t.Helper()
	ctx := context.Background()
	st, err := store.Open(filepath.Join(t.TempDir(), "mail.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	a, err := st.EnsureAccount(ctx, "work")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertFolders(ctx, a, []store.Mailbox{{Name: mailapi.Inbox, Role: mailapi.RoleInbox}, {Name: "Archive", Role: mailapi.RoleArchive, Delim: "/"}}); err != nil {
		t.Fatal(err)
	}
	inbox, err := st.FolderByName(ctx, a, mailapi.Inbox)
	if err != nil {
		t.Fatal(err)
	}
	var msgs []store.NewMessage
	for i := 1; i <= 4; i++ {
		var flags store.Flags
		if i%2 == 0 {
			flags = store.FlagSeen
		}
		msgs = append(msgs, store.NewMessage{
			UID: store.UID(i), Flags: flags, Size: int64(100 * i),
			Envelope: envelope.Envelope{
				MessageID: fmt.Sprintf("%d@x", i), Date: when.Add(time.Duration(i) * time.Hour),
				From: envelope.Address{Name: "Grace", Addr: "grace@navy.example"}, Subject: fmt.Sprintf("subject %d", i),
				Recipients: envelope.Recipients{To: []envelope.Address{{Name: "Ada", Addr: "ada@example.org"}}},
			},
			Snippet:     fmt.Sprintf("snippet %d", i),
			Attachments: i == 3,
		})
	}
	ids, err := st.AddMessages(ctx, inbox.ID, msgs)
	if err != nil {
		t.Fatal(err)
	}
	inbox, err = st.Folder(ctx, inbox.ID)
	if err != nil {
		t.Fatal(err)
	}
	parser, err := body.NewParser(helperPath, body.DefaultMemory, body.DefaultTimeout)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(parser.Close)
	bus := dbustest.Start(t)
	server := bus.Conn(t)
	eng := &engine{id: a, status: imapsync.Status{State: mailapi.StateOnline}}
	work := accountsapi.Account{ID: "work", Name: "Work", Identity: accountsapi.Identity{Address: "ada@example.org"}}
	logs := &logBuffer{}
	svc := mailbus.NewService(server, mailbus.Config{
		Store: st, Cache: newCache(t), Parser: parser, Remote: remoteFake{}, Log: log.New(logs, "", 0),
		Report: func(accountsapi.Status) error { return nil }, EngineFor: func(context.Context, accountsapi.Account, imapsync.Events) (mailbus.Engine, error) { return eng, nil },
	})
	if err := svc.Apply(ctx, []accountsapi.Account{work}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(svc.Close)
	release, err := mailbus.Serve(server, svc)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(release)
	client := bus.Conn(t)
	return &fixture{client: client, remote: dbusx.NewRemote(client, mailapi.ServiceAddress), svc: svc, store: st, engine: eng, ids: ids, inbox: inbox, logs: logs}
}

func (f *fixture) call(out any, method string, args ...any) error {
	return f.remote.Call(context.Background(), method, []any{out}, args...)
}

func (f *fixture) tell(method string, args ...any) error {
	return f.remote.Call(context.Background(), method, nil, args...)
}

func errorName(err error) string {
	if de, ok := errors.AsType[dbus.Error](err); ok {
		return de.Name
	}
	return fmt.Sprintf("not a D-Bus error: %v", err)
}

func TestAccountsAndFoldersCarryTheirUnreadCounts(t *testing.T) {
	f := newFixture(t)
	var accounts []mailapi.Account
	if err := f.call(&accounts, "Accounts"); err != nil {
		t.Fatal(err)
	}
	if want := []mailapi.Account{{ID: "work", Name: "Work", Address: "ada@example.org", State: "online"}}; !slices.Equal(accounts, want) {
		t.Fatalf("accounts %+v", accounts)
	}
	var folders []mailapi.Folder
	if err := f.call(&folders, "Folders", "work"); err != nil {
		t.Fatal(err)
	}
	if want := []mailapi.Folder{{Name: "Archive", Role: "archive", Delim: "/"}, {Name: "INBOX", Role: "inbox", Unread: 2}}; !slices.Equal(folders, want) {
		t.Fatalf("folders %+v", folders)
	}
	if err := f.call(&folders, "Folders", "home"); !errors.Is(err, mailapi.ErrNoSuchAccount) {
		t.Fatalf("folders of an unknown account: %v", err)
	}
	f.engine.mu.Lock()
	f.engine.status = imapsync.Status{State: mailapi.StateFailed, Err: errors.New("account work: log in: refused")}
	f.engine.mu.Unlock()
	if err := f.call(&accounts, "Accounts"); err != nil {
		t.Fatal(err)
	}
	if accounts[0].State != "failed" || accounts[0].Error != "account work: log in: refused" {
		t.Fatalf("a failed account %+v", accounts[0])
	}
}

func TestNewestUnreadListsSenderSubjectTimeAndSnippet(t *testing.T) {
	f := newFixture(t)
	var got []mailapi.Summary
	if err := f.call(&got, "NewestUnread", "work", mailapi.Inbox, uint32(10)); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("newest unread %+v", got)
	}
	want := mailapi.Summary{ID: int64(f.ids[2]), Thread: got[0].Thread, Date: when.Add(3 * time.Hour).Unix(), Account: "work", Folder: mailapi.Inbox, FromName: "Grace", FromAddr: "grace@navy.example", Subject: "subject 3", Snippet: "snippet 3", Flags: []mailapi.Flag{}, Attachments: true}
	if fmt.Sprint(got[0]) != fmt.Sprint(want) || got[1].Subject != "subject 1" || got[1].Attachments {
		t.Fatalf("newest unread %+v, want first %+v", got, want)
	}
	for name, args := range map[string][]any{
		"no limit": {"work", mailapi.Inbox, uint32(0)},
		"too many": {"work", mailapi.Inbox, uint32(store.MaxPage + 1)},
	} {
		if err := f.call(&got, "NewestUnread", args...); errorName(err) != dbusx.NameInvalidArgs {
			t.Errorf("%s: %v", name, err)
		}
	}
	if err := f.call(&got, "NewestUnread", "work", "Nope", uint32(5)); !errors.Is(err, mailapi.ErrNoFolder) {
		t.Errorf("an unknown folder: %v", err)
	}
}

const mime = "Content-Type: multipart/alternative; boundary=b\r\n\r\n" +
	"--b\r\nContent-Type: text/plain\r\n\r\nplain text\r\n" +
	"--b\r\nContent-Type: text/html\r\n\r\n<p>html</p>\r\n--b--\r\n"

func TestEnvelopeAndBodyByID(t *testing.T) {
	f := newFixture(t)
	var env mailapi.Envelope
	if err := f.call(&env, "Envelope", int64(f.ids[0])); err != nil {
		t.Fatal(err)
	}
	if env.Account != "work" || env.Folder != mailapi.Inbox || env.MessageID != "1@x" || env.Subject != "subject 1" ||
		env.From != (mailapi.Address{Name: "Grace", Addr: "grace@navy.example"}) || len(env.To) != 1 || env.To[0].Addr != "ada@example.org" || env.Size != 100 {
		t.Fatalf("envelope %+v", env)
	}
	if err := f.call(&env, "Envelope", int64(9999)); !errors.Is(err, mailapi.ErrNoSuchMessage) {
		t.Fatalf("an unknown envelope: %v", err)
	}
	f.engine.set([]byte(mime), nil)
	var b mailapi.Body
	if err := f.call(&b, "Body", int64(f.ids[0])); err != nil {
		t.Fatal(err)
	}
	if b.Text != "plain text" || b.HTML != "<p>html</p>" || len(b.Attachments) != 0 {
		t.Fatalf("body %+v", b)
	}
	f.engine.set(bodytest.Damaged(), nil)
	err := f.call(&b, "Body", int64(f.ids[0]))
	if errorName(err) != dbusx.NameFailed {
		t.Fatalf("a damaged body: %v", err)
	}
	f.engine.set(nil, fmt.Errorf("account work: read: %w", imapsync.ErrOffline))
	if err := f.call(&b, "Body", int64(f.ids[0])); !errors.Is(err, mailapi.ErrOffline) {
		t.Fatalf("a body while offline: %v", err)
	}
}

func TestMarkReadArchiveAndDeleteReachTheAccount(t *testing.T) {
	f := newFixture(t)
	if err := f.tell("MarkRead", []int64{int64(f.ids[2]), int64(f.ids[0])}, true); err != nil {
		t.Fatal(err)
	}
	if err := f.tell("Archive", []int64{int64(f.ids[1])}); err != nil {
		t.Fatal(err)
	}
	if err := f.tell("Delete", []int64{int64(f.ids[3])}); err != nil {
		t.Fatal(err)
	}
	want := []call{{op: "seen", uids: []store.UID{1, 3}, seen: true}, {op: "archive", uids: []store.UID{2}}, {op: "delete", uids: []store.UID{4}}}
	if calls, _ := f.engine.recorded(); fmt.Sprint(calls) != fmt.Sprint(want) {
		t.Fatalf("engine calls %+v, want %+v", calls, want)
	}
	if err := f.tell("MarkRead", []int64{}, true); errorName(err) != dbusx.NameInvalidArgs {
		t.Fatalf("marking nothing: %v", err)
	}
	if err := f.tell("Archive", []int64{int64(f.ids[0]), 9999}); !errors.Is(err, mailapi.ErrNoSuchMessage) {
		t.Fatalf("archiving an unknown message: %v", err)
	}
	if calls, _ := f.engine.recorded(); len(calls) != 3 {
		t.Fatalf("a refused call reached the account: %+v", calls)
	}
	err := f.tell("Sync", "work")
	if _, kicked := f.engine.recorded(); err != nil || kicked != 1 {
		t.Fatalf("sync: %v, kicked %d", err, kicked)
	}
	if err := f.tell("Sync", "home"); !errors.Is(err, mailapi.ErrNoSuchAccount) {
		t.Fatalf("syncing an unknown account: %v", err)
	}
}

func TestSignalsAnnounceCountsNewMailAndState(t *testing.T) {
	f := newFixture(t)
	counts := make(chan mailapi.CountsEvent, 4)
	mail := make(chan mailapi.NewMailEvent, 4)
	states := make(chan mailapi.AccountEvent, 4)
	w, err := dbusx.WatchSignals(context.Background(), f.client, dbusx.FromOwner(mailapi.ServiceAddress.Name), func(err error) { t.Error(err) },
		dbusx.On(mailapi.CountsChanged, mailapi.ServiceAddress.Path, func(v mailapi.CountsEvent, _ dbus.Sequence) error { counts <- v; return nil }),
		dbusx.On(mailapi.NewMail, mailapi.ServiceAddress.Path, func(v mailapi.NewMailEvent, _ dbus.Sequence) error { mail <- v; return nil }),
		dbusx.On(mailapi.AccountChanged, mailapi.ServiceAddress.Path, func(v mailapi.AccountEvent, _ dbus.Sequence) error { states <- v; return nil }))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = w.Stop() })
	f.svc.Counts("work", mailapi.Inbox, 7)
	f.svc.NewMail("work", mailapi.Inbox, []store.Summary{{ID: 42, Date: when, From: envelope.Address{Name: "Grace", Addr: "g@x"}, Subject: "hi", Snippet: "there"}})
	f.svc.Status("work", imapsync.Status{State: mailapi.StateOffline, Err: errors.New("account work: connect: refused")})
	if got := waittest.For(t, counts, "CountsChanged"); got != (mailapi.CountsEvent{Account: "work", Folder: mailapi.Inbox, Unread: 7}) {
		t.Errorf("counts %+v", got)
	}
	got := waittest.For(t, mail, "NewMail")
	if got.Account != "work" || len(got.Messages) != 1 || got.Messages[0].ID != 42 || got.Messages[0].Account != "work" || got.Messages[0].Folder != mailapi.Inbox || got.Messages[0].Subject != "hi" || got.Messages[0].Snippet != "there" || got.Messages[0].Date != when.Unix() {
		t.Errorf("new mail %+v", got)
	}
	if got := waittest.For(t, states, "AccountChanged"); got != (mailapi.AccountEvent{Account: "work", State: "offline", Error: "account work: connect: refused"}) {
		t.Errorf("state %+v", got)
	}
}

func TestTheNameIsServedOnce(t *testing.T) {
	bus := dbustest.Start(t)
	conn := bus.Conn(t)
	other := bus.Conn(t)
	st, err := store.Open(filepath.Join(t.TempDir(), "mail.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	svc := mailbus.NewService(conn, mailbus.Config{Store: st, Cache: newCache(t), Log: log.New(io.Discard, "", 0)})
	release, err := mailbus.Serve(conn, svc)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(release)
	if _, err := mailbus.Serve(other, svc); !errors.Is(err, dbusx.ErrNameTaken) {
		t.Fatalf("a second service took the name: %v", err)
	}
}

func TestTheInterfaceHasItsDocumentedSignatures(t *testing.T) {
	f := newFixture(t)
	var xml string
	if err := f.client.Object(mailapi.ServiceAddress.Name, mailapi.ServiceAddress.Path).Call(dbusx.MethodIntrospect, 0).Store(&xml); err != nil {
		t.Fatal(err)
	}
	var node introspect.Node
	if err := stdxml.Unmarshal([]byte(xml), &node); err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, iface := range node.Interfaces {
		if iface.Name != mailapi.Interface {
			continue
		}
		for _, m := range iface.Methods {
			var in, out strings.Builder
			for _, a := range m.Args {
				if a.Direction == "in" {
					in.WriteString(a.Type)
				} else {
					out.WriteString(a.Type)
				}
			}
			got[m.Name] = in.String() + "->" + out.String()
		}
		for _, s := range iface.Signals {
			var args strings.Builder
			for _, a := range s.Args {
				args.WriteString(a.Type)
			}
			got[s.Name] = args.String()
		}
	}
	want := map[string]string{
		"Accounts":          "->a(sssss)",
		"Folders":           "s->a(sssu)",
		"NewestUnread":      "ssu->a(xxxssssssasb)",
		"Envelope":          "x->(xssxssxs(ss)a(ss)a(ss)a(ss)xas)",
		"Body":              "x->(ssa(sssxs))",
		"Page":              "ss(ybbxx)(xx)u->a(xxxssssssasb)",
		"Inboxes":           "(ybbxx)(xx)u->a(xxxssssssasb)",
		"Thread":            "xu->a(xxxssssssasb)",
		"Display":           "x->hasa(sssxs)",
		"DisplayWithRemote": "x->hasa(sssxs)",
		"RemotePictures":    "xas->h",
		"Attachment":        "xs->h",
		"Source":            "x->h",
		"Flag":              "axb->",
		"Move":              "axs->a(xs)",
		"MoveTo":            "axs->a(xs)",
		"Search":            "s(ybbxx)xu->a(xxxssssssasb)",
		"Find":              "s(ybbxx)(xsaas)u->(a(xxxssssssasb)u(xsaas))",
		"From":              "s(ybbxx)(xx)u->a(xxxssssssasb)",
		"ByMessageID":       "s->x",
		"Linked":            "ss->x",
		"MarkRead":          "axb->",
		"Archive":           "ax->",
		"Delete":            "ax->",
		"Sync":              "s->",
		"Identities":        "->a(ssss)",
		"Send":              "(ssa(ss)a(ss)a(ss)sssxxa(xss)a((ssh)s))->as",
		"SaveDraft":         "(ssa(ss)a(ss)a(ss)sssxxa(xss)a((ssh)s))->xa(xss)as",
		"Draft":             "x->(ssa(ss)a(ss)a(ss)sssxxa(xss)a((ssh)s))a(sssxs)",
		"CountsChanged":     "ssu",
		"NewMail":           "ssa(xxxssssssasb)",
		"AccountChanged":    "sss",
		"AccountsChanged":   "a(sssss)",
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("signatures %v, want %v", got, want)
	}
}

func TestTheClientReadsAccountsAndFoldersAndSyncs(t *testing.T) {
	f := newFixture(t)
	c := mailapi.NewClient(f.client)
	ctx := context.Background()
	accounts, err := c.Accounts(ctx)
	if want := []mailapi.Account{{ID: "work", Name: "Work", Address: "ada@example.org", State: mailapi.StateOnline}}; err != nil || !slices.Equal(accounts, want) {
		t.Fatalf("accounts %+v, %v", accounts, err)
	}
	folders, err := c.Folders(ctx, "work")
	if want := []mailapi.Folder{{Name: "Archive", Role: "archive", Delim: "/"}, {Name: mailapi.Inbox, Role: "inbox", Unread: 2}}; err != nil || !slices.Equal(folders, want) {
		t.Fatalf("folders %+v, %v", folders, err)
	}
	if err := c.Sync(ctx, "work"); err != nil {
		t.Fatal(err)
	}
	if _, kicked := f.engine.recorded(); kicked != 1 {
		t.Fatalf("kicked %d, want 1", kicked)
	}
	if _, err := c.Folders(ctx, "home"); !errors.Is(err, mailapi.ErrNoSuchAccount) || !strings.Contains(err.Error(), "account home") {
		t.Fatalf("folders of an unknown account: %v, want NoSuchAccount naming it", err)
	}
	if err := c.Sync(ctx, "home"); !errors.Is(err, mailapi.ErrNoSuchAccount) || !strings.Contains(err.Error(), "sync account home") {
		t.Fatalf("syncing an unknown account: %v, want NoSuchAccount naming it", err)
	}
	if _, kicked := f.engine.recorded(); kicked != 1 {
		t.Fatalf("an unknown account kicked the engine: %d", kicked)
	}
}

func TestTheClientFailsWithoutTheService(t *testing.T) {
	bus := dbustest.Start(t)
	c := mailapi.NewClient(bus.Conn(t))
	if _, err := c.Accounts(context.Background()); err == nil || !strings.Contains(err.Error(), mailapi.ServiceAddress.Name) {
		t.Fatalf("accounts without lys-mail: %v, want an error naming it", err)
	}
}

func TestAHiddenFolderIsLeftOutOfTheFolders(t *testing.T) {
	f := newFixture(t)
	hiding := accountsapi.Account{ID: "work", Name: "Work", Identity: accountsapi.Identity{Address: "ada@example.org"}, Mail: accountsapi.MailSettings{Hide: []string{"Archive"}}}
	if err := f.svc.Apply(context.Background(), []accountsapi.Account{hiding}); err != nil {
		t.Fatal(err)
	}
	var folders []mailapi.Folder
	if err := f.call(&folders, "Folders", "work"); err != nil {
		t.Fatal(err)
	}
	if want := []mailapi.Folder{{Name: "INBOX", Role: "inbox", Unread: 2}}; !slices.Equal(folders, want) {
		t.Fatalf("with Archive hidden the folders are %+v", folders)
	}
	var page []mailapi.Summary
	if err := f.call(&page, "Page", "work", "Archive", mailapi.Filter{}, mailapi.Cursor{}, uint32(5)); err != nil {
		t.Fatalf("a hidden folder that is stored still pages: %v", err)
	}
}
