package shell

import (
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/agents/tool"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/lib/posixsh"
)

func fixture(t *testing.T) place {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"w/a", "w/sub/b", "w/bin/cat", "out"} {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, nil, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	root = filepath.Join(root, "w")
	return place{root: root, dir: root}
}

// told is claims in short: the rule, the first letter of the effect, a ! for
// one that is asked about each time, and the files.
func told(at place, claims []tool.Claim) string {
	out := make([]string, len(claims))
	for i, c := range claims {
		out[i] = c.Rule + ":" + c.Effect.String()[:1]
		if c.EachTime {
			out[i] += "!"
		}
		for sign, paths := range map[string][]string{" <": c.Files.Reads, " >": c.Files.Changes} {
			for _, p := range paths {
				below, err := filepath.Rel(at.root, p)
				if err != nil {
					below = p
				}
				out[i] += sign + below
			}
		}
	}
	return strings.Join(out, "; ")
}

const asked = "shell:d!"

func TestJudge(t *testing.T) {
	at := fixture(t)
	trusted := at
	trusted.trusted = true
	for command, want := range map[string]string{
		"cat a":                              "shell_cat:r <a",
		"cat a sub/b | grep -n x":            "shell_cat:r <a <sub/b; shell_grep:r <. <x",
		"cat 'a' && head -n 3 \"sub/b\"; ls": "shell_cat:r <a; shell_head:r <3 <sub/b; shell_ls:r <.",
		"grep -r foo sub":                    "shell_grep:r <foo <sub",
		"grep -fa x":                         "shell_grep:r <a <x",
		"cat sub/*.go":                       "shell_cat:r <sub",
		"cat ../out":                         "shell_cat:r <../out",
		"cd sub && cat b | wc -l":            "shell_cat:r <sub/b; shell_wc:r",
		"cd sub && ls":                       "shell_ls:r <sub",
		"find . -name '*.go'":                "shell_find:r <. <*.go",
		"echo hi > a":                        "shell_echo:r; write:w >a",
		"echo hi 2>/dev/null >> ../out":      "shell_echo:r; write:d >../out",
		"wc -l < a 2>&1":                     "shell_wc:r; read:r <a",
		"> a":                                "write:w >a",
		"go test ./... # all of them":        "shell_go:d",
		"rm -rf a":                           "shell_rm:d <a",
		"cp --target-directory=sub a":        "shell_cp:d <a",
		"cat a\nls sub\n":                    "shell_cat:r <a; shell_ls:r <sub",
		"sort a -o sub/b":                    "shell_sort:d <a <sub/b",
		"sort -uo a a":                       "shell_sort:d <a",
		"sort --out=a a":                     "shell_sort:d <a",
		"find . -delete":                     "shell_find:d",
		"find . -exec rm x +":                "shell_find:d",
		"rg --pre=x y":                       "shell_rg:d",
		"rg --p x":                           "shell_rg:d",
		"rg *":                               "shell_rg:d",
		"uniq a":                             "shell_uniq:r <a",
		"uniq a sub/b":                       "shell_uniq:d <a <sub/b",
		"cat -- -a":                          "shell_cat:d",
		"cat /proc/1/environ":                "",
		"git status":                         "shell_git:d",
		"sed -i s/a/b/ a":                    "shell_sed:d <a",

		"":                 asked,
		"# nothing":        asked,
		"echo $HOME":       asked,
		"echo \"`id`\"":    asked,
		"cat ~/x":          asked,
		"cat {a,b}":        asked,
		"(cat a)":          asked,
		"cat <<x\nx":       asked,
		"cat <(ls)":        asked,
		"A=b cat a":        asked,
		"env cat a":        asked,
		"/usr/bin/env ls":  asked,
		"bash -c ls":       asked,
		"xargs rm":         asked,
		"eval ls":          asked,
		"export PATH=.":    asked,
		"if true":          asked,
		"cat a &&":         asked,
		"cat a | | cat":    asked,
		"cat 'a":           asked,
		"cat \"a":          asked,
		"cat a\\":          asked,
		"echo a > *":       asked,
		"echo a >&out":     asked,
		"cat sub/../a":     asked,
		"cd sub; cat a":    asked,
		"cd sub || cat a":  asked,
		"ls && cd sub":     asked,
		"cd sub && ls; ls": asked,
		"cd - && ls":       asked,
		"cd && ls":         asked,
		"cd sub | cat a":   asked,
		"*/x":              asked,
		"[ -f a ]":         asked,
	} {
		got := told(at, judge(command, at))
		if command == "cat /proc/1/environ" {
			if !strings.HasPrefix(got, "shell_cat:d") {
				t.Errorf("%q is %s", command, got)
			}
			continue
		}
		if got != want {
			t.Errorf("%q is %s, want %s", command, got, want)
		}
	}
	for command, want := range map[string]string{
		"git status":              "shell_git:r <.",
		"git diff -- a":           "shell_git:r <. <a",
		"git log --output=a":      "shell_git:d <a",
		"git diff --ext-diff":     "shell_git:d",
		"git grep -Ovi x":         "shell_git:d",
		"git -c core.pager=x log": "shell_git:d",
		"git push":                "shell_git:d",
		"git":                     "shell_git:d",
	} {
		if got := told(trusted, judge(command, trusted)); got != want {
			t.Errorf("trusted, %q is %s, want %s", command, got, want)
		}
	}
}

func TestAProgramOfTheProjectStandsInForNone(t *testing.T) {
	at := fixture(t)
	for path, want := range map[string]op.Effect{
		"/usr/bin":                              op.Read,
		filepath.Join(at.root, "bin"):           op.Destructive,
		filepath.Join(at.root, "bin") + ":/bin": op.Destructive,
		"bin":                                   op.Destructive,
		":/bin":                                 op.Destructive,
	} {
		at.path = path
		if got := judge("cat a", at)[0].Effect; got != want {
			t.Errorf("with the path %q cat is %v, want %v", path, got, want)
		}
	}
	at.path, at.trusted = filepath.Join(at.root, "bin"), true
	if got := judge("cat a", at)[0].Effect; got != op.Read {
		t.Errorf("in a trusted project cat is %v", got)
	}
}

// TestWordsAreThoseOfTheShell holds what parse takes a command for to what
// the shell makes of it.
func TestWordsAreThoseOfTheShell(t *testing.T) {
	random := rand.New(rand.NewPCG(3, 4))
	pieces := []string{"a", "b ", " ", "\t", "'", "\"", "\\", "\\\n", "#", "2", "=", "-", "é", "%", ",", ":", "^", "\n"}
	understood := 0
	var script, lines strings.Builder
	var want []string
	for range 4000 {
		lines.Reset()
		for range 1 + random.IntN(9) {
			lines.WriteString(pieces[random.IntN(len(pieces))])
		}
		command := "show " + lines.String()
		programs, err := parse(command)
		if err != nil || len(programs) != 1 {
			continue
		}
		understood++
		var words []string
		for _, w := range programs[0].words[1:] {
			words = append(words, "<"+w.text+">")
		}
		want = append(want, strings.Join(words, "")+"\x01")
		script.WriteString(command + "\n")
	}
	const show = "show() { for w; do printf '<%s>' \"$w\"; done; printf '\\001'; }\n"
	got, err := exec.Command(posixsh.Path, "-c", show+script.String()).Output()
	if err != nil {
		t.Fatal(err)
	}
	if understood < 500 || string(got) != strings.Join(want, "") {
		for i, one := range strings.SplitAfter(string(got), "\x01") {
			if i < len(want) && one != want[i] {
				t.Fatalf("of %d, command %d gives %q, want %q", understood, i, one, want[i])
			}
		}
		t.Errorf("only %d understood", understood)
	}
}

func FuzzParse(f *testing.F) {
	f.Add("cat a | grep 'x' > b; ls")
	f.Add("a 2>&1 &>> b \\\n\"\\")
	f.Fuzz(func(t *testing.T, command string) {
		programs, err := parse(command)
		if err != nil {
			return
		}
		if unquoted := strings.ContainsAny(command, "$`"); unquoted && !strings.ContainsAny(command, `'"\#`) {
			t.Errorf("%q was understood as %+v", command, programs)
		}
		if slices.ContainsFunc(programs, func(p simple) bool { return len(p.words)+len(p.reads)+len(p.writes) == 0 }) {
			t.Errorf("%q has an empty program", command)
		}
	})
}
