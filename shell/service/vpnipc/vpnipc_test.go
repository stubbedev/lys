package vpnipc

import (
	"errors"
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/shellbus/shellbustest"
)

func TestASignInIsCompletedOnlyWhileOneWaits(t *testing.T) {
	bus := dbustest.Start(t)
	client := NewClient(bus.Conn(t))
	const uri = "globalprotectcallback:abc"
	if err := client.CompleteSignIn(t.Context(), uri); !errors.Is(err, dbusx.ErrNotRunning) {
		t.Errorf("without a shell: %v, want %v", err, dbusx.ErrNotRunning)
	}
	var delivered dbustest.Var[[]string]
	var waiting dbustest.Var[bool]
	waiting.Store(true)
	shellbustest.Serve(t, bus.Conn(t), NewDaemon(func(uri string) bool {
		delivered.Update(func(uris []string) []string { return append(uris, uri) })
		return waiting.Load()
	}).Export)
	if err := client.CompleteSignIn(t.Context(), uri); err != nil {
		t.Errorf("a sign-in waits: %v", err)
	}
	waiting.Store(false)
	if err := client.CompleteSignIn(t.Context(), "globalprotectcallback:stale"); !errors.Is(err, dbusx.ErrNotFound) {
		t.Errorf("no sign-in waits: %v, want %v", err, dbusx.ErrNotFound)
	}
	if got, want := delivered.Load(), []string{uri, "globalprotectcallback:stale"}; !slices.Equal(got, want) {
		t.Errorf("the shell got %q, want %q", got, want)
	}
}
