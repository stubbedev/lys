package mailbus_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/accounts/credential"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/filemagic"
	"github.com/stubbedev/lys/lib/mediatype"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/urischeme"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/mail/body"
	"github.com/stubbedev/lys/mail/compose"
	"github.com/stubbedev/lys/mail/imapsync/imaptest"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/mail/mailtest"
	imap "github.com/stubbedev/lys/mail/third_party/goimap"
)

type composing struct {
	*followed
	imap *imaptest.Server
	acct accountsapi.Account
}

func startComposing(t *testing.T, change func(*accountsapi.Account)) *composing {
	t.Helper()
	srv := imaptest.Start(t, "Sent", "Drafts", "Trash")
	imaptest.Append(t, srv.Admin(), mailapi.Inbox, imaptest.RFC822("Engines", "parent@navy.example", "<root@navy.example>", "Will it run?"))
	f := startFollowing(t, srv)
	a := testAccount("work", srv)
	a.Identity = accountsapi.Identity{Name: "Ada", Address: mailtest.User, Signature: "Ada"}
	a.Aliases = []accountsapi.Identity{{Name: "Countess", Address: "countess@example.org", Signature: "The Countess"}}
	a.Mail.IMAP.Username = mailtest.User
	a.Mail.Sent, a.Mail.Drafts, a.Mail.Trash = "Sent", "Drafts", "Trash"
	change(&a)
	f.write(t, a)
	c := &composing{followed: f, imap: srv, acct: a}
	c.inbox(t)
	return c
}

func (c *composing) page(t *testing.T, folder string) []mailapi.Summary {
	t.Helper()
	page, err := c.client.Page(context.Background(), "work", folder, mailapi.Filter{}, mailapi.Cursor{}, 50)
	if err != nil {
		t.Fatal(err)
	}
	return page
}

func (c *composing) inbox(t *testing.T) mailapi.Summary {
	t.Helper()
	var got []mailapi.Summary
	waittest.Until(t, func() bool {
		page, err := c.client.Page(context.Background(), "work", mailapi.Inbox, mailapi.Filter{}, mailapi.Cursor{}, 50)
		got = page
		accounts, aerr := c.client.Accounts(context.Background())
		return err == nil && aerr == nil && len(page) == 1 && len(accounts) == 1 && accounts[0].State == mailapi.StateOnline
	}, "the account to come online")
	return got[0]
}

func (c *composing) server(t *testing.T, folder string) [][]imap.Flag {
	t.Helper()
	admin := c.imap.Admin()
	if _, err := admin.Select(folder, nil).Wait(); err != nil {
		t.Fatal(err)
	}
	bufs, err := admin.Fetch(imap.SeqSet{{Start: 1, Stop: 0}}, &imap.FetchOptions{Flags: true}).Collect()
	if err != nil {
		t.Fatal(err)
	}
	out := make([][]imap.Flag, len(bufs))
	for i, b := range bufs {
		out[i] = b.Flags
	}
	return out
}

func attach(t *testing.T, name, data string) mailapi.DraftFile {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Close() })
	return mailapi.DraftFile{Name: name, Type: mediatype.Text, Data: dbus.UnixFD(f.Fd())}
}

var grace = []mailapi.Address{{Name: "Grace", Addr: "grace@navy.example"}}

func TestIdentitiesAreEveryAccountsAddressesWithTheirSignatures(t *testing.T) {
	c := startComposing(t, func(*accountsapi.Account) {})
	got, err := c.client.Identities(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := []mailapi.Identity{{Account: "work", Name: "Ada", Address: mailtest.User, Signature: "Ada"}, {Account: "work", Name: "Countess", Address: "countess@example.org", Signature: "The Countess"}}
	if !slices.Equal(got, want) {
		t.Fatalf("identities %+v, want %+v", got, want)
	}
}

func TestAReplyIsSentSavedToSentAndMarksItsMessageAnswered(t *testing.T) {
	c := startComposing(t, func(*accountsapi.Account) {})
	ctx := context.Background()
	parent := c.inbox(t)
	problems, err := c.client.Send(ctx, mailapi.Draft{
		Account: "work", From: "Countess@example.org", To: grace, Bcc: []mailapi.Address{{Addr: "alan@example.net"}},
		Subject: "Re: Engines", Text: "It runs.\n\n-- \nThe Countess\n", Reply: parent.ID,
		Files: []mailapi.DraftFile{attach(t, "plan.txt", "the plan")},
	})
	if err != nil || len(problems) != 0 {
		t.Fatalf("send: %v, problems %q", err, problems)
	}
	sent := c.smtp.Delivered()
	if len(sent) != 1 || sent[0].From != "countess@example.org" || !slices.Equal(sent[0].To, []string{"grace@navy.example", "alan@example.net"}) {
		t.Fatalf("delivered %+v", sent)
	}
	raw := string(sent[0].Data)
	for _, want := range []string{`From: "Countess" <countess@example.org>`, "Date: Mon, 02 Mar 2026 12:30:00 +0000", "Message-ID: <" + strings.Repeat("2a", 16) + "@example.org>", "In-Reply-To: <parent@navy.example>", "References: <root@navy.example> <parent@navy.example>", "filename=plan.txt", "It runs."} {
		if !strings.Contains(raw, want) {
			t.Errorf("the message sent lacks %q:\n%s", want, raw)
		}
	}
	if strings.Contains(raw, "alan@example.net") {
		t.Errorf("the message sent names its Bcc:\n%s", raw)
	}
	if got := c.server(t, "Sent"); len(got) != 1 || !slices.Contains(got[0], imap.FlagSeen) {
		t.Fatalf("the server's sent folder %v", got)
	}
	waittest.UntilShowing(t, func() bool {
		got := c.server(t, mailapi.Inbox)
		return len(got) == 1 && slices.Contains(got[0], imap.FlagAnswered)
	}, "the replied-to message to be answered on the server", func() string { return fmt.Sprint(c.server(t, mailapi.Inbox)) })
	if got := c.page(t, "Sent"); len(got) != 1 || got[0].Subject != "Re: Engines" {
		t.Fatalf("the stored sent folder %+v", got)
	}
}

func TestADraftIsSavedResumedReplacedAndSent(t *testing.T) {
	c := startComposing(t, func(*accountsapi.Account) {})
	ctx := context.Background()
	draft := mailapi.Draft{
		Account: "work", From: mailtest.User, To: grace, Bcc: []mailapi.Address{{Name: "Alan", Addr: "alan@example.net"}},
		Subject: "Half a thought", Text: "So far:\n", Files: []mailapi.DraftFile{attach(t, "notes.txt", "some notes")},
	}
	first, err := c.client.SaveDraft(ctx, draft)
	if err != nil || first.ID == 0 || len(first.Problems) != 0 {
		t.Fatalf("save: %+v %v", first, err)
	}
	resumed, err := c.client.Draft(ctx, first.ID)
	if err != nil {
		t.Fatal(err)
	}
	d := resumed.Draft
	if d.Account != "work" || d.From != mailtest.User || !slices.Equal(d.To, grace) || !slices.Equal(d.Bcc, draft.Bcc) || len(d.Cc) != 0 ||
		d.Subject != "Half a thought" || d.Text != "So far:\r\n" || d.HTML != "" || d.Replaces != first.ID || len(d.Files) != 0 {
		t.Fatalf("resumed %+v", d)
	}
	if len(resumed.Attachments) != 1 || resumed.Attachments[0].Name != "notes.txt" || !slices.Equal(d.Parts, first.Parts) || len(d.Parts) != 1 || d.Parts[0].Message != first.ID {
		t.Fatalf("the resumed attachments %+v, parts %+v, saved as %+v", resumed.Attachments, d.Parts, first.Parts)
	}
	d.Text += "and more.\n"
	d.HTML = "<html><body><div>So far:</div><div>and <b>more</b>.</div></body></html>"
	second, err := c.client.SaveDraft(ctx, d)
	if err != nil || second.ID == 0 || second.ID == first.ID || len(second.Problems) != 0 {
		t.Fatalf("save again: %+v %v", second, err)
	}
	if got := c.server(t, "Drafts"); len(got) != 1 || !slices.Contains(got[0], imap.FlagDraft) {
		t.Fatalf("the server's drafts after replacing one %v", got)
	}
	if got := c.server(t, "Trash"); len(got) != 0 {
		t.Fatalf("a replaced draft went to the trash: %v", got)
	}
	again, err := c.client.Draft(ctx, second.ID)
	if err != nil || len(again.Attachments) != 1 || again.Draft.Text != "So far:\r\nand more.\r\n" || again.Draft.HTML != d.HTML+"\r\n" {
		t.Fatalf("the second draft %+v %v", again, err)
	}
	problems, err := c.client.Send(ctx, again.Draft)
	if err != nil || len(problems) != 0 {
		t.Fatalf("send the draft: %v %q", err, problems)
	}
	if got := c.server(t, "Drafts"); len(got) != 0 {
		t.Fatalf("the sent draft is still a draft: %v", got)
	}
	sent := c.smtp.Delivered()
	if len(sent) != 1 || !bytes.Contains(sent[0].Data, []byte("filename=notes.txt")) || !bytes.Contains(sent[0].Data, []byte(mediatype.Alternative)) || !slices.Contains(sent[0].To, "alan@example.net") {
		t.Fatalf("delivered %+v", sent)
	}
}

func TestWhatCannotBeSentIsRefusedAndNothingGoesOut(t *testing.T) {
	c := startComposing(t, func(*accountsapi.Account) {})
	ctx := context.Background()
	parent := c.inbox(t)
	untyped := attach(t, "plan.txt", "the plan")
	untyped.Type = "text"
	for name, d := range map[string]mailapi.Draft{
		"a file of no type":   {Account: "work", From: mailtest.User, To: grace, Files: []mailapi.DraftFile{untyped}},
		"another's address":   {Account: "work", From: "grace@navy.example", To: grace, Subject: "x"},
		"no recipient":        {Account: "work", From: mailtest.User, Subject: "x"},
		"no address":          {Account: "work", From: mailtest.User, To: []mailapi.Address{{Addr: "grace"}}},
		"replacing a message": {Account: "work", From: mailtest.User, To: grace, Replaces: parent.ID},
		"an unknown part":     {Account: "work", From: mailtest.User, To: grace, Parts: []mailapi.Part{{Message: parent.ID, Part: "7"}}},
	} {
		if _, err := c.client.Send(ctx, d); errorName(err) != dbusx.NameInvalidArgs {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := c.client.Send(ctx, mailapi.Draft{Account: "home", From: mailtest.User, To: grace}); !errors.Is(err, mailapi.ErrNoSuchAccount) {
		t.Errorf("an unknown account: %v", err)
	}
	if _, err := c.client.Draft(ctx, parent.ID); errorName(err) != dbusx.NameInvalidArgs {
		t.Errorf("resuming a message that is no draft: %v", err)
	}
	big := mailapi.Draft{Account: "work", From: mailtest.User, To: grace, Files: []mailapi.DraftFile{attach(t, "big.bin", strings.Repeat("x", compose.MaxAttached+1))}}
	if _, err := c.client.Send(ctx, big); !errors.Is(err, mailapi.ErrTooLarge) {
		t.Errorf("attachments past %d bytes: %v", compose.MaxAttached, err)
	}
	if got := c.smtp.Delivered(); len(got) != 0 {
		t.Fatalf("delivered %+v", got)
	}
}

func TestAPartOfATypeThatCannotBeWrittenIsForwardedWithoutIt(t *testing.T) {
	c := startComposing(t, func(*accountsapi.Account) {})
	ctx := context.Background()
	imaptest.Append(t, c.imap.Admin(), mailapi.Inbox, []byte(strings.ReplaceAll(`From: Grace <grace@navy.example>
To: Ada <ada@example.org>
Subject: Two plans
Message-ID: <plans@navy.example>
Date: Mon, 02 Mar 2026 11:00:00 +0000
MIME-Version: 1.0
Content-Type: multipart/mixed; boundary=b

--b
Content-Type: text/plain

Both attached.
--b
Content-Type: application/p@df; name=odd.pdf

odd plan
--b
Content-Type: application/pdf; name=good.pdf

good plan
--b--
`, "\n", "\r\n")))
	var plans mailapi.Summary
	waittest.Until(t, func() bool {
		page := c.page(t, mailapi.Inbox)
		at := slices.IndexFunc(page, func(s mailapi.Summary) bool { return s.Subject == "Two plans" })
		if at >= 0 {
			plans = page[at]
		}
		return at >= 0
	}, "the plans to arrive")
	problems, err := c.client.Send(ctx, mailapi.Draft{
		Account: "work", From: mailtest.User, To: grace, Subject: "Fwd: Two plans", Text: "See both.\n",
		Parts: []mailapi.Part{{Message: plans.ID, Part: "2"}, {Message: plans.ID, Part: "3"}},
	})
	if err != nil || len(problems) != 0 {
		t.Fatalf("forward the plans: %v %q", err, problems)
	}
	sent := c.smtp.Delivered()
	if len(sent) != 1 {
		t.Fatalf("delivered %+v", sent)
	}
	shown, err := body.Show(sent[0].Data)
	if err != nil {
		t.Fatal(err)
	}
	want := []body.Attachment{
		{Part: compose.AttachmentPart(0), Type: mediatype.Bytes, Name: "odd.pdf", Size: int64(len("odd plan"))},
		{Part: compose.AttachmentPart(1), Type: mediatype.PDF, Name: "good.pdf", Size: int64(len("good plan"))},
	}
	if !slices.Equal(shown.Attachments, want) {
		t.Errorf("the forward carries %+v, want %+v", shown.Attachments, want)
	}
	if !c.logs.has(`"application/p@df"`) {
		t.Error("the type left out was not logged")
	}
}

func TestARefusedLoginSendsNothingAndSavesNothing(t *testing.T) {
	c := startComposing(t, func(*accountsapi.Account) {})
	if err := c.accounts.Keyring.Store(context.Background(), "", credential.OfMail("work", accountsapi.SMTP), []byte("wrong")); err != nil {
		t.Fatal(err)
	}
	_, err := c.client.Send(context.Background(), mailapi.Draft{Account: "work", From: mailtest.User, To: grace, Subject: "x"})
	if err == nil || !strings.Contains(err.Error(), "refused the login") {
		t.Fatalf("a refused login: %v", err)
	}
	if got := c.server(t, "Sent"); len(got) != 0 || len(c.smtp.Delivered()) != 0 {
		t.Fatalf("sent %v, delivered %d", got, len(c.smtp.Delivered()))
	}
}

func TestGmailKeepsItsOwnCopyOfWhatItSends(t *testing.T) {
	c := startComposing(t, func(a *accountsapi.Account) { a.Mail.SMTP.Host = "smtp.gmail.com" })
	if _, err := c.client.Send(context.Background(), mailapi.Draft{Account: "work", From: mailtest.User, To: grace, Subject: "x"}); err != nil {
		t.Fatal(err)
	}
	if got := c.server(t, "Sent"); len(got) != 0 || len(c.smtp.Delivered()) != 1 {
		t.Fatalf("a Gmail account saved %d to Sent, delivered %d", len(got), len(c.smtp.Delivered()))
	}
}

func TestADraftNeedsADraftsFolder(t *testing.T) {
	c := startComposing(t, func(a *accountsapi.Account) { a.Mail.Drafts = "" })
	_, err := c.client.SaveDraft(context.Background(), mailapi.Draft{Account: "work", From: mailtest.User, Subject: "x"})
	if !errors.Is(err, mailapi.ErrNoFolder) || !strings.Contains(err.Error(), "drafts") {
		t.Fatalf("saving without a drafts folder: %v", err)
	}
}

func TestSendingWithoutASentFolderSaysSoAfterSending(t *testing.T) {
	c := startComposing(t, func(a *accountsapi.Account) { a.Mail.Sent = "" })
	problems, err := c.client.Send(context.Background(), mailapi.Draft{Account: "work", From: mailtest.User, To: grace, Subject: "x"})
	if err != nil || len(problems) != 1 || !strings.Contains(problems[0], "not saved") || len(c.smtp.Delivered()) != 1 {
		t.Fatalf("send without a sent folder: %v, problems %q, delivered %d", err, problems, len(c.smtp.Delivered()))
	}
	if !c.logs.has("not saved") {
		t.Fatal("the problem after sending was not logged")
	}
}

// picture is a file of a picture a draft shows under the Content-ID
// cid.
func picture(t *testing.T, name, data, cid string) mailapi.DraftFile {
	t.Helper()
	f := attach(t, name, data)
	f.Type, f.ContentID = mediatype.PNG, cid
	return f
}

const (
	catID    = "cat.1@lys.example"
	catBytes = filemagic.PNG + " cat"
)

// catHTML is a text showing the picture catID names.
const catHTML = `<html><body><div>Look:</div><div><img src="cid:` + catID + `" alt="cat.png"></div></body></html>`

func TestAPictureDraftedInlineStaysInlineAndIsSentDrawnNotListed(t *testing.T) {
	c := startComposing(t, func(*accountsapi.Account) {})
	ctx := context.Background()
	draft := mailapi.Draft{
		Account: "work", From: mailtest.User, To: grace, Subject: "A cat", Text: "Look:\n[picture: cat.png]\n", HTML: catHTML,
		Files: []mailapi.DraftFile{picture(t, "cat.png", catBytes, catID), attach(t, "notes.txt", "some notes")},
	}
	saved, err := c.client.SaveDraft(ctx, draft)
	if err != nil || saved.ID == 0 {
		t.Fatalf("save: %+v %v", saved, err)
	}
	if len(saved.Parts) != 2 || saved.Parts[0].ContentID != catID || saved.Parts[1].ContentID != "" || saved.Parts[1].Part != compose.AttachmentPart(0) {
		t.Fatalf("the draft's parts %+v, want the picture under its id, then the notes attached", saved.Parts)
	}
	resumed, err := c.client.Draft(ctx, saved.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(resumed.Draft.HTML, urischeme.CID+catID) {
		t.Errorf("the resumed draft's HTML %q no longer shows the picture", resumed.Draft.HTML)
	}
	for _, p := range saved.Parts {
		if !slices.Contains(resumed.Draft.Parts, p) {
			t.Errorf("the resumed draft's parts %+v lack %+v", resumed.Draft.Parts, p)
		}
	}
	if _, err := c.client.Send(ctx, resumed.Draft); err != nil {
		t.Fatal(err)
	}
	sent := c.smtp.Delivered()
	if len(sent) != 1 {
		t.Fatalf("delivered %+v", sent)
	}
	shown, err := body.Show(sent[0].Data)
	if err != nil {
		t.Fatal(err)
	}
	if len(shown.Attachments) != 1 || shown.Attachments[0].Name != "notes.txt" {
		t.Errorf("the message sent lists %+v, want only the notes", shown.Attachments)
	}
	display, err := body.ReadDisplay(shown.Message)
	if err != nil {
		t.Fatal(err)
	}
	if m, ok := display.(body.Markup); !ok || string(m.Pictures[body.ContentURL(catID)]) != catBytes {
		t.Errorf("the message sent shows %T without the picture drawn", display)
	}
}

func TestAPictureThatCannotBeShownIsRefused(t *testing.T) {
	c := startComposing(t, func(*accountsapi.Account) {})
	ctx := context.Background()
	for name, d := range map[string]mailapi.Draft{
		"without HTML":       {Account: "work", From: mailtest.User, To: grace, Text: "x", Files: []mailapi.DraftFile{picture(t, "cat.png", "cat", catID)}},
		"of a bad id":        {Account: "work", From: mailtest.User, To: grace, HTML: catHTML, Files: []mailapi.DraftFile{picture(t, "cat.png", "cat", "<cat>")}},
		"not a picture":      {Account: "work", From: mailtest.User, To: grace, HTML: catHTML, Files: []mailapi.DraftFile{{File: attach(t, "a.txt", "x").File, ContentID: catID}}},
		"under one id twice": {Account: "work", From: mailtest.User, To: grace, HTML: catHTML, Files: []mailapi.DraftFile{picture(t, "a.png", "a", catID), picture(t, "b.png", "b", catID)}},
	} {
		if _, err := c.client.Send(ctx, d); errorName(err) != dbusx.NameInvalidArgs {
			t.Errorf("a picture %s: %v", name, err)
		}
	}
	big := mailapi.Draft{Account: "work", From: mailtest.User, To: grace, HTML: catHTML, Files: []mailapi.DraftFile{picture(t, "cat.png", strings.Repeat("x", compose.MaxAttached+1), catID)}}
	if _, err := c.client.Send(ctx, big); !errors.Is(err, mailapi.ErrTooLarge) {
		t.Errorf("a picture past %d bytes: %v", compose.MaxAttached, err)
	}
	if got := c.smtp.Delivered(); len(got) != 0 {
		t.Fatalf("delivered %+v", got)
	}
}
