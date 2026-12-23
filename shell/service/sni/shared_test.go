package sni

import (
	"testing"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/statusnotifier"
)

func TestCloseHandsTheWatcherAndASharedConnectionBack(t *testing.T) {
	bus := dbustest.Start(t)
	conn := bus.Conn(t)
	host, err := NewHostOn(conn, NewStore())
	if err != nil {
		t.Fatal(err)
	}
	if err := host.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if rules := dbustest.MatchRules(t, conn); len(rules) != 0 {
		t.Fatalf("Close left the match rules %q", rules)
	}
	if err := dbustest.RoundTrip(conn); err != nil {
		t.Fatalf("Close closed the shared connection: %v", err)
	}
	hasOwner, err := dbusx.HasOwner(t.Context(), conn, statusnotifier.WatcherName)
	if err != nil {
		t.Fatal(err)
	}
	if hasOwner {
		t.Error("the watcher name outlived Close")
	}
	other := bus.Conn(t)
	if err := other.Object(conn.Names()[0], statusnotifier.WatcherPath).Call(dbusx.MethodGetAll, 0, statusnotifier.WatcherInterface).Err; err == nil {
		t.Error("the watcher object is still exported after Close")
	}
	again, err := NewHostOn(conn, NewStore())
	if err != nil {
		t.Fatalf("a second host on the same connection: %v", err)
	}
	t.Cleanup(func() { _ = again.Close() })
	if again.watcher == nil {
		t.Error("the second host did not become the watcher")
	}
}
