package groups

import (
	"context"
	"errors"
	"testing"

	"github.com/stubbedev/lys/desktop/service/outputs"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/mcp"
)

type fakeDisplays struct {
	view     outputs.View
	viewErr  error
	editErr  error
	edits    []string
	mirrors  []string
	unmirror []string
	primary  []string
	clear    int
}

func (f *fakeDisplays) View(context.Context) (outputs.View, error) { return f.view, f.viewErr }
func (f *fakeDisplays) Edit(_ context.Context, name string, edit outputs.Edit) error {
	if f.editErr != nil {
		return f.editErr
	}
	i := -1
	for j, h := range f.view.Heads {
		if h.Name == name {
			i = j
			break
		}
	}
	if i < 0 {
		return mcp.Unknown("output", name)
	}
	settings := outputs.Settings(f.view.Heads)
	settings[i] = edit(f.view.Heads[i], settings[i])
	f.view.Heads[i].Enabled = settings[i].Enabled
	f.view.Heads[i].Scale = settings[i].Scale
	f.view.Heads[i].Transform = settings[i].Transform
	f.edits = append(f.edits, name)
	return nil
}

func (f *fakeDisplays) Mirror(_ context.Context, output, source string) error {
	f.mirrors = append(f.mirrors, output+">"+source)
	return nil
}

func (f *fakeDisplays) Unmirror(_ context.Context, output string) error {
	f.unmirror = append(f.unmirror, output)
	return nil
}

func (f *fakeDisplays) MakePrimary(_ context.Context, output string) error {
	f.primary = append(f.primary, output)
	return nil
}

func (f *fakeDisplays) ClearPrimary(context.Context) error {
	f.clear++
	return nil
}

func displaysFixture() *fakeDisplays {
	return &fakeDisplays{view: outputs.View{
		Heads: []outputs.Head{
			{
				Name: "DP-1", Make: "Dell", Model: "U2720Q", Enabled: true, X: 0, Y: 0, Scale: 1,
				Modes: []outputs.Mode{{Width: 1920, Height: 1080, RefreshMHz: 60000, Preferred: true}}, Current: 0,
			},
			{
				Name: "HDMI-A-1", Description: "Living room", Enabled: false, Scale: 1,
				Modes: []outputs.Mode{{Width: 1280, Height: 720, RefreshMHz: 60000}}, Current: -1,
			},
		},
		Outputs: []wmipc.Output{
			{Name: "DP-1", Primary: true},
			{Name: "HDMI-A-1"},
			{Name: "DP-2", MirrorOf: "DP-1", Description: "Mirror"},
		},
	}}
}

func TestDisplaysListAndEdits(t *testing.T) {
	fd := displaysFixture()
	g := NewDisplaysGroup(fd)
	res, err := callTool(t, g, mcp.DefaultSettings(), nil, "displays.list", "")
	if err != nil {
		t.Fatal(err)
	}
	rows := res.Data.([]DisplayRow)
	if len(rows) != 3 || rows[0].Name != "DP-1" || !rows[0].Primary || rows[0].Mode == nil || rows[0].Mode.Width != 1920 || rows[2].MirrorOf != "DP-1" {
		t.Fatalf("rows = %+v", rows)
	}
	if _, err := callTool(t, g, mcp.DefaultSettings(), nil, "displays.set_mode", `{"output":"HDMI-A-1","width":1280,"height":720}`); err != nil {
		t.Fatal(err)
	}
	if !fd.view.Heads[1].Enabled || len(fd.edits) != 1 {
		t.Fatalf("set_mode head=%+v edits=%v", fd.view.Heads[1], fd.edits)
	}
	if _, err := callTool(t, g, mcp.DefaultSettings(), nil, "displays.set_scale", `{"output":"DP-1","scale":1.5}`); err != nil {
		t.Fatal(err)
	}
	if fd.view.Heads[0].Scale != 1.5 {
		t.Fatalf("scale = %v", fd.view.Heads[0].Scale)
	}
	if _, err := callTool(t, g, mcp.DefaultSettings(), nil, "displays.set_rotation", `{"output":"DP-1","rotation":"90"}`); err != nil {
		t.Fatal(err)
	}
	if fd.view.Heads[0].Transform != outputs.Rotate90 {
		t.Fatalf("rotation = %v", fd.view.Heads[0].Transform)
	}
	if _, err := callTool(t, g, mcp.DefaultSettings(), nil, "displays.set_enabled", `{"output":"DP-1","enabled":false}`); err != nil {
		t.Fatal(err)
	}
	if fd.view.Heads[0].Enabled {
		t.Fatal("DP-1 still enabled")
	}
	if _, err := callTool(t, g, mcp.DefaultSettings(), nil, "displays.mirror", `{"output":"HDMI-A-1","source":"DP-1"}`); err != nil {
		t.Fatal(err)
	}
	if _, err := callTool(t, g, mcp.DefaultSettings(), nil, "displays.unmirror", `{"output":"DP-2"}`); err != nil {
		t.Fatal(err)
	}
	if _, err := callTool(t, g, mcp.DefaultSettings(), nil, "displays.set_primary", `{"output":"HDMI-A-1"}`); err != nil {
		t.Fatal(err)
	}
	if _, err := callTool(t, g, mcp.DefaultSettings(), nil, "displays.set_primary", `{}`); err != nil {
		t.Fatal(err)
	}
	if len(fd.mirrors) != 1 || len(fd.unmirror) != 1 || len(fd.primary) != 1 || fd.clear != 1 {
		t.Fatalf("roles mirror=%v unmirror=%v primary=%v clear=%d", fd.mirrors, fd.unmirror, fd.primary, fd.clear)
	}
}

func TestDisplaysRefusesBadValuesAndServiceErrors(t *testing.T) {
	g := NewDisplaysGroup(displaysFixture())
	for _, tc := range []struct{ tool, args string }{
		{"displays.set_mode", `{"output":"DP-1","width":1,"height":1}`},
		{"displays.set_mode", `{"output":"NOPE","width":1920,"height":1080}`},
		{"displays.set_scale", `{"output":"DP-1","scale":0}`},
		{"displays.set_rotation", `{"output":"DP-1","rotation":"sideways"}`},
		{"displays.mirror", `{"output":"DP-1"}`},
		{"displays.unmirror", `{}`},
	} {
		if _, err := callTool(t, g, mcp.DefaultSettings(), nil, tc.tool, tc.args); err == nil {
			t.Errorf("%s %s: no error", tc.tool, tc.args)
		}
	}
	sentinel := errors.New("no output management")
	g = NewDisplaysGroup(&fakeDisplays{viewErr: sentinel})
	if _, err := callTool(t, g, mcp.DefaultSettings(), nil, "displays.list", ""); !errors.Is(err, sentinel) {
		t.Fatalf("view error = %v, want %v", err, sentinel)
	}
	g = NewDisplaysGroup(&fakeDisplays{view: displaysFixture().view, editErr: sentinel})
	if _, err := callTool(t, g, mcp.DefaultSettings(), nil, "displays.set_scale", `{"output":"DP-1","scale":2}`); !errors.Is(err, sentinel) {
		t.Fatalf("edit error = %v, want %v", err, sentinel)
	}
}
