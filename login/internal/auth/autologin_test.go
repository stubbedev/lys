package auth

import (
	"errors"
	"testing"

	"github.com/stubbedev/lys/lib/pam"
	"github.com/stubbedev/lys/login/program"
)

func diskKey(secret string) diskPassphraseFunc {
	return func() ([]byte, error) {
		if secret == "" {
			return nil, nil
		}
		return []byte(secret), nil
	}
}

func TestAutologinTakesTheDiskPassphraseAsTheSecret(t *testing.T) {
	f := &fakePAM{permit: true}
	l, err := logins{pam: f, diskKey: diskKey("luks passphrase")}.passwordless(program.AutologinService, "alice")
	if err != nil {
		t.Fatal(err)
	}
	if got := string(l.TakeSecret().Password); got != "luks passphrase" {
		t.Errorf("the secret is %q, want the passphrase systemd-cryptsetup cached", got)
	}
	if f.service != program.AutologinService || f.user != "alice" {
		t.Errorf("transaction %s for %s", f.service, f.user)
	}
}

func TestAutologinWithoutAKeyHasNoSecret(t *testing.T) {
	l, err := logins{pam: &fakePAM{permit: true}, diskKey: diskKey("")}.passwordless(program.AutologinService, "alice")
	if err != nil {
		t.Fatal(err)
	}
	if secret := l.TakeSecret().Password; secret != nil {
		t.Errorf("no key left a secret %q", secret)
	}
}

func TestAutologinFailsWhenTheKeyringCannotBeRead(t *testing.T) {
	broken := errors.New("keyctl read: permission denied")
	_, err := logins{pam: &fakePAM{permit: true}, diskKey: func() ([]byte, error) { return nil, broken }}.passwordless(program.AutologinService, "alice")
	if !errors.Is(err, broken) {
		t.Fatalf("an unreadable keyring: %v, want it reported", err)
	}
}

func TestAutologinRefusesAStackThatAsks(t *testing.T) {
	f := &fakePAM{password: "pw", batches: [][]pamMessage{{{style: pamPromptEchoOff, text: pam.PasswordPrompt}}}}
	_, err := logins{pam: f, diskKey: diskKey("unused")}.passwordless(program.AutologinService, "alice")
	if _, ok := errors.AsType[*RefusedError](err); !ok {
		t.Fatalf("a prompting stack: %v, want a refusal", err)
	}
}

func TestTheDiskKeyYieldsItsLastPassword(t *testing.T) {
	for _, c := range []struct{ payload, want string }{
		{"only", "only"},
		{"first\x00second", "second"},
		{"first\x00second\x00", "second"},
		{"", ""},
		{"\x00", ""},
	} {
		payload := []byte(c.payload)
		if got := string(lastPassword(payload)); got != c.want {
			t.Errorf("lastPassword(%q) = %q, want %q", c.payload, got, c.want)
		}
		for _, b := range payload {
			if b != 0 {
				t.Errorf("lastPassword(%q) left the payload uncleared: %q", c.payload, payload)
				break
			}
		}
	}
}
