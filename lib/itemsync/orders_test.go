package itemsync_test

import (
	"testing"

	"github.com/stubbedev/lys/lib/itemsync/itemsynctest"
	"github.com/stubbedev/lys/lib/testbuild"
)

// Whatever the order of two changes, the steps of a sync and a crash, no
// change is lost and none is there twice. The race detector gets the
// orders without a crash: nothing here shares memory between goroutines.
func TestNoOrderOfTwoChangesLosesOne(t *testing.T) {
	for _, tc := range []struct {
		name                     string
		stamps, forgets, crashes bool
	}{
		{name: "a server that keeps items as they are sent"},
		{name: "a server that rewrites them", stamps: true, crashes: true},
		{name: "a server that forgets its tokens", forgets: true, crashes: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			itemsynctest.Orders(t, tc.crashes && !testbuild.Race, func() itemsynctest.World {
				remote := itemsynctest.NewRemote(tc.stamps)
				w := itemsynctest.World{Store: itemsynctest.NewStore(), Remote: remote, Server: remote}
				if tc.forgets {
					w.Restarted = remote.ForgetTokens
				}
				return w
			})
		})
	}
}
