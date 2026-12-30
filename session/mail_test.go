package session

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/accounts/accountsfile"
	"github.com/stubbedev/lys/accounts/provider"
	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/link"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/mail/envelope"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/mail/rawcache"
	"github.com/stubbedev/lys/mail/store"
)

// letter is a message that Mail fetched before the session, from an account
// whose server no longer answers.
const (
	letter       = "the long walk"
	letterText   = "Shall we walk on Sunday?"
	letterID     = "walk@example.org"
	letterSender = "grace@example.org"
	letterReader = "ann@example.org"
)

// noServer is where nothing listens on any machine.
var noServer = accountsapi.Server{Host: "127.0.0.1", Port: 1, Security: accountsapi.TLS, Username: "ann"}

// keepLetter has the account and the letter on the disk, as Mail leaves them.
func keepLetter(d *desktop) {
	d.t.Helper()
	const account accountsapi.ID = "home"
	ctx := d.t.Context()
	check := func(err error) {
		d.t.Helper()
		if err != nil {
			d.t.Fatal(err)
		}
	}
	accounts, err := accountsfile.NewStore(provider.Known, xdg.OS)
	check(err)
	check(accounts.Save(accountsfile.Config{Accounts: []accountsapi.Account{{
		ID: account, Name: "Home", Identity: accountsapi.Identity{Name: "Ann", Address: letterReader},
		Services: []accountsapi.Service{accountsapi.ServiceMail},
		Mail:     accountsapi.MailSettings{IMAP: noServer, SMTP: noServer, InitialFetch: accountsfile.DefaultInitialFetch, Poll: accountsfile.DefaultPoll},
	}}}))
	data, _ := xdg.OS.DataDir(mailapi.Program)
	kept, err := store.Open(filepath.Join(data, store.FileName))
	check(err)
	defer func() { check(kept.Close()) }()
	owner, err := kept.EnsureAccount(ctx, string(account))
	check(err)
	check(kept.UpsertFolders(ctx, owner, []store.Mailbox{{Name: mailapi.Inbox, Role: mailapi.RoleInbox, Delim: "/"}}))
	inbox, err := kept.FolderByName(ctx, owner, mailapi.Inbox)
	check(err)
	const uid, validity = 1, 1
	check(kept.SetFolderState(ctx, inbox.ID, store.FolderState{UIDValidity: validity, UIDNext: uid + 1}))
	sent := time.Now().Add(-time.Hour).UTC()
	raw := []byte(strings.Join([]string{
		"From: <" + letterSender + ">", "To: <" + letterReader + ">", "Subject: " + letter, "Message-ID: <" + letterID + ">",
		"Date: " + sent.Format(time.RFC1123Z), "Content-Type: text/plain; charset=utf-8", "", letterText, "",
	}, "\r\n"))
	_, err = kept.AddMessages(ctx, inbox.ID, []store.NewMessage{{
		UID: uid, Size: int64(len(raw)), Snippet: letterText, Text: letterText,
		Envelope: envelope.Envelope{MessageID: letterID, Date: sent, From: envelope.Address{Addr: letterSender}, Recipients: envelope.Recipients{To: []envelope.Address{{Addr: letterReader}}}, Subject: letter},
	}})
	check(err)
	cached, _ := xdg.OS.CacheDir(mailapi.Program)
	cache, err := rawcache.Open(filepath.Join(cached, rawcache.DirName), rawcache.DefaultLimit, time.Now)
	check(err)
	check(cache.Put(rawcache.Key{Folder: rawcache.Folder{Account: account, Name: mailapi.Inbox}, Validity: validity, UID: uid}, raw))
}

// readLetter has the user open the letter.
func readLetter(w *window) []made {
	type message struct{ Account, Subject string }
	got := listed[message](w, "mail", "list")
	if len(got) != 1 || got[0].Subject != letter {
		w.d.t.Fatalf("lysctl lists the messages %+v, want %q", got, letter)
	}
	w.click(anything, letterSender)
	w.find(anything, letterText)
	address, err := link.Parse(mailapi.Link{Account: got[0].Account, MessageID: letterID}.String())
	if err != nil {
		w.d.t.Fatal(err)
	}
	return []made{{address: address, role: anything, shows: letterText}}
}

// letterIsDraggedOntoADay drags the letter from Mail onto a day in Calendar,
// where an event about it begins.
func letterIsDraggedOntoADay(d *desktop, letterAt link.Address) {
	mail := d.begin("mail")
	mail.active()
	calendar := d.begin("calendar")
	calendar.active(mail)
	mail.focus()
	mail.active(calendar)
	calendar.focus()
	calendar.active(mail)
	calendar.tap(evdev.Key4)
	calendar.find("frame", time.Now().Month().String())
	from := mail.at(anything, letterSender)
	views := calendar.bounds()
	to := views.Min.Add(views.Max).Div(2)
	if err := d.seat.DragTo(from.X, from.Y, to.X, to.Y, dragSteps); err != nil {
		d.t.Fatal(err)
	}
	calendar.find("entry", "Title")
	d.picture("letter-dragged")
	calendar.click("push button", "Add")
	type about struct{ Summary, URL string }
	now := time.Now()
	first := now.AddDate(0, 0, 1-now.Day())
	last := first.AddDate(0, 1, -1)
	var got []about
	d.until(func() bool {
		got = listed[about](calendar, "calendar", "events", "--from", first.Format(time.DateOnly), "--until", last.Format(time.DateOnly))
		return slices.Contains(got, about{letter, letterAt.String()})
	}, "the event about the letter in lysctl", func() string { return fmt.Sprintf("%+v\n%s", got, calendar.tree()) })
	calendar.close()
	mail.close()
}
