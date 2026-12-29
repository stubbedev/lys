// Package accountstest runs lys-accounts as it is on a bus of the test, with a
// keyring in memory and a user who only listens.
package accountstest

import (
	"context"
	"crypto/rand"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/accounts/accountsbus"
	"github.com/stubbedev/lys/accounts/accountsfile"
	"github.com/stubbedev/lys/accounts/credential"
	"github.com/stubbedev/lys/accounts/credential/credentialtest"
	"github.com/stubbedev/lys/accounts/discover/discovertest"
	"github.com/stubbedev/lys/accounts/oauth"
	"github.com/stubbedev/lys/accounts/provider"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/mail/mailapi"
)

// Announced is what the user was told, and Until ends once it is taken back.
type Announced struct {
	Account accountsapi.Account
	Until   context.Context
}

type announcer chan Announced

func (a announcer) SignInEnded(ctx context.Context, account accountsapi.Account) error {
	a <- Announced{Account: account, Until: ctx}
	<-ctx.Done()
	return nil
}

// Logs is what the service logged.
type Logs struct {
	mu   sync.Mutex
	text strings.Builder
}

func (l *Logs) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.text.Write(p)
}

func (l *Logs) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.text.String()
}

// everyone lets the programs of a test, which are the test itself, do all.
type everyone struct{}

func (everyone) Runs(string, accountsapi.Service) error { return nil }
func (everyone) Manages(string) error                   { return nil }
func (everyone) Left(string)                            {}

// Service is a lys-accounts that Serve starts. What it works with may be
// changed until then.
type Service struct {
	Bus     *dbustest.Bus
	Store   accountsfile.Store
	Keyring credential.Keyring
	HTTP    *http.Client
	World   discovertest.World
	Now     func() time.Time
	// Gate lets everyone do all unless the test replaces it.
	Gate accountsbus.Gate
	// Start finds every program running unless the test replaces it.
	Start     func(context.Context, accountsapi.Service) error
	Announced chan Announced
	Logs      *Logs

	running *accountsbus.Service
}

// New is a service whose files are in a directory of the test.
func New(t testing.TB, bus *dbustest.Bus, table provider.Table) *Service {
	t.Helper()
	dir := t.TempDir()
	return &Service{
		Bus: bus, Keyring: credentialtest.New(), HTTP: &http.Client{Timeout: time.Second}, Now: time.Now, Gate: everyone{},
		Start:     func(context.Context, accountsapi.Service) error { return nil },
		Store:     accountsfile.Store{Table: table, File: filepath.Join(dir, "lys", accountsfile.FileName), Former: filepath.Join(dir, mailapi.Program, accountsfile.FileName)},
		Announced: make(chan Announced, 8), Logs: &Logs{},
	}
}

// Serve runs the service until the test is over.
func (s *Service) Serve(t testing.TB) {
	t.Helper()
	s.running = accountsbus.New(s.Bus.Conn(t), accountsbus.Config{
		Store:    s.Store,
		Effects:  oauth.Effects{Keyring: s.Keyring, HTTP: s.HTTP, Now: s.Now, Random: rand.Reader},
		Finder:   s.World.Finder(provider.Known),
		Announce: announcer(s.Announced),
		Gate:     s.Gate,
		Start:    s.Start,
		Log:      log.New(s.Logs, "", 0),
	})
	release, err := s.running.Serve()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		release()
		s.running.Close()
	})
}

// FollowFile has the running service follow its file.
func (s *Service) FollowFile(t testing.TB) {
	t.Helper()
	watcher, err := s.Store.Watch(time.Millisecond, func(err error) { t.Error(err) })
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		s.running.Follow(ctx, watcher.Changed())
	}()
	t.Cleanup(func() {
		cancel()
		<-done
		if err := watcher.Close(); err != nil {
			t.Error(err)
		}
	})
}

// Client asks the service on a connection of its own.
func (s *Service) Client(t testing.TB) accountsapi.Client {
	t.Helper()
	return accountsapi.NewClient(s.Bus.Conn(t))
}

// Write puts data in a file, with the directory it is in.
func Write(t testing.TB, path, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
}
