package settings

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/mail/mailapi"
)

type fakeMailFolders struct {
	accounts []mailapi.Account
	folders  map[string][]mailapi.Folder
	err      error
}

func (s *fakeMailFolders) Accounts(context.Context) ([]mailapi.Account, error) {
	return s.accounts, s.err
}

func (s *fakeMailFolders) Folders(_ context.Context, id string) ([]mailapi.Folder, error) {
	return s.folders[id], s.err
}

func TestMailFoldersListEveryAccountsFoldersInboxFirst(t *testing.T) {
	service := &fakeMailFolders{}
	m := mailServices{mail: service}
	service.accounts = []mailapi.Account{{ID: "a"}, {ID: "b"}}
	service.folders = map[string][]mailapi.Folder{"a": {{Name: "Lists"}, {Name: mailapi.Inbox}}, "b": {{Name: "Archive"}, {Name: "Lists"}}}
	if got, err := m.folders(context.Background()); err != nil || !slices.Equal(got, []string{mailapi.Inbox, "Archive", "Lists"}) {
		t.Errorf("folders %v, %v", got, err)
	}
	service.err = errors.New("lys-mail is not running")
	if _, err := m.folders(context.Background()); !errors.Is(err, service.err) {
		t.Errorf("folders without lys-mail: %v", err)
	}
}

type fakeMail struct{ all []accountsapi.Account }

func (c fakeMail) Accounts(context.Context) ([]accountsapi.Account, error) { return c.all, nil }

func (fakeMail) folders(context.Context) ([]string, error) {
	return []string{mailapi.Inbox, "Lists"}, nil
}

func mailKit(t *testing.T, all ...accountsapi.Account) *kit {
	t.Helper()
	k := testKit(t, "")
	k.mailAccounts = func() (mailControl, func(), error) { return fakeMail{all}, func() {}, nil }
	return k
}

func TestMailAccountCards(t *testing.T) {
	k := testKit(t, "")
	path := "modules.mail.accounts"
	c := cardListFor(t, k, k.store, field(path, mailAccountList))
	c.local = append(c.local, c.spec.blank())
	c.commit()
	c.rebuild()
	layOutCards(c)
	if got, _ := k.store.value(path).([]any); len(got) != 0 {
		t.Fatalf("an account without an id was stored: %v", got)
	}
	mustPartAt[*liveText](c.cards[0].identity.widget()).root.Insert("work")
	got, _ := k.store.value(path).([]any)
	if len(got) != 1 {
		t.Fatalf("an account with an id stored %v", got)
	}
	m := got[0].(map[string]any)
	if folders, _ := m["folders"].([]any); m["id"] != "work" || len(folders) != 1 || folders[0] != mailapi.Inbox || m["provider"] != "generic" {
		t.Errorf("account %v, want the id with its inbox and the default provider", m)
	}
	if _, has := m["icon"]; has {
		t.Errorf("an empty icon was stored: %v", m)
	}
	provider := mustPartAt[*choiceControl](c.cards[0].controls[1].widget())
	pickChoice(provider.pick, slices.Index(shownValues(provider), "fastmail"))
	folders := mustPartAt[*nameChips](c.cards[0].controls[0].widget())
	folders.entry.SetText("Lists")
	folders.add()
	folders.entry.SetText("Lists")
	folders.add()
	if !folders.problem.Visible() {
		t.Error("a folder counted twice was taken")
	}
	_ = c.fieldSlot(0, "icon").set(symbolic.Mail)
	_ = c.fieldSlot(0, "icon").set("")
	got, _ = k.store.value(path).([]any)
	if _, has := got[0].(map[string]any)["icon"]; has {
		t.Errorf("a cleared icon was stored: %v", got[0])
	}
	cfg := k.store.svc.Config()
	if len(cfg.Mail.Accounts) != 1 || cfg.Mail.Accounts[0].Provider != config.MailProviderFastmail || cfg.Mail.Accounts[0].Icon != nil || !slices.Equal(cfg.Mail.Accounts[0].Folders, []string{mailapi.Inbox, "Lists"}) {
		t.Errorf("config accounts %+v", cfg.Mail.Accounts)
	}
}
