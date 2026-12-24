package imaptest

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/mail/mailtest"
	"github.com/stubbedev/lys/mail/third_party/goimap"
	"github.com/stubbedev/lys/mail/third_party/goimap/imapclient"
)

type rawConn struct {
	t     *testing.T
	c     net.Conn
	lines chan string
	n     int
}

func dialRaw(t *testing.T, srv *Server) *rawConn {
	t.Helper()
	c, err := net.Dial("tcp", srv.ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	r := &rawConn{t: t, c: c, lines: make(chan string, 64)}
	go r.read()
	waittest.For(t, r.lines, "the greeting")
	r.ok(fmt.Sprintf("LOGIN %q %q", mailtest.User, mailtest.Password))
	return r
}

func (r *rawConn) read() {
	defer close(r.lines)
	br := bufio.NewReader(r.c)
	var resp strings.Builder
	for {
		line, err := br.ReadString('\n')
		if err != nil {
			return
		}
		resp.WriteString(line)
		if size, ok := literalSize([]byte(line)); ok {
			if _, err := io.CopyN(&resp, br, size); err != nil {
				return
			}
			continue
		}
		r.lines <- strings.TrimSuffix(resp.String(), "\r\n")
		resp.Reset()
	}
}

func (r *rawConn) send(cmd string) string {
	r.t.Helper()
	r.n++
	tag := "t" + strconv.Itoa(r.n)
	if _, err := io.WriteString(r.c, tag+" "+cmd+"\r\n"); err != nil {
		r.t.Fatal(err)
	}
	return tag
}

func (r *rawConn) answer(tag string) ([]string, string) {
	r.t.Helper()
	var untagged []string
	for {
		line := waittest.For(r.t, r.lines, "the answer to "+tag)
		if rest, ok := strings.CutPrefix(line, tag+" "); ok {
			return untagged, rest
		}
		untagged = append(untagged, line)
	}
}

func (r *rawConn) do(cmd string) ([]string, string) {
	r.t.Helper()
	return r.answer(r.send(cmd))
}

func (r *rawConn) ok(cmd string) []string {
	r.t.Helper()
	untagged, done := r.do(cmd)
	if !strings.HasPrefix(done, "OK") {
		r.t.Fatalf("%s: %s", cmd, done)
	}
	return untagged
}

func fetches(lines []string) []string {
	return slices.DeleteFunc(slices.Clone(lines), func(l string) bool { return !strings.Contains(l, " FETCH (") })
}

func storeFlags(t *testing.T, c *imapclient.Client, uid imap.UID, op imap.StoreFlagsOp, flags ...imap.Flag) {
	t.Helper()
	if err := c.Store(imap.UIDSetNum(uid), &imap.StoreFlags{Op: op, Silent: true, Flags: flags}, nil).Close(); err != nil {
		t.Fatal(err)
	}
}

func threeMessages(t *testing.T, srv *Server) *imapclient.Client {
	t.Helper()
	admin := srv.Admin()
	for i := 1; i <= 3; i++ {
		Append(t, admin, mailapi.Inbox, RFC822(fmt.Sprintf("m%d", i), fmt.Sprintf("%d@x", i), "", "text"))
	}
	if _, err := admin.Select(mailapi.Inbox, nil).Wait(); err != nil {
		t.Fatal(err)
	}
	storeFlags(t, admin, 2, imap.StoreFlagsAdd, imap.FlagFlagged)
	return admin
}

func TestOnlyTheCondStoreServerOffersCondStore(t *testing.T) {
	for _, tc := range []struct {
		name  string
		start func(testing.TB, ...string) *Server
		want  bool
	}{
		{"plain", Start, false},
		{"condstore", StartCondStore, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.start(t).Admin().Caps().Has(imap.CapCondStore); got != tc.want {
				t.Fatalf("CONDSTORE offered %v, want %v", got, tc.want)
			}
		})
	}
}

func TestAPlainServerRefusesCondStoreSyntax(t *testing.T) {
	r := dialRaw(t, Start(t))
	for _, cmd := range []string{"SELECT INBOX (CONDSTORE)", "STATUS INBOX (HIGHESTMODSEQ)"} {
		if _, done := r.do(cmd); !strings.HasPrefix(done, "BAD") {
			t.Fatalf("%s on a server without CONDSTORE: %s", cmd, done)
		}
	}
}

func TestSelectReportsTheHighestModSeqEveryChangeRaises(t *testing.T) {
	srv := StartCondStore(t)
	r := dialRaw(t, srv)
	if got := r.ok("EXAMINE INBOX"); !slices.Contains(got, "* OK [HIGHESTMODSEQ 1] Highest") {
		t.Fatalf("an empty mailbox examined without CONDSTORE answers %q", got)
	}
	admin := srv.Admin()
	Append(t, admin, mailapi.Inbox, RFC822("one", "1@x", "", "a"))
	if _, err := admin.Select(mailapi.Inbox, nil).Wait(); err != nil {
		t.Fatal(err)
	}
	steps := []struct {
		what   string
		change func()
		want   uint64
	}{
		{"append", func() {}, 2},
		{"store", func() { storeFlags(t, admin, 1, imap.StoreFlagsAdd, imap.FlagSeen) }, 3},
		{"store that changes nothing", func() { storeFlags(t, admin, 1, imap.StoreFlagsAdd, imap.FlagSeen) }, 3},
		{"expunge", func() {
			storeFlags(t, admin, 1, imap.StoreFlagsAdd, imap.FlagDeleted)
			if err := admin.Expunge().Close(); err != nil {
				t.Fatal(err)
			}
		}, 5},
	}
	for _, step := range steps {
		step.change()
		data, err := srv.Admin().Select(mailapi.Inbox, &imap.SelectOptions{CondStore: true}).Wait()
		if err != nil {
			t.Fatal(err)
		}
		if data.HighestModSeq != step.want {
			t.Fatalf("HIGHESTMODSEQ after the %s is %d, want %d", step.what, data.HighestModSeq, step.want)
		}
	}
}

func TestEveryMessageCarriesTheModSeqOfItsLastChange(t *testing.T) {
	srv := StartCondStore(t)
	threeMessages(t, srv)
	c := srv.Admin()
	if _, err := c.Select(mailapi.Inbox, nil).Wait(); err != nil {
		t.Fatal(err)
	}
	bufs, err := c.Fetch(imap.UIDSetNum(1, 2, 3), &imap.FetchOptions{UID: true, ModSeq: true}).Collect()
	if err != nil {
		t.Fatal(err)
	}
	got := map[imap.UID]uint64{}
	for _, b := range bufs {
		got[b.UID] = b.ModSeq
	}
	if want := map[imap.UID]uint64{1: 2, 2: 5, 3: 4}; fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("modseqs %v, want %v", got, want)
	}
}

func TestChangedSinceFetchesOnlyTheMessagesChangedAfterIt(t *testing.T) {
	srv := StartCondStore(t)
	threeMessages(t, srv)
	r := dialRaw(t, srv)
	r.ok("SELECT INBOX (CONDSTORE)")
	for _, tc := range []struct {
		cmd  string
		want []string
	}{
		{"UID FETCH 1:* (UID FLAGS) (CHANGEDSINCE 3)", []string{`* 2 FETCH (UID 2 MODSEQ (5) FLAGS (\flagged))`, `* 3 FETCH (UID 3 MODSEQ (4) FLAGS ())`}},
		{"FETCH 1:* (FLAGS) (CHANGEDSINCE 4)", []string{`* 2 FETCH (UID 2 MODSEQ (5) FLAGS (\flagged))`}},
		{"UID FETCH 1:* (UID FLAGS) (CHANGEDSINCE 5)", nil},
		{"FETCH 1:2 (UID) (CHANGEDSINCE 1)", []string{`* 1 FETCH (UID 1 MODSEQ (2))`, `* 2 FETCH (UID 2 MODSEQ (5))`}},
	} {
		if got := fetches(r.ok(tc.cmd)); !slices.Equal(got, tc.want) {
			t.Fatalf("%s answers %q, want %q", tc.cmd, got, tc.want)
		}
	}
	if _, done := r.do("UID FETCH 1:* (UID) (CHANGEDSINCE x)"); !strings.HasPrefix(done, "BAD") {
		t.Fatalf("a CHANGEDSINCE that is no number: %s", done)
	}
}

func TestModSeqIsSentOnceAConnectionEnabledCondStore(t *testing.T) {
	srv := StartCondStore(t)
	admin := threeMessages(t, srv)
	enabled, plain, viaEnable := dialRaw(t, srv), dialRaw(t, srv), dialRaw(t, srv)
	enabled.ok("SELECT INBOX (CONDSTORE)")
	plain.ok("SELECT INBOX")
	if got := viaEnable.ok("ENABLE CONDSTORE"); !slices.Equal(got, []string{"* ENABLED CONDSTORE"}) {
		t.Fatalf("ENABLE CONDSTORE answers %q", got)
	}
	viaEnable.ok("SELECT INBOX")
	if got := fetches(enabled.ok("UID STORE 3 +FLAGS (\\Seen)")); !slices.Equal(got, []string{`* 3 FETCH (UID 3 MODSEQ (6) FLAGS (\seen))`}) {
		t.Fatalf("a STORE on a CONDSTORE connection answers %q", got)
	}
	storeFlags(t, admin, 1, imap.StoreFlagsAdd, imap.FlagAnswered)
	for _, tc := range []struct {
		name string
		r    *rawConn
		want []string
	}{
		{"selected with CONDSTORE", enabled, []string{`* 1 FETCH (UID 1 MODSEQ (7) FLAGS (\answered))`}},
		{"enabled", viaEnable, []string{`* 3 FETCH (UID 3 MODSEQ (6) FLAGS (\seen))`, `* 1 FETCH (UID 1 MODSEQ (7) FLAGS (\answered))`}},
		{"never enabled", plain, []string{`* 3 FETCH (UID 3 FLAGS (\seen))`, `* 1 FETCH (UID 1 FLAGS (\answered))`}},
	} {
		if got := fetches(tc.r.ok("NOOP")); !slices.Equal(got, tc.want) {
			t.Fatalf("the updates a connection %s is told of: %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestStatusAnswersTheHighestModSeqWhenAsked(t *testing.T) {
	srv := StartCondStore(t, "Archive")
	threeMessages(t, srv)
	c := srv.Admin()
	data, err := c.Status(mailapi.Inbox, &imap.StatusOptions{NumMessages: true, HighestModSeq: true}).Wait()
	if err != nil {
		t.Fatal(err)
	}
	if data.NumMessages == nil || *data.NumMessages != 3 || data.HighestModSeq != 5 {
		t.Fatalf("STATUS of the inbox %+v", data)
	}
	r := dialRaw(t, srv)
	for _, tc := range []struct{ cmd, want string }{
		{"STATUS Archive (HIGHESTMODSEQ)", `* STATUS "Archive" (HIGHESTMODSEQ 1)`},
		{"STATUS INBOX (MESSAGES)", `* STATUS INBOX (MESSAGES 3)`},
	} {
		if got := r.ok(tc.cmd); !slices.Equal(got, []string{tc.want}) {
			t.Fatalf("%s answers %q, want %q", tc.cmd, got, tc.want)
		}
	}
}

func TestReadingABodyMarksItSeenUnderANewModSeq(t *testing.T) {
	srv := StartCondStore(t)
	threeMessages(t, srv)
	r := dialRaw(t, srv)
	r.ok("SELECT INBOX (CONDSTORE)")
	got := fetches(r.ok("UID FETCH 1 (BODY[HEADER.FIELDS (SUBJECT)])"))
	want := []string{
		"* 1 FETCH (UID 1 MODSEQ (6) FLAGS (\\seen) BODY[HEADER.FIELDS (\"SUBJECT\")] {15}\r\nSubject: m1\r\n\r\n)",
		"* 1 FETCH (UID 1 MODSEQ (6) FLAGS (\\seen))",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("reading a body answers %q, want %q", got, want)
	}
}

func TestALiteralThatLooksLikeAFetchIsLeftAsItIs(t *testing.T) {
	srv := StartCondStore(t)
	text := "* 1 FETCH (UID 1 FLAGS ())\r\n* OK [HIGHESTMODSEQ 99] fake"
	Append(t, srv.Admin(), mailapi.Inbox, RFC822("tricky", "t@x", "", text))
	r := dialRaw(t, srv)
	r.ok("SELECT INBOX (CONDSTORE)")
	got := fetches(r.ok("UID FETCH 1 (BODY.PEEK[TEXT])"))
	if len(got) != 1 || !strings.Contains(got[0], "\r\n"+text+"\r\n") || strings.Count(got[0], "MODSEQ (") != 1 {
		t.Fatalf("the literal came back as %q", got)
	}
}

func TestPipelinedCommandsAreAnsweredInTurn(t *testing.T) {
	srv := StartCondStore(t)
	threeMessages(t, srv)
	r := dialRaw(t, srv)
	if _, err := io.WriteString(r.c, "p1 SELECT INBOX (CONDSTORE)\r\np2 UID FETCH 1:* (UID) (CHANGEDSINCE 4)\r\n"); err != nil {
		t.Fatal(err)
	}
	if _, done := r.answer("p1"); !strings.HasPrefix(done, "OK") {
		t.Fatalf("the pipelined SELECT: %s", done)
	}
	if got, done := r.answer("p2"); !strings.HasPrefix(done, "OK") || !slices.Equal(fetches(got), []string{"* 2 FETCH (UID 2 MODSEQ (5))"}) {
		t.Fatalf("the pipelined FETCH answers %q, %s", got, done)
	}
}

func TestCommandsRecordsWhatEachConnectionSent(t *testing.T) {
	srv := StartCondStore(t)
	r := dialRaw(t, srv)
	r.ok("SELECT INBOX (CONDSTORE)")
	want := []Command{{Conn: 1, Line: fmt.Sprintf("LOGIN %q %q", mailtest.User, mailtest.Password)}, {Conn: 1, Line: "SELECT INBOX (CONDSTORE)"}}
	if got := srv.Commands(); !slices.Equal(got, want) {
		t.Fatalf("commands %+v, want %+v", got, want)
	}
}
