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
	"github.com/stubbedev/lys/agents/tool/files"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/lib/posixsh"
	"github.com/stubbedev/lys/lib/xdg"
)

// env is a user whose home folder is not where the tests work.
func env(name string) string {
	return map[string]string{"HOME": "/home/u", xdg.RuntimeDirEnv: "/run/user/7"}[name]
}

func at(root string) place {
	return place{Bounds: files.NewBounds(tool.Place{Root: root}, env), dir: root}
}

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
	return at(root)
}

// told is claims in short: the rule, the first letter of the effect, a ! for
// one that is asked about each time, and the files. The digest of a command that
// is allowed alone is left out.
func told(at place, claims []tool.Claim) string {
	out := make([]string, len(claims))
	for i, c := range claims {
		rule, _, exact := strings.Cut(c.Rule, "=")
		if exact {
			rule += "="
		}
		out[i] = rule + ":" + c.Effect.String()[:1]
		if c.EachTime {
			out[i] += "!"
		}
		for _, part := range []struct {
			sign  string
			paths []string
		}{{" <", c.Files.Reads}, {" >", c.Files.Changes}} {
			for _, p := range part.paths {
				below, err := filepath.Rel(at.Root, p)
				if err != nil {
					below = p
				}
				out[i] += part.sign + below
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
		"cat 'a' && head -n 3 \"sub/b\"; ls": "shell_cat:r <a; shell_head:r <sub/b; shell_ls:r <.",
		"grep -r foo sub":                    "shell_grep:r <foo <sub",
		"grep -fa x":                         "shell_grep:r <a <x",
		"cat sub/*.go":                       "shell_cat:r <sub",
		"cat ../out":                         "shell_cat:r <../out",
		"cd sub && cat b | wc -l":            "shell_cat:r <sub/b; shell_wc:r",
		"cd sub && ls":                       "shell_ls:r <sub",
		"find . -name '*.go'":                "shell_find:r <.",
		"echo hi > a":                        "shell_echo:r; write:w >a",
		"echo hi 2>/dev/null >> ../out":      "shell_echo:r; write:d >../out",
		"wc -l < a 2>&1":                     "shell_wc:r; read:r <a",
		"> a":                                "write:w >a",
		"go test ./... # all of them":        "shell_go_test:d",
		"rm -rf a":                           "shell_rm:d >a",
		"cp --target-directory=sub a":        "shell_cp:d <a >sub/a",
		"cat a\nls sub\n":                    "shell_cat:r <a; shell_ls:r <sub",
		"sort a -o sub/b":                    "shell_sort_=:d <a <sub/b",
		"sort -uo a a":                       "shell_sort_=:d <a",
		"sort --out=a a":                     "shell_sort_=:d <a",
		"find . -delete":                     "shell_find_=:d",
		"find . -exec rm x +":                "shell_find_=:d",
		"rg --pre=x y":                       "shell_rg_=:d",
		"rg --p x":                           "shell_rg_=:d",
		"rg *":                               "shell_rg_=:d",
		"uniq a":                             "shell_uniq:r <a",
		"uniq a sub/b":                       "shell_uniq_=:d <a <sub/b",
		"cat -- -a":                          "shell_cat:r <-a",
		"gofmt -l -s sub":                    "shell_gofmt:r <sub",
		"gofmt -w a":                         "shell_gofmt:d >a",
		"gofmt -l -w sub/b a":                "shell_gofmt:d >a >sub/b",
		"gofmt -cpuprofile=x a":              "shell_gofmt:d!",
		"gofmt -w .git/x":                    "shell_gofmt:d! >.git/x",
		"cd . && ls; ls sub":                 "shell_ls:r <.; shell_ls:r <sub",
		"cd . || rm a":                       "shell_rm:d >a",
		"cd . && cat a && cd sub":            asked,
		"cd . && cd .":                       asked,
		"gofmt -l . && go vet ./... && go test ./... 2>&1 | tail -5": "shell_gofmt:r <.; shell_go_vet:d; shell_go_test:d; shell_tail:r",
		"go vet ./... && go run ./x":                                 "shell_go_vet:d; shell_go_=:d",
		"go vet ./... && $X":                                         asked,
		"cat /proc/1/environ":                                        "",
		"git status":                                                 "shell_git_=:d",
		"sed -i s/a/b/ a":                                            "shell_sed_=:d <a",

		"uniq *":                     "shell_uniq_=:d",
		"uniq sub/*":                 "shell_uniq_=:d",
		"cat *":                      "shell_cat:r <.",
		"cat -n* a":                  "shell_cat:r <. <a",
		"sort *":                     "shell_sort_=:d",
		"sort sub/*":                 "shell_sort:r <sub",
		"sort -- *":                  "shell_sort:r <.",
		"tree -R":                    "shell_tree_=:d",
		"tree -Io a":                 "shell_tree_=:d <a",
		"tree -L 2 sub":              "shell_tree:r <sub",
		"printf -v PATH %s /x; ls":   "shell_printf_=:d; shell_ls:r <.",
		"printf '%n' x":              "shell_printf_=:d",
		"printf '%s %5.2f%%\\n' a 1": "shell_printf:r",
		"test -v 'a[0]'":             "shell_test_=:d",
		"test -f a":                  "shell_test:r <a",
		"test -e *":                  "shell_test_=:d",
		"echo - -v *":                "shell_echo_=:d",
		"echo -v":                    "shell_echo:r",
		"true x":                     "shell_true_=:d",
		"date +%s":                   "shell_date:r",
		"date 010101012030":          "shell_date_=:d",
		"diff -l a sub/b":            "shell_diff_=:d <a <sub/b",
		"rg -z x":                    "shell_rg_=:d",
		"strings @a":                 "shell_strings_=:d",
		"grep --regex a":             "shell_grep_=:d <a",
		"/usr/bin/git add a":         "shell_git_=:d <a",
		"echo x > .git/config":       "shell_echo:r; write:d! >.git/config",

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
		"git status":              "shell_git_status:r <.",
		"git diff -- a":           "shell_git_diff:r <. <a",
		"git log --output=a":      "shell_git_=:d <a",
		"git diff --ext-diff":     "shell_git_=:d",
		"git grep -Ovi x":         "shell_git_=:d",
		"git -c core.pager=x log": "shell_git_=:d",
		"git push":                "shell_git_=:d",
		"git":                     "shell_git_=:d",
	} {
		if got := told(trusted, judge(command, trusted)); got != want {
			t.Errorf("trusted, %q is %s, want %s", command, got, want)
		}
	}
}

func TestWhatMayBeAllowedForGood(t *testing.T) {
	at := fixture(t)
	for command, want := range map[string]string{
		"rm a":                                "shell_rm",
		"git add a":                           "shell_git_add",
		"git --no-pager commit -m x":          "shell_git_commit",
		"git push --force":                    "",
		"git -c alias.x='!cmd' x":             "",
		"git -C sub add .":                    "",
		"git config alias.x '!cmd'":           "",
		"git fetch --upload-pack=cmd":         "",
		"git rebase -x cmd":                   "",
		"git a*":                              "",
		"go test -race -run X ./...":          "shell_go_test",
		"go test -run=X ./...":                "shell_go_test",
		"go test -exec cmd ./...":             "",
		"go test *":                           "",
		"go build -toolexec=cmd ./...":        "",
		"go run ./x":                          "",
		"go generate ./...":                   "",
		"go env -w GOFLAGS=-toolexec=x":       "",
		"cargo test --release -- --nocapture": "shell_cargo_test",
		"cargo test --config a=b":             "",
		"cargo +nightly test":                 "",
		"npm test":                            "shell_npm_test",
		"npm run build":                       "shell_npm_run_build",
		"npm run build -- x":                  "",
		"npm run":                             "",
		"npm install x":                       "",
		"npm exec x":                          "",
		"docker ps -a":                        "shell_docker_ps",
		"docker compose logs x":               "shell_docker_compose_logs",
		"docker run x":                        "",
		"docker compose exec x y":             "",
		"systemctl --user restart x":          "shell_systemctl_restart",
		"systemctl status -H host":            "",
		"systemctl edit x":                    "",
		"nix build .#x":                       "shell_nix_build",
		"nix flake check":                     "shell_nix_flake_check",
		"nix build --option builders x":       "",
		"nix run .#x":                         "",
		"gh pr view 3":                        "shell_gh_pr_view",
		"gh api x":                            "",
		"gh extension exec x":                 "",
		"just test":                           "",
		"make":                                "",
		"python x.py":                         "",
		"/bin/rm a":                           "",
		"node -e 1":                           "",
		"perl x":                              "",
		"awk 1 a":                             "",
		"find . -exec rm a +":                 "",
		"tar xf a":                            "",
		"what-nobody-knows":                   "",
		"go mod vendor -o /x":                 "",
		"go mod edit -replace a=/x":           "",
		"go mod tidy -v":                      "shell_go_mod_tidy",
		"go doc -http":                        "",
		"go doc fmt.Println":                  "shell_go_doc",
		"gh pr create --body-file /x":         "",
		"gh pr create -t x -b y":              "shell_gh_pr_create",
		"gh pr comment 3 --body-file=/x":      "",
		"gh pr comment 3 -F /x":               "",
		"gh pr comment 3 -b x":                "shell_gh_pr_comment",
		"gh issue create --body-file /x":      "",
		"gh issue create --recover /x":        "",
		"gh issue comment 3 -R a/b -b x":      "",
		"gh issue view 3 --web":               "",
		"gh issue view 3 --comments":          "shell_gh_issue_view",
		"git commit -F /x":                    "",
		"git commit -t /x":                    "",
		"git commit --template=/x":            "",
		"git commit --pathspec-from-file=/x":  "",
		"git commit --amend --no-edit -aqm x": "shell_git_commit",
		"git merge -s x y":                    "",
		"git merge --strategy=x y":            "",
		"git merge --no-ff y":                 "shell_git_merge",
		"git tag -F /x v1":                    "",
		"git tag -s v1":                       "",
		"git tag -am x v1":                    "shell_git_tag",
		"git checkout --pathspec-from-file=x": "",
		"git checkout -b x":                   "shell_git_checkout",
		"git restore --pathspec-from-file x":  "",
		"git restore --staged a":              "shell_git_restore",
		"docker compose -f /x ps":             "",
		"docker compose down --rmi all":       "",
		"docker -H host ps":                   "",
		"docker inspect --format x y":         "shell_docker_inspect",
		"docker logs -f x":                    "shell_docker_logs",
	} {
		claims := judge(command, at)
		if len(claims) != 1 || claims[0].Effect != op.Destructive || claims[0].EachTime {
			t.Errorf("%q claims %+v", command, claims)
			continue
		}
		got := claims[0].Rule
		if want != "" {
			if got != want {
				t.Errorf("%q may be allowed as %s, want %s", command, got, want)
			}
			continue
		}
		elsewhere := at
		elsewhere.dir = filepath.Join(at.Root, "sub")
		if again := judge(command, at)[0].Rule; !strings.Contains(got, "_=") || again != got ||
			judge(command+" ", at)[0].Rule == got || judge(command+" | sort", at)[0].Rule == got || judge(command, elsewhere)[0].Rule == got {
			t.Errorf("%q may be allowed as %s", command, got)
		}
	}
}

func TestAProgramOfTheProjectStandsInForNone(t *testing.T) {
	at := fixture(t)
	for path, want := range map[string]op.Effect{
		"/usr/bin":                              op.Read,
		filepath.Join(at.Root, "bin"):           op.Destructive,
		filepath.Join(at.Root, "bin") + ":/bin": op.Destructive,
		"bin":                                   op.Destructive,
		":/bin":                                 op.Destructive,
	} {
		at.path = path
		if got := judge("cat a", at)[0].Effect; got != want {
			t.Errorf("with the path %q cat is %v, want %v", path, got, want)
		}
	}
	at.path, at.trusted = filepath.Join(at.Root, "bin"), true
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

// tell is the claims of command, and whether the user is asked about it each
// time.
func tell(command string, at place) (string, bool) {
	claims := judge(command, at)
	return told(at, claims), slices.ContainsFunc(claims, func(c tool.Claim) bool { return c.EachTime })
}

func TestWritersSayWhatTheyChange(t *testing.T) {
	at := fixture(t)
	for _, name := range []string{".git/hooks/x", "held/deep/.git/config", "deep/held/a"} {
		path := filepath.Join(at.Root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for link, to := range map[string]string{"hooks": ".git/hooks", "lost": "nowhere", "linked": "sub"} {
		if err := os.Symlink(to, filepath.Join(at.Root, link)); err != nil {
			t.Fatal(err)
		}
	}
	for command, want := range map[string]string{
		"cp a b":                      "shell_cp:d <a >b",
		"cp a sub":                    "shell_cp:d <a >sub/a",
		"cp a linked":                 "shell_cp:d <a >sub/a",
		"cp -T a new":                 "shell_cp:d <a >new",
		"cp a sub/b new/":             "shell_cp:d <a <sub/b >new/a >new/b",
		"cp -tsub a":                  "shell_cp:d <a >sub/a",
		"cp -r -t sub deep":           "shell_cp:d <deep >sub/deep",
		"cp -- -a b":                  "shell_cp:d <-a >b",
		"mv a b":                      "shell_mv:d >a >b",
		"mv a sub/b deep":             "shell_mv:d >a >deep/a >deep/b >sub/b",
		"ln -s a b":                   "shell_ln:d >a >b",
		"ln -s ../a sub/l":            "shell_ln:d >a >sub/l",
		"ln -sr a sub/l":              "shell_ln:d >a >sub/l",
		"ln sub/b":                    "shell_ln:d >b >sub/b",
		"tee -a a new":                "shell_tee:d >a >new",
		"touch -r a new":              "shell_touch:d <a >new",
		"touch a":                     "shell_touch:d >a",
		"truncate -s 0 a":             "shell_truncate:d >a",
		"chmod +x a":                  "shell_chmod:d >a",
		"chmod -R u+w sub":            "shell_chmod:d >sub",
		"chown u:g a":                 "shell_chown:d >a",
		"chgrp g a":                   "shell_chgrp:d >a",
		"mkdir -p new/deep":           "shell_mkdir:d >new/deep",
		"rmdir new":                   "shell_rmdir:d >new",
		"rm -r sub deep":              "shell_rm:d >deep >sub",
		"mktemp -d":                   "shell_mktemp:d",
		"mktemp new.XXX":              "shell_mktemp:d >new.XXX",
		"cp a /home/u/.bashrc":        "shell_cp:d <a >" + away(at, "/home/u/.bashrc"),
		"tee /home/u/x":               "shell_tee:d >" + away(at, "/home/u/x"),
		"ln -s x /home/u/.config/y":   "shell_ln:d >" + away(at, "/home/u/.config/x") + " >" + away(at, "/home/u/.config/y"),
		"cp --target-directory=sub a": "shell_cp:d <a >sub/a",
	} {
		if got, each := tell(command, at); got != want || each {
			t.Errorf("%q is %s, want %s", command, got, want)
		}
	}
	for _, command := range []string{
		"cp a .git/hooks/pre-commit", "cp a .git", "cp -t .git/hooks a", "cp --target-directory=.git/hooks a", "cp a hooks", "cp a hooks/x", "cp -r .git sub", "cp .git/config a",
		"cp -r held new", "cp -r . /elsewhere", "cp -r held/. .", "cp /home/u/.ssh/id a", "cp a lost", "cp --target a", "cp -S x a b", "cp --backup a b", "cp a", "cp * sub", "cp a s*", "cp '' a",
		"mv a .git/hooks/post-checkout", "mv held/deep/.git .", "mv held new", "mv a held/deep/.git", "mv .git x",
		"ln -s .git/hooks x", "ln -s ../.git/hooks sub/x", "ln .git/config x", "ln -s /x/.git/config", "ln -s a .git/hooks/x", "ln -sn a linked",
		"tee .git/config", "tee a .git/config", "touch .git/x", "truncate -s 0 .git/config", "chmod +x .git/hooks/x", "chmod -R u+w .", "chmod -x a", "chmod --reference=a sub", "chown -R u .", "chgrp g .git",
		"mkdir .git", "mkdir -p x/.git/hooks", "rmdir .git/hooks", "mktemp .git/hooks/XXX", "mktemp -p .git/hooks", "mktemp -t x",
		"rm -r .", "rm -rf held", "rm -r *", "rm --no-preserve-root a", "rm sub/../a", "cd .git/hooks && tee pre-commit",
	} {
		if got, each := tell(command, at); !each {
			t.Errorf("%q is asked about once: %s", command, got)
		}
	}
	for _, command := range []string{"cd .git/hooks && go build /x", "cd /home/u && git checkout x"} {
		if got := judge(command, at)[0].Rule; !strings.Contains(got, "_=") {
			t.Errorf("%q may be allowed as %s", command, got)
		}
	}
	home := t.TempDir()
	if err := os.Mkdir(filepath.Join(home, ".ssh"), 0o700); err != nil {
		t.Fatal(err)
	}
	at.Bounds = files.NewBounds(tool.Place{Root: at.Root}, func(name string) string { return map[string]string{"HOME": home}[name] })
	if got, each := tell("git add "+home+"/.ssh", at); !each {
		t.Errorf("a private file is given to git: %s", got)
	}
}

// away is an absolute path as told shows it.
func away(at place, path string) string {
	below, err := filepath.Rel(at.Root, path)
	if err != nil {
		return path
	}
	return below
}

func TestPrivateFilesAreAskedAbout(t *testing.T) {
	at := fixture(t)
	for command, want := range map[string]op.Effect{
		"cat a": op.Read, "grep -r x .": op.Read, "cat /etc/hostname": op.Read, "ls /usr": op.Read, "cat /home/u/notes": op.Read,
		"cat /home/u/.ssh/id_ed25519": op.Destructive, "grep -r x /home/u": op.Destructive, "ls /home": op.Destructive, "find /": op.Destructive, "cat < /home/u/.netrc": op.Destructive,
		"grep -f/home/u/.netrc a": op.Destructive, "cat /home/u/.ssh/*": op.Destructive, "cd /home/u/.ssh && ls": op.Destructive, "cat /run/user/7/x": op.Destructive, "diff a /home/u/.netrc": op.Destructive,
	} {
		claims := judge(command, at)
		if got := claims[len(claims)-1].Effect; len(claims) == 0 || got != want {
			t.Errorf("%q is %v, want %v", command, got, want)
		}
	}
}
