package credential_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/accounts/credential"
	"github.com/stubbedev/lys/accounts/credential/credentialtest"
)

func store(t *testing.T, k *credentialtest.Keyring, attrs map[string]string, value string) {
	t.Helper()
	if err := k.Store(t.Context(), "", attrs, []byte(value)); err != nil {
		t.Fatal(err)
	}
}

func want(t *testing.T, k *credentialtest.Keyring, p accountsapi.Protocol, password string) {
	t.Helper()
	got, err := credential.Password(t.Context(), k, "work", p)
	if password == "" {
		if !errors.Is(err, accountsapi.ErrNoPassword) || !strings.Contains(err.Error(), "work") || !strings.Contains(err.Error(), string(p)) {
			t.Errorf("%s: %q, %v, want ErrNoPassword", p, got, err)
		}
		return
	}
	if err != nil || string(got) != password {
		t.Errorf("%s: %q, %v, want %q", p, got, err, password)
	}
}

func TestThePasswordsMailHasStillLogItIn(t *testing.T) {
	k := credentialtest.New()
	store(t, k, map[string]string{"xdg:schema": "dev.stubbe.lys.Mail.Password", "account": "work", "protocol": "imap"}, "in")
	store(t, k, map[string]string{"xdg:schema": "dev.stubbe.lys.Mail.Password", "account": "work", "protocol": "smtp"}, "out")
	want(t, k, accountsapi.IMAP, "in")
	want(t, k, accountsapi.SMTP, "out")
	want(t, k, accountsapi.CalDAV, "")
}

func TestOnePasswordIsForEveryServiceWithoutItsOwn(t *testing.T) {
	k := credentialtest.New()
	store(t, k, credential.OfMail("work", accountsapi.IMAP), "old")
	if err := credential.SetPassword(t.Context(), k, "work", accountsapi.ServiceCalendar, []byte("calendars")); err != nil {
		t.Fatal(err)
	}
	want(t, k, accountsapi.IMAP, "old")
	want(t, k, accountsapi.SMTP, "")
	want(t, k, accountsapi.CardDAV, "")
	if err := credential.SetPassword(t.Context(), k, "work", "", []byte("one")); err != nil {
		t.Fatal(err)
	}
	want(t, k, accountsapi.IMAP, "one")
	want(t, k, accountsapi.SMTP, "one")
	want(t, k, accountsapi.CalDAV, "calendars")
	want(t, k, accountsapi.CardDAV, "one")
	if k.Len() != 2 {
		t.Errorf("%d items, want the account's and the calendar's", k.Len())
	}
}

func TestForgettingAnAccountLeavesTheOthers(t *testing.T) {
	k := credentialtest.New()
	for _, id := range []accountsapi.ID{"work", "home"} {
		store(t, k, credential.OfAccount(id), "one")
		store(t, k, credential.OfService(id, accountsapi.ServiceContacts), "two")
		store(t, k, credential.OfMail(id, accountsapi.SMTP), "three")
	}
	if err := credential.ForgetPasswords(t.Context(), k, "work"); err != nil {
		t.Fatal(err)
	}
	for _, p := range accountsapi.Protocols() {
		want(t, k, p, "")
	}
	if k.Len() != 3 {
		t.Errorf("%d items of the other account are left, want 3", k.Len())
	}
}

func TestAKeyringThatFailsIsNotAMissingPassword(t *testing.T) {
	k := credentialtest.New()
	k.Fail(errors.New("bus down"))
	if _, err := credential.Password(t.Context(), k, "work", accountsapi.IMAP); err == nil || errors.Is(err, accountsapi.ErrNoPassword) || !strings.Contains(err.Error(), "bus down") {
		t.Errorf("reading: %v", err)
	}
	if err := credential.SetPassword(t.Context(), k, "work", "", nil); err == nil {
		t.Error("storing in a keyring that fails succeeded")
	}
	if err := credential.ForgetPasswords(t.Context(), k, "work"); err == nil {
		t.Error("forgetting in a keyring that fails succeeded")
	}
}
