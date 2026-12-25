package portaldialogs

import (
	"strings"
	"sync"
	"testing"

	"github.com/stubbedev/lys/lib/dbustest"
)

// Handles never repeat: not among one connection's requests, however
// they overlap, and not across connections, as a process that restarts
// makes its requests on a new one.
func TestHandlesAreUniqueOnTheBus(t *testing.T) {
	bus := dbustest.Session(t)
	const base, perConn = "/test/prompt", 16
	seen := map[string]bool{}
	var mu sync.Mutex
	for range 2 {
		handles := NewHandles(bus.Conn(t), base)
		var wg sync.WaitGroup
		for range perConn {
			wg.Go(func() {
				h := handles.Next()
				mu.Lock()
				defer mu.Unlock()
				if seen[h] {
					t.Errorf("handle %s given out twice", h)
				}
				seen[h] = true
			})
		}
		wg.Wait()
	}
	if len(seen) != 2*perConn {
		t.Errorf("%d handles, want %d", len(seen), 2*perConn)
	}
	for h := range seen {
		if !strings.HasPrefix(h, base+"/") {
			t.Errorf("handle %s is not under %s", h, base)
		}
	}
}
