package search

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/logtest"
	"github.com/stubbedev/lys/secrets/vault"
)

// fakeVault is an open vault whose codes expire at expires; an item it
// does not list is gone, and a protected one opens with "master".
type fakeVault struct {
	items        []vault.Item
	err          error
	expires      time.Time
	reads        []string
	sends        []vault.NewTextSend
	fileSends    []vault.NewFileSend
	newFileSends []vault.NewFileSend
	sendErr      error
	fileSendErr  error
	sendFileErr  error
}

func (v *fakeVault) Items(context.Context) ([]vault.Item, error) { return v.items, v.err }

func (v *fakeVault) Field(_ context.Context, id string, f vault.Field, password string) (vault.Value, error) {
	v.reads = append(v.reads, id)
	i := slices.IndexFunc(v.items, func(it vault.Item) bool { return it.ID == id })
	switch {
	case i < 0:
		return vault.Value{}, fmt.Errorf("item %s: %w", id, vault.ErrNoSuchItem)
	case v.items[i].Reprompt && password != "master":
		return vault.Value{}, vault.ErrWrongPassword
	case f != vault.FieldTOTP:
		return vault.Value{}, vault.ErrNoSuchField
	}
	return vault.Value{Text: "123456", Expires: v.expires}, nil
}

func (v *fakeVault) CreateTextSend(_ context.Context, s vault.NewTextSend) (vault.CreatedSend, error) {
	if v.sendErr != nil {
		return vault.CreatedSend{}, v.sendErr
	}
	v.sends = append(v.sends, s)
	return vault.CreatedSend{ID: "s1", URL: "https://send.example/#/s1/key"}, nil
}

func (v *fakeVault) CreateFileSend(_ context.Context, s vault.NewFileSend) (vault.CreatedSend, error) {
	err := v.fileSendErr
	if err == nil {
		err = v.sendFileErr
	}
	if err == nil {
		err = v.sendErr
	}
	if err != nil {
		return vault.CreatedSend{}, err
	}
	v.fileSends = append(v.fileSends, s)
	v.newFileSends = append(v.newFileSends, s)
	return vault.CreatedSend{ID: "s1", URL: "https://send.example/#/s1/key"}, nil
}

var vaultNow = time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)

func vaultDeps(v *fakeVault, secrets *fakeSecrets) BitwardenDeps {
	return BitwardenDeps{
		Vault: v, Secrets: secrets, SendLifetime: 7 * 24 * time.Hour, Now: func() time.Time { return vaultNow },
		Presets: func() []PasswordPreset {
			return []PasswordPreset{
				{Name: "Strong", Caption: "32 · a-z A-Z", Icon: symbolic.KeyRound, Generate: func() (string, error) { return "drawn-value", nil }},
				{Name: "Broken", Generate: func() (string, error) { return "", errors.New("no randomness") }},
			}
		},
	}
}

func codesFixture() *fakeVault {
	return &fakeVault{expires: vaultNow.Add(23 * time.Second), items: []vault.Item{
		{ID: "gh", Name: "GitHub", Username: "me", Fields: []vault.Field{vault.FieldPassword, vault.FieldUsername, vault.FieldTOTP}},
		{ID: "bank", Name: "Bank", Reprompt: true, Fields: []vault.Field{vault.FieldPassword, vault.FieldTOTP}},
		{ID: "mail", Name: "Mail", Fields: []vault.Field{vault.FieldPassword}},
		{ID: "broken", Name: "Broken", Undecryptable: true, Fields: []vault.Field{vault.FieldTOTP}},
	}}
}

func codeRows(t *testing.T, p *VerificationCodes) []Entry {
	t.Helper()
	var rows []Entry
	p.Load(context.Background(), func(e []Entry) { rows = e })
	return rows
}

func TestAVerificationCodeIsCopiedAsASecretWithTheSecondsItHasLeft(t *testing.T) {
	v, secrets := codesFixture(), &fakeSecrets{}
	p := NewVerificationCodes(vaultDeps(v, secrets))
	rows := codeRows(t, p)
	if got := fallbackTitles(rows); !slices.Equal(got, []string{"GitHub", "Bank"}) {
		t.Fatalf("rows %q: only the items with a code that opened", got)
	}
	if len(v.reads) != 0 || rows[0].Learn != "vault-code:gh" || rows[0].Preview.Any() {
		t.Fatalf("listing read %v, learns %q", v.reads, rows[0].Learn)
	}
	o := p.Actions(rows[0])[0].Run(context.Background())
	if o != (Stay{Message: shelllocale.T("launcher-vault-code-copied", i18n.Int("seconds", 23))}) {
		t.Errorf("copy = %#v, want the seconds left said", o)
	}
	if !slices.Equal(secrets.copied, []string{"123456"}) || secrets.expires[0] != 23*time.Second {
		t.Errorf("copied %q expiring %v, want the code cleared as it expires", secrets.copied, secrets.expires)
	}
}

func TestAProtectedItemsCodeAsksForTheMasterPassword(t *testing.T) {
	v, secrets := codesFixture(), &fakeSecrets{}
	p := NewVerificationCodes(vaultDeps(v, secrets))
	bank := codeRows(t, p)[1]
	push, ok := p.Actions(bank)[0].Run(context.Background()).(Push)
	if !ok || !push.Level.Mask || len(v.reads) != 0 {
		t.Fatalf("a protected item: %#v, read %v", push, v.reads)
	}
	if o, ok := push.Level.Submit(context.Background(), "wrong").(Replace); !ok || o.Level.Message != shelllocale.T("launcher-vault-wrong-password") || !o.Level.Mask || len(secrets.copied) != 0 {
		t.Errorf("a wrong password: %#v, copied %q", o, secrets.copied)
	}
	if _, ok := push.Level.Submit(context.Background(), "master").(Stay); !ok || !slices.Equal(secrets.copied, []string{"123456"}) {
		t.Errorf("the right password copied %q", secrets.copied)
	}
}

func TestACodeOfAnItemGoneOrAVaultNotOpenSaysSoOrShowsNothing(t *testing.T) {
	logtest.Capture(t)
	v, secrets := codesFixture(), &fakeSecrets{}
	p := NewVerificationCodes(vaultDeps(v, secrets))
	gh := codeRows(t, p)[0]
	v.items = v.items[1:]
	if o, ok := p.Actions(gh)[0].Run(context.Background()).(Failed); !ok || o.Summary != shelllocale.T("launcher-vault-item-gone", i18n.Str("item", "GitHub")) || !errors.Is(o.Err, vault.ErrNoSuchItem) {
		t.Errorf("an item gone: %#v", o)
	}
	for _, err := range []error{vault.ErrLocked, errors.New(dbusx.NameServiceUnknown)} {
		if rows := codeRows(t, NewVerificationCodes(vaultDeps(&fakeVault{err: err}, secrets))); rows != nil {
			t.Errorf("%v: rows %q", err, fallbackTitles(rows))
		}
	}
}

func TestTheGeneratorCopiesAFreshValueAsASecret(t *testing.T) {
	secrets := &fakeSecrets{}
	p := NewPasswordGenerator(vaultDeps(&fakeVault{}, secrets))
	var rows []Entry
	p.Load(context.Background(), func(e []Entry) { rows = e })
	if len(rows) != 2 || rows[0].Title != shelllocale.T("launcher-generate-preset", i18n.Str("preset", "Strong")) || rows[0].Subtitle != "32 · a-z A-Z" {
		t.Fatalf("rows %+v", rows)
	}
	closes(t, p.Actions(rows[0])[0].Run(context.Background()))
	if !slices.Equal(secrets.copied, []string{"drawn-value"}) {
		t.Errorf("copied %q", secrets.copied)
	}
	if _, ok := p.Actions(rows[1])[0].Run(context.Background()).(Failed); !ok || len(secrets.copied) != 1 {
		t.Error("a generator that failed copied something or closed")
	}
}

func TestSendTextCreatesASendAndCopiesItsLinkAsASecret(t *testing.T) {
	v, secrets := &fakeVault{}, &fakeSecrets{}
	p := NewBitwardenSend(vaultDeps(v, secrets))
	var rows []Entry
	p.Load(context.Background(), func(e []Entry) { rows = e })
	if len(rows) != 1 || !p.TakesQuery(rows[0]) {
		t.Fatalf("rows %+v", rows)
	}
	push, ok := p.PassQuery(context.Background(), rows[0], "the query").(Push)
	if !ok || push.Level.Query != "the query" {
		t.Fatalf("Tab = %#v, want the text level holding the query", push)
	}
	if o, ok := push.Level.Submit(context.Background(), "  ").(Stay); !ok || o.Message == "" || len(v.sends) != 0 {
		t.Errorf("blank text: %#v", o)
	}
	text := strings.Repeat("n", 70) + "\nsecond line"
	closes(t, push.Level.Submit(context.Background(), text))
	want := vault.NewTextSend{Name: strings.Repeat("n", sendNameRunes) + "…", Text: text, Deletion: vaultNow.Add(7 * 24 * time.Hour)}
	if !slices.Equal(v.sends, []vault.NewTextSend{want}) || !slices.Equal(secrets.copied, []string{"https://send.example/#/s1/key"}) {
		t.Errorf("sent %+v, copied %q", v.sends, secrets.copied)
	}
	v.sendErr = fmt.Errorf("%w: text too long", vault.ErrInvalidInput)
	if _, ok := push.Level.Submit(context.Background(), "x").(Failed); !ok || len(secrets.copied) != 1 {
		t.Error("a Send refused closed the panel or copied")
	}
	if p.TakesQuery(Entry{Data: "other"}) {
		t.Error("another row takes the query")
	}
}

func TestSendFileCreatesAFileSendAndCopiesItsLinkAsASecret(t *testing.T) {
	v, secrets := &fakeVault{}, &fakeSecrets{}
	d := vaultDeps(v, secrets)
	send := NewBitwardenFileSend(d)
	files := NewFiles(Env{}, FilesConfig{SendFile: send})
	file := Entry{Data: &fileData{path: "/home/x/plan.txt"}}
	action := actionTitled(t, files.Actions(file), shelllocale.T("launcher-send-file"))
	closes(t, action.Run(context.Background()))
	want := vault.NewFileSend{Name: "plan.txt", File: "/home/x/plan.txt", Deletion: vaultNow.Add(7 * 24 * time.Hour)}
	if !slices.Equal(v.fileSends, []vault.NewFileSend{want}) || !slices.Equal(secrets.copied, []string{"https://send.example/#/s1/key"}) || secrets.expires[0] != 0 {
		t.Errorf("sent %+v, copied %q expiring %v", v.fileSends, secrets.copied, secrets.expires)
	}
	dir := Entry{Data: &fileData{path: "/home/x", dir: true}}
	if slices.ContainsFunc(files.Actions(dir), func(a Action) bool { return a.Title == shelllocale.T("launcher-send-file") }) {
		t.Error("a folder offers Send File with Bitwarden")
	}
	if plain := NewFiles(Env{}, FilesConfig{}).Actions(file); slices.ContainsFunc(plain, func(a Action) bool { return a.Title == shelllocale.T("launcher-send-file") }) {
		t.Error("a file offers Send File with Bitwarden without the source")
	}
	p := NewBitwardenSend(d)
	if got := actionTitled(t, files.Actions(file), shelllocale.T("launcher-send-file")); got.Title == "" {
		t.Error("the Bitwarden Send source does not offer the file action")
	}
	if got := p.FileSend()("/home/x/plan.txt"); got.Title != action.Title {
		t.Errorf("BitwardenSend.FileSend title = %q, want %q", got.Title, action.Title)
	}
	v.fileSendErr = fmt.Errorf("%w: file too large", vault.ErrInvalidInput)
	if _, ok := action.Run(context.Background()).(Failed); !ok || len(secrets.copied) != 1 {
		t.Error("a file Send refused closed the panel or copied")
	}
}
