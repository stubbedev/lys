package mailbus_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/mail/account"
	"github.com/stubbedev/lys/mail/body"
	"github.com/stubbedev/lys/mail/imapsync"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/mail/store"
)

type remoteFake struct{}

func (remoteFake) Fetch(_ context.Context, urls []string) ([]body.Resource, error) {
	var out []body.Resource
	var errs []string
	for _, u := range urls {
		if !strings.HasSuffix(u, ".png") {
			errs = append(errs, "fetch "+u+": 404 Not Found")
			continue
		}
		out = append(out, body.Resource{URL: u, Type: mediatype.PNG, Data: []byte("\x89PNG\r\n\x1a\n")})
	}
	if len(errs) > 0 {
		return out, fmt.Errorf("%s", strings.Join(errs, "; "))
	}
	return out, nil
}

func subjects(list []mailapi.Summary) []string {
	out := make([]string, len(list))
	for i, m := range list {
		out[i] = m.Subject
	}
	return out
}

func TestPagesOfAFolderAndOfEveryInboxFollowTheirCursor(t *testing.T) {
	f := newFixture(t)
	c := mailapi.NewClient(f.client)
	ctx := context.Background()
	first, err := c.Page(ctx, "work", account.Inbox, mailapi.Filter{}, mailapi.Cursor{}, 3)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"subject 4", "subject 3", "subject 2"}; !slices.Equal(subjects(first), want) {
		t.Fatalf("first page %v, want %v", subjects(first), want)
	}
	rest, err := c.Page(ctx, "work", account.Inbox, mailapi.Filter{}, mailapi.After(first[2]), 3)
	if err != nil || !slices.Equal(subjects(rest), []string{"subject 1"}) {
		t.Fatalf("second page %v %v", subjects(rest), err)
	}
	all, err := c.Inboxes(ctx, mailapi.Filter{}, mailapi.Cursor{}, 10)
	if err != nil || !slices.Equal(subjects(all), []string{"subject 4", "subject 3", "subject 2", "subject 1"}) {
		t.Fatalf("every inbox %v %v", subjects(all), err)
	}
	after, err := c.Inboxes(ctx, mailapi.Filter{}, mailapi.After(all[1]), 10)
	if err != nil || !slices.Equal(subjects(after), []string{"subject 2", "subject 1"}) {
		t.Fatalf("every inbox after the second %v %v", subjects(after), err)
	}
	unread, err := c.Inboxes(ctx, mailapi.Filter{Read: mailapi.ReadUnread}, mailapi.Cursor{}, 10)
	if err != nil || !slices.Equal(subjects(unread), []string{"subject 3", "subject 1"}) {
		t.Fatalf("every inbox unread %v %v", subjects(unread), err)
	}
	attached, err := c.Page(ctx, "work", account.Inbox, mailapi.Filter{Attachments: true, Since: first[1].Date}, mailapi.Cursor{}, 10)
	if err != nil || !slices.Equal(subjects(attached), []string{"subject 3"}) {
		t.Fatalf("the inbox with attachments since the third %v %v", subjects(attached), err)
	}
	thread, err := c.Thread(ctx, first[0].Thread, 10)
	if err != nil || !slices.Equal(subjects(thread), []string{"subject 4"}) {
		t.Fatalf("thread %v %v", subjects(thread), err)
	}
	env, err := c.Envelope(ctx, first[0].ID)
	if err != nil || env.Subject != "subject 4" || env.Account != "work" {
		t.Fatalf("envelope %+v %v", env, err)
	}
	for name, call := range map[string]func() error{
		"no limit": func() error {
			_, err := c.Page(ctx, "work", account.Inbox, mailapi.Filter{}, mailapi.Cursor{}, 0)
			return err
		},
		"too many": func() error {
			_, err := c.Inboxes(ctx, mailapi.Filter{}, mailapi.Cursor{}, store.MaxPage+1)
			return err
		},
		"bad cursor":   func() error { _, err := c.Inboxes(ctx, mailapi.Filter{}, mailapi.Cursor{ID: -1}, 5); return err },
		"thread limit": func() error { _, err := c.Thread(ctx, 1, 0); return err },
	} {
		if err := call(); errorName(err) != dbusx.NameInvalidArgs {
			t.Errorf("%s: %v, want InvalidArgs", name, err)
		}
	}
	if _, err := c.Page(ctx, "work", "Nope", mailapi.Filter{}, mailapi.Cursor{}, 5); !errors.Is(err, mailapi.ErrNoFolder) || errors.Is(err, mailapi.ErrNotSynced) || !strings.Contains(err.Error(), `"Nope"`) {
		t.Fatalf("a page of a folder the account does not have: %v", err)
	}
	if _, err := c.Page(ctx, "home", account.Inbox, mailapi.Filter{}, mailapi.Cursor{}, 5); !errors.Is(err, mailapi.ErrNoSuchAccount) || !strings.Contains(err.Error(), "account home") {
		t.Fatalf("a page of an unknown account: %v", err)
	}
	if _, err := c.Envelope(ctx, 9999); !errors.Is(err, mailapi.ErrNoSuchMessage) {
		t.Fatalf("an unknown envelope: %v", err)
	}
}

func TestAPageBeforeTheFirstSyncListedTheFoldersIsNotSyncedYet(t *testing.T) {
	f := newFixture(t)
	c := mailapi.NewClient(f.client)
	ctx := context.Background()
	folders, err := f.store.Folders(ctx, f.inbox.Account)
	if err != nil {
		t.Fatal(err)
	}
	for _, folder := range folders {
		if err := f.store.DropFolder(ctx, folder.ID); err != nil {
			t.Fatal(err)
		}
	}
	_, err = c.Page(ctx, "work", account.Inbox, mailapi.Filter{}, mailapi.Cursor{}, 5)
	if !errors.Is(err, mailapi.ErrNotSynced) || !strings.Contains(err.Error(), "account work") {
		t.Fatalf("a page of an account that has listed no folder yet: %v", err)
	}
	var unread []mailapi.Summary
	if err := f.call(&unread, "NewestUnread", "work", account.Inbox, uint32(5)); !errors.Is(err, mailapi.ErrNotSynced) {
		t.Fatalf("the newest unread of an account that has listed no folder yet: %v", err)
	}
}

const remoteMail = "From: Grace <grace@navy.example>\r\nSubject: news\r\n" +
	"Content-Type: multipart/mixed; boundary=m\r\n\r\n" +
	"--m\r\nContent-Type: text/html\r\n\r\n" +
	`<p onclick="x()">news</p><img src="https://pics.example/a.png"><img src="https://pics.example/b.gif"><script>x()</script>` + "\r\n" +
	"--m\r\nContent-Type: application/pdf\r\nContent-Disposition: attachment; filename=r.pdf\r\n" +
	"Content-Transfer-Encoding: base64\r\n\r\nJVBERi0xLjQK\r\n--m--\r\n"

func readAll(t *testing.T, f *os.File) string {
	t.Helper()
	defer func() { _ = f.Close() }()
	b, err := io.ReadAll(f)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Write([]byte("x")); err == nil {
		t.Error("the file handed over can be written")
	}
	return string(b)
}

func TestDisplayHandsOverTheSanitisedMessageAndFetchesRemoteContentOnRequest(t *testing.T) {
	f := newFixture(t)
	c := mailapi.NewClient(f.client)
	ctx := context.Background()
	f.engine.set([]byte(remoteMail), nil)
	blocked, err := c.Display(ctx, int64(f.ids[0]))
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"https://pics.example/a.png", "https://pics.example/b.gif"}; !slices.Equal(blocked.Remote, want) {
		t.Errorf("blocked %v, want %v", blocked.Remote, want)
	}
	if want := []mailapi.Attachment{{Part: "2", Type: mediatype.PDF, Name: "r.pdf", Size: 9}}; !slices.Equal(blocked.Attachments, want) {
		t.Errorf("attachments %+v, want %+v", blocked.Attachments, want)
	}
	msg := readAll(t, blocked.Message)
	if !strings.Contains(msg, "Subject: news") || strings.Contains(msg, "pics.example") || !strings.Contains(msg, mediatype.Related) {
		t.Errorf("the message shown:\n%s", msg)
	}
	allowed, err := c.DisplayWithRemote(ctx, int64(f.ids[0]))
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"https://pics.example/b.gif"}; !slices.Equal(allowed.Remote, want) {
		t.Errorf("still blocked once allowed %v, want %v", allowed.Remote, want)
	}
	if msg := readAll(t, allowed.Message); !strings.Contains(msg, "Content-ID: <remote-1@lys.invalid>") {
		t.Errorf("the message shown with its remote content:\n%s", msg)
	}
	form, err := c.RemotePictures(ctx, int64(f.ids[0]), blocked.Remote)
	if err != nil {
		t.Fatal(err)
	}
	if pictures, err := body.ReadPictures([]byte(readAll(t, form))); err != nil || len(pictures) != 1 || string(pictures[body.RemotePicture(0)]) != "\x89PNG\r\n\x1a\n" {
		t.Errorf("the pictures by themselves %q, %v; want the first of the two", pictures, err)
	}
	if _, err := c.RemotePictures(ctx, int64(f.ids[0]), []string{"file:///etc/passwd"}); errorName(err) != dbusx.NameInvalidArgs {
		t.Errorf("a picture that is no web address: %v, want InvalidArgs", err)
	}
	f.engine.set(nil, fmt.Errorf("account work: read: %w", imapsync.ErrOffline))
	if _, err := c.Display(ctx, int64(f.ids[0])); !errors.Is(err, mailapi.ErrOffline) {
		t.Fatalf("a message shown while offline: %v", err)
	}
	if _, err := c.Display(ctx, 9999); !errors.Is(err, mailapi.ErrNoSuchMessage) {
		t.Fatalf("an unknown message shown: %v", err)
	}
}

func TestDisplayShowsAMessageOfAnyRFC5322FieldNameAndLogsTheLinesThatAreNoField(t *testing.T) {
	f := newFixture(t)
	c := mailapi.NewClient(f.client)
	f.engine.set([]byte("From: a@x\r\nX-CopenhostA/S-Class: ham\r\nX-Foo[1]: x\r\nX-A@B: y\r\nSubject: kept\r\n\r\nthe body\r\n"), nil)
	shown, err := c.Display(context.Background(), int64(f.ids[0]))
	if err != nil {
		t.Fatal(err)
	}
	if msg := readAll(t, shown.Message); !strings.Contains(msg, "Subject: kept") || !strings.Contains(msg, "From: a@x") {
		t.Errorf("the message shown:\n%s", msg)
	}
	if got := f.logs.String(); strings.Contains(got, "no field") {
		t.Errorf("a header of fields alone logged %q", got)
	}
	f.engine.set([]byte("From: a@x\r\nno colon\r\nSubject: kept\r\n\r\nthe body\r\n"), nil)
	shown, err = c.Display(context.Background(), int64(f.ids[0]))
	if err != nil {
		t.Fatal(err)
	}
	if msg := readAll(t, shown.Message); !strings.Contains(msg, "Subject: kept") {
		t.Errorf("the message shown:\n%s", msg)
	}
	if got := f.logs.String(); !strings.Contains(got, `["no colon"]`) {
		t.Errorf("the log %q, want the line that is no field", got)
	}
}

func TestSourceHandsOverTheMessageAsTheServerHasIt(t *testing.T) {
	f := newFixture(t)
	c := mailapi.NewClient(f.client)
	ctx := context.Background()
	f.engine.set([]byte(remoteMail), nil)
	file, err := c.Source(ctx, int64(f.ids[0]))
	if err != nil {
		t.Fatal(err)
	}
	if got := readAll(t, file); got != remoteMail {
		t.Errorf("the source reads %q, want the message as the server has it", got)
	}
	if _, err := c.Source(ctx, 9999); !errors.Is(err, mailapi.ErrNoSuchMessage) {
		t.Fatalf("the source of an unknown message: %v", err)
	}
}

func TestAttachmentHandsOverThePartsBytes(t *testing.T) {
	f := newFixture(t)
	c := mailapi.NewClient(f.client)
	ctx := context.Background()
	f.engine.set([]byte(remoteMail), nil)
	file, err := c.Attachment(ctx, int64(f.ids[0]), "2")
	if err != nil {
		t.Fatal(err)
	}
	if got := readAll(t, file); got != "%PDF-1.4\n" {
		t.Fatalf("attachment %q", got)
	}
	if _, err := c.Attachment(ctx, int64(f.ids[0]), "9"); errorName(err) != dbusx.NameInvalidArgs || !strings.Contains(err.Error(), "no such part") {
		t.Fatalf("a missing part: %v", err)
	}
	calls, _ := f.engine.recorded()
	if _, err := c.Attachment(ctx, int64(f.ids[0]), "../x"); errorName(err) != dbusx.NameInvalidArgs {
		t.Fatalf("a part that is no part's name: %v", err)
	}
	if after, _ := f.engine.recorded(); len(after) != len(calls) {
		t.Fatal("a part that is no part's name fetched the message")
	}
}

func TestFlagAndMovesReachTheAccountAndNameWhereEachMessageCameFrom(t *testing.T) {
	f := newFixture(t)
	c := mailapi.NewClient(f.client)
	ctx := context.Background()
	if err := c.Flag(ctx, []int64{int64(f.ids[0])}, true); err != nil {
		t.Fatal(err)
	}
	moved, err := c.MoveTo(ctx, []int64{int64(f.ids[1]), int64(f.ids[2])}, "archive")
	if want := []mailapi.Moved{{ID: int64(f.ids[1]) + 100, From: account.Inbox}, {ID: int64(f.ids[2]) + 100, From: account.Inbox}}; err != nil || !slices.Equal(moved, want) {
		t.Fatalf("moved %+v %v, want %+v", moved, err, want)
	}
	if _, err := c.Move(ctx, []int64{int64(f.ids[3])}, "Lists"); err != nil {
		t.Fatal(err)
	}
	calls, _ := f.engine.recorded()
	want := []call{{op: "flagged", uids: []store.UID{1}, seen: true}, {op: "move the archive folder", uids: []store.UID{2, 3}}, {op: `move folder "Lists"`, uids: []store.UID{4}}}
	if fmt.Sprint(calls) != fmt.Sprint(want) {
		t.Fatalf("engine calls %+v, want %+v", calls, want)
	}
	for name, call := range map[string]func() error{
		"no role":         func() error { _, err := c.MoveTo(ctx, []int64{int64(f.ids[0])}, ""); return err },
		"bad role":        func() error { _, err := c.MoveTo(ctx, []int64{int64(f.ids[0])}, "spam"); return err },
		"no folder":       func() error { _, err := c.Move(ctx, []int64{int64(f.ids[0])}, ""); return err },
		"no messages":     func() error { return c.Flag(ctx, nil, true) },
		"empty search":    func() error { _, err := c.Search(ctx, "  ", mailapi.Filter{}, 0, 5); return err },
		"search limit":    func() error { _, err := c.Search(ctx, "x", mailapi.Filter{}, 0, 0); return err },
		"from no address": func() error { _, err := c.From(ctx, "grace", mailapi.Filter{}, mailapi.Cursor{}, 5); return err },
		"from limit": func() error {
			_, err := c.From(ctx, "grace@navy.example", mailapi.Filter{}, mailapi.Cursor{}, 0)
			return err
		},
		"from bad cursor": func() error {
			_, err := c.From(ctx, "grace@navy.example", mailapi.Filter{}, mailapi.Cursor{ID: -1}, 5)
			return err
		},
		"no read state": func() error {
			_, err := c.Inboxes(ctx, mailapi.Filter{Read: mailapi.ReadSeen + 1}, mailapi.Cursor{}, 5)
			return err
		},
		"negative since": func() error {
			_, err := c.Page(ctx, "work", account.Inbox, mailapi.Filter{Since: -1}, mailapi.Cursor{}, 5)
			return err
		},
		"backwards dates": func() error { _, err := c.Search(ctx, "x", mailapi.Filter{Since: 20, Before: 10}, 0, 5); return err },
		"empty date range": func() error {
			_, err := c.From(ctx, "grace@navy.example", mailapi.Filter{Since: 10, Before: 10}, mailapi.Cursor{}, 5)
			return err
		},
		"no message id":      func() error { _, err := c.ByMessageID(ctx, "<>"); return err },
		"no addresses":       func() error { _, err := c.Addresses(ctx, "x", 0); return err },
		"too many addresses": func() error { _, err := c.Addresses(ctx, "x", store.MaxAddresses+1); return err },
	} {
		if err := call(); errorName(err) != dbusx.NameInvalidArgs {
			t.Errorf("%s: %v, want InvalidArgs", name, err)
		}
	}
	if calls, _ := f.engine.recorded(); len(calls) != 3 {
		t.Fatalf("a refused call reached the account: %+v", calls)
	}
}

func TestSearchFindsMessagesNewestFirstAndPagesBeforeAnID(t *testing.T) {
	f := newFixture(t)
	c := mailapi.NewClient(f.client)
	ctx := context.Background()
	got, err := c.Search(ctx, "grace", mailapi.Filter{}, 0, 3)
	if err != nil || !slices.Equal(subjects(got), []string{"subject 4", "subject 3", "subject 2"}) || got[0].Account != "work" {
		t.Fatalf("search %v %v", subjects(got), err)
	}
	rest, err := c.Search(ctx, "grace", mailapi.Filter{}, got[2].ID, 3)
	if err != nil || !slices.Equal(subjects(rest), []string{"subject 1"}) {
		t.Fatalf("search before %d: %v %v", got[2].ID, subjects(rest), err)
	}
	if none, err := c.Search(ctx, "absent", mailapi.Filter{}, 0, 3); err != nil || len(none) != 0 {
		t.Fatalf("a search that finds nothing: %v %v", none, err)
	}
}

func TestFromListsASendersMessagesNewestFirstAndPagesAfterACursor(t *testing.T) {
	f := newFixture(t)
	c := mailapi.NewClient(f.client)
	ctx := context.Background()
	got, err := c.From(ctx, "Grace@Navy.example", mailapi.Filter{}, mailapi.Cursor{}, 3)
	if err != nil || !slices.Equal(subjects(got), []string{"subject 4", "subject 3", "subject 2"}) || got[0].Account != "work" {
		t.Fatalf("from grace: %v %v", subjects(got), err)
	}
	rest, err := c.From(ctx, "grace@navy.example", mailapi.Filter{}, mailapi.After(got[2]), 3)
	if err != nil || !slices.Equal(subjects(rest), []string{"subject 1"}) {
		t.Fatalf("from grace after %+v: %v %v", mailapi.After(got[2]), subjects(rest), err)
	}
	if none, err := c.From(ctx, "absent@navy.example", mailapi.Filter{}, mailapi.Cursor{}, 3); err != nil || len(none) != 0 {
		t.Fatalf("from an address that sent nothing: %v %v", subjects(none), err)
	}
}

func TestAddressesAreTheStoresSendersAndRecipientsMatchingAPrefix(t *testing.T) {
	f := newFixture(t)
	c := mailapi.NewClient(f.client)
	ctx := context.Background()
	got, err := c.Addresses(ctx, "gr", 5)
	if want := []mailapi.Address{{Name: "Grace", Addr: "grace@navy.example"}}; err != nil || !slices.Equal(got, want) {
		t.Fatalf("gr: %+v %v, want %+v", got, err, want)
	}
	all, err := c.Addresses(ctx, "", 5)
	if err != nil || len(all) != 2 || all[0].Addr != "grace@navy.example" {
		t.Fatalf("every address: %+v %v, want the sender before the recipient", all, err)
	}
	if none, err := c.Addresses(ctx, "zed", 5); err != nil || len(none) != 0 {
		t.Fatalf("zed: %+v %v", none, err)
	}
}

func TestByMessageIDNamesTheStoredMessageOfAMessageID(t *testing.T) {
	f := newFixture(t)
	c := mailapi.NewClient(f.client)
	ctx := context.Background()
	for _, given := range []string{"2@x", "<2@x>", " <2@x> "} {
		if got, err := c.ByMessageID(ctx, given); err != nil || got != int64(f.ids[1]) {
			t.Fatalf("%q: %d %v, want %d", given, got, err, f.ids[1])
		}
	}
	if _, err := c.ByMessageID(ctx, "<absent@x>"); !errors.Is(err, mailapi.ErrNoSuchMessage) {
		t.Fatalf("an unknown Message-ID: %v", err)
	}
}
