package programs

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAFileIsReadWhole(t *testing.T) {
	dir := t.TempDir()
	for name, tc := range map[string]struct {
		size int
		want string
	}{
		"as large as it may be": {size: maxFile},
		"too large":             {size: maxFile + 1, want: "larger than"},
	} {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, make([]byte, tc.size), 0o600); err != nil {
			t.Fatal(err)
		}
		data, err := Read(path)
		if (err != nil) != (tc.want != "") || err != nil && !strings.Contains(err.Error(), tc.want) || err == nil && len(data) != tc.size {
			t.Errorf("%s: %d bytes, %v", name, len(data), err)
		}
	}
	if data, err := Read(filepath.Join(dir, "none")); data != nil || err != nil {
		t.Errorf("no file: %q, %v", data, err)
	}
}

func TestWhatNamesAProgram(t *testing.T) {
	for name, tc := range map[string]struct {
		err  error
		want string
	}{
		"a name":                  {err: CheckName("biome-2.x_y")},
		"a wildcard":              {err: CheckName("a*"), want: "no name"},
		"no name":                 {err: CheckName(""), want: "no name"},
		"a command":               {err: CheckCommand([]string{"a", ""})},
		"no command":              {err: CheckCommand(nil), want: "no command"},
		"a zero byte":             {err: CheckCommand([]string{"a", "b\x00"}), want: "zero byte"},
		"found on the path":       {err: CheckOwn([]string{"biome"})},
		"from the root":           {err: CheckOwn([]string{"/opt/biome"})},
		"from wherever it is":     {err: CheckOwn([]string{"./biome"}), want: "from the root"},
		"an object":               {err: Strict([]byte(`{"a":1}`), &struct{ A int }{})},
		"with an unknown field":   {err: Strict([]byte(`{"b":1}`), &struct{ A int }{}), want: "unknown field"},
		"with something after it": {err: Strict([]byte(`{"a":1} 2`), &struct{ A int }{}), want: "follows"},
	} {
		if (tc.err != nil) != (tc.want != "") || tc.err != nil && !strings.Contains(tc.err.Error(), tc.want) {
			t.Errorf("%s: %v, want %q", name, tc.err, tc.want)
		}
	}
}
