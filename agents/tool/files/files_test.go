package files

import (
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/stubbedev/lys/agents/tool"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/xdg"
)

// env is a user whose home folder is not where the tests work.
func env(name string) string { return map[string]string{"HOME": "/home/u"}[name] }

type host struct {
	tool.Host
	mu    sync.Mutex
	seen  map[string]string
	blind bool
}

func (h *host) Seen(_ context.Context, path string) (string, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.seen[path], nil
}

func (h *host) SetSeen(_ context.Context, path, version string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.seen[path] = version
	return nil
}

func (h *host) Blind() bool { return h.blind }

type workspace struct {
	*testing.T
	root  string
	host  *host
	tools tool.Set
}

func open(t *testing.T) *workspace {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	w := &workspace{T: t, root: filepath.Join(root, "work"), host: &host{seen: map[string]string{}}}
	w.file("a.txt", "one\ntwo\nthree\n")
	if w.tools, err = New(env).Kit(t.Context(), tool.Place{Root: w.root, Host: w.host}); err != nil {
		t.Fatal(err)
	}
	return w
}

func (w *workspace) file(name, text string) {
	w.Helper()
	path := filepath.Join(w.root, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		w.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		w.Fatal(err)
	}
}

func (w *workspace) holds(name, want string) {
	w.Helper()
	if got, err := os.ReadFile(filepath.Join(w.root, name)); err != nil || string(got) != want {
		w.Errorf("%s holds %q, %v, want %q", name, got, err, want)
	}
}

func (w *workspace) plan(name string, args any) (tool.Plan, error) {
	w.Helper()
	found, err := w.tools.Find(name)
	if err != nil {
		w.Fatal(err)
	}
	data, err := json.Marshal(args)
	if err != nil {
		w.Fatal(err)
	}
	return found.Plan(w.Context(), data)
}

func (w *workspace) call(name string, args any) (tool.Output, error) {
	w.Helper()
	plan, err := w.plan(name, args)
	if err != nil {
		return tool.Output{}, err
	}
	return plan.Run(w.Context(), func(string) {})
}

type args = map[string]any

func edits(pairs ...string) []args {
	var out []args
	for i := 0; i < len(pairs); i += 2 {
		out = append(out, args{"old_string": pairs[i], "new_string": pairs[i+1]})
	}
	return out
}

// gives holds a call to a part of its text, or with an error to a part of
// that.
func (w *workspace) gives(name string, a args, want string, fails bool) tool.Output {
	w.Helper()
	out, err := w.call(name, a)
	got := out.Text
	if err != nil {
		got = err.Error()
	}
	if (err != nil) != fails || !strings.Contains(got, want) {
		w.Errorf("%s %v gives %q (failed: %v), want %q", name, a, got, err != nil, want)
	}
	return out
}

func TestRead(t *testing.T) {
	w := open(t)
	w.file("long.txt", strings.Repeat("ø", maxLine+1)+"\n"+strings.Repeat("x\n", 300))
	w.file("empty", "")
	w.file("binary", "ELF\x00")
	w.file("latin", "\xe9t\xe9")
	w.file("windows", "a\r\nb")
	w.file("config.yaml", "")
	for _, tc := range []struct {
		args  args
		want  string
		fails bool
	}{
		{args{"file_path": "a.txt"}, "     1\tone\n     2\ttwo\n     3\tthree\n", false},
		{args{"file_path": filepath.Join(w.root, "a.txt"), "offset": 1, "limit": 1}, "     2\ttwo\n\n[1 line more; go on with offset 2.]", false},
		{args{"file_path": "a.txt", "offset": 3}, "only 3 lines", false},
		{args{"file_path": "long.txt"}, "ø… [2001 characters in all]\n     2\tx", false},
		{args{"file_path": "long.txt"}, "[101 lines more; go on with offset 200.]", false},
		{args{"file_path": "windows"}, "1\ta\n     2\tb\n", false},
		{args{"file_path": "empty"}, "empty", false},
		{args{"file_path": "."}, "a.txt\nbinary\nconfig.yaml\nempty\n", false},
		{args{"file_path": "binary"}, "no UTF-8 text", true},
		{args{"file_path": "latin"}, "no UTF-8 text", true},
		{args{"file_path": "config.yml"}, "beside it there is config.yaml", true},
		{args{"file_path": "zzz"}, "there is no zzz", true},
		{args{"file_path": ""}, "empty", true},
		{args{"file_path": "a.txt", "offset": -1}, "negative", true},
	} {
		w.gives("read", tc.args, tc.want, tc.fails)
	}
}

func TestReadShowsPicturesToModelsThatSee(t *testing.T) {
	w := open(t)
	file, err := os.Create(filepath.Join(w.root, "p.png"))
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(file, image.NewGray(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	if out := w.gives("read", args{"file_path": "p.png"}, "p.png", false); len(out.Files) != 1 || out.Files[0].MIME != mediatype.PNG {
		t.Errorf("gives %+v", out.Files)
	}
	w.host.blind = true
	w.gives("read", args{"file_path": "p.png"}, "reads none", true)
}

func TestWhatACallClaims(t *testing.T) {
	w := open(t)
	outside := filepath.Dir(w.root)
	if err := os.Symlink(outside, filepath.Join(w.root, "out")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("gone", filepath.Join(w.root, "dangling")); err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct {
		tool   string
		args   args
		effect op.Effect
		path   string
	}{
		"a read":                 {"read", args{"file_path": "a.txt"}, op.Read, w.root + "/a.txt"},
		"a read through a link":  {"read", args{"file_path": "out/x"}, op.Read, outside + "/x"},
		"a read of a process":    {"read", args{"file_path": "/proc/1/environ"}, op.Destructive, "/proc/1/environ"},
		"a search":               {"search", args{"pattern": "x"}, op.Read, w.root},
		"a write":                {"write", args{"file_path": "new/x", "content": ""}, op.Write, w.root + "/new/x"},
		"a write outside":        {"write", args{"file_path": "../x", "content": ""}, op.Destructive, outside + "/x"},
		"a write through a link": {"write", args{"file_path": "out/new/x", "content": ""}, op.Destructive, outside + "/new/x"},
		"an edit":                {"edit", args{"file_path": "a.txt", "edits": edits("a", "b")}, op.Write, w.root + "/a.txt"},
		"an edit of a sibling":   {"edit", args{"file_path": w.root + "2/x", "edits": edits("a", "b")}, op.Destructive, w.root + "2/x"},
	} {
		plan, err := w.plan(tc.tool, tc.args)
		if err != nil || len(plan.Claims) != 1 {
			t.Errorf("%s: %+v, %v", name, plan, err)
			continue
		}
		claim := plan.Claims[0]
		if paths := append(claim.Files.Reads, claim.Files.Changes...); claim.Effect != tc.effect || len(paths) != 1 || paths[0] != tc.path {
			t.Errorf("%s claims %+v", name, claim)
		}
	}
	w.gives("write", args{"file_path": "dangling", "content": ""}, "link to nothing", true)
}

func TestEdit(t *testing.T) {
	for name, tc := range map[string]struct {
		text  string
		edits []args
		want  string
		says  string
		fails bool
	}{
		"in order":             {"a b\n", edits("a", "c", "c b", "d"), "d\n", "1 line added, 1 removed", false},
		"twice":                {"x x\n", edits("x", "y"), "x x\n", "2 times", true},
		"every one":            {"x x\n", []args{{"old_string": "x", "new_string": "y", "replace_all": true}}, "y y\n", "replaced 2 times", false},
		"some of them":         {"a b\n", edits("z", "y", "a", "c"), "c b\n", "Edit 1 was not made", false},
		"another indentation":  {"f {\n\t\tif x {\n\t\t\ty\n\t\t}\n}\n", edits("if x {\n\ty\n}", "if z {\n\ty\n\tw\n}"), "f {\n\t\tif z {\n\t\t\ty\n\t\t\tw\n\t\t}\n}\n", "another indentation", false},
		"indentation, twice":   {" a c\n  a c\n", edits("\ta c", "b"), " a c\n  a c\n", "2 times with another indentation", true},
		"nothing like it":      {"a\n", edits("zz", "b"), "a\n", "nothing in it is like it", true},
		"something like it":    {"one\nfunc foo(a int) {\nthree\n", edits("func foo(b int) {", "b"), "one\nfunc foo(a int) {\nthree\n", "2\tfunc foo(a int) {", true},
		"windows lines":        {"a\r\nb\r\nc\r\n", edits("a\nb", "x\ny"), "x\r\ny\r\nc\r\n", "Changed", false},
		"there and back":       {"a\n", edits("a", "b", "b", "a"), "a\n", "as it was", false},
		"a file that is there": {"a\n", edits("", "b"), "a\n", "exists", true},
		"no edits":             {"a\n", []args{}, "a\n", "no edits", true},
		"no change":            {"a\n", edits("a", "a"), "a\n", "changes nothing", true},
		"a later creation":     {"a\n", edits("a", "b", "", "c"), "a\n", "only the first", true},
		"too much":             {"a\n", edits("a", strings.Repeat("x", minNew+2)), "a\n", "more than", true},
	} {
		t.Run(name, func(t *testing.T) {
			w := open(t)
			w.file("f", tc.text)
			w.gives("read", args{"file_path": "f"}, "", false)
			w.gives("edit", args{"file_path": "f", "edits": tc.edits}, tc.says, tc.fails)
			w.holds("f", tc.want)
		})
	}
}

func TestEditCreatesAFile(t *testing.T) {
	w := open(t)
	out := w.gives("edit", args{"file_path": "new/f", "edits": edits("", "a\n", "a", "b")}, "Created new/f: 1 line added, 0 removed.", false)
	w.holds("new/f", "b\n")
	if out.Detail.Diff != "@@ -0,0 +1 @@\n+b\n" || out.Detail.Added != 1 {
		t.Errorf("detail %+v", out.Detail)
	}
	w.gives("edit", args{"file_path": "gone", "edits": edits("a", "b")}, "there is no gone", true)
}

func TestAFileMustBeAsItWasSeen(t *testing.T) {
	w := open(t)
	w.file("twice", "x x\n")
	w.gives("write", args{"file_path": "a.txt", "content": "x"}, "read it first", true)
	w.gives("edit", args{"file_path": "twice", "edits": []args{{"old_string": "x", "new_string": "y", "replace_all": true}}}, "read it first", true)
	w.gives("edit", args{"file_path": "a.txt", "edits": edits("two", "2")}, "Changed", false)
	w.gives("write", args{"file_path": "a.txt", "content": "one\n2\nthree\n"}, "already", false)
	w.file("a.txt", "someone else's two\n")
	w.gives("edit", args{"file_path": "a.txt", "edits": edits("two", "2")}, "changed since", true)
	w.gives("write", args{"file_path": "a.txt", "content": "x"}, "changed since", true)
	w.gives("read", args{"file_path": "a.txt"}, "", false)
	w.gives("write", args{"file_path": "a.txt", "content": "x"}, "Changed a.txt", false)
	w.holds("a.txt", "x")
	w.gives("write", args{"file_path": "big", "content": strings.Repeat("x", maxWrite+1)}, "more than", true)
}

func TestAChangeKeepsTheMode(t *testing.T) {
	w := open(t)
	path := filepath.Join(w.root, "a.txt")
	if err := os.Chmod(path, 0o750); err != nil {
		t.Fatal(err)
	}
	w.gives("edit", args{"file_path": "a.txt", "edits": edits("one", "1")}, "Changed", false)
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o750 {
		t.Errorf("mode %v, %v", info.Mode(), err)
	}
}

func TestChangesOfOneFileTakeTurns(t *testing.T) {
	w := open(t)
	var text strings.Builder
	for i := range 20 {
		fmt.Fprintf(&text, "line %d.\n", i)
	}
	w.file("f", text.String())
	w.gives("read", args{"file_path": "f"}, "", false)
	var all sync.WaitGroup
	for i := range 20 {
		all.Go(func() {
			w.gives("edit", args{"file_path": "f", "edits": edits(fmt.Sprintf("line %d.", i), fmt.Sprintf("done %d.", i))}, "Changed", false)
		})
	}
	all.Wait()
	w.holds("f", strings.ReplaceAll(text.String(), "line", "done"))
}

func TestSearch(t *testing.T) {
	w := open(t)
	w.file(".gitignore", "*.log\n/build/\n")
	w.file("x.log", "two")
	w.file("build/b.txt", "two")
	w.file("src/c.go", "a two\nTWO b\n")
	w.file("src/.git/two", "two")
	w.file("src/bin", "two\x00")
	w.file("src/deep/long.go", "two "+strings.Repeat("x", maxHitLine))
	for _, tc := range []struct {
		args  args
		want  string
		fails bool
	}{
		{args{}, ".gitignore\na.txt\nsrc/bin\nsrc/c.go\nsrc/deep/long.go\n", false},
		{args{"files": "*.go"}, "src/c.go\nsrc/deep/long.go\n", false},
		{args{"files": "deep/**", "path": "src"}, "src/deep/long.go\n", false},
		{args{"pattern": "^two$"}, "a.txt:2: two\n", false},
		{args{"pattern": "two", "files": "c.go"}, "src/c.go:1: a two\n", false},
		{args{"pattern": "two", "files": "c.go", "ignore_case": true}, "src/c.go:1: a two\nsrc/c.go:2: TWO b\n", false},
		{args{"pattern": "two", "names_only": true}, "a.txt\nsrc/c.go\nsrc/deep/long.go\n", false},
		{args{"pattern": "two", "names_only": true, "include_ignored": true}, "a.txt\nbuild/b.txt\nsrc/c.go\nsrc/deep/long.go\nx.log\n", false},
		{args{"pattern": "two", "path": "x.log"}, "x.log:1: two\n", false},
		{args{"pattern": "two", "limit": 1}, "a.txt:2: two\n\n[There is more than these 1 result; narrow the search or raise limit.]", false},
		{args{"pattern": "absent"}, "Nothing matches.", false},
		{args{"pattern": "("}, "missing closing )", true},
		{args{"path": "gone"}, "there is no gone", true},
		{args{"files": "#"}, "not a pattern", true},
		{args{"limit": -1}, "negative", true},
	} {
		out, err := w.call("search", tc.args)
		if tc.fails {
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("%v fails with %v, want %q", tc.args, err, tc.want)
			}
			continue
		}
		if err != nil || out.Text != tc.want {
			t.Errorf("%v gives\n%s%v, want\n%s", tc.args, out.Text, err, tc.want)
		}
	}
	if out := w.gives("search", args{"pattern": "two", "files": "long.go"}, "characters in all", false); len(out.Text) > maxHitLine+100 {
		t.Errorf("a long line gives %d bytes", len(out.Text))
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	plan, err := w.plan("search", args{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := plan.Run(ctx, nil); err == nil {
		t.Error("a cancelled search ends well")
	}
}

func TestWhatIsAskedAboutBeforeAWrite(t *testing.T) {
	for path, want := range map[string]struct {
		effect   op.Effect
		eachTime bool
	}{
		"/w/a.go":              {op.Write, false},
		"/w/.gitignore":        {op.Write, false},
		"/w/.git/config":       {op.Destructive, true},
		"/w/sub/.git/hooks/pc": {op.Destructive, true},
		"/w/.git":              {op.Destructive, true},
		"/elsewhere/a.go":      {op.Destructive, false},
		"/other/.git/config":   {op.Destructive, true},
	} {
		if got := NewBounds(tool.Place{Root: "/w"}, env).WriteClaim(path); got.Effect != want.effect || got.EachTime != want.eachTime {
			t.Errorf("%s is claimed as %+v", path, got)
		}
	}
}

func TestWhatIsPrivate(t *testing.T) {
	const home = "/home/u"
	own := map[string]string{"HOME": home, xdg.ConfigHomeEnv: "/conf", xdg.RuntimeDirEnv: "/run/user/7"}
	for name, tc := range map[string]struct {
		root  string
		env   map[string]string
		asked []string
		free  []string
	}{
		"a project": {
			root: home + "/git/w", env: own,
			asked: []string{home, "/home", "/", home + "/.ssh/id", home + "/.netrc", home + "/.local/share/x", home + "/.local", "/conf", "/conf/x", "/run/user/7/bus", "/run", "/proc/1/environ"},
			free:  []string{home + "/git/w", home + "/git/w/.env", home + "/git", home + "/notes", "/etc/hosts", "/usr", "/config", "/run/user/70", "/scratch/log"},
		},
		"a project among the settings": {
			root: home + "/.config/nvim", env: map[string]string{"HOME": home},
			asked: []string{home + "/.config", home + "/.config/gh/hosts", home + "/.ssh", home},
			free:  []string{home + "/.config/nvim", home + "/.config/nvim/init.lua"},
		},
		"the home folder itself": {
			root: home, env: own,
			asked: []string{home, home + "/.ssh/id"},
			free:  []string{home + "/notes"},
		},
		"a user without a home": {
			root: "/w", env: nil,
			asked: []string{"/etc/hosts", "/home/u/x"},
			free:  []string{"/w/a", "/scratch/log"},
		},
	} {
		b := NewBounds(tool.Place{Root: tc.root, Scratch: "/scratch"}, func(name string) string { return tc.env[name] })
		for want, paths := range map[op.Effect][]string{op.Destructive: tc.asked, op.Read: tc.free} {
			for _, path := range paths {
				if got := b.ReadClaim(path).Effect; got != want {
					t.Errorf("in %s, reading %s is %v, want %v", name, path, got, want)
				}
			}
		}
	}
}

func TestTheReadingToolsAskAboutPrivateFiles(t *testing.T) {
	w := open(t)
	for name, key := range map[string]string{"read": "file_path", "search": "path"} {
		found, err := w.tools.Find(name)
		if err != nil {
			t.Fatal(err)
		}
		for path, want := range map[string]op.Effect{"a.txt": op.Read, "/home/u/.ssh/id": op.Destructive, "/home/u": op.Destructive} {
			plan, err := found.Plan(t.Context(), json.RawMessage(fmt.Sprintf(`{%q: %q}`, key, path)))
			if err != nil || len(plan.Claims) != 1 || plan.Claims[0].Effect != want {
				t.Errorf("%s of %s claims %+v, %v", name, path, plan.Claims, err)
			}
		}
	}
}

func TestADirectoryIsAskedAboutForWhatItHolds(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "held", "deep", ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "many"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("held", filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]bool{".": true, "held": true, "held/deep/.git/x": true, "many": false, "none": false, "link": false} {
		if got := TouchesGit(filepath.Join(root, name)); got != want {
			t.Errorf("%s: %v, want %v", name, got, want)
		}
	}
}
