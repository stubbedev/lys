package daemon

import (
	"github.com/stubbedev/lys/splash/internal/protocol"
	"github.com/stubbedev/lys/splash/internal/server"
)

// reloads are the Reload calls waiting for the next theme load, which run one
// at a time: calls that arrive during a load wait for the next, so the theme
// they see was read after they asked.
type reloads struct {
	waiting []*server.Call
	running bool
}

// add queues c and says whether a load is to start for it.
func (r *reloads) add(c *server.Call) bool {
	r.waiting = append(r.waiting, c)
	return !r.running
}

// start takes the calls a load starting answers.
func (r *reloads) start() []*server.Call {
	calls := r.waiting
	r.waiting, r.running = nil, true
	return calls
}

// finished ends the running load and says whether another is to start for
// the calls that came during it.
func (r *reloads) finished() bool {
	r.running = false
	return len(r.waiting) > 0
}

// refuse answers every call waiting NAK, as the daemon quits.
func (r *reloads) refuse() []error {
	errs := make([]error, len(r.waiting))
	for i, c := range r.waiting {
		errs[i] = c.Reply(protocol.Nak{})
	}
	r.waiting = nil
	return errs
}
