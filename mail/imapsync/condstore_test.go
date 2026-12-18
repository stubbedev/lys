package imapsync

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/mail/account"
	"github.com/stubbedev/lys/mail/imapsync/imaptest"
	"github.com/stubbedev/lys/mail/third_party/goimap"
)

const polled = "Archive"

type resync struct {
	f        *fixture
	stored   uint64
	commands []imaptest.Command
}

func readOneOfThreeElsewhere(t *testing.T, srv *imaptest.Server) resync {
	t.Helper()
	admin := srv.Admin()
	for i := 1; i <= 3; i++ {
		imaptest.Append(t, admin, polled, imaptest.RFC822(fmt.Sprintf("archived %d", i), fmt.Sprintf("a%d@x", i), "", "kept"))
	}
	imaptest.Append(t, admin, account.Inbox, imaptest.RFC822("inbox", "i@x", "", "new"))
	f := newFixture(t, srv, testAccount(), password(imaptest.Password), fastBackoff)
	f.start(t)
	f.events.online(t)
	srv.WaitIdling(t, 1)
	stored := f.folder(t, polled).State.HighestModSeq
	if _, err := admin.Select(polled, nil).Wait(); err != nil {
		t.Fatal(err)
	}
	if err := admin.Store(imap.UIDSetNum(2), &imap.StoreFlags{Op: imap.StoreFlagsAdd, Silent: true, Flags: []imap.Flag{imap.FlagSeen}}, nil).Close(); err != nil {
		t.Fatal(err)
	}
	since := len(srv.Commands())
	f.engine.Kick()
	f.events.waitFor(t, "the read flag set elsewhere to arrive", func(ev event) bool { return ev.kind == "counts" && ev.folder == polled && ev.unread == 2 })
	var after []imaptest.Command
	waittest.Until(t, func() bool {
		after = srv.Commands()[since:]
		return slices.ContainsFunc(after, func(c imaptest.Command) bool { return c.Line == "IDLE" })
	}, "the engine to idle again after the resync")
	locs := byUID(t, f, polled)
	if len(locs) != 3 || locs[0].Flags.Seen() || !locs[1].Flags.Seen() || locs[2].Flags.Seen() {
		t.Fatalf("stored flags after uid 2 was read elsewhere: %+v", locs)
	}
	return resync{f: f, stored: stored, commands: after}
}

func (r resync) lines(match func(string) bool) []string {
	var out []string
	for _, c := range r.commands {
		if match(c.Line) {
			out = append(out, c.Line)
		}
	}
	return out
}

func isFetch(line string) bool { return strings.Contains(line, "FETCH ") }

func isSelect(line string) bool { return strings.HasPrefix(line, "SELECT ") }

func TestACondStoreResyncFetchesOnlyTheFlagsChangedSinceTheStoredModSeq(t *testing.T) {
	srv := imaptest.StartCondStore(t, polled, "Trash")
	r := readOneOfThreeElsewhere(t, srv)
	if r.stored == 0 {
		t.Fatal("the first sync stored no HIGHESTMODSEQ from a server offering CONDSTORE")
	}
	want := []string{fmt.Sprintf("UID FETCH 1:3 (UID FLAGS) (CHANGEDSINCE %d)", r.stored)}
	if got := r.lines(isFetch); !slices.Equal(got, want) {
		t.Fatalf("the resync fetched %q, want only the flags changed since %d and nothing for the unchanged inbox", got, r.stored)
	}
	for _, sel := range r.lines(isSelect) {
		if !strings.HasSuffix(sel, " (CONDSTORE)") {
			t.Fatalf("a resync selected without CONDSTORE: %q", sel)
		}
	}
	if now := r.f.folder(t, polled).State.HighestModSeq; now <= r.stored {
		t.Fatalf("HIGHESTMODSEQ stored after the resync %d, before %d", now, r.stored)
	}
}

func TestWithoutCondStoreAResyncFetchesTheFlagsOfEveryStoredMessage(t *testing.T) {
	srv := imaptest.Start(t, polled, "Trash")
	r := readOneOfThreeElsewhere(t, srv)
	if r.stored != 0 {
		t.Fatalf("a server without CONDSTORE left a HIGHESTMODSEQ of %d", r.stored)
	}
	fetched := r.lines(isFetch)
	if !slices.Contains(fetched, "UID FETCH 1:3 (UID FLAGS)") {
		t.Fatalf("the resync fetched %q, want the flags of every stored message", fetched)
	}
	if len(fetched) != 2 || slices.ContainsFunc(fetched, func(l string) bool { return strings.Contains(l, "CHANGEDSINCE") }) {
		t.Fatalf("the resync fetched %q, want the full flags of both folders and no CHANGEDSINCE", fetched)
	}
	if sel := r.lines(func(l string) bool { return isSelect(l) && strings.Contains(l, "CONDSTORE") }); sel != nil {
		t.Fatalf("selected with CONDSTORE on a server without it: %q", sel)
	}
}
