package mail

import (
	"context"
	"errors"
	"fmt"
	"html"
	"io"
	"iter"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/opstest"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/testhome"
	"github.com/stubbedev/lys/mail/mailapi"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

func TestImportingCostsNothing(t *testing.T) { testbuild.RequireNoInit(t) }

// fakeMail is two accounts, keeping in did what was asked of it.
type fakeMail struct {
	accounts []mailapi.Account
	files    map[string]string
	pages    map[string][]mailapi.Summary
	did      []string
	drafted  []mailapi.Draft
	arriving []mailapi.NewMailEvent
	counts   []mailapi.CountsEvent
	failure  error
}

func newFakeMail() *fakeMail {
	return &fakeMail{
		accounts: []mailapi.Account{
			{ID: "work", Name: "Work", Address: "ann@work.example", State: mailapi.StateOnline},
			{ID: "home", Name: "Home", Address: "ann@home.example", State: mailapi.StateFailed, Error: "wrong password"},
		},
		files: map[string]string{"2": "a report", "3": "another", "4": "a trap"},
		pages: map[string][]mailapi.Summary{
			"Drafts": {{ID: 21, Date: 1772623800, Account: "work", FromAddr: "ann@work.example", Subject: "Plans", Flags: []mailapi.Flag{mailapi.FlagSeen, mailapi.FlagDraft}}},
			"Unsent": {{ID: 22, Date: 1772710200, Account: "home", FromAddr: "ann@home.example", Subject: "Garden", Flags: []mailapi.Flag{mailapi.FlagSeen, mailapi.FlagDraft}}},
		},
	}
}

func (f *fakeMail) do(format string, args ...any) error {
	f.did = append(f.did, fmt.Sprintf(format, args...))
	return f.failure
}

func (f *fakeMail) Accounts(context.Context) ([]mailapi.Account, error) {
	return slices.Clone(f.accounts), f.failure
}

func (f *fakeMail) Folders(_ context.Context, account string) ([]mailapi.Folder, error) {
	if account == "home" {
		return []mailapi.Folder{{Name: mailapi.Inbox, Role: mailapi.RoleInbox}, {Name: "Unsent", Role: mailapi.RoleDrafts}}, f.failure
	}
	return []mailapi.Folder{
		{Name: mailapi.Inbox, Role: mailapi.RoleInbox, Unread: 3},
		{Name: "Sent"},
		{Name: "Sent Items", Role: mailapi.RoleSent},
		{Name: "Drafts", Role: mailapi.RoleDrafts},
	}, f.failure
}

func (f *fakeMail) Identities(context.Context) ([]mailapi.Identity, error) {
	return []mailapi.Identity{
		{Account: "work", Name: "Ann", Address: "ann@work.example", Signature: "Ann"},
		{Account: "home", Address: "ann@home.example"},
	}, f.failure
}

func (f *fakeMail) Sync(_ context.Context, account string) error { return f.do("sync %s", account) }

func summaries() []mailapi.Summary {
	return []mailapi.Summary{
		{ID: 12, Thread: 7, Date: 1772623800, Account: "work", Folder: mailapi.Inbox, FromName: "Bo", FromAddr: "bo@example.org", Subject: "The report", Snippet: "Here", Attachments: true},
		{ID: 11, Thread: 11, Date: 1772537400, Account: "home", Folder: mailapi.Inbox, FromAddr: "news@example.org", Subject: "News\x1b[2J", Flags: []mailapi.Flag{mailapi.FlagSeen, mailapi.FlagFlagged}},
	}
}

func (f *fakeMail) Inboxes(_ context.Context, only mailapi.Filter, after mailapi.Cursor, limit uint32) ([]mailapi.Summary, error) {
	return summaries(), f.do("inboxes %+v %+v %d", only, after, limit)
}

func (f *fakeMail) Page(_ context.Context, account, folder string, only mailapi.Filter, after mailapi.Cursor, limit uint32) ([]mailapi.Summary, error) {
	return f.pages[folder], f.do("page %s/%s %+v %+v %d", account, folder, only, after, limit)
}

func (f *fakeMail) Search(_ context.Context, terms string, only mailapi.Filter, before int64, limit uint32) ([]mailapi.Summary, error) {
	return summaries()[:1], f.do("search %q %+v %d %d", terms, only, before, limit)
}

func (f *fakeMail) Thread(_ context.Context, thread int64, limit uint32) ([]mailapi.Summary, error) {
	return summaries()[:1], f.do("thread %d %d", thread, limit)
}

func (f *fakeMail) Envelope(_ context.Context, message int64) (mailapi.Envelope, error) {
	if message != 12 {
		return mailapi.Envelope{}, fmt.Errorf("the envelope of message %d: %w", message, mailapi.ErrNoSuchMessage)
	}
	return mailapi.Envelope{
		ID: 12, Thread: 7, Account: "work", Folder: mailapi.Inbox, Date: 1772623800, Subject: "The report", MessageID: "a@example.org", Size: 900,
		From: mailapi.Address{Name: "Bo", Addr: "bo@example.org"}, To: []mailapi.Address{{Addr: "ann@work.example"}, {Name: "Cy, Jr", Addr: "cy@example.org"}},
	}, f.failure
}

func (f *fakeMail) Body(_ context.Context, message int64) (mailapi.Body, error) {
	if message != 12 {
		return mailapi.Body{Text: "Nothing else."}, f.failure
	}
	return mailapi.Body{
		Text: "Here it is.\r\n\r\n\x1b]0;owned\aBo\n", HTML: "<p>Here it is.",
		Attachments: []mailapi.Attachment{
			{Part: "2", Type: mediatype.PDF, Name: "report.pdf", Size: 8},
			{Part: "3", Type: mediatype.PDF, Name: "report.pdf", Size: 7},
			{Part: "4", Type: mediatype.Text, Name: "../../.profile", Size: 6},
		},
	}, f.failure
}

func handed(text string) (*os.File, error) {
	r, w, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	_, err = io.WriteString(w, text)
	return r, errors.Join(err, w.Close())
}

func (f *fakeMail) Source(context.Context, int64) (*os.File, error) {
	if f.failure != nil {
		return nil, f.failure
	}
	return handed("Subject: The report\r\n\r\nHere it is.\r\n")
}

func (f *fakeMail) Attachment(_ context.Context, _ int64, part string) (*os.File, error) {
	if f.failure != nil {
		return nil, f.failure
	}
	return handed(f.files[part])
}

func (f *fakeMail) Display(context.Context, int64) (mailapi.Shown, error) {
	message, err := handed("without")
	return mailapi.Shown{Message: message, Remote: []string{"https://example.org/a.png"}}, errors.Join(err, f.failure)
}

func (f *fakeMail) DisplayWithRemote(context.Context, int64) (mailapi.Shown, error) {
	message, err := handed("with")
	return mailapi.Shown{Message: message, Remote: []string{}}, errors.Join(err, f.failure)
}

func (f *fakeMail) Draft(_ context.Context, message int64) (mailapi.Resumed, error) {
	return mailapi.Resumed{
		Draft: mailapi.Draft{
			Account: "work", From: "ann@work.example", To: []mailapi.Address{{Name: "Bo", Addr: "bo@example.org"}},
			Bcc: []mailapi.Address{{Addr: "di@example.org"}}, Subject: "Plans", Text: "So far.\r\n", Replaces: message,
		},
		Attachments: []mailapi.Attachment{{Part: "2", Type: mediatype.PDF, Name: "plan.pdf", Size: 8}},
	}, f.failure
}

func (f *fakeMail) SaveDraft(_ context.Context, d mailapi.Draft) (mailapi.Saved, error) {
	f.drafted = append(f.drafted, d)
	return mailapi.Saved{ID: 23, Problems: []string{"the old one is still there"}}, f.failure
}

func (f *fakeMail) SignIn(_ context.Context, account string) (string, error) {
	return "https://login.example/" + account, f.do("sign in %s", account)
}

func each[T any](events []T, failure error) iter.Seq2[T, error] {
	return func(yield func(T, error) bool) {
		for _, event := range events {
			if !yield(event, nil) {
				return
			}
		}
		if failure != nil {
			var none T
			yield(none, failure)
		}
	}
}

func (f *fakeMail) NewMail(context.Context) iter.Seq2[mailapi.NewMailEvent, error] {
	return each(f.arriving, f.failure)
}

func (f *fakeMail) Counts(context.Context) iter.Seq2[mailapi.CountsEvent, error] {
	return each(f.counts, f.failure)
}

func (f *fakeMail) MarkRead(_ context.Context, messages []int64, read bool) error {
	return f.do("read %v %t", messages, read)
}

func (f *fakeMail) Flag(_ context.Context, messages []int64, flagged bool) error {
	return f.do("flag %v %t", messages, flagged)
}

func moved(messages []int64) []mailapi.Moved {
	out := make([]mailapi.Moved, len(messages))
	for i, message := range messages {
		out[i] = mailapi.Moved{ID: message + 100, From: mailapi.Inbox}
	}
	return out
}

func (f *fakeMail) Move(_ context.Context, messages []int64, folder string) ([]mailapi.Moved, error) {
	return moved(messages), f.do("move %v to folder %s", messages, folder)
}

func (f *fakeMail) MoveTo(_ context.Context, messages []int64, role mailapi.Role) ([]mailapi.Moved, error) {
	return moved(messages), f.do("move %v to role %s", messages, role)
}

func (f *fakeMail) Delete(_ context.Context, messages []int64) error {
	return f.do("delete %v", messages)
}

func (f *fakeMail) Send(_ context.Context, d mailapi.Draft) ([]string, error) {
	f.drafted = append(f.drafted, d)
	files := make([]string, len(d.Files))
	for i, file := range d.Files {
		files[i] = file.Name + " " + file.Type
	}
	return []string{"the copy was not kept"}, f.do("send %s %s to %v cc %v bcc %v %q %q %q", d.Account, d.From, d.To, d.Cc, d.Bcc, d.Subject, d.Text, files)
}

type fakeWindow struct {
	did     []string
	failure error
}

func (w *fakeWindow) do(format string, args ...any) error {
	w.did = append(w.did, fmt.Sprintf(format, args...))
	return w.failure
}

func (w *fakeWindow) Open(_ context.Context, message int64, token string) error {
	return w.do("open %d %q", message, token)
}

func (w *fakeWindow) Answer(_ context.Context, how mailapi.Answer, message int64, token string) error {
	return w.do("%s %d %q", how.Method(), message, token)
}

func (w *fakeWindow) Compose(_ context.Context, m mailapi.NewMessage, token string) error {
	files := make([]string, len(m.Files))
	for i, file := range m.Files {
		files[i] = file.Name
	}
	return w.do("compose %q %q %q %q", m.To, m.Body, files, token)
}

func on(f *fakeMail, w *fakeWindow) op.Noun {
	return noun(clitest.Service[mailbox](f), clitest.Service[window](w))
}

func inUTC(t *testing.T) {
	t.Helper()
	before := time.Local
	time.Local = time.UTC
	t.Cleanup(func() { time.Local = before })
}

const (
	firstRow  = "12\t2026-03-04 11:30\tBo\tThe report\tunread, attachments\n"
	secondRow = "11\t2026-03-03 11:30\tnews@example.org\tNews[2J\tflagged\n"
	garden    = "22\t2026-03-05 11:30\tann@home.example\tGarden\t\n"
	plans     = "21\t2026-03-04 11:30\tann@work.example\tPlans\t\n"
	firstJSON = `{"id":12,"thread":7,"account":"work","date":"2026-03-04T11:30:00Z","from":{"name":"Bo","addr":"bo@example.org"},"subject":"The report","snippet":"Here","unread":true,"flagged":false,"attachments":true}`
)

func help(verb string) string {
	return "Run 'lysctl mail " + verb + " --help' for how to use it.\n"
}

func TestCommands(t *testing.T) {
	inUTC(t)
	report := filepath.Join(t.TempDir(), "report.html")
	if err := os.WriteFile(report, []byte("<p>"), 0o600); err != nil {
		t.Fatal(err)
	}
	const anything = "{Read:0 Flagged:false Attachments:false Since:0 Before:0}"
	const newest = "{Date:0 ID:0}"
	for _, tc := range []struct {
		args []string
		want clitest.Outcome
		did  []string
	}{
		{[]string{"accounts"}, clitest.Outcome{Out: "Work\tann@work.example\tonline\twork\t\nHome\tann@home.example\tfailed\thome\twrong password\n"}, nil},
		{[]string{"folders"}, clitest.Outcome{Out: "INBOX\t3\tinbox\twork\nSent\t0\t\twork\nSent Items\t0\tsent\twork\nDrafts\t0\tdrafts\twork\nINBOX\t0\tinbox\thome\nUnsent\t0\tdrafts\thome\n"}, nil},
		{[]string{"folders", "ann@home.example", "--json"}, clitest.Outcome{Out: `[{"account":"home","name":"INBOX","role":"inbox","delim":"","unread":0},{"account":"home","name":"Unsent","role":"drafts","delim":"","unread":0}]` + "\n"}, nil},
		{[]string{"folders", "play"}, clitest.Outcome{Status: 1, Err: "lysctl mail folders: the fake service: no account is called \"play\"\n"}, nil},
		{[]string{"identities"}, clitest.Outcome{Out: "ann@work.example\tAnn\twork\nann@home.example\t\thome\n"}, nil},
		{[]string{"sync"}, clitest.Outcome{Out: "work, home\tlooking for new mail\n"}, []string{"sync work", "sync home"}},
		{[]string{"sync", "HOME", "--json"}, clitest.Outcome{Out: `{"accounts":["home"]}` + "\n"}, []string{"sync home"}},

		{[]string{"sign-in", "home"}, clitest.Outcome{Out: "https://login.example/home\n"}, []string{"sign in home"}},
		{[]string{"sign-in", "Home", "--json"}, clitest.Outcome{Out: `{"account":"home","address":"https://login.example/home"}` + "\n"}, []string{"sign in home"}},
		{[]string{"sign-in", "play"}, clitest.Outcome{Status: 1, Err: "lysctl mail sign-in: the fake service: no account is called \"play\"\n"}, nil},

		{[]string{"drafts"}, clitest.Outcome{Out: garden + plans}, []string{"page work/Drafts " + anything + " " + newest + " 20", "page home/Unsent " + anything + " " + newest + " 20"}},
		{[]string{"drafts", "-n", "1"}, clitest.Outcome{Out: garden}, []string{"page work/Drafts " + anything + " " + newest + " 1", "page home/Unsent " + anything + " " + newest + " 1"}},
		{[]string{"drafts", "work", "--before", "12"}, clitest.Outcome{Out: plans}, []string{"page work/Drafts " + anything + " {Date:1772623800 ID:12} 20"}},
		{[]string{"draft", "21"}, clitest.Outcome{Out: "From\tann@work.example\nTo\tBo <bo@example.org>\nCc\t\nBcc\tdi@example.org\nSubject\tPlans\nSo far.\n2\tplan.pdf\t8 B\n"}, nil},

		{[]string{"list"}, clitest.Outcome{Out: firstRow + secondRow}, []string{"inboxes " + anything + " " + newest + " 20"}},
		{[]string{"list", "--unread", "--flagged", "--attachments", "-n", "5", "--before", "12"}, clitest.Outcome{Out: firstRow + secondRow}, []string{"inboxes {Read:1 Flagged:true Attachments:true Since:0 Before:0} {Date:1772623800 ID:12} 5"}},
		{[]string{"list", "--account", "home"}, clitest.Outcome{Err: "There are no messages.\n"}, []string{"page home/INBOX " + anything + " " + newest + " 20"}},
		{[]string{"list", "Sent", "-a", "work"}, clitest.Outcome{Err: "There are no messages.\n"}, []string{"page work/Sent " + anything + " " + newest + " 20"}},
		{[]string{"list", "sent", "-a", "work", "--json"}, clitest.Outcome{Out: "[]\n"}, []string{"page work/Sent Items " + anything + " " + newest + " 20"}},
		{[]string{"list", "sent"}, clitest.Outcome{Status: 2, Err: "lysctl mail list: there are 2 accounts; name the one that is meant\n" + help("list")}, nil},
		{[]string{"list", "sent", "-a", "home"}, clitest.Outcome{Status: 1, Err: "lysctl mail list: the fake service: account home has no folder called \"sent\"\n"}, nil},
		{[]string{"list", "--before", "9"}, clitest.Outcome{Status: 1, Err: "lysctl mail list: the fake service: the envelope of message 9: no such message\n"}, nil},
		{[]string{"search", "the", "report", "--before", "40"}, clitest.Outcome{Out: firstRow}, []string{`search "the report" ` + anything + " 40 20"}},
		{[]string{"thread", "12", "--json"}, clitest.Outcome{Out: "[" + firstJSON + "]\n"}, []string{"thread 7 100"}},
		{[]string{"show", "12"}, clitest.Outcome{Out: "From\tBo <bo@example.org>\nTo\tann@work.example, \"Cy, Jr\" <cy@example.org>\nCc\t\nDate\t2026-03-04 11:30\nFolder\twork/INBOX\nSubject\tThe report\nHere it is.\n\n]0;ownedBo\n2\treport.pdf\t8 B\n3\treport.pdf\t7 B\n4\tprofile\t6 B\n"}, nil},
		{[]string{"envelope", "12"}, clitest.Outcome{Out: "From\tBo <bo@example.org>\nTo\tann@work.example, \"Cy, Jr\" <cy@example.org>\nCc\t\nDate\t2026-03-04 11:30\nFolder\twork/INBOX\nSubject\tThe report\n"}, nil},
		{[]string{"display", "12"}, clitest.Outcome{Out: "without"}, nil},
		{[]string{"display", "12", "--json"}, clitest.Outcome{Out: `{"text":"without","remote":["https://example.org/a.png"]}` + "\n"}, nil},
		{[]string{"display", "12", "--remote"}, clitest.Outcome{Out: "with"}, nil},
		{[]string{"attachment", "12", "2"}, clitest.Outcome{Out: "a report"}, nil},
		{[]string{"raw", "12"}, clitest.Outcome{Out: "Subject: The report\r\n\r\nHere it is.\r\n"}, nil},

		{[]string{"mark", "read", "12", "11"}, clitest.Outcome{Out: "2 messages marked read\n"}, []string{"read [12 11] true"}},
		{[]string{"mark", "unread", "12"}, clitest.Outcome{Out: "1 message marked unread\n"}, []string{"read [12] false"}},
		{[]string{"mark", "flagged", "12", "--json"}, clitest.Outcome{Out: `{"messages":[12],"mark":"flagged"}` + "\n"}, []string{"flag [12] true"}},
		{[]string{"mark", "unflagged", "12"}, clitest.Outcome{Out: "1 message marked unflagged\n"}, []string{"flag [12] false"}},
		{[]string{"archive", "12"}, clitest.Outcome{Out: "1 message moved to archive\n"}, []string{"move [12] to role archive"}},
		{[]string{"trash", "12", "11"}, clitest.Outcome{Out: "2 messages moved to trash\n"}, []string{"move [12 11] to role trash"}},
		{[]string{"junk", "12"}, clitest.Outcome{Out: "1 message moved to junk\n"}, []string{"move [12] to role junk"}},
		{[]string{"move", "Sent", "12", "--json"}, clitest.Outcome{Out: `{"folder":"Sent","messages":[{"id":112,"from":"INBOX"}]}` + "\n"}, []string{"move [12] to folder Sent"}},
		{[]string{"delete", "12"}, clitest.Outcome{Status: 2, Err: "lysctl mail delete: Delete 1 message for good? There is nobody to ask; --yes says yes\n" + help("delete")}, nil},
		{[]string{"delete", "12", "--yes"}, clitest.Outcome{Out: "1 message deleted\n"}, []string{"delete [12]"}},

		{
			[]string{"send", "Bo <bo@example.org>", "--cc", "cy@example.org", "--bcc", "di@example.org", "-s", "Hi", "-t", "There", "--attach", report, "--yes"},
			clitest.Outcome{Out: "sent\tBo <bo@example.org>, cy@example.org, di@example.org\nthe copy was not kept\n"},
			[]string{`send work ann@work.example to [{Bo bo@example.org}] cc [{ cy@example.org}] bcc [{ di@example.org}] "Hi" "There" ["report.html text/html; charset=utf-8"]`},
		},
		{
			[]string{"send", "bo@example.org", "--from", "Ann@Home.example", "--yes", "--json"},
			clitest.Outcome{Out: `{"from":"ann@home.example","to":[{"name":"","addr":"bo@example.org"}],"subject":"","problems":["the copy was not kept"]}` + "\n"},
			[]string{`send home ann@home.example to [{ bo@example.org}] cc [] bcc [] "" "" []`},
		},
		{[]string{"send", "bo@example.org", "-s", "Hi"}, clitest.Outcome{Status: 2, Err: "lysctl mail send: Send \"Hi\" to bo@example.org? There is nobody to ask; --yes says yes\n" + help("send")}, nil},
		{[]string{"send", "bo@example.org", "--from", "eve@example.org", "--yes"}, clitest.Outcome{Status: 1, Err: "lysctl mail send: the fake service: no account sends from \"eve@example.org\"\n"}, nil},
	} {
		t.Run(strings.Join(tc.args[:min(2, len(tc.args))], " "), func(t *testing.T) {
			fake, window := newFakeMail(), &fakeWindow{}
			got := clitest.Run(on(fake, window), append([]string{"mail"}, tc.args...)...)
			if got != tc.want {
				t.Errorf("%q:\n got %+v\nwant %+v", tc.args, got, tc.want)
			}
			if !slices.Equal(fake.did, tc.did) || window.did != nil {
				t.Errorf("%q did %q and %q in the window, want %q", tc.args, fake.did, window.did, tc.did)
			}
		})
	}
}

func TestCommandsOfTheMailClient(t *testing.T) {
	report := filepath.Join(t.TempDir(), "report.html")
	if err := os.WriteFile(report, []byte("<p>"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		args []string
		did  string
	}{
		{[]string{"open", "12"}, `open 12 ""`},
		{[]string{"reply", "12"}, `Reply 12 ""`},
		{[]string{"reply", "12", "--all"}, `ReplyAll 12 ""`},
		{[]string{"forward", "12"}, `Forward 12 ""`},
		{[]string{"compose"}, `compose [] "" [] ""`},
		{[]string{"compose", "Cy Jr <cy@example.org>", "bo@example.org", "--text", "Hi", "--attach", report}, `compose ["Cy Jr <cy@example.org>" "bo@example.org"] "Hi" ["report.html"] ""`},
	} {
		window := &fakeWindow{}
		got := clitest.Run(on(newFakeMail(), window), append([]string{"mail"}, tc.args...)...)
		if want := (clitest.Outcome{Out: "opened in the mail client\n"}); got != want || !slices.Equal(window.did, []string{tc.did}) {
			t.Errorf("%q: got %+v and %q, want %+v and %q", tc.args, got, window.did, want, tc.did)
		}
		window.failure = errors.New("no window")
		got = clitest.Run(on(newFakeMail(), window), append([]string{"mail"}, tc.args...)...)
		if want := (clitest.Outcome{Status: 1, Err: "lysctl mail " + tc.args[0] + ": the fake service: no window\n"}); got != want {
			t.Errorf("%q with a client that fails: got %+v, want %+v", tc.args, got, want)
		}
	}
}

func TestAnAddressOrAFileThatIsNoneSendsNothing(t *testing.T) {
	for _, args := range [][]string{
		{"send", "bo", "--yes"},
		{"send", "bo@example.org, cy@example.org", "--yes"},
		{"send", "", "--yes"},
		{"send", "bo@example.org", "--html", "<p>Hi", "--yes"},
		{"save-draft", "bo"},
		{"save-draft", "--html", "<p>Hi"},
		{"save-draft", "--from", "eve@example.org"},
		{"send-reply", "12", "--from", "eve@example.org", "--yes"},
		{"send-reply", "12", "--attach", filepath.Join(t.TempDir(), "gone.pdf"), "--yes"},
		{"send-reply", "9", "--yes"},
		{"send-forward", "12", "--yes"},
		{"send", "bo@example.org", "--attach", filepath.Join(t.TempDir(), "gone.pdf"), "--yes"},
		{"compose", "bo"},
		{"compose", "--attach", filepath.Join(t.TempDir(), "gone.pdf")},
	} {
		fake, window := newFakeMail(), &fakeWindow{}
		got := clitest.Run(on(fake, window), append([]string{"mail"}, args...)...)
		if got.Status == 0 || got.Err == "" || fake.did != nil || window.did != nil {
			t.Errorf("%q: got %+v, and did %q and %q", args, got, fake.did, window.did)
		}
	}
}

func TestSaveKeepsWhatIsThere(t *testing.T) {
	dir := t.TempDir()
	run := func(args ...string) clitest.Outcome {
		return clitest.Run(on(newFakeMail(), &fakeWindow{}), append([]string{"mail", "save"}, args...)...)
	}
	path := func(name string) string { return filepath.Join(dir, name) }
	for _, tc := range []struct {
		args []string
		want clitest.Outcome
	}{
		{[]string{"12"}, clitest.Outcome{Out: path("report.pdf") + "\t8 B\n" + path("report (2).pdf") + "\t7 B\n" + path("profile") + "\t6 B\n"}},
		{[]string{"12", "3", "--json"}, clitest.Outcome{Out: `[{"path":"` + path("report (3).pdf") + `","part":"3","type":"application/pdf","size":7}]` + "\n"}},
		{[]string{"12", "9"}, clitest.Outcome{Status: 1, Err: "lysctl mail save: the fake service: message 12 has no attachment \"9\"\n"}},
		{[]string{"11"}, clitest.Outcome{Status: 1, Err: "lysctl mail save: the fake service: message 11 has no attachments\n"}},
	} {
		if got := run(append(tc.args, "--into", dir)...); got != tc.want {
			t.Errorf("%q:\n got %+v\nwant %+v", tc.args, got, tc.want)
		}
	}
	for name, want := range map[string]string{"report.pdf": "a report", "report (2).pdf": "another", "report (3).pdf": "another", "profile": "a trap"} {
		if got, err := os.ReadFile(path(name)); err != nil || string(got) != want {
			t.Errorf("%s holds %q, %v; want %q", name, got, err, want)
		}
	}
	if got := run("12", "--into", path("gone")); got.Status != 1 || got.Out != "" {
		t.Errorf("saving to a folder that is not there: %+v", got)
	}
}

func TestSaveTellsTheFilesItMakes(t *testing.T) {
	for args, want := range map[string][]string{
		`{"message":12,"into":"/srv/../a"}`:       {"/a/report.pdf", "/a/report.pdf", "/a/profile"},
		`{"message":12,"part":["4"],"into":"/a"}`: {"/a/profile"},
		`{"message":12,"part":["9"],"into":"/a"}`: nil,
	} {
		fake := newFakeMail()
		if got, err := opstest.Files(t, on(fake, &fakeWindow{}), "save", args); !slices.Equal(got.Changes, want) || (err != nil) != (want == nil) {
			t.Errorf("%s: %q, %v, want %q", args, got, err, want)
		}
	}
}

func TestAnAttachedFileIsRead(t *testing.T) {
	for verb, args := range map[string]string{
		"send":         `"to":["ann@example.org"]`,
		"send-reply":   `"message":12`,
		"send-forward": `"message":12,"to":["ann@example.org"]`,
		"save-draft":   `"to":["ann@example.org"]`,
		"compose":      `"to":["ann@example.org"]`,
	} {
		for attached, want := range map[string][]string{"": nil, `,"attach":["/srv/../a","/b"]`: {"/a", "/b"}} {
			got, err := opstest.Files(t, on(newFakeMail(), &fakeWindow{}), verb, "{"+args+attached+"}")
			if err != nil || !slices.Equal(got.Reads, want) || len(got.Changes) > 0 {
				t.Errorf("%s with %q touches %q, %v, want %q read", verb, attached, got, err, want)
			}
		}
	}
}

func TestEveryCommandReportsAFailure(t *testing.T) {
	for _, args := range [][]string{
		{"accounts"},
		{"folders"},
		{"identities"},
		{"sync"},
		{"list"},
		{"list", "-a", "work"},
		{"search", "x"},
		{"thread", "12"},
		{"show", "12"},
		{"raw", "12"},
		{"envelope", "12"},
		{"display", "12"},
		{"display", "12", "--remote"},
		{"attachment", "12", "2"},
		{"save", "12"},
		{"sign-in", "work"},
		{"drafts"},
		{"draft", "21"},
		{"save-draft", "bo@example.org"},
		{"send-reply", "12", "--yes"},
		{"send-forward", "12", "bo@example.org", "--yes"},
		{"watch"},
		{"watch-unread"},
		{"mark", "read", "12"},
		{"mark", "flagged", "12"},
		{"archive", "12"},
		{"move", "Sent", "12"},
		{"delete", "12", "--yes"},
		{"send", "bo@example.org", "--yes"},
	} {
		fake := newFakeMail()
		fake.failure = errors.New("no store")
		got := clitest.Run(on(fake, &fakeWindow{}), append([]string{"mail"}, args...)...)
		if want := (clitest.Outcome{Status: 1, Err: "lysctl mail " + args[0] + ": the fake service: no store\n"}); got != want {
			t.Errorf("%q: got %+v, want %+v", args, got, want)
		}
	}
}

func TestOneAccountNeedsNoNaming(t *testing.T) {
	fake := newFakeMail()
	fake.accounts = fake.accounts[:1]
	if got := clitest.Run(on(fake, nil), "mail", "list", "sent"); got.Status != 0 || len(fake.did) != 1 || !strings.HasPrefix(fake.did[0], "page work/Sent Items ") {
		t.Errorf("got %+v, did %q", got, fake.did)
	}
	fake.accounts = nil
	if got := clitest.Run(on(fake, nil), "mail", "list", "sent"); got.Status != 1 || !strings.Contains(got.Err, "no mail account is set up") {
		t.Errorf("without an account: %+v", got)
	}
}

func TestAPersonIsAskedBeforeMailGoesOut(t *testing.T) {
	for _, tc := range []struct {
		answer string
		sent   bool
	}{{"y\n", true}, {"n\n", false}, {"\n", false}} {
		fake := newFakeMail()
		console := clitest.Console{Input: tc.answer, Interactive: true}
		got := console.Run(on(fake, nil), "mail", "send", "bo@example.org", "-s", "Hi")
		if !strings.HasPrefix(got.Err, `Send "Hi" to bo@example.org? `) || (len(fake.did) == 1) != tc.sent {
			t.Errorf("answer %q: %+v, did %q", tc.answer, got, fake.did)
		}
	}
}

func TestCompletions(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"folders", ""}, "work\tWork\nhome\tHome\n:4\n"},
		{[]string{"list", ""}, "INBOX\twork\nSent\twork\nSent Items\twork\nDrafts\twork\nINBOX\thome\nUnsent\thome\n:4\n"},
		{[]string{"list", "--account", "home", ""}, "INBOX\thome\nUnsent\thome\n:4\n"},
		{[]string{"show", ""}, "12\tBo: The report\n11\tnews@example.org: News[2J\n:4\n"},
		{[]string{"save", "12", ""}, "2\treport.pdf\n3\treport.pdf\n4\t../../.profile\n:4\n"},
		{[]string{"mark", ""}, "read\nunread\nflagged\nunflagged\n:4\n"},
		{[]string{"attachment", "12", ""}, "2\treport.pdf\n3\treport.pdf\n4\t../../.profile\n:4\n"},
		{[]string{"draft", ""}, "22\tGarden\n21\tPlans\n:4\n"},
		{[]string{"send", "--from", ""}, "ann@work.example\tAnn\nann@home.example\n:4\n"},
	} {
		got := clitest.Run(on(newFakeMail(), nil), append([]string{"__complete", "mail"}, tc.args...)...)
		if got.Out != tc.want {
			t.Errorf("%q: got %q, want %q", tc.args, got.Out, tc.want)
		}
	}
}

func TestOnATerminal(t *testing.T) {
	inUTC(t)
	for _, args := range [][]string{{"accounts"}, {"list"}, {"show", "12"}, {"draft", "21"}} {
		got := clitest.Terminal.Run(on(newFakeMail(), nil), append([]string{"mail"}, args...)...)
		clitest.Golden(t, args[0]+".golden", got.Out)
	}
}

func TestWhatIsWrittenReachesTheService(t *testing.T) {
	inUTC(t)
	const quote = "On 2026-03-04 11:30, Bo wrote:\n> Here it is.\n>\n> \x1b]0;owned\aBo\n"
	const forwarded = "-------- Forwarded Message --------\nSubject: The report\nDate: 2026-03-04 11:30\nFrom: Bo <bo@example.org>\n" +
		"To: ann@work.example, \"Cy, Jr\" <cy@example.org>\n\nHere it is.\n\n\x1b]0;owned\aBo\n"
	const signature = "\n-- \nAnn\n"
	bo, cy := mailapi.Address{Name: "Bo", Addr: "bo@example.org"}, mailapi.Address{Name: "Cy, Jr", Addr: "cy@example.org"}
	parts := []mailapi.Part{{Message: 12, Part: "2"}, {Message: 12, Part: "3"}, {Message: 12, Part: "4"}}
	for _, tc := range []struct {
		args []string
		out  string
		want mailapi.Draft
	}{
		{
			[]string{"send-reply", "12", "-t", "Thanks.", "--yes"},
			"sent\tBo <bo@example.org>\nthe copy was not kept\n",
			mailapi.Draft{Account: "work", From: "ann@work.example", To: []mailapi.Address{bo}, Subject: "Re: The report", Text: "Thanks.\n\n" + quote + signature, Reply: 12},
		},
		{
			[]string{"send-reply", "12", "--all", "--html", "<p>Thanks.</p>", "-t", "Thanks.", "--from", "ann@home.example", "--yes"},
			"sent\tBo <bo@example.org>, \"Cy, Jr\" <cy@example.org>\nthe copy was not kept\n",
			mailapi.Draft{
				Account: "home", From: "ann@home.example", To: []mailapi.Address{bo}, Cc: []mailapi.Address{cy}, Subject: "Re: The report", Text: "Thanks.\n\n" + quote, Reply: 12,
				HTML: `<p>Thanks.</p><br><div style="white-space: pre-wrap">` + html.EscapeString(quote) + "</div>",
			},
		},
		{
			[]string{"send-forward", "12", "di@example.org", "--yes"},
			"sent\tdi@example.org\nthe copy was not kept\n",
			mailapi.Draft{Account: "work", From: "ann@work.example", To: []mailapi.Address{{Addr: "di@example.org"}}, Subject: "Fwd: The report", Text: forwarded + signature, Parts: parts},
		},
		{
			[]string{"send", "di@example.org", "-t", "Hi", "--html", "<b>Hi</b>", "--reply", "12", "--replaces", "21", "--yes"},
			"sent\tdi@example.org\nthe copy was not kept\n",
			mailapi.Draft{Account: "work", From: "ann@work.example", To: []mailapi.Address{{Addr: "di@example.org"}}, Text: "Hi", HTML: "<b>Hi</b>", Reply: 12, Replaces: 21},
		},
		{
			[]string{"save-draft", "--subject", "Later", "--replaces", "21"},
			"saved\t23\nthe old one is still there\n",
			mailapi.Draft{Account: "work", From: "ann@work.example", Subject: "Later", Replaces: 21},
		},
	} {
		fake := newFakeMail()
		got := clitest.Run(on(fake, nil), append([]string{"mail"}, tc.args...)...)
		if want := (clitest.Outcome{Out: tc.out}); got != want {
			t.Errorf("%q: got %+v, want %+v", tc.args, got, want)
		}
		if len(fake.drafted) != 1 || fmt.Sprintf("%+v", fake.drafted[0]) != fmt.Sprintf("%+v", tc.want) {
			t.Errorf("%q handed over\n%+v, want\n%+v", tc.args, fake.drafted, tc.want)
		}
	}
}

func TestAnAnswerIsAskedForBeforeItGoesOut(t *testing.T) {
	for _, tc := range []struct {
		args []string
		asks string
	}{
		{[]string{"send-reply", "12"}, "Send a reply to message 12?"},
		{[]string{"send-reply", "12", "--all"}, "Send a reply to everybody message 12 went to?"},
		{[]string{"send-forward", "12", "bo@example.org"}, "Forward message 12 to bo@example.org?"},
	} {
		fake := newFakeMail()
		got := clitest.Run(on(fake, nil), append([]string{"mail"}, tc.args...)...)
		if got.Status != 2 || !strings.Contains(got.Err, tc.asks) || fake.drafted != nil {
			t.Errorf("%q: got %+v, sent %+v; want it to ask %q", tc.args, got, fake.drafted, tc.asks)
		}
	}
}

func TestWatches(t *testing.T) {
	inUTC(t)
	fake := newFakeMail()
	fake.arriving = []mailapi.NewMailEvent{{Account: "work", Folder: mailapi.Inbox, Messages: summaries()[:1]}, {Account: "home", Folder: "Lists", Messages: summaries()[1:]}}
	fake.counts = []mailapi.CountsEvent{{Account: "work", Folder: mailapi.Inbox, Unread: 4}, {Account: "work", Folder: mailapi.Inbox, Unread: 3}}
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"watch"}, "12\t2026-03-04 11:30\tBo\tThe report\twork/INBOX\n11\t2026-03-03 11:30\tnews@example.org\tNews[2J\thome/Lists\n"},
		{[]string{"watch-unread"}, "4\twork/INBOX\n3\twork/INBOX\n"},
		{[]string{"watch-unread", "--json"}, `{"account":"work","folder":"INBOX","unread":4}` + "\n" + `{"account":"work","folder":"INBOX","unread":3}` + "\n"},
	} {
		if got := clitest.Run(on(fake, nil), append([]string{"mail"}, tc.args...)...); got != (clitest.Outcome{Out: tc.want}) {
			t.Errorf("%q: got %+v, want %q", tc.args, got, tc.want)
		}
	}
}

func TestStandardInputIsOneValue(t *testing.T) {
	console := clitest.Console{Input: "<p>Hi"}
	fake := newFakeMail()
	got := console.Run(on(fake, nil), "mail", "save-draft", "--text", "Hi", "--html", "-")
	if got.Status != 0 || len(fake.drafted) != 1 || fake.drafted[0].HTML != "<p>Hi" {
		t.Errorf("a page from standard input: %+v, saved %+v", got, fake.drafted)
	}
	fake = newFakeMail()
	got = console.Run(on(fake, nil), "mail", "save-draft", "--text", "-", "--html", "-")
	want := clitest.Outcome{Status: 2, Err: "lysctl mail save-draft: --html: standard input was read for another value already\n" + help("save-draft")}
	if got != want || fake.drafted != nil {
		t.Errorf("two values from standard input: %+v, saved %+v; want %+v", got, fake.drafted, want)
	}
}
