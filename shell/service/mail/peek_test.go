package mail

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/mail/mailapi"
)

func peekIDs(a AccountUnread) []int64 {
	out := make([]int64, len(a.Peek))
	for i, m := range a.Peek {
		out[i] = m.ID
	}
	return out
}

func account(svc *Service, id string) AccountUnread {
	for _, a := range svc.State().Accounts {
		if a.ID == id {
			return a
		}
	}
	return AccountUnread{}
}

func peeking() *fakeBackend {
	b := twoAccounts()
	b.newest = map[string][]mailapi.Summary{
		"work/INBOX":   {message(1, 90, "Ada", "a"), message(2, 70, "Bob", "b")},
		"work/Lists":   {message(3, 100, "List", "c"), message(4, 80, "List", "d"), message(5, 60, "List", "e"), message(6, 50, "List", "f"), message(7, 40, "List", "g")},
		"home/INBOX":   {message(8, 10, "Eve", "h")},
		"home/Archive": {message(9, 999, "Old", "i")},
	}
	return b
}

func TestThePeekIsTheNewestUnreadOfTheCountedFoldersAndBounded(t *testing.T) {
	cfg := config.DefaultsMail()
	cfg.Accounts = []config.MailAccount{
		{ID: "work", Folders: []string{mailapi.Inbox, "Lists"}},
		{ID: "home", Folders: []string{mailapi.Inbox}},
	}
	b := peeking()
	svc, _ := startService(t, cfg, b, nil)
	if got := peekIDs(account(svc, "work")); !slices.Equal(got, []int64{3, 1, 4, 2, 5}) {
		t.Errorf("work peeks %v, want the newest %d of both folders, newest first", got, peekMax)
	}
	if got := peekIDs(account(svc, "home")); !slices.Equal(got, []int64{8}) {
		t.Errorf("home peeks %v, want its inbox alone and not the uncounted archive", got)
	}
	if got := b.peeks(); slices.Contains(got, "home/Archive") {
		t.Errorf("an uncounted folder was read: %v", got)
	}
}

func TestAFolderWithoutUnreadMailIsNotRead(t *testing.T) {
	b := peeking()
	b.folders["home"][0].Unread = 0
	svc, _ := startService(t, config.DefaultsMail(), b, nil)
	if got := b.peeks(); !slices.Equal(got, []string{"work/INBOX"}) {
		t.Errorf("read %v, want only the folder with unread mail", got)
	}
	if home := account(svc, "home"); len(home.Peek) != 0 || home.PeekErr != nil || home.Count != 0 {
		t.Errorf("an empty account = %+v, want no peek and no error", home)
	}
}

func TestAPeekThatCannotBeReadKeepsTheCount(t *testing.T) {
	b := peeking()
	broken := errors.New("store locked")
	b.newestErr = broken
	svc, _ := startService(t, config.DefaultsMail(), b, nil)
	work := account(svc, "work")
	if !errors.Is(work.PeekErr, broken) || len(work.Peek) != 0 {
		t.Errorf("work = %+v, want the peek's error", work)
	}
	if st := svc.State(); st.Err != nil || work.Count != 2 || st.Total != 3 {
		t.Errorf("state = %+v: a peek's failure must not fail the counts", st)
	}
}

func TestCountsChangedReadsThePeekAgain(t *testing.T) {
	b := peeking()
	svc, _ := startService(t, config.DefaultsMail(), b, nil)
	b.set(func(f *fakeBackend) {
		f.newest["work/INBOX"] = []mailapi.Summary{message(11, 200, "Cy", "new")}
		f.newest["work/Lists"] = []mailapi.Summary{message(12, 300, "List", "uncounted")}
	})
	read := len(b.peeks())
	b.send(CountsChanged{Account: "work", Folder: "Lists", Unread: 8})
	b.send(CountsChanged{Account: "work", Folder: mailapi.Inbox, Unread: 1})
	waittest.Until(t, func() bool { return slices.Equal(peekIDs(account(svc, "work")), []int64{11}) }, "the peek read again")
	if got := b.peeks()[read:]; !slices.Equal(got, []string{"work/INBOX"}) {
		t.Errorf("read %v after the changes, want the counted folder alone", got)
	}
	b.send(CountsChanged{Account: "work", Folder: mailapi.Inbox, Unread: 0})
	waittest.Until(t, func() bool { return len(account(svc, "work").Peek) == 0 }, "the emptied peek")
	if got := b.peeks()[read:]; len(got) != 1 {
		t.Errorf("an emptied folder was read: %v", got)
	}
}

func TestThePeeksGoWithLysMail(t *testing.T) {
	b := peeking()
	svc, _ := startService(t, config.DefaultsMail(), b, nil)
	b.send(Stopped{})
	waittest.Until(t, func() bool { return errors.Is(svc.State().Err, errStopped) }, "the stopped state")
	if st := svc.State(); len(st.Accounts) != 0 {
		t.Errorf("state = %+v, want no stale peeks", st)
	}
	b.send(Started{})
	waittest.Until(t, func() bool { return len(account(svc, "work").Peek) == 2 }, "the peeks read again")
}

func TestMarkReadAndArchiveGoThroughLysMail(t *testing.T) {
	b := peeking()
	svc, _ := startService(t, config.DefaultsMail(), b, nil)
	ctx := context.Background()
	if err := svc.MarkRead(ctx, 1); err != nil {
		t.Fatal(err)
	}
	if err := svc.Archive(ctx, 2); err != nil {
		t.Fatal(err)
	}
	b.mu.Lock()
	marked, archived := b.marked, b.archived
	b.mu.Unlock()
	if len(marked) != 1 || !slices.Equal(marked[0], []int64{1}) || len(archived) != 1 || !slices.Equal(archived[0], []int64{2}) {
		t.Errorf("marked %v archived %v, want message 1 read and message 2 archived", marked, archived)
	}
	refused := errors.New("dev.stubbe.lys.Mail1.Error.Offline")
	b.set(func(f *fakeBackend) { f.actErr = refused })
	if err := svc.MarkRead(ctx, 1); !errors.Is(err, refused) {
		t.Errorf("mark read = %v, want lys-mail's refusal", err)
	}
	if err := svc.Archive(ctx, 2); !errors.Is(err, refused) {
		t.Errorf("archive = %v, want lys-mail's refusal", err)
	}
}

func TestOpenCommandIsNotifyClickForTheThread(t *testing.T) {
	cfg := config.DefaultsMail()
	cfg.NotifyClick = "mail-open thread:{{ thread }}"
	if got := New(cfg, &fakeBackend{}, nil).OpenCommand(70); got != "mail-open thread:70" {
		t.Errorf("open = %q, want notify-click for thread 70", got)
	}
	cfg.NotifyClick = ""
	if got := New(cfg, &fakeBackend{}, nil).OpenCommand(70); got != "" {
		t.Errorf("open without notify-click = %q, want none", got)
	}
}

func TestAccountsChangedCountsTheNewListWithoutAskingAgain(t *testing.T) {
	b := twoAccounts()
	svc, _ := startService(t, config.DefaultsMail(), b, nil)
	b.set(func(f *fakeBackend) { f.folders["club"] = []mailapi.Folder{{Name: mailapi.Inbox, Unread: 4}} })
	b.send(AccountsChanged{Accounts: []mailapi.Account{
		{ID: "club", Name: "Club", State: mailapi.StateOnline},
		{ID: "work", Name: "Office", State: mailapi.StateOnline},
	}})
	waittest.Until(t, func() bool { return counted(svc)["club"] == 4 }, "the new account")
	st := svc.State()
	if len(st.Accounts) != 2 || st.Accounts[0].ID != "club" || st.Accounts[1].Name != "Office" || st.Total != 6 {
		t.Errorf("state = %+v, want club and the renamed work, home gone", st)
	}
	if n := b.seeds(); n != 1 {
		t.Errorf("listed the accounts %d times, want the signal's list used", n)
	}
}

func TestAccountsChangedKeepsToTheConfiguredAccounts(t *testing.T) {
	cfg := config.DefaultsMail()
	cfg.Accounts = []config.MailAccount{{ID: "club", Folders: []string{mailapi.Inbox}}}
	b := twoAccounts()
	b.folders["club"] = []mailapi.Folder{{Name: mailapi.Inbox, Unread: 4}}
	svc, _ := startService(t, cfg, b, nil)
	if !errors.Is(account(svc, "club").Err, errNoAccount) {
		t.Fatalf("club = %+v, want it not served yet", account(svc, "club"))
	}
	b.send(AccountsChanged{Accounts: append(slices.Clone(b.accounts), mailapi.Account{ID: "club", Name: "Club", State: mailapi.StateOnline})})
	waittest.Until(t, func() bool { return account(svc, "club").Err == nil }, "the configured account served")
	if st := svc.State(); len(st.Accounts) != 1 || st.Total != 4 {
		t.Errorf("state = %+v, want the configured club alone", st)
	}
}

func TestAnAccountWaitingForSignInStillCountsAndSaysSo(t *testing.T) {
	b := twoAccounts()
	b.accounts[0].State = mailapi.StateSignIn
	svc, _ := startService(t, config.DefaultsMail(), b, nil)
	work := account(svc, "work")
	if !work.SignIn || work.Err != nil || work.Count != 2 || svc.State().Err != nil {
		t.Fatalf("work = %+v, want it waiting for sign-in, counted and not failed", work)
	}
	if account(svc, "home").SignIn {
		t.Error("an online account waits for sign-in")
	}
	b.send(AccountChanged{Account: "work", State: mailapi.StateOnline})
	waittest.Until(t, func() bool { return !account(svc, "work").SignIn }, "the signed-in account")
	b.send(AccountChanged{Account: "home", State: mailapi.StateFailed, Error: "refused"})
	waittest.Until(t, func() bool { return account(svc, "home").Err != nil }, "the failed account")
	if account(svc, "home").SignIn {
		t.Error("a failed account reads as waiting for sign-in")
	}
	b.send(AccountChanged{Account: "home", State: mailapi.StateSignIn})
	waittest.Until(t, func() bool { return account(svc, "home").SignIn }, "the revoked account")
	if home := account(svc, "home"); home.Err != nil || home.Count != 1 {
		t.Errorf("home = %+v, want its failure gone and its count back", home)
	}
}
