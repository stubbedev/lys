package gograph

import (
	"reflect"
	"strings"
	"testing"
)

func TestParseReadsTheGraphAndNamesTheFileItCannot(t *testing.T) {
	t.Parallel()
	g, err := Parse("nix/go-packages.json", []byte(`{"wm/x": {"imports": ["lib/y"], "testExternal": ["testing"]}}`))
	if err != nil {
		t.Fatal(err)
	}
	if want := (Graph{"wm/x": {Imports: []string{"lib/y"}, TestExternal: []string{"testing"}}}); !reflect.DeepEqual(g, want) {
		t.Errorf("Parse = %+v, want %+v", g, want)
	}
	if _, err := Parse("nix/go-packages.json", []byte("[")); err == nil || !strings.Contains(err.Error(), "nix/go-packages.json") {
		t.Errorf("a graph that does not parse = %v, want an error naming its file", err)
	}
}

func TestSkippedDirIsWhatTheGoToolIgnores(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"testdata", "vendor", ".git", "_old"} {
		if !SkippedDir(name) {
			t.Errorf("%s is not skipped", name)
		}
	}
	for _, name := range []string{"internal", "cmd", "data", "vendored", "a_b"} {
		if SkippedDir(name) {
			t.Errorf("%s is skipped", name)
		}
	}
}
