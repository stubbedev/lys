package vtconsole_test

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/vtconsole"
	"github.com/stubbedev/lys/lib/vtconsole/vtconsoletest"
)

func checkBound(t *testing.T, k vtconsoletest.Kernel, when string, want map[string]bool) {
	t.Helper()
	got := map[string]bool{}
	for entry := range want {
		got[entry] = k.Bound(t, entry)
	}
	if !maps.Equal(got, want) {
		t.Errorf("%s the consoles' binds are %v, want %v", when, got, want)
	}
}

func TestUnbindingAndBindingAgainLeavesTheOtherConsolesAlone(t *testing.T) {
	t.Parallel()
	k := vtconsoletest.New(t)
	k.Add(t, "vtcon0", vtconsoletest.Dummy, true)
	k.Add(t, "vtcon1", vtconsoletest.Framebuffer, true)
	k.Add(t, "vtcon2", vtconsoletest.Framebuffer, false)
	unbound, err := k.UnbindFramebuffer()
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(unbound, []string{"vtcon1"}) {
		t.Errorf("unbound %q, want only the bound framebuffer console vtcon1", unbound)
	}
	checkBound(t, k, "after unbinding", map[string]bool{"vtcon0": true, "vtcon1": false, "vtcon2": false})
	if again, err := k.UnbindFramebuffer(); err != nil || len(again) != 0 {
		t.Errorf("unbinding again unbound %q with %v, want nothing", again, err)
	}
	if err := k.Bind(unbound); err != nil {
		t.Fatal(err)
	}
	checkBound(t, k, "after binding again", map[string]bool{"vtcon0": true, "vtcon1": true, "vtcon2": false})
}

func TestUnbindingFramebufferConsolesWithoutVTsDoesNothing(t *testing.T) {
	t.Parallel()
	if got, err := vtconsoletest.New(t).UnbindFramebuffer(); err != nil || len(got) != 0 {
		t.Errorf("unbound %q with %v on a kernel without VT consoles, want nothing", got, err)
	}
}

func unnamed(t *testing.T, k vtconsole.Class) string {
	t.Helper()
	dir := filepath.Join(k.Consoles, "vtcon0")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestAVTConsoleWithoutANameIsAnError(t *testing.T) {
	t.Parallel()
	k := vtconsoletest.New(t)
	dir := unnamed(t, k.Class)
	if _, err := k.UnbindFramebuffer(); err == nil || !strings.Contains(err.Error(), "read the name of "+dir) {
		t.Errorf("got %v, want an error naming the console whose name could not be read", err)
	}
}

func TestBindingAConsoleThatIsGoneNamesIt(t *testing.T) {
	t.Parallel()
	k := vtconsoletest.New(t)
	if err := k.Bind([]string{"vtcon7"}); err == nil || !strings.Contains(err.Error(), "bind "+filepath.Join(k.Consoles, "vtcon7")) {
		t.Errorf("got %v, want an error naming the console that could not be bound", err)
	}
}
