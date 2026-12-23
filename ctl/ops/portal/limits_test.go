package portal

import (
	"testing"

	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/opstest"
)

func TestWhatAnAppPastTheLimitsWasGrantedIsNotThere(t *testing.T) {
	fake := newFakeStore()
	for _, c := range []opstest.Case{
		{Verb: "list-permissions", Want: `[{"app":"org.app","table":"global-shortcuts","entry":"toggle-recording","granted":"Start or stop recording"}]`},
		{Verb: "revoke-permission", Args: `{"app":"com.example.Chat","table":"devices"}`, Fails: "the fake service: unknown app: com.example.Chat"},
	} {
		c.Denied = opstest.Denied{op.App: {"com.example.Chat"}}
		c.Run(t, noun(clitest.Service[store](fake), op.Service[dialogs]{}))
	}
	if len(fake.revoked) > 0 {
		t.Errorf("revoked %q", fake.revoked)
	}
}
