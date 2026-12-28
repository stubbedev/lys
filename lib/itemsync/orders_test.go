package itemsync_test

import (
	"testing"

	"github.com/stubbedev/lys/lib/itemsync/itemsynctest"
)

// Whatever the order of two changes, the steps of a sync and a crash, no
// change is lost and none is there twice.
func TestNoOrderOfTwoChangesLosesOne(t *testing.T) {
	for _, tc := range []struct {
		name                               string
		stamps, forgets, crashes, nameless bool
	}{
		{name: "a server that keeps items as they are sent"},
		{name: "a server that rewrites them", stamps: true, crashes: true},
		{name: "a server that forgets its tokens", forgets: true, crashes: true},
		{name: "a server that has no place for all of an item", nameless: true, stamps: true, crashes: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			itemsynctest.Orders(t, tc.crashes, func() itemsynctest.World {
				remote := itemsynctest.NewRemote(tc.stamps)
				w := itemsynctest.World{Store: itemsynctest.NewStore(), Remote: remote, Server: remote, Nameless: tc.nameless}
				if tc.nameless {
					remote.Unname()
				}
				if tc.forgets {
					w.Restarted = remote.ForgetTokens
				}
				return w
			})
		})
	}
}
