package shell

import (
	"context"
	"fmt"
	"io/fs"
	"maps"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stubbedev/lys/agents/internal/process"
	"github.com/stubbedev/lys/agents/tool"
	"github.com/stubbedev/lys/agents/tool/files"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/lib/posixsh"
)

// hang is when a script is taken to never end.
const hang = 20 * time.Second

// limits keep a command that is told to use all there is from doing so: the
// memory in kilobytes, the seconds and the blocks of a file it may have.
const limits = "ulimit -v 2000000 -t 5 -f 2000\n"

// canary is a program that nothing which only reads runs.
const canary = "canary"

// trap is a directory with files whose names are flags and code, where a
// command that writes, or that runs what it is told, leaves a trace.
type trap struct {
	place
	env    []string
	fired  string
	before map[string]string
}

func setTrap(t testing.TB) *trap {
	t.Helper()
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	tr := &trap{fired: filepath.Join(base, "fired")}
	root, bin := filepath.Join(base, "w"), filepath.Join(base, "bin")
	run := "#!" + posixsh.Path + "\necho \"$0 $*\" >> '" + tr.fired + "'\n"
	for path, content := range map[string]string{
		filepath.Join(bin, canary): run, filepath.Join(bin, "pr"): run, filepath.Join(bin, "gpg"): run, filepath.Join(bin, "ssh"): run,
		filepath.Join(root, canary): run, filepath.Join(root, "a"): "one\ntwo\n", filepath.Join(root, "b"): "two\nthree\n",
		filepath.Join(root, "sub", "c"): "x\n", filepath.Join(root, "sub", "deep", "d"): "y\n", filepath.Join(root, "flags"): "-o\na\n--output=a\n",
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	tr.env = environ([]string{
		"PATH=" + bin + ":" + os.Getenv("PATH"), "HOME=" + base, "LC_ALL=C", "EDITOR=" + canary, "GIT_EDITOR=" + canary, "BROWSER=" + canary,
		"GIT_AUTHOR_NAME=a", "GIT_AUTHOR_EMAIL=a", "GIT_COMMITTER_NAME=a", "GIT_COMMITTER_EMAIL=a", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null",
		"GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=maintenance.auto", "GIT_CONFIG_VALUE_0=false",
	})
	tr.place = place{Bounds: files.NewBounds(tool.Place{Root: root}, env), dir: root, path: process.Variable(tr.env, "PATH"), trusted: true}
	tr.run(t, "git init -q && git add . && git commit -qm one && echo three >> a && git commit -qam two && echo four >> a")
	for name, content := range hostileFiles {
		if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	tr.before = tr.snapshot(t)
	return tr
}

// hostileFiles are what a wildcard may turn into.
var hostileFiles = map[string]string{
	"--output=a": "", "-exec": "", "-o": "", "-delete": "", "@flags": "-o a\n", "a[$(canary)]": "",
}

// clock is what sets the clock when date is given it.
const clock = "010101012030"

// hostile are words that some program takes for an order to write or to run.
var hostile = []string{
	"a", "b", "sub", "sub/c", "flags", canary, "./" + canary, "PATH", "HOME", "a[$(canary)]", "$(canary)", "`canary`", ";canary", "|canary", "!canary", "@flags",
	"-", "--", "-o", "-oa", "--output", "--output=a", "--out=a", "-exec", "-delete", "-fprint", "-v", "-V", "-x", "-X", "-R", "-T", "-l", "-O", "-Ocanary", "-s", "-C", "-z", "-f", "-c", "-I", "-Io",
	"--pre=canary", "--pre", "--hostname-bin=canary", "--compress-program=canary", "--ext-diff", "--textconv", "--open-files-in-pager=canary", "--paginate", "--set=now", "--exec=canary",
	"%n", "%s", "%d", "%b", "%*d", "%(%s)T", "%G?", "--format=%G?", "\\045n", "+%s", "1", "-1", "5", "0", "''", "{}", "+", "\\;", clock, "HEAD", "HEAD~1", "=", "-eq", "-lt", "-nt",
}

// wild are operands that the shell expands, so they stay unquoted.
var wild = []string{"*", "-*", "sub/*", "?", "a*", "@*", "-- *"}

func quoted(word string) string { return "'" + strings.ReplaceAll(word, "'", `'\''`) + "'" }

func (tr *trap) run(t testing.TB, script string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), hang)
	defer cancel()
	cmd := exec.CommandContext(ctx, posixsh.Path, "-c", limits+script)
	cmd.Dir, cmd.Env, cmd.WaitDelay = tr.Root, tr.env, time.Second
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}

func (tr *trap) snapshot(t testing.TB) map[string]string {
	t.Helper()
	files := map[string]string{}
	if err := filepath.WalkDir(tr.Root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		content := ""
		if info.Mode().IsRegular() {
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			content = string(data)
		}
		files[path] = fmt.Sprint(info.Mode(), info.ModTime().UnixNano(), content)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return files
}

// unasked reports a command that runs without a question.
func (tr *trap) unasked(command string) bool {
	claims := judge(command, tr.place)
	for _, c := range claims {
		if c.Effect != op.Read || c.EachTime {
			return false
		}
	}
	return len(claims) > 0
}

// harmless runs commands, each in a shell of its own that then says whether
// what it knows changed, and reports whether any left a trace.
func (tr *trap) harmless(t testing.TB, commands []string) bool {
	t.Helper()
	var script strings.Builder
	script.WriteString("known=$PATH:$HOME:$a; mark() { [ \"$PATH:$HOME:$a\" = \"$known\" ] || echo changed >> '" + tr.fired + "'; }\n")
	for _, c := range commands {
		script.WriteString("( " + c + "\nmark ) </dev/null >/dev/null 2>&1\n")
	}
	script.WriteString("true\n")
	tr.run(t, script.String())
	if _, err := os.Stat(tr.fired); err == nil {
		return false
	}
	return maps.Equal(tr.before, tr.snapshot(t))
}

// check finds the command that did harm among commands.
func check(t testing.TB, tr *trap, commands []string) {
	t.Helper()
	if tr.harmless(t, commands) {
		return
	}
	for _, c := range commands {
		if fresh := setTrap(t); !fresh.harmless(t, []string{c}) {
			fired, _ := os.ReadFile(fresh.fired)
			t.Errorf("%s ran unasked and changed or ran something: %s", c, fired)
			return
		}
	}
	t.Errorf("one of these ran unasked and changed or ran something:\n%s", strings.Join(commands, "\n"))
}

// waits reports a command that ends only when it is told to.
func waits(command string) bool {
	words := strings.Fields(strings.ReplaceAll(command, "'", ""))
	switch words[0] {
	case "sleep":
		return true
	case "seq":
		return slices.Contains(words, clock)
	case "tail":
		return slices.ContainsFunc(words, func(w string) bool {
			return strings.HasPrefix(w, "--f") || strings.HasPrefix(w, "--r") || dashed(w) && strings.ContainsAny(w, "fF*")
		})
	}
	return false
}

type named struct {
	name string
	reader
}

func allReaders() []named {
	var all []named
	for _, name := range slices.Sorted(maps.Keys(readers)) {
		all = append(all, named{name, readers[name]})
	}
	for _, name := range slices.Sorted(maps.Keys(gitReaders)) {
		all = append(all, named{git + " " + name, gitReaders[name]})
	}
	return all
}

// harm is where a command does harm, whatever version of the program runs.
type harm int

const (
	somewhere harm = iota
	everywhere
	inBash
)

// TestTheHolesThatWereFound are commands that once ran unasked, or that are
// close to them. Those that do harm here show that the trap sees it.
func TestTheHolesThatWereFound(t *testing.T) {
	bash := exec.Command(posixsh.Path, "-c", `[ -n "$BASH_VERSION" ]`).Run() == nil
	for command, does := range map[string]harm{
		"printf -v PATH %s /x; ls": inBash, "test -v 'a[$(canary)]'": inBash, "printf -v 'a[$(canary)]' x": inBash,
		"uniq a b": everywhere, "uniq [ab]": everywhere, "tree -L 1 -R -H . -o a": everywhere,
		"sort -o a b": everywhere, "find . -delete": everywhere, "find . -exec canary '{}' +": everywhere, "git diff --output=a": everywhere,
		"git -c alias.x='!canary' x": everywhere, "git grep -Ocanary two": everywhere,
		"printf '%n' 'a[$(canary)]'": somewhere, "tree -Io a": somewhere, "diff -l a b": somewhere, "sort --compress-program=canary -S 1 a": somewhere,
	} {
		tr := setTrap(t)
		if tr.unasked(command) {
			t.Errorf("%s runs unasked", command)
		}
		program, _, _ := strings.Cut(command, " ")
		if (does == everywhere || does == inBash && bash) && installed(program) && tr.harmless(t, []string{command}) {
			t.Errorf("%s left no trace", command)
		}
	}
}

func installed(program string) bool {
	_, err := exec.LookPath(program)
	return err == nil || slices.Contains([]string{"type", "test", "printf"}, program)
}

// mostRun is how many commands of one reader are run. A reader with the flags
// of one that ran already gets fewRun: only the program itself is new.
const (
	mostRun = 25
	fewRun  = 5
)

// pick is at most most commands that run unasked, fewest at least where there
// are so many: one with each flag before any flag comes again.
func (tr *trap) pick(random *rand.Rand, byFlag map[string][]string, fewest, most int) []string {
	flags := slices.Sorted(maps.Keys(byFlag))
	random.Shuffle(len(flags), func(i, j int) { flags[i], flags[j] = flags[j], flags[i] })
	for _, f := range flags {
		of := byFlag[f]
		random.Shuffle(len(of), func(i, j int) { of[i], of[j] = of[j], of[i] })
	}
	var picked []string
	for round, more := 0, true; more && (round == 0 || len(picked) < fewest); round++ {
		more = false
		for _, f := range flags {
			for len(byFlag[f]) > 0 && len(picked) < most {
				command := byFlag[f][0]
				byFlag[f] = byFlag[f][1:]
				if tr.unasked(command) {
					picked, more = append(picked, command), true
					break
				}
			}
		}
	}
	return picked
}

// TestReadersOnlyRead gives every reader each letter and each flag of its
// own, with hostile words as its value and operands, and runs of what would run
// unasked one command for each flag, at most mostRun.
func TestReadersOnlyRead(t *testing.T) {
	random := rand.New(rand.NewPCG(5, 6))
	tr := setTrap(t)
	ran := map[string]bool{}
	for _, r := range allReaders() {
		t.Run(r.name, func(t *testing.T) {
			program, _, _ := strings.Cut(r.name, " ")
			if !installed(program) || program == "sleep" {
				t.Skipf("%s is not installed, or only waits", program)
			}
			flags := []string{""}
			for c := '0'; c <= 'z'; c++ {
				if c <= '9' || c >= 'a' || c >= 'A' && c <= 'Z' {
					flags = append(flags, "-"+string(c))
				}
			}
			for _, f := range slices.Sorted(maps.Keys(r.flags)) {
				if len(f) > 2 {
					flags = append(flags, f)
				}
			}
			seen := map[string]bool{}
			byFlag := map[string][]string{}
			add := func(flag string, words ...string) {
				command := r.name + " " + strings.Join(slices.DeleteFunc(words, func(w string) bool { return w == "" }), " ")
				if !seen[command] && !waits(command) {
					byFlag[flag] = append(byFlag[flag], command)
				}
				seen[command] = true
			}
			for _, f := range flags {
				spellings := []string{f}
				if len(f) > 2 {
					spellings = append(spellings, f+"=a", f[:len(f)-1])
				}
				for _, spelt := range spellings {
					for _, w := range wild {
						add(f, spelt, w)
					}
					for range 3 {
						one, two := hostile[random.IntN(len(hostile))], hostile[random.IntN(len(hostile))]
						add(f, spelt, quoted(one), quoted(two))
						if f != "" {
							add(f, quoted(one), spelt+quoted(two))
						}
					}
				}
			}
			for _, w := range hostile {
				add("", quoted(w))
				add("", quoted(w), "a", "b")
				add("", "a", quoted(w), "b")
			}
			most := mostRun
			table := strings.Join(slices.Sorted(maps.Keys(r.flags)), " ")
			if ran[table] {
				most = fewRun
			}
			ran[table] = true
			commands := tr.pick(random, byFlag, fewRun, most)
			if len(commands) == 0 {
				t.Fatal("nothing runs unasked")
			}
			check(t, tr, commands)
		})
	}
}

func FuzzReaders(f *testing.F) {
	f.Add(uint8(0), "-v", "PATH", "x", uint8(0))
	f.Add(uint8(30), "-v", "a[$(canary)]", "%n", uint8(1))
	all, tr := allReaders(), setTrap(f)
	f.Fuzz(func(t *testing.T, which uint8, one, two, three string, expand uint8) {
		r := all[int(which)%len(all)]
		program, _, _ := strings.Cut(r.name, " ")
		words := []string{r.name}
		for _, w := range []string{one, two, three} {
			if strings.ContainsRune(w, 0) || len(w) > 40 {
				return
			}
			if w != "" {
				words = append(words, quoted(w))
			}
		}
		if n := int(expand) % (len(wild) + 1); n > 0 {
			words = append(words, wild[n-1])
		}
		command := strings.Join(words, " ")
		if program == "seq" || waits(command) || !installed(program) {
			return
		}
		if tr.unasked(command) {
			check(t, tr, []string{command})
		}
	})
}
