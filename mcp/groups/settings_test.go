package groups

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stubbedev/lys/mcp"
)

type fakeSettings struct {
	sections []string
	values   map[string]any
	defaults map[string]any
	setPath  string
	setValue any
	reset    string
	resetAll int
	err      error
}

func (f *fakeSettings) Sections(context.Context) ([]string, error) { return f.sections, f.err }
func (f *fakeSettings) Get(_ context.Context, path string) (any, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.values[path], nil
}

func (f *fakeSettings) Default(_ context.Context, path string) (any, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.defaults[path], nil
}

func (f *fakeSettings) Set(_ context.Context, path string, value any) error {
	if f.err != nil {
		return f.err
	}
	f.setPath, f.setValue = path, value
	return nil
}

func (f *fakeSettings) Reset(_ context.Context, path string) (bool, error) {
	if f.err != nil {
		return false, f.err
	}
	f.reset = path
	return true, nil
}

func (f *fakeSettings) ResetAll(context.Context) error {
	if f.err != nil {
		return f.err
	}
	f.resetAll++
	return nil
}

func TestSettingsToolsReadWriteResetAndParseValues(t *testing.T) {
	fsettings := &fakeSettings{
		sections: []string{"bar", "mcp"},
		values:   map[string]any{"bar.border-show": true},
		defaults: map[string]any{"bar.border-show": false},
	}
	g := NewSettingsGroup(fsettings)
	res, err := callTool(t, g, mcp.DefaultSettings(), nil, "settings.sections", "")
	if err != nil {
		t.Fatal(err)
	}
	if sections := res.Data.([]string); len(sections) != 2 || sections[1] != "mcp" {
		t.Fatalf("sections = %v", sections)
	}
	res, err = callTool(t, g, mcp.DefaultSettings(), nil, "settings.get", `{"path":"bar.border-show"}`)
	if err != nil {
		t.Fatal(err)
	}
	if data := res.Data.(map[string]any); data["value"] != true || data["path"] != "bar.border-show" {
		t.Fatalf("get = %#v", data)
	}
	res, err = callTool(t, g, mcp.DefaultSettings(), nil, "settings.default", `{"path":"bar.border-show"}`)
	if err != nil {
		t.Fatal(err)
	}
	if data := res.Data.(map[string]any); data["value"] != false {
		t.Fatalf("default = %#v", data)
	}
	if _, err := callTool(t, g, mcp.DefaultSettings(), nil, "settings.set", `{"path":"styling.scale","value":1.5}`); err != nil {
		t.Fatal(err)
	}
	if fsettings.setPath != "styling.scale" || fsettings.setValue != 1.5 {
		t.Fatalf("set = %q %#v", fsettings.setPath, fsettings.setValue)
	}
	if _, err := callTool(t, g, mcp.DefaultSettings(), nil, "settings.set", `{"path":"general.terminal","value":"foot"}`); err != nil {
		t.Fatal(err)
	}
	if fsettings.setValue != "foot" {
		t.Fatalf("string set = %#v", fsettings.setValue)
	}
	res, err = callTool(t, g, mcp.DefaultSettings(), nil, "settings.reset", `{"path":"styling.scale"}`)
	if err != nil {
		t.Fatal(err)
	}
	if data := res.Data.(map[string]any); data["cleared"] != true || fsettings.reset != "styling.scale" {
		t.Fatalf("reset = %#v path=%q", data, fsettings.reset)
	}
	if _, err := callTool(t, g, mcp.DefaultSettings(), &recordingConfirmer{allow: true}, "settings.reset_all", ""); err != nil {
		t.Fatal(err)
	}
	if fsettings.resetAll != 1 {
		t.Fatalf("reset_all calls = %d", fsettings.resetAll)
	}
}

func TestSettingsRefusesBadArgumentsAndServiceErrors(t *testing.T) {
	g := NewSettingsGroup(&fakeSettings{})
	for _, tc := range []struct{ tool, args string }{
		{"settings.get", `{}`},
		{"settings.set", `{"path":"x"}`},
		{"settings.reset", `{}`},
	} {
		if _, err := callTool(t, g, mcp.DefaultSettings(), nil, tc.tool, tc.args); err == nil {
			t.Errorf("%s %s: no error", tc.tool, tc.args)
		}
	}
	sentinel := errors.New("config is unreadable")
	g = NewSettingsGroup(&fakeSettings{err: sentinel})
	for _, tc := range []struct{ tool, args string }{
		{"settings.sections", `{}`},
		{"settings.get", `{"path":"bar"}`},
		{"settings.default", `{"path":"bar"}`},
		{"settings.set", `{"path":"bar","value":true}`},
		{"settings.reset", `{"path":"bar"}`},
		{"settings.reset_all", `{}`},
	} {
		if _, err := callTool(t, g, mcp.DefaultSettings(), &recordingConfirmer{allow: true}, tc.tool, tc.args); !errors.Is(err, sentinel) {
			t.Errorf("%s error = %v, want %v", tc.tool, err, sentinel)
		}
	}
}

func TestRealSettingsReadsSetsAndResetsLysShellConfig(t *testing.T) {
	configHome := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configHome)
	t.Setenv("HOME", t.TempDir())
	dir := filepath.Join(configHome, "lys-shell")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte("osd:\n  enabled: false\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	g := NewSettingsGroup(NewRealSettings())
	res, err := callTool(t, g, mcp.DefaultSettings(), nil, "settings.get", `{"path":"osd.enabled"}`)
	if err != nil {
		t.Fatal(err)
	}
	if data := res.Data.(map[string]any); data["value"] != false {
		t.Fatalf("config value = %#v", data)
	}
	if _, err := callTool(t, g, mcp.DefaultSettings(), nil, "settings.set", `{"path":"osd.enabled","value":true}`); err != nil {
		t.Fatal(err)
	}
	res, err = callTool(t, g, mcp.DefaultSettings(), nil, "settings.get", `{"path":"osd.enabled"}`)
	if err != nil {
		t.Fatal(err)
	}
	if data := res.Data.(map[string]any); data["value"] != true {
		t.Fatalf("set value = %#v", data)
	}
	res, err = callTool(t, g, mcp.DefaultSettings(), nil, "settings.reset", `{"path":"osd.enabled"}`)
	if err != nil {
		t.Fatal(err)
	}
	if data := res.Data.(map[string]any); data["cleared"] != true {
		t.Fatalf("reset = %#v", data)
	}
	res, err = callTool(t, g, mcp.DefaultSettings(), nil, "settings.get", `{"path":"osd.enabled"}`)
	if err != nil {
		t.Fatal(err)
	}
	if data := res.Data.(map[string]any); data["value"] != false {
		t.Fatalf("config value after reset = %#v", data)
	}
	res, err = callTool(t, g, mcp.DefaultSettings(), nil, "settings.sections", "")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, sec := range res.Data.([]string) {
		if sec == "mcp" {
			found = true
		}
	}
	if !found {
		t.Fatal("mcp section not listed")
	}
}
