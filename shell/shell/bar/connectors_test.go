package bar

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/ui/app"
)

// scriptedOutputs is an outputSource whose outputs come and go as told.
type scriptedOutputs struct {
	outputs           []*app.Output
	identity, removed func(*app.Output)
}

func (s *scriptedOutputs) Outputs() []*app.Output { return s.outputs }

func (s *scriptedOutputs) WatchOutputIdentity(fn func(*app.Output)) func() {
	s.identity = fn
	return func() { s.identity = nil }
}

func (s *scriptedOutputs) WatchOutputs(_, removed func(*app.Output)) func() {
	s.removed = removed
	return func() { s.removed = nil }
}

func TestTheConnectorsAreToldAsOutputsComeAndGo(t *testing.T) {
	panel, monitor := &app.Output{Name: "eDP-1"}, &app.Output{}
	sess := &scriptedOutputs{outputs: []*app.Output{panel, monitor}}
	var told []string
	stop := followConnectors(sess, func(names []string) { told = names })
	requireTold := func(when string, want ...string) {
		t.Helper()
		if !slices.Equal(told, want) {
			t.Errorf("%s: told %q, want %q", when, told, want)
		}
	}
	requireTold("with a monitor not named yet", "eDP-1")
	monitor.Name = "DP-2"
	sess.identity(monitor)
	requireTold("once it has its name", "eDP-1", "DP-2")
	sess.outputs = sess.outputs[1:]
	sess.removed(panel)
	requireTold("once the panel is gone", "DP-2")
	stop()
	if sess.identity != nil || sess.removed != nil {
		t.Error("the outputs are still followed")
	}
}
