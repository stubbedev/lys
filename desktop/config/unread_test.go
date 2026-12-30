package config

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/identity"
)

func TestWhatIsUnreadIsToldForItsSection(t *testing.T) {
	for name, tc := range map[string]struct{ main, runtime, path, says string }{
		"nothing":                     {main: "mcp: {confirm: []}\n", path: "mcp"},
		"another section":             {main: "bar: {no-such: 1}\n", path: "mcp"},
		"an unknown key":              {main: "mcp: {no-such: 1}\n", path: "mcp", says: "mcp.no-such"},
		"a bad value above the path":  {main: "mcp: 1\n", path: "mcp.confirm", says: "mcp"},
		"a removed key":               {main: "mcp: {apps: {deny: [a]}}\n", path: "mcp", says: "mcp.deny-apps"},
		"a bad change":                {runtime: "mcp: {confirm: 1}\n", path: "mcp", says: "mcp.confirm"},
		"a file that is broken":       {main: "mcp: [\n", path: "mcp", says: "config.yaml"},
		"changes that are broken":     {runtime: "mcp: [\n", path: "mcp", says: "runtime.yaml"},
		"a section with a like name":  {main: "mcpx: 1\n", path: "mcp"},
		"a bad value beside the path": {main: "mcp: {confirm: 1}\n", path: "mcp.deny-tools"},
	} {
		dir := t.TempDir()
		writeFile(t, dir, "config.yaml", tc.main)
		if tc.runtime != "" {
			writeFile(t, dir, "runtime.yaml", tc.runtime)
		}
		err := Load(dir, DiscardDiagnostics).Unread(tc.path)
		if (err != nil) != (tc.says != "") || err != nil && !strings.Contains(err.Error(), tc.says) {
			t.Errorf("%s: %v, want it to name %q", name, err, tc.says)
		}
	}
}

func TestAFileThatIsRepairedIsReadAgain(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "config.yaml", "mcp: {confirm: []}\n")
	svc := Load(dir, DiscardDiagnostics)
	for _, step := range []struct {
		file, text string
		reload     func() error
		unread     bool
	}{
		{"config.yaml", "mcp: [\n", svc.reloadMain, true},
		{"config.yaml", "mcp: {confirm: []}\n", svc.reloadMain, false},
		{"runtime.yaml", "mcp: [\n", svc.reloadRuntime, true},
		{"runtime.yaml", "mcp: {confirm: [a]}\n", svc.reloadRuntime, false},
	} {
		writeFile(t, dir, step.file, step.text)
		if err := step.reload(); (err != nil) != step.unread {
			t.Fatalf("%s with %q: %v", step.file, step.text, err)
		}
		if err := svc.Unread("mcp"); (err != nil) != step.unread {
			t.Errorf("%s with %q: %v is unread", step.file, step.text, err)
		}
	}
}

func TestAFormerFileIsReported(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, identity.Name)
	for _, moved := range movedFiles {
		if err := os.MkdirAll(filepath.Dir(moved.of(dir)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(moved.of(dir), []byte("{}"), 0o600); err != nil {
			t.Fatal(err)
		}
		sink, diags := collectDiags()
		svc := Load(dir, sink)
		if err := svc.Unread(moved.path); err == nil || !strings.Contains(err.Error(), moved.of(dir)) {
			t.Errorf("%s is unread: %v", moved.path, err)
		}
		if err := svc.Unread("bar"); err != nil {
			t.Errorf("the bar is unread: %v", err)
		}
		if !slices.ContainsFunc(diags(), func(d Diagnostic) bool { return strings.Contains(d.Error(), moved.of(dir)) }) {
			t.Errorf("%s is not reported", moved.of(dir))
		}
		if err := os.Remove(moved.of(dir)); err != nil {
			t.Fatal(err)
		}
		if err := svc.Unread(moved.path); err != nil {
			t.Errorf("once it is gone: %v", err)
		}
	}
}

func TestFilesFollowsTheImports(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "config.yaml", "imports: [a.yaml, gone.yaml]\n")
	writeFile(t, dir, "a.yaml", "imports: [b.yaml]\n")
	writeFile(t, dir, "b.yaml", "bar: {location: left}\n")
	files := Files(dir)
	for name, want := range map[string]bool{"config.yaml": true, "runtime.yaml": true, "a.yaml": true, "b.yaml": true, "c.yaml": false} {
		if slices.Contains(files, filepath.Join(dir, name)) != want {
			t.Errorf("%s among %q: want %t", name, files, want)
		}
	}
}
