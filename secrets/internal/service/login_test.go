package service

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/kernfs"
	"github.com/stubbedev/lys/secrets/internal/keyring"
	"github.com/stubbedev/lys/secrets/internal/lockedmem"
)

func TestStartRefusesAConfigMissingADependency(t *testing.T) {
	t.Parallel()
	for name, drop := range map[string]func(*Config){
		"Stretch": func(c *Config) { c.Derivation.Keys.Stretch = nil },
		"Memory":  func(c *Config) { c.Derivation.Keys.Memory = nil },
		"Now":     func(c *Config) { c.Now = nil },
		"Proc":    func(c *Config) { c.Proc = "" },
		"Self":    func(c *Config) { c.Self = "" },
		"Logf":    func(c *Config) { c.Logf = nil },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			cfg := Config{Dir: t.TempDir(), Derivation: keyring.Derivation{KDF: testKDF, Keys: keyring.Keys{Stretch: keyring.Argon2id, Memory: lockedmem.NewMemory(t.Logf)}}, Prompter: &fakePrompter{}, Now: time.Now, Proc: kernfs.Proc, Self: testSelf, Logf: t.Logf}
			drop(&cfg)
			if svc, err := Start(nil, cfg); err == nil || !strings.HasPrefix(err.Error(), "start the secret service: ") {
				t.Errorf("Start without %s = %v, %v; want it refused", name, svc, err)
			}
		})
	}
}

func TestALoginSecretIsOwnedByLysSecretsItself(t *testing.T) {
	f := newFixture(t)
	if _, err := f.svc.UnlockLogin([]byte("pw")); err != nil {
		t.Fatal(err)
	}
	attrs := map[string]string{"purpose": "test"}
	if err := f.svc.StoreLoginSecret("Test", attrs, []byte("s3cret")); err != nil {
		t.Fatal(err)
	}
	f.svc.mu.Lock()
	kr := f.svc.colls[LoginID].kr
	ids := kr.Search(attrs)
	it, err := kr.Item(ids[0])
	f.svc.mu.Unlock()
	if err != nil || len(ids) != 1 || !slices.Equal(it.Owners, []keyring.Owner{testSelf}) {
		t.Errorf("the login secret is %+v (%v), %d of them; want one owned by %s", it, err, len(ids), testSelf)
	}
	if secret, found, err := f.svc.LoginSecret(attrs); err != nil || !found || string(secret) != "s3cret" {
		t.Errorf("LoginSecret = %q, %v, %v", secret, found, err)
	}
}
