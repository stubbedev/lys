package bar

import (
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/compositor"
	"github.com/stubbedev/lys/desktop/config"
)

// advertise sets exactly the named compositor variables, hiding the
// rest the host session exports.
func advertise(t *testing.T, set ...string) {
	t.Helper()
	clearCompositorEnv(t)
	for _, name := range set {
		t.Setenv(name, "/run/test-"+name)
	}
}

// A Hyprland session is Hyprland's, never sway's, whatever else it
// exports: the workspaces module is Hyprland's.
func TestWorkspacesUnderHyprlandIsNotSways(t *testing.T) {
	fakeI3(t, "[]", `{"id":1,"type":"root","nodes":[],"floating_nodes":[]}`)
	ctx := newTestContext(t, config.Defaults())
	ctx.Compositor = compositor.Sway
	if _, err := createOnHeadlessLoop(config.ModuleWorkspaces, ctx); err != nil {
		t.Fatalf("workspaces under sway: %v", err)
	}
	ctx.Compositor = compositor.Hyprland
	_, err := createOnHeadlessLoop(config.ModuleWorkspaces, ctx)
	if err == nil || !strings.Contains(err.Error(), "Hyprland") {
		t.Errorf("workspaces under Hyprland without its connection: %v, want Hyprland's error", err)
	}
}

func TestNewWorkspacesFollowsTheCompositor(t *testing.T) {
	_, err := newWorkspaces(ModuleContext{})
	if err == nil || !strings.Contains(err.Error(), "unknown") {
		t.Errorf("no compositor: %v, want an error naming it", err)
	}
	t.Setenv(compositor.SwaySocketEnv, "/nonexistent/sway.sock")
	ctx := newTestContext(t, config.Defaults())
	ctx.Compositor = compositor.Sway
	if _, err = newWorkspaces(ctx); err != nil {
		t.Errorf("under sway the workspaces module was refused: %v", err)
	}
}

func TestEveryBackendWithAWindowReadsTheLayoutToo(t *testing.T) {
	for kind, backend := range compositorBackends {
		if backend.workspaces == nil {
			t.Errorf("%v has no workspace module", kind)
		}
		if (backend.windowTitle == nil) != (backend.keyboardLayout == nil) {
			t.Errorf("%v reads one of the focused window and the keyboard layout without the other", kind)
		}
	}
	if _, ok := compositorBackends[compositor.Unknown]; ok {
		t.Error("an unknown compositor has a backend")
	}
}
