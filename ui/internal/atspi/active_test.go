package atspi

import (
	"fmt"
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/ui/internal/atspi/proto"
	"github.com/stubbedev/lys/ui/widget"
)

// windowEvents are the events of which window is active and of the focus, in the
// order the bus had them, up to the end-th.
func (r *fakeRegistry) windowEvents(t *testing.T, end int) (out []string) {
	t.Helper()
	waittest.Until(t, func() bool {
		r.mu.Lock()
		defer r.mu.Unlock()
		out = nil
		for _, sig := range r.recorded {
			switch {
			case sig.Name == "org.a11y.atspi.Event.Window.Activate", sig.Name == "org.a11y.atspi.Event.Window.Deactivate":
				out = append(out, fmt.Sprintf("%s %s %s", sig.Path, sig.Name, sig.Body[3]))
			case sig.Name == eventObject("StateChanged") && (sig.Body[0] == "active" || sig.Body[0] == "focused"):
				out = append(out, fmt.Sprintf("%s %s %d", sig.Path, sig.Body[0], sig.Body[1]))
			}
		}
		return len(out) >= end
	}, fmt.Sprintf("%d events of the windows", end))
	return out
}

func TestTheWindowWithTheKeyboardIsActive(t *testing.T) {
	f := newFixture(t)
	other := widget.NewBox(widget.Column, 0, 0)
	other.SetAccessibleName("Other")
	field := widget.NewSwitch(false)
	other.Append(field, false)
	arrange(t, other, 300, 400)
	f.root.SetAccessibleName("First")
	f.scene.roots = append(f.scene.roots, other)
	f.br.Refresh()
	path := func(w widget.Widget) string { return string(widgetPath(idOf(t, f.br, w))) }
	first, second := path(f.root), path(other)
	on, off := "org.a11y.atspi.Event.Window.Activate", "org.a11y.atspi.Event.Window.Deactivate"
	for _, step := range []struct {
		name          string
		active, focus widget.Widget
		want          []string
	}{
		{"the keyboard comes", f.root, f.btn, []string{
			first + " " + on + ` "First"`, first + " active 1", path(f.btn) + " focused 1",
		}},
		{"it stays", f.root, f.btn, nil},
		{"it moves to the other window", other, field, []string{
			first + " " + off + ` "First"`, first + " active 0", second + " " + on + ` "Other"`, second + " active 1",
			path(f.btn) + " focused 0", path(field) + " focused 1",
		}},
		{"it goes", nil, field, []string{second + " " + off + ` "Other"`, second + " active 0"}},
	} {
		f.bus.drainSignals()
		f.scene.mu.Lock()
		f.scene.active, f.scene.focus = step.active, step.focus
		f.scene.mu.Unlock()
		f.br.Refresh()
		if got := f.bus.windowEvents(t, len(step.want)); !slices.Equal(got, step.want) {
			t.Errorf("%s: heard %q, want %q", step.name, got, step.want)
		}
		for _, w := range []widget.Widget{f.root, other} {
			var states []uint32
			if err := f.obj(widgetPath(idOf(t, f.br, w))).Call(proto.IfaceAccessible+".GetState", 0).Store(&states); err != nil {
				t.Fatal(err)
			}
			if got := hasState(states, stateActive); got != (w == step.active) {
				t.Errorf("%s: %s is active: %t", step.name, path(w), got)
			}
		}
	}
}
