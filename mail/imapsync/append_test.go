package imapsync

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/emersion/go-imap/v2"

	"github.com/stubbedev/lys/mail/account"
	"github.com/stubbedev/lys/mail/imapsync/imaptest"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/mail/store"
)

func composing(t *testing.T) *fixture {
	t.Helper()
	srv := imaptest.Start(t, "Archive", "Trash", "Drafts", "Sent Items")
	a := testAccount()
	a.Drafts, a.Sent = "Drafts", "Sent Items"
	f := newFixture(t, srv, a, password(imaptest.Password), fastBackoff)
	f.start(t)
	f.events.online(t)
	return f
}

func TestTheConfiguredSentAndDraftsFoldersTakeTheirRoles(t *testing.T) {
	f := composing(t)
	for name, want := range map[string]mailapi.Role{"Drafts": mailapi.RoleDrafts, "Sent Items": mailapi.RoleSent, "Archive": mailapi.RoleArchive, account.Inbox: mailapi.RoleInbox} {
		if got := f.folder(t, name).Role; got != want {
			t.Errorf("folder %q has the role %q, want %q", name, got, want)
		}
	}
}

func TestRolesComeFromTheServerUnlessTheAccountNamesTheFolder(t *testing.T) {
	a := testAccount()
	a.Sent = "Outbox"
	for _, c := range []struct {
		name  string
		attrs []imap.MailboxAttr
		want  mailapi.Role
	}{
		{"inbox", nil, mailapi.RoleInbox},
		{"Outbox", nil, mailapi.RoleSent},
		{"Sent", []imap.MailboxAttr{imap.MailboxAttrSent}, mailapi.RoleNone},
		{"Entwürfe", []imap.MailboxAttr{imap.MailboxAttrDrafts}, mailapi.RoleDrafts},
		{"Spam", []imap.MailboxAttr{imap.MailboxAttrJunk}, mailapi.RoleJunk},
		{"Bin", []imap.MailboxAttr{imap.MailboxAttrTrash}, mailapi.RoleNone},
		{"Trash", nil, mailapi.RoleTrash},
		{"Lists", []imap.MailboxAttr{imap.MailboxAttrHasNoChildren}, mailapi.RoleNone},
	} {
		if got := roleOf(a, &imap.ListData{Mailbox: c.name, Attrs: c.attrs}); got != c.want {
			t.Errorf("%q %v: role %q, want %q", c.name, c.attrs, got, c.want)
		}
	}
}

func TestADraftIsSavedAndNamedThenDeletedForGood(t *testing.T) {
	f := composing(t)
	ctx := context.Background()
	admin := f.srv.Admin()
	id, err := f.engine.Append(ctx, mailapi.RoleDrafts, imaptest.RFC822("unfinished", "draft@x", "", "half a thought"), store.FlagDraft|store.FlagSeen)
	if err != nil {
		t.Fatal(err)
	}
	locs, err := f.store.Locate(ctx, []store.MessageID{id})
	if err != nil || len(locs) != 1 || locs[0].Name != "Drafts" || locs[0].Flags != store.FlagDraft|store.FlagSeen {
		t.Fatalf("the draft saved as %d is stored as %+v (%v)", id, locs, err)
	}
	server := uidFlags(t, admin, "Drafts")
	if len(server) != 1 || !slices.Contains(server[imap.UID(locs[0].UID)], imap.FlagDraft) || !slices.Contains(server[imap.UID(locs[0].UID)], imap.FlagSeen) {
		t.Fatalf("the server's drafts %v", server)
	}
	if err := f.engine.Expunge(ctx, locs); err != nil {
		t.Fatal(err)
	}
	if got := len(uidFlags(t, admin, "Drafts")); got != 0 {
		t.Fatalf("the server keeps %d drafts", got)
	}
	if got := f.subjects(t, "Drafts"); len(got) != 0 {
		t.Fatalf("the store keeps the drafts %q", got)
	}
	if got := len(uidFlags(t, admin, "Trash")); got != 0 {
		t.Fatalf("a draft deleted for good went to the trash: %d there", got)
	}
}

func TestSavingNeedsTheFolderOfItsRole(t *testing.T) {
	f := newFixture(t, imaptest.Start(t, "Sent"), testAccount(), password(imaptest.Password), fastBackoff)
	f.start(t)
	f.events.online(t)
	_, err := f.engine.Append(context.Background(), mailapi.RoleSent, imaptest.RFC822("s", "s@x", "", "x"), store.FlagSeen)
	if !errors.Is(err, ErrNoRole) || !strings.Contains(err.Error(), "sent") || !strings.Contains(err.Error(), "account work") {
		t.Fatalf("saving without a sent folder: %v", err)
	}
}

func TestAReplyMarksTheMessageAnsweredOnTheServer(t *testing.T) {
	f := composing(t)
	admin := f.srv.Admin()
	imaptest.Append(t, admin, account.Inbox, imaptest.RFC822("question", "q@x", "", "?"))
	f.engine.Kick()
	f.events.waitFor(t, "the question to arrive", func(ev event) bool { return ev.kind == "new" && ev.folder == account.Inbox })
	locs := byUID(t, f, account.Inbox)
	if err := f.engine.SetAnswered(context.Background(), locs); err != nil {
		t.Fatal(err)
	}
	if got := uidFlags(t, admin, account.Inbox)[imap.UID(locs[0].UID)]; !slices.Contains(got, imap.FlagAnswered) {
		t.Fatalf("the server's flags %v", got)
	}
	if got := byUID(t, f, account.Inbox)[0].Flags; got&store.FlagAnswered == 0 {
		t.Fatalf("the stored flags %v", got)
	}
}

func TestAHeaderIsReadWithoutItsBody(t *testing.T) {
	f := composing(t)
	imaptest.Append(t, f.srv.Admin(), account.Inbox, imaptest.RFC822("reply", "r@x", "<root@x>", "the body text"))
	f.engine.Kick()
	f.events.waitFor(t, "the message to arrive", func(ev event) bool { return ev.kind == "new" && ev.folder == account.Inbox })
	header, err := f.engine.Header(context.Background(), byUID(t, f, account.Inbox)[0])
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(header), "References: <root@x>") || strings.Contains(string(header), "the body text") {
		t.Fatalf("header %q", header)
	}
}
