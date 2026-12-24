package service

import (
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/kernfs"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/secrets/internal/keyring"
	"github.com/stubbedev/lys/secrets/internal/lockedmem"
	"github.com/stubbedev/lys/secrets/secretbus"
)

const testInterface = "org.example.Test"

// The watch of clients leaving reads every signal the service's
// connection is sent, and closes the descriptors of those it drops.
func TestTheDescriptorsOfSignalsTheLeaverWatchDropsAreClosed(t *testing.T) {
	f := newFixture(t)
	rule := []dbus.MatchOption{dbus.WithMatchInterface(testInterface)}
	if err := f.svc.conn.AddMatchSignal(rule...); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.svc.conn.RemoveMatchSignal(rule...) })
	pipe := dbustest.NewPipe(t)
	client := f.bus.Conn(t)
	sess := openSession(t, client)
	if err := client.Emit("/", testInterface+".Hand", pipe.Write); err != nil {
		t.Fatal(err)
	}
	_ = client.Close()
	waittest.Until(t, func() bool { return !f.sessionOpen(sess) }, "the session to close with its client")
	pipe.RequireEveryCopyClosed(t)
}

// Close and a failed Start leave the connection's match rules as they
// were.
func TestTheLeaverWatchLeavesNoMatchRule(t *testing.T) {
	bus := dbustest.Session(t)
	conn := bus.Conn(t)
	before := dbustest.MatchRules(t, conn)
	svc, err := Start(conn, Config{Dir: t.TempDir(), Derivation: keyring.Derivation{KDF: testKDF, Keys: keyring.Keys{Stretch: keyring.Argon2id, Memory: lockedmem.NewMemory(t.Logf)}}, Prompter: &fakePrompter{}, Now: time.Now, Proc: kernfs.Proc, Self: testSelf, Logf: t.Logf})
	if err != nil {
		t.Fatal(err)
	}
	if got := dbustest.MatchRules(t, conn); slices.Equal(got, before) {
		t.Fatalf("match rules while serving = %q, want the leaver watch's added", got)
	}
	svc.Close()
	if got := dbustest.MatchRules(t, conn); !slices.Equal(got, before) {
		t.Errorf("match rules after Close = %q, want %q", got, before)
	}
	other := bus.Conn(t)
	if _, err := other.RequestName(secretbus.BusName, dbus.NameFlagDoNotQueue); err != nil {
		t.Fatal(err)
	}
	if _, err := Start(conn, Config{Dir: t.TempDir(), Derivation: keyring.Derivation{KDF: testKDF, Keys: keyring.Keys{Stretch: keyring.Argon2id, Memory: lockedmem.NewMemory(t.Logf)}}, Prompter: &fakePrompter{}, Now: time.Now, Proc: kernfs.Proc, Self: testSelf, Logf: t.Logf}); err == nil {
		t.Fatal("Start beside another provider succeeded")
	}
	if got := dbustest.MatchRules(t, conn); !slices.Equal(got, before) {
		t.Errorf("match rules after a failed Start = %q, want %q", got, before)
	}
}
