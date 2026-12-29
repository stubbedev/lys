package imapsync

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/sqlitedb"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/mail/body"
	"github.com/stubbedev/lys/mail/imapsync/imaptest"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/mail/mailtest"
	"github.com/stubbedev/lys/mail/store"
	"github.com/stubbedev/lys/mail/third_party/goimap"
	"github.com/stubbedev/lys/mail/third_party/goimap/imapclient"
)

const held = 12

var servers = []struct {
	name  string
	start func(testing.TB, ...string) *imaptest.Server
	flags bool
}{
	{"plain", imaptest.Start, true},
	{"CONDSTORE", imaptest.StartCondStore, false},
	{"QRESYNC", imaptest.StartQResync, false},
}

type puller struct {
	*fixture
	t      *testing.T
	admin  *imapclient.Client
	conn   *conn
	folder store.FolderID
}

func appendInbox(t *testing.T, admin *imapclient.Client, id string) {
	t.Helper()
	imaptest.Append(t, admin, mailapi.Inbox, imaptest.RFC822(id, id+"@x", "", "text"))
}

func dialled(t *testing.T, f *fixture) *conn {
	t.Helper()
	c, err := f.engine.connect(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.close)
	return c
}

func newPuller(t *testing.T, srv *imaptest.Server) *puller {
	t.Helper()
	admin := srv.Admin()
	for i := 1; i <= held; i++ {
		appendInbox(t, admin, fmt.Sprintf("m%d", i))
	}
	a := testAccount()
	a.Mail.InitialFetch = 2 * held
	f := newFixture(t, srv, a, password(mailtest.Password), fastBackoff)
	c := dialled(t, f)
	if _, err := c.syncFolders(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Select(mailapi.Inbox, nil).Wait(); err != nil {
		t.Fatal(err)
	}
	return &puller{fixture: f, t: t, admin: admin, conn: c, folder: f.folder(t, mailapi.Inbox).ID}
}

func (p *puller) pull() []string {
	p.t.Helper()
	since := len(p.srv.Commands())
	if err := p.conn.sync(context.Background(), p.folder); err != nil {
		p.t.Fatal(err)
	}
	var out []string
	for _, c := range p.srv.Commands()[since:] {
		out = append(out, c.Line)
	}
	return out
}

func (p *puller) mark(flag imap.Flag, uids ...imap.UID) {
	p.t.Helper()
	if err := p.admin.Store(imap.UIDSetNum(uids...), &imap.StoreFlags{Op: imap.StoreFlagsAdd, Silent: true, Flags: []imap.Flag{flag}}, nil).Close(); err != nil {
		p.t.Fatal(err)
	}
}

func (p *puller) expunge(uids ...imap.UID) {
	p.t.Helper()
	p.mark(imap.FlagDeleted, uids...)
	if err := p.admin.UIDExpunge(imap.UIDSetNum(uids...)).Close(); err != nil {
		p.t.Fatal(err)
	}
}

func (p *puller) mirrors() {
	p.t.Helper()
	want := map[store.UID]store.Flags{}
	for uid, flags := range uidFlags(p.t, p.admin, mailapi.Inbox) {
		want[store.UID(uid)] = flagsOf(flags)
	}
	got := byUID(p.t, p.fixture, mailapi.Inbox)
	for _, l := range got {
		if flags, ok := want[l.UID]; !ok || flags != l.Flags {
			p.t.Errorf("uid %d is stored with the flags %b, the server has it %v with %b", l.UID, l.Flags, ok, flags)
		}
	}
	if len(got) != len(want) {
		p.t.Errorf("%d messages are stored, the server has %d", len(got), len(want))
	}
}

func searches(lines []string) int {
	n := 0
	for _, l := range lines {
		if strings.HasPrefix(l, "UID SEARCH") {
			n++
		}
	}
	return n
}

func TestAPullWithNothingChangedReadsNoMessagesAndSendsNoSearch(t *testing.T) {
	for _, s := range servers {
		t.Run(s.name, func(t *testing.T) {
			p := newPuller(t, s.start(t))
			p.pull()
			p.pull()
			p.sql.Reset()
			lines := p.pull()
			want := 1
			if s.flags {
				want = 2
			}
			if len(lines) != want || searches(lines) != 0 {
				t.Errorf("the pull sent %q, want %d commands and no search", lines, want)
			}
			const bounds = 2
			if n := p.sql.RowsOf("messages"); n != bounds {
				t.Errorf("the pull read %d message rows of %d, want the %d ends of the uid range", n, held, bounds)
			}
			for _, q := range p.sql.Prepared() {
				if q := strings.TrimSpace(q); strings.HasPrefix(q, "UPDATE folders") {
					t.Errorf("the pull wrote the folder it left as it was: %s", q)
				}
			}
			p.mirrors()
		})
	}
}

func TestAPullTakesWhatHappenedElsewhere(t *testing.T) {
	for _, s := range servers {
		for _, tc := range []struct {
			name   string
			change func(p *puller)
		}{
			{"an expunge", func(p *puller) { p.expunge(7) }},
			{"expunges at both ends", func(p *puller) { p.expunge(1, 2, held) }},
			{"as many arriving as leaving", func(p *puller) {
				p.expunge(3, 4)
				appendInbox(p.t, p.admin, "new1")
				appendInbox(p.t, p.admin, "new2")
			}},
			{"an arrival expunged at once", func(p *puller) {
				appendInbox(p.t, p.admin, "brief")
				p.expunge(held + 1)
			}},
			{"flags", func(p *puller) { p.mark(imap.FlagSeen, 5, 6); p.mark(imap.FlagFlagged, 6) }},
			{"flags and an expunge", func(p *puller) { p.mark(imap.FlagSeen, 5); p.expunge(6) }},
			{"everything expunged", func(p *puller) {
				var all []imap.UID
				for uid := imap.UID(1); uid <= held; uid++ {
					all = append(all, uid)
				}
				p.expunge(all...)
			}},
		} {
			t.Run(s.name+" "+tc.name, func(t *testing.T) {
				p := newPuller(t, s.start(t))
				p.pull()
				p.pull()
				tc.change(p)
				p.pull()
				p.mirrors()
			})
		}
	}
}

func TestAFolderMadeAgainWithAsManyMessagesIsFetchedAgain(t *testing.T) {
	for _, s := range servers {
		t.Run(s.name, func(t *testing.T) {
			p := newPuller(t, s.start(t))
			p.pull()
			p.pull()
			if err := p.srv.User().Delete(mailapi.Inbox); err != nil {
				t.Fatal(err)
			}
			if err := p.srv.User().Create(mailapi.Inbox, nil); err != nil {
				t.Fatal(err)
			}
			want := make([]string, held)
			for i := range want {
				want[i] = fmt.Sprintf("again %d", i)
				appendInbox(t, p.admin, want[i])
			}
			slices.Sort(want)
			p.pull()
			if got := p.subjects(t, mailapi.Inbox); !slices.Equal(got, want) {
				t.Fatalf("the folder made again holds %q", got)
			}
		})
	}
}

type hooked struct {
	excerpter
	before func()
}

func (h *hooked) Excerpts(ctx context.Context, raws []body.Message) ([]string, error) {
	if h.before != nil {
		h.before()
	}
	return h.excerpter.Excerpts(ctx, raws)
}

func TestAPullCutShortIsMadeGoodByTheNext(t *testing.T) {
	for _, s := range servers {
		for _, first := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s first %v", s.name, first), func(t *testing.T) {
				p := newPuller(t, s.start(t))
				if !first {
					p.pull()
					p.pull()
				}
				p.expunge(4)
				p.mark(imap.FlagSeen, 9)
				appendInbox(t, p.admin, "late")
				ctx, cancel := context.WithCancel(context.Background())
				p.engine.cfg.Excerpts = &hooked{before: cancel}
				if err := p.conn.sync(ctx, p.folder); !errors.Is(err, context.Canceled) {
					t.Fatalf("a pull cancelled between its fetch and its store: %v", err)
				}
				p.engine.cfg.Excerpts = excerpter{}
				p.expunge(5)
				p.pull()
				p.mirrors()
			})
		}
	}
}

func TestAMessageStoredUnderNoUIDValidityGoesOnceTheServerHasExpungedIt(t *testing.T) {
	for _, s := range servers {
		t.Run(s.name, func(t *testing.T) {
			p := newPuller(t, s.start(t))
			if _, err := p.store.AddMessages(context.Background(), p.folder, []store.NewMessage{{UID: 2}}); err != nil {
				t.Fatal(err)
			}
			p.expunge(2)
			p.pull()
			p.mirrors()
		})
	}
}

func TestAFirstFetchMakesGoodTheOneCutShortBeforeIt(t *testing.T) {
	const window = 4
	arrive := func(p *puller, n int) {
		for i := range n {
			appendInbox(p.t, p.admin, fmt.Sprintf("late %d", i))
		}
	}
	for _, s := range servers {
		for _, tc := range []struct {
			name   string
			change func(p *puller)
		}{
			{"nothing changed", func(*puller) {}},
			{"a stored message expunged", func(p *puller) { p.expunge(held - 1) }},
			{"every stored message expunged", func(p *puller) { p.expunge(held-3, held-2, held-1, held) }},
			{"a stored message read, and out of the window", func(p *puller) { p.mark(imap.FlagSeen, held-1); arrive(p, window) }},
			{"more unread arriving than the window holds", func(p *puller) { arrive(p, 2*window) }},
			{"the folder made again", func(p *puller) {
				if err := errors.Join(p.srv.User().Delete(mailapi.Inbox), p.srv.User().Create(mailapi.Inbox, nil)); err != nil {
					p.t.Fatal(err)
				}
				arrive(p, 1)
				if _, err := p.admin.Select(mailapi.Inbox, nil).Wait(); err != nil {
					p.t.Fatal(err)
				}
			}},
		} {
			t.Run(s.name+" "+tc.name, func(t *testing.T) {
				p := newPuller(t, s.start(t))
				p.engine.cfg.Account.Mail.InitialFetch = window
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				batches := 0
				p.engine.cfg.Excerpts = &hooked{before: func() {
					if batches++; batches == 2 {
						cancel()
					}
				}}
				if err := p.conn.sync(ctx, p.folder); !errors.Is(err, context.Canceled) {
					t.Fatalf("a first fetch cancelled in its second batch: %v", err)
				}
				if stored := byUID(t, p.fixture, mailapi.Inbox); len(stored) != window {
					t.Fatalf("the fetch cut short left %d messages, want its first batch of %d", len(stored), window)
				}
				p.engine.cfg.Excerpts = excerpter{}
				tc.change(p)
				p.pull()
				p.mirrors()
			})
		}
	}
}

// restartedWithoutModSeqs is p in another run of the program, on the store p
// leaves, whose folders know no modseq, as one from before first fetches were
// made good has them once it is migrated.
func (p *puller) restartedWithoutModSeqs() *puller {
	p.t.Helper()
	if err := p.store.Close(); err != nil {
		p.t.Fatal(err)
	}
	db, err := sql.Open(sqlitedb.Driver, p.path)
	if err != nil {
		p.t.Fatal(err)
	}
	_, err = db.Exec("UPDATE folders SET highestmodseq = 0")
	if err := errors.Join(err, db.Close()); err != nil {
		p.t.Fatal(err)
	}
	f := newFixtureOn(p.t, p.path, p.srv, p.engine.cfg.Account, password(mailtest.Password), fastBackoff)
	return &puller{fixture: f, t: p.t, admin: p.admin, conn: dialled(p.t, f), folder: p.folder}
}

func TestAStoreFromBeforeFirstFetchesMadeGoodIsComparedInFullOnce(t *testing.T) {
	for _, s := range servers {
		t.Run(s.name, func(t *testing.T) {
			ctx := context.Background()
			p := newPuller(t, s.start(t))
			p.pull()
			p.expunge(2)
			p.mark(imap.FlagSeen, 5)
			p.pull()
			if _, err := p.store.AddMessages(ctx, p.folder, []store.NewMessage{{UID: 2}}); err != nil {
				t.Fatal(err)
			}
			if err := p.store.SetFlags(ctx, p.folder, []store.FlagUpdate{{UID: 5}}); err != nil {
				t.Fatal(err)
			}

			p = p.restartedWithoutModSeqs()
			if n := searches(p.pull()); n != 1 {
				t.Errorf("the first pull listed the uids %d times, want once", n)
			}
			p.mirrors()
			lines := p.pull()
			if searches(lines) != 0 || !s.flags && slices.ContainsFunc(lines, isFetch) {
				t.Errorf("the pull after it sent %q", lines)
			}
			p.mirrors()
		})
	}
}

func TestTwoConnectionsPullAFolderOneAfterTheOther(t *testing.T) {
	p := newPuller(t, imaptest.Start(t))
	p.pull()
	other := dialled(t, p.fixture)
	appendInbox(t, p.admin, "late")
	fetched, release := make(chan struct{}), make(chan struct{})
	p.engine.cfg.Excerpts = &hooked{before: func() { close(fetched); <-release }}
	since := len(p.srv.Commands())
	first, second := make(chan error, 1), make(chan error, 1)
	go func() { first <- p.conn.sync(context.Background(), p.folder) }()
	waittest.For(t, fetched, "the first pull to fetch the new message")
	p.expunge(held + 1)
	go func() { second <- other.sync(context.Background(), p.folder) }()
	close(release)
	for _, done := range []chan error{first, second} {
		if err := waittest.For(t, done, "a pull"); err != nil {
			t.Fatal(err)
		}
	}
	commands := p.srv.Commands()[since:]
	p.mirrors()
	var conns []int
	for _, c := range commands {
		if strings.HasPrefix(c.Line, "SELECT") || strings.HasPrefix(c.Line, "UID SEARCH") {
			conns = append(conns, c.Conn)
		}
	}
	if !slices.IsSorted(conns) || conns[0] == conns[len(conns)-1] {
		t.Fatalf("the two pulls ran into each other: commands on the connections %v", conns)
	}
}

func TestAMailboxIsUnchangedOnlyWhenTheServerNumbersIt(t *testing.T) {
	last := mailbox{validity: 7, next: 12, messages: 5}
	for _, tc := range []struct {
		now  mailbox
		last mailbox
		want bool
	}{
		{last, last, true},
		{mailbox{validity: 8, next: 12, messages: 5}, last, false},
		{mailbox{validity: 7, next: 13, messages: 5}, last, false},
		{mailbox{validity: 7, next: 12, messages: 4}, last, false},
		{mailbox{validity: 7, messages: 5}, mailbox{validity: 7, messages: 5}, false},
		{last, mailbox{}, false},
	} {
		if got := tc.now.holdsWhat(tc.last); got != tc.want {
			t.Errorf("%+v after %+v: %v, want %v", tc.now, tc.last, got, tc.want)
		}
	}
}

func TestGapsAreWhatTheServerDoesNotName(t *testing.T) {
	const top = store.UID(1<<32 - 1)
	for _, tc := range []struct {
		present string
		span    store.UIDSpan
		want    []store.UIDSpan
	}{
		{"", store.UIDSpan{Low: 3, High: 9}, []store.UIDSpan{{Low: 3, High: 9}}},
		{"3:9", store.UIDSpan{Low: 3, High: 9}, nil},
		{"1:20", store.UIDSpan{Low: 3, High: 9}, nil},
		{"4,6:7", store.UIDSpan{Low: 3, High: 9}, []store.UIDSpan{{Low: 3, High: 3}, {Low: 5, High: 5}, {Low: 8, High: 9}}},
		{"1:2,9", store.UIDSpan{Low: 3, High: 9}, []store.UIDSpan{{Low: 3, High: 8}}},
		{"4294967295", store.UIDSpan{Low: top - 1, High: top}, []store.UIDSpan{{Low: top - 1, High: top - 1}}},
	} {
		var present imap.UIDSet
		for part := range strings.SplitSeq(tc.present, ",") {
			var lo, hi imap.UID
			switch n, _ := fmt.Sscanf(part, "%d:%d", &lo, &hi); n {
			case 1:
				present.AddNum(lo)
			case 2:
				present.AddRange(lo, hi)
			}
		}
		if got := gaps(within(present, tc.span), tc.span); !slices.Equal(got, tc.want) {
			t.Errorf("%q within %+v leaves %+v, want %+v", tc.present, tc.span, got, tc.want)
		}
	}
}

func TestAnExcerptsHeaderEndsInABlankLineBeforeItsText(t *testing.T) {
	for head, want := range map[string]string{
		"":             "\r\ntext",
		"A: b":         "A: b\r\n\r\ntext",
		"A: b\r\n":     "A: b\r\n\r\ntext",
		"A: b\n":       "A: b\n\r\ntext",
		"A: b\n\n":     "A: b\n\ntext",
		"A: b\r\n\r\n": "A: b\r\n\r\ntext",
	} {
		if got := string(excerptInput([]byte(head), []byte("text")).Whole()); got != want {
			t.Errorf("%q and its text join as %q, want %q", head, got, want)
		}
	}
}
