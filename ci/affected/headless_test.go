package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/stubbedev/lys/lib/wltest"
	"github.com/stubbedev/lys/lib/wmipc"
)

const setupAction = "../../.github/actions/setup/action.yml"

// Where nothing sets it every test that starts a compositor skips, and no job
// says so.
func TestTheContainerAndEveryCIJobLetTestsStartACompositor(t *testing.T) {
	if args := dockerArgs(t, nil, "wm", "test", "1g"); !forwards(args, wltest.HeadlessEnv+"=1") {
		t.Errorf("a container does not get %s=1: %q", wltest.HeadlessEnv, args)
	}
	action, err := os.ReadFile(setupAction)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(action), `echo "`+wltest.HeadlessEnv+`=1" >> "$GITHUB_ENV"`) {
		t.Errorf("%s does not export %s", setupAction, wltest.HeadlessEnv)
	}
}

var compositors = []string{"sway", "cage", "Hyprland", "labwc", "weston", "niri", "river", "wayfire", "mango", wmipc.Program}

// startsCompositor is whether call runs a compositor by its name, or lys-wm,
// whatever its path, on a backend.
func startsCompositor(call *ast.CallExpr) bool {
	var name string
	switch fn := call.Fun.(type) {
	case *ast.SelectorExpr:
		name = fn.Sel.Name
	case *ast.Ident:
		name = fn.Name
	}
	if !slices.Contains([]string{"Command", "CommandContext", "LookPath", "Require", "run"}, name) {
		return false
	}
	starts := false
	ast.Inspect(call, func(n ast.Node) bool {
		if lit, ok := n.(*ast.BasicLit); ok && lit.Kind == token.STRING {
			text, err := strconv.Unquote(lit.Value)
			starts = starts || err == nil && (slices.Contains(compositors, text) || strings.TrimLeft(text, "-") == "backend")
		}
		return !starts
	})
	return starts
}

// guards is whether call asks package wltest whether the run lets it.
func guards(call *ast.CallExpr) bool {
	fn, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	pkg, ok := fn.X.(*ast.Ident)
	return ok && pkg.Name == "wltest" && slices.Contains([]string{"Headless", "Compositor", "Require"}, fn.Sel.Name)
}

// unguarded are the directories of tree whose test code starts a compositor and
// nowhere asks whether it may.
func unguarded(t *testing.T, tree fs.FS) []string {
	t.Helper()
	starts, asks := map[string]bool{}, map[string]bool{}
	files := token.NewFileSet()
	err := fs.WalkDir(tree, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if base := path.Base(name); name != "." && strings.HasPrefix(base, ".") || base == "third_party" {
				return fs.SkipDir
			}
			return nil
		}
		if path.Ext(name) != ".go" {
			return nil
		}
		text, err := fs.ReadFile(tree, name)
		if err != nil {
			return err
		}
		if !strings.Contains(string(text), `"testing"`) {
			return nil
		}
		file, err := parser.ParseFile(files, name, text, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		ast.Inspect(file, func(n ast.Node) bool {
			if call, ok := n.(*ast.CallExpr); ok {
				starts[path.Dir(name)] = starts[path.Dir(name)] || startsCompositor(call)
				asks[path.Dir(name)] = asks[path.Dir(name)] || guards(call)
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for dir, does := range starts {
		if does && !asks[dir] {
			out = append(out, dir)
		}
	}
	slices.Sort(out)
	return out
}

func TestATestThatStartsACompositorUnaskedIsFound(t *testing.T) {
	file := func(body string) *fstest.MapFile {
		return &fstest.MapFile{Data: []byte("package a\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {\n" + body + "\n}\n")}
	}
	got := unguarded(t, fstest.MapFS{
		"by-name/a_test.go":  file(`exec.Command("sway", "-c", "x")`),
		"by-flag/a_test.go":  file(`exec.Command(bin, append([]string{"--backend", "headless"}, extra...)...)`),
		"guarded/a_test.go":  file(`wltest.Headless(t); exec.Command("sway")`),
		"named/a_test.go":    file(`desktop("sway"); exec.Command("true")`),
		"no-test/program.go": {Data: []byte("package a\n\nfunc run() { exec.Command(\"sway\") }\n")},
	})
	if want := []string{"by-flag", "by-name"}; !slices.Equal(got, want) {
		t.Errorf("found %q, want %q", got, want)
	}
}

func TestOnlyAGuardedTestStartsACompositor(t *testing.T) {
	for _, dir := range unguarded(t, os.DirFS("../..")) {
		t.Errorf("tests in %s start a compositor beside whatever session runs them: ask wltest.Headless or wltest.Compositor first", dir)
	}
}
