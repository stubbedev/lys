package groups

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/stubbedev/lys/mcp"
	"github.com/stubbedev/lys/shell/service/dialogqueueipc"
)

func callTool(t *testing.T, g mcp.Group, settings mcp.Settings, conf mcp.Confirmer, name string, args string) (mcp.Result, error) {
	t.Helper()
	reg := mcp.NewRegistry([]mcp.Group{g}, settings, conf, nil)
	if args == "" {
		args = "{}"
	}
	res, _, err := reg.Call(context.Background(), name, json.RawMessage(args))
	return res, err
}

type recordingConfirmer struct {
	allow bool
	calls int
	act   string
}

func (c *recordingConfirmer) Confirm(_ context.Context, _, action string) (dialogqueueipc.Decision, error) {
	c.calls++
	c.act = action
	if c.allow {
		return dialogqueueipc.AllowOnce, nil
	}
	return dialogqueueipc.Deny, nil
}

func TestNewGroupsDeniedGroupAndToolAreAbsentAndUnknown(t *testing.T) {
	groups := []mcp.Group{
		NewDisplaysGroup(&fakeDisplays{}),
		NewSettingsGroup(&fakeSettings{}),
		NewLauncherGroup(&fakeLauncher{}),
	}
	for _, g := range groups {
		t.Run(g.Name(), func(t *testing.T) {
			tools := g.Tools()
			if len(tools) == 0 {
				t.Fatal("group has no tools")
			}
			deniedGroup := mcp.DefaultSettings()
			deniedGroup.Deny.Groups = []string{g.Name()}
			reg := mcp.NewRegistry([]mcp.Group{g}, deniedGroup, nil, nil)
			if len(reg.Tools()) != 0 {
				t.Fatalf("denied group lists %d tools", len(reg.Tools()))
			}
			if _, _, err := reg.Call(context.Background(), tools[0].Name, json.RawMessage(`{}`)); !errors.Is(err, mcp.ErrUnknownTool) {
				t.Fatalf("denied group call error = %v, want unknown tool", err)
			}
			deniedTool := mcp.DefaultSettings()
			deniedTool.Deny.Tools = []string{tools[0].Name}
			reg = mcp.NewRegistry([]mcp.Group{g}, deniedTool, nil, nil)
			for _, tool := range reg.Tools() {
				if tool.Name == tools[0].Name {
					t.Fatalf("denied tool %s is listed", tool.Name)
				}
			}
			if _, _, err := reg.Call(context.Background(), tools[0].Name, json.RawMessage(`{}`)); !errors.Is(err, mcp.ErrUnknownTool) {
				t.Fatalf("denied tool call error = %v, want unknown tool", err)
			}
		})
	}
}
