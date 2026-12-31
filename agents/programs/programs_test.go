package programs

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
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

func TestWhatTheUserNamesIsRefusedAsAWhole(t *testing.T) {
	hook := config.AgentHook{Event: config.AgentHookStop, Command: []string{"a"}}
	narrowed, near := hook, hook
	narrowed.Matcher, near.Command = "read", []string{"./a"}
	many := map[string]config.AgentMCPServer{}
	for i := range Most + 1 {
		many["s"+strings.Repeat("x", i)] = config.AgentMCPServer{}
	}
	both := config.AgentMCPServer{Command: []string{"a"}, URL: "http://a"}
	for name, tc := range map[string]struct {
		err  error
		want string
	}{
		"hooks":                      {err: CheckHooks([]config.AgentHook{hook})},
		"a second for no tool":       {err: CheckHooks([]config.AgentHook{hook, narrowed}), want: "agents.hooks[1]: nothing of this event is matched"},
		"one of wherever it runs":    {err: CheckHooks([]config.AgentHook{near}), want: "from the root"},
		"servers":                    {err: CheckMCPServers(map[string]config.AgentMCPServer{"a": {Command: []string{"a"}}, "b": {URL: "http://b"}})},
		"a command and an address":   {err: CheckMCPServers(map[string]config.AgentMCPServer{"a": both}), want: "agents.mcp-servers.a: it has a command and a url"},
		"two that are one to a rule": {err: CheckMCPServers(map[string]config.AgentMCPServer{"a_b": {}, "A-b": {}}), want: "the same to a rule"},
		"too many":                   {err: CheckMCPServers(many), want: "more than 64"},
	} {
		if (tc.err != nil) != (tc.want != "") || tc.err != nil && !strings.Contains(tc.err.Error(), tc.want) {
			t.Errorf("%s: %v, want %q", name, tc.err, tc.want)
		}
	}
}

func TestAKnownLanguageServerIsKeptButForWhatTheUserSaid(t *testing.T) {
	all, err := LanguageServers(map[string]config.AgentLanguageServer{"gopls": {Command: []string{"/opt/gopls"}}, "mine": {Command: []string{"mine"}, Languages: map[string]string{".X": "x"}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != len(KnownLanguageServers())+1 || all[0].Command[0] != "/opt/gopls" || !all[0].Own {
		t.Errorf("they are %+v", all)
	}
	for path, want := range map[string]string{"/w/a.go": "go", "/w/go.mod": "go.mod"} {
		if got, ok := all[0].Language(path); !ok || got != want {
			t.Errorf("%s is %q", path, got)
		}
	}
	if got, ok := all[1].Language("a.x"); !ok || got != "x" {
		t.Errorf("an ending in capitals reads %q", got)
	}
}
