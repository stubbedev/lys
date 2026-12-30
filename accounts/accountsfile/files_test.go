package accountsfile

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/accounts/provider"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/mail/mailapi"
)

func storeIn(t *testing.T, config string) Store {
	t.Helper()
	s, err := NewStore(provider.Known, func(name string) string {
		if name == xdg.ConfigHomeEnv {
			return config
		}
		return ""
	})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func write(t *testing.T, path, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
}

func wantAccounts(t *testing.T, s Store, n int) {
	t.Helper()
	if cfg, err := s.Load(); err != nil || len(cfg.Accounts) != n {
		t.Fatalf("loaded %d accounts, %v, want %d", len(cfg.Accounts), err, n)
	}
}

func TestMailsFileMovesOverOnceAndUnchanged(t *testing.T) {
	config := t.TempDir()
	s := storeIn(t, config)
	if want := filepath.Join(config, mailapi.Program, "accounts.yaml"); s.Former != want {
		t.Fatalf("the former file is %s, want %s", s.Former, want)
	}
	if want := filepath.Join(config, "lys", "accounts.yaml"); s.File != want {
		t.Fatalf("the file is %s, want %s", s.File, want)
	}
	write(t, s.Former, full)
	if moved, err := s.Adopt(); err != nil || !moved {
		t.Fatalf("moved %t, %v", moved, err)
	}
	if data, err := os.ReadFile(s.File); err != nil || string(data) != full {
		t.Fatalf("the moved file holds %q, %v", data, err)
	}
	if target, err := os.Readlink(s.Former); err != nil || target != "../lys/accounts.yaml" {
		t.Fatalf("the former file links to %q, %v", target, err)
	}
	if data, err := os.ReadFile(s.Former); err != nil || string(data) != full {
		t.Fatalf("a Mail from before reads %q, %v", data, err)
	}
	wantAccounts(t, s, 2)
	if moved, err := s.Adopt(); err != nil || moved {
		t.Fatalf("moved again: %t, %v", moved, err)
	}

	if err := os.Remove(s.Former); err != nil {
		t.Fatal(err)
	}
	write(t, s.Former, "accounts: []\n")
	if moved, err := s.Adopt(); err != nil || moved {
		t.Fatalf("a second file moved over the accounts: %t, %v", moved, err)
	}
	if data, err := os.ReadFile(s.Former); err != nil || string(data) != "accounts: []\n" {
		t.Fatalf("a file somebody put there became %q, %v", data, err)
	}
	wantAccounts(t, s, 2)
}

func TestAMoveThatWasCutShortIsFinished(t *testing.T) {
	s := storeIn(t, t.TempDir())
	write(t, s.Former, full)
	write(t, s.File, full)
	if moved, err := s.Adopt(); err != nil || moved {
		t.Fatalf("moved %t, %v", moved, err)
	}
	if target, err := os.Readlink(s.Former); err != nil || target != "../lys/accounts.yaml" {
		t.Fatalf("the former file links to %q, %v", target, err)
	}
	wantAccounts(t, s, 2)
}

func TestAFileThatIsNotThereIsNotAFileWithoutAccounts(t *testing.T) {
	s := storeIn(t, t.TempDir())
	if moved, err := s.Adopt(); moved || err != nil {
		t.Fatalf("moved %t, %v", moved, err)
	}
	if _, err := s.Load(); !errors.Is(err, accountsapi.ErrNoFile) || !strings.Contains(err.Error(), s.File) {
		t.Fatalf("no file: %v, want ErrNoFile that names %s", err, s.File)
	}
	write(t, s.File, "accounts: []\n")
	wantAccounts(t, s, 0)
}

func TestALinkIsLeftAloneAndReadInPlace(t *testing.T) {
	for name, link := range map[string]func(t *testing.T, s Store, generated string){
		"the file": func(t *testing.T, s Store, generated string) {
			if err := os.MkdirAll(filepath.Dir(s.Former), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(filepath.Join(generated, FileName), s.Former); err != nil {
				t.Fatal(err)
			}
		},
		"its directory": func(t *testing.T, s Store, generated string) {
			if err := os.Symlink(generated, filepath.Dir(s.Former)); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			s, generated := storeIn(t, t.TempDir()), t.TempDir()
			write(t, filepath.Join(generated, FileName), full)
			link(t, s, generated)
			moved, err := s.Adopt()
			if moved || !errors.Is(err, accountsapi.ErrLinked) || !strings.Contains(err.Error(), s.File) {
				t.Fatalf("moved %t, %v, want ErrLinked that names %s", moved, err, s.File)
			}
			wantAccounts(t, s, 2)

			write(t, s.File, "accounts: []\n")
			if _, err := s.Adopt(); err != nil {
				t.Fatalf("with the accounts written in their place: %v", err)
			}
			wantAccounts(t, s, 0)
		})
	}
}

func TestAFileThatCannotMoveIsUsedWhereItIs(t *testing.T) {
	s := storeIn(t, t.TempDir())
	write(t, s.Former, full)
	write(t, filepath.Dir(s.File), "not a directory")
	if moved, err := s.Adopt(); moved || err == nil {
		t.Fatalf("moved %t, %v", moved, err)
	}
	if data, err := os.ReadFile(s.Former); err != nil || string(data) != full {
		t.Fatalf("a failed move left %q, %v", data, err)
	}
}

func TestSaveWritesPrivatelyAndARefusedOneChangesNothing(t *testing.T) {
	s := storeIn(t, t.TempDir())
	one := parseOne(t, "imap: {host: h}, smtp: {host: h}")
	if err := s.Save(Config{Accounts: []accountsapi.Account{one}}); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(s.File)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v, %v, want 0600", info, err)
	}
	if err := s.Save(Config{Accounts: []accountsapi.Account{{ID: "BAD"}}}); err == nil {
		t.Fatal("saved an invalid account")
	}
	wantAccounts(t, s, 1)
}

func TestSaveRefusesALink(t *testing.T) {
	s, generated := storeIn(t, t.TempDir()), filepath.Join(t.TempDir(), "generated.yaml")
	write(t, generated, "accounts: []\n")
	if err := os.MkdirAll(filepath.Dir(s.File), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(generated, s.File); err != nil {
		t.Fatal(err)
	}
	if err := s.Save(Config{}); !errors.Is(err, accountsapi.ErrLinked) || !strings.Contains(err.Error(), s.File) {
		t.Fatalf("saving over a link: %v, want ErrLinked naming the file", err)
	}
	if target, err := os.Readlink(s.File); err != nil || target != generated {
		t.Fatalf("the link was replaced: %q, %v", target, err)
	}
	if err := os.Remove(generated); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Load(); err == nil {
		t.Fatal("a link to nothing is no accounts rather than an error")
	}
}

func TestLoadNamesTheFileThatHasAMistake(t *testing.T) {
	s := storeIn(t, t.TempDir())
	write(t, s.File, "accounts: [")
	if _, err := s.Load(); !errors.Is(err, accountsapi.ErrBadFile) || !strings.Contains(err.Error(), s.File) {
		t.Fatalf("a broken file: %v", err)
	}
}
