package harness

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/wmipc"

	"github.com/stubbedev/lys/wm/internal/backend/headless"
	"github.com/stubbedev/lys/wm/internal/compositor"
	"github.com/stubbedev/lys/wm/internal/ipc"
	"github.com/stubbedev/lys/wm/internal/wm"
)

func dispatchAction(h *Harness, action string) error {
	_, err := ipc.Do(h.IPCSocket(), ipc.Request{Request: wmipc.KindDispatch, Action: action})
	return err
}

func mirrorsOf(h *Harness) map[string]string {
	out := map[string]string{}
	for _, o := range query[[]wmipc.Output](h, wmipc.KindOutputs) {
		out[o.Name] = o.MirrorOf
	}
	return out
}

func workspaceOutputs(h *Harness) []string {
	var out []string
	for _, ws := range query[[]wmipc.Workspace](h, wmipc.KindWorkspaces) {
		if !slices.Contains(out, ws.Output) {
			out = append(out, ws.Output)
		}
	}
	slices.Sort(out)
	return out
}

func expectRefused(t *testing.T, h *Harness, action, want string) {
	t.Helper()
	before := mirrorsOf(h)
	err := dispatchAction(h, action)
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("%s answered %v, want an error naming %q", action, err, want)
	}
	if after := mirrorsOf(h); !maps.Equal(before, after) {
		t.Fatalf("the refused %s changed the outputs from %v to %v", action, before, after)
	}
}

func TestAnOutputMirrorsAndStopsAtRuntimeUntilTheNextReload(t *testing.T) {
	t.Parallel()
	var cfg compositor.Config
	h := StartWith(t, func(c *compositor.Config) { cfg = *c }, small, small)
	if err := dispatchAction(h, "mirror HEADLESS-2 HEADLESS-1"); err != nil {
		t.Fatal(err)
	}
	if got := mirrorsOf(h); got["HEADLESS-2"] != "HEADLESS-1" || got["HEADLESS-1"] != "" {
		t.Fatalf("after mirror, outputs mirror %v, want HEADLESS-2 showing HEADLESS-1", got)
	}
	if got := workspaceOutputs(h); !slices.Equal(got, []string{"HEADLESS-1"}) {
		t.Fatalf("with HEADLESS-2 mirroring, workspaces are on %v, want HEADLESS-1 only", got)
	}
	h.Eventually("the mirror drawing its source", func(_ *headless.Backend, c *compositor.Compositor) bool {
		draws, ok := c.MirrorDraws("HEADLESS-2")
		return ok && draws > 0
	})
	if err := dispatchAction(h, "unmirror HEADLESS-2"); err != nil {
		t.Fatal(err)
	}
	if got := mirrorsOf(h); got["HEADLESS-2"] != "" {
		t.Fatalf("after unmirror, outputs mirror %v, want none", got)
	}
	if got := workspaceOutputs(h); !slices.Equal(got, []string{"HEADLESS-1", "HEADLESS-2"}) {
		t.Fatalf("after unmirror, workspaces are on %v, want both outputs", got)
	}
	if err := dispatchAction(h, "unmirror HEADLESS-2"); err != nil {
		t.Fatalf("unmirror of an output that mirrors nothing: %v, want nothing done", err)
	}
	if err := dispatchAction(h, "mirror HEADLESS-2 HEADLESS-1"); err != nil {
		t.Fatal(err)
	}
	h.Do(func(_ *headless.Backend, c *compositor.Compositor) error { return c.Reconfigure(cfg) })
	if got := mirrorsOf(h); got["HEADLESS-2"] != "" {
		t.Fatalf("after a reload, outputs mirror %v, want the config's none", got)
	}
}

func TestAMirrorTurnsAnOffOutputOn(t *testing.T) {
	t.Parallel()
	h := StartWith(t, func(c *compositor.Config) {
		c.Outputs.Named = []compositor.OutputRule{{Match: wm.OutputMatch{Name: "HEADLESS-2"}, Disabled: true}}
	}, small, small)
	if got := mirrorsOf(h); len(got) != 1 {
		t.Fatalf("outputs %v, want HEADLESS-2 off", got)
	}
	if err := dispatchAction(h, "mirror HEADLESS-2 HEADLESS-1"); err != nil {
		t.Fatal(err)
	}
	if got := mirrorsOf(h); got["HEADLESS-2"] != "HEADLESS-1" {
		t.Fatalf("outputs mirror %v, want the off HEADLESS-2 on, showing HEADLESS-1", got)
	}
}

func TestAMirrorThatLeavesNothingOnTheDesktopIsRefused(t *testing.T) {
	t.Parallel()
	h := StartWith(t, func(c *compositor.Config) {
		c.Outputs.Named = []compositor.OutputRule{{Match: wm.OutputMatch{Name: "HEADLESS-3"}, Disabled: true}}
	}, small, small, small)
	expectRefused(t, h, "mirror HEADLESS-1 HEADLESS-3", "HEADLESS-3, which would not show the desktop")
	if err := dispatchAction(h, "mirror HEADLESS-2 HEADLESS-1"); err != nil {
		t.Fatal(err)
	}
	expectRefused(t, h, "mirror HEADLESS-1 HEADLESS-2", wmipc.ErrNoOutputLit.Error())
	expectRefused(t, h, "mirror HEADLESS-1 HEADLESS-3", wmipc.ErrNoOutputLit.Error())
	expectRefused(t, h, "mirror HEADLESS-1 DP-9", `no output "DP-9"`)
	expectRefused(t, h, "unmirror DP-9", `no output "DP-9"`)
}

func TestThePrimaryOutputChangesAtRuntimeUntilTheNextReload(t *testing.T) {
	t.Parallel()
	var cfg compositor.Config
	h := StartWith(t, func(c *compositor.Config) {
		c.PrimaryOutput = &wm.OutputMatch{Name: "HEADLESS-1"}
		cfg = *c
	}, small, small, small)
	lines := h.watch()
	if err := dispatchAction(h, "primaryoutput HEADLESS-2"); err != nil {
		t.Fatal(err)
	}
	awaitOutputEvent(t, lines, "HEADLESS-2 turning primary", func(o wmipc.Output) bool { return o.Name == "HEADLESS-2" && o.Primary })
	if got := primaries(h); !slices.Equal(got, []string{"HEADLESS-2"}) {
		t.Fatalf("primary outputs %v, want HEADLESS-2", got)
	}
	if err := dispatchAction(h, "mirror HEADLESS-3 HEADLESS-1"); err != nil {
		t.Fatal(err)
	}
	for action, want := range map[string]string{
		"primaryoutput HEADLESS-3": "HEADLESS-3 is off or mirrors another",
		"primaryoutput DP-9":       `no output "DP-9"`,
	} {
		if err := dispatchAction(h, action); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s answered %v, want an error naming %q", action, err, want)
		}
	}
	if got := primaries(h); !slices.Equal(got, []string{"HEADLESS-2"}) {
		t.Fatalf("after refused changes, primary outputs %v, want HEADLESS-2 still", got)
	}
	if err := dispatchAction(h, "clearprimaryoutput"); err != nil {
		t.Fatal(err)
	}
	if got := primaries(h); len(got) != 0 {
		t.Fatalf("after clearprimaryoutput, primary outputs %v, want none", got)
	}
	h.Do(func(_ *headless.Backend, c *compositor.Compositor) error { return c.Reconfigure(cfg) })
	if got := primaries(h); !slices.Equal(got, []string{"HEADLESS-1"}) {
		t.Fatalf("after a reload, primary outputs %v, want the config's HEADLESS-1", got)
	}
}
