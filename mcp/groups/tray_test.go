package groups

import (
	"context"
	"errors"
	"testing"

	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/mcp"
	"github.com/stubbedev/lys/shell/service/trayipc"
)

type fakeTray struct {
	activated string
	invoked   int32
	err       error
}

func (f *fakeTray) Items(context.Context) ([]trayipc.Item, error) {
	return []trayipc.Item{{ID: "chat", Status: trayipc.Active, Menu: true}}, f.err
}

func (f *fakeTray) Activate(_ context.Context, id string) error {
	f.activated = id
	return f.err
}

func (f *fakeTray) Menu(context.Context, string) ([]trayipc.Entry, error) {
	return []trayipc.Entry{{ID: 1, Label: "Quit", Enabled: true}}, f.err
}

func (f *fakeTray) Invoke(_ context.Context, _ string, entry int32) error {
	f.invoked = entry
	return f.err
}

func TestTrayTools(t *testing.T) {
	calls := map[string]string{"tray.items": "", "tray.activate": `{"id":"chat"}`, "tray.menus": `{"id":"chat"}`, "tray.invoke_menu": `{"id":"chat","entry":1}`}
	tray := &fakeTray{}
	for tool, args := range calls {
		if _, err := callTool(t, NewTrayGroup(tray), mcp.DefaultSettings(), nil, tool, args); err != nil {
			t.Errorf("%s: %v", tool, err)
		}
	}
	if tray.activated != "chat" || tray.invoked != 1 {
		t.Errorf("activated %q and chose %d", tray.activated, tray.invoked)
	}
	tray.err = dbusx.ErrNotFound
	for tool, args := range calls {
		if _, err := callTool(t, NewTrayGroup(tray), mcp.DefaultSettings(), nil, tool, args); !errors.Is(err, dbusx.ErrNotFound) {
			t.Errorf("%s of a gone item: %v", tool, err)
		}
	}
}
