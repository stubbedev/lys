package shell

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/stubbedev/lys/agents/tool"
	"github.com/stubbedev/lys/agents/tool/files"
	"github.com/stubbedev/lys/ctl/op"
)

const (
	// ruleShell is a command that is not told from its text. A program has
	// the rule ruleProgram with its name.
	ruleShell   = "shell"
	ruleProgram = ruleShell + "_"

	nowhere = "/dev/null"
)

// reader is a program that only reads, unless it is given a flag of bans: a
// letter for a short one, else the name of a long one.
type reader struct {
	bans []string
	// here reads the directory it runs in when it is given no file.
	here bool
	// operands is how many arguments that are no flags it may have, 0 for any.
	operands int
	// words are arguments that are no files.
	words bool
}

var readers = func() map[string]reader {
	all := map[string]reader{
		"date": {bans: []string{"s", "set"}, words: true},
		"diff": {bans: []string{"output"}},
		"du":   {here: true},
		"file": {bans: []string{"C", "compile"}},
		"find": {bans: []string{"exec", "execdir", "ok", "okdir", "delete", "fprint", "fprint0", "fprintf", "fls"}, here: true},
		"fd":   {bans: []string{"x", "X", "exec", "exec-batch"}, here: true},
		"rg":   {bans: []string{"pre", "hostname-bin"}, here: true},
		"sort": {bans: []string{"o", "output", "compress-program", "T", "temporary-directory"}},
		"tree": {bans: []string{"o", "output"}, here: true},
		"uniq": {operands: 1},
	}
	for name := range strings.FieldsSeq("grep egrep fgrep ls") {
		all[name] = reader{here: true}
	}
	for name := range strings.FieldsSeq("cat head tail wc stat realpath readlink cut tac rev fold paste comm join nl column cmp od hexdump strings md5sum sha1sum sha256sum sha512sum cksum df test pwd") {
		all[name] = reader{}
	}
	for name := range strings.FieldsSeq("echo printf basename dirname true false uname whoami id which seq sleep tr type") {
		all[name] = reader{words: true}
	}
	return all
}()

const git = "git"

// gitReaders are the commands of git that change nothing, as long as the
// repository is trusted: its configuration names programs that they run.
var gitReaders = strings.Fields("status diff log show blame rev-parse ls-files ls-tree describe merge-base cat-file shortlog rev-list name-rev grep")

var gitBans = []string{"output", "ext-diff", "textconv", "O", "open-files-in-pager"}

// opaque are the words that run what follows them, or change what the rest
// of a command means.
var opaque = strings.Fields("env sudo doas su xargs sh bash dash zsh fish ksh busybox eval source . exec command builtin nohup setsid time timeout nice ionice stdbuf watch ssh parallel script strace unshare chroot nsenter systemd-run flatpak-spawn " +
	"export unset set alias unalias trap shopt declare typeset local readonly read pushd popd hash enable " +
	"if then else elif fi for while until do done case esac function select in [[ coproc")

// place is where a command runs.
type place struct {
	root, dir string
	path      string
	trusted   bool
}

// unclear asks about a command each time, as nothing can be allowed for good
// that is not known.
func unclear() []tool.Claim {
	return []tool.Claim{{Rule: ruleShell, Effect: op.Destructive, EachTime: true}}
}

// judge is what a command does as far as its text tells.
func judge(command string, at place) []tool.Claim {
	programs, err := parse(command)
	if err != nil || len(programs) == 0 {
		return unclear()
	}
	var claims []tool.Claim
	for i, p := range programs {
		if len(p.words) > 0 && p.words[0].text == "cd" {
			dir, ok := changed(programs, i, at.dir)
			if !ok {
				return unclear()
			}
			at.dir = dir
		} else if len(p.words) > 0 {
			claim, ok := at.program(p.words)
			if !ok {
				return unclear()
			}
			claims = append(claims, claim)
		}
		redirections, ok := at.redirections(p)
		if !ok {
			return unclear()
		}
		claims = append(claims, redirections...)
	}
	return claims
}

// changed is the directory after the cd that is the program i, where the
// rest runs in it or not at all.
func changed(programs []simple, i int, from string) (string, bool) {
	words := programs[i].words
	if len(words) != 2 || words[1].glob >= 0 || strings.HasPrefix(words[1].text, "-") || i > 0 {
		return "", false
	}
	for n, p := range programs[1:] {
		if p.after != andThen && (p.after != pipe || n == 0) {
			return "", false
		}
	}
	dir, ok := resolve(from, words[1].text)
	return dir, ok
}

// resolve is the file a program opens by name. One that goes up again after
// it went down is not told: a link on its way leads elsewhere.
func resolve(dir, name string) (string, bool) {
	if wanders(name) {
		return "", false
	}
	path, err := files.Resolve(dir, name)
	return path, err == nil
}

func wanders(name string) bool {
	down := false
	for part := range strings.SplitSeq(name, "/") {
		switch part {
		case "", ".":
		case "..":
			if down {
				return true
			}
		default:
			down = true
		}
	}
	return false
}

func (at place) redirections(p simple) ([]tool.Claim, bool) {
	var claims []tool.Claim
	for _, w := range p.reads {
		path, ok := resolve(at.dir, w.text)
		if !ok {
			return nil, false
		}
		claims = append(claims, files.ReadClaim(path))
	}
	for _, w := range p.writes {
		if w.text == nowhere {
			continue
		}
		path, ok := resolve(at.dir, w.text)
		if !ok {
			return nil, false
		}
		claims = append(claims, files.WriteClaim(at.root, path))
	}
	return claims, true
}

func (at place) program(words []word) (tool.Claim, bool) {
	name := words[0].text
	if words[0].glob >= 0 || strings.ContainsAny(name, "= \t\n") || slices.Contains(opaque, filepath.Base(name)) {
		return tool.Claim{}, false
	}
	args := words[1:]
	if slices.ContainsFunc(args, func(a word) bool { return wanders(a.text) }) {
		return tool.Claim{}, false
	}
	claim := tool.Claim{Rule: ruleProgram + name, Effect: op.Destructive}
	if strings.Contains(name, "/") {
		path, ok := resolve(at.dir, name)
		if !ok {
			return tool.Claim{}, false
		}
		claim.Rule = ruleProgram + path
	} else if reads, ok := at.reads(name, args); ok && at.system(name) {
		claim.Effect, claim.Files.Reads = files.ReadEffect(reads...), reads
		return claim, true
	}
	for _, path := range at.existing(args) {
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
			claim.Files.Reads = append(claim.Files.Reads, path)
		}
	}
	return claim, true
}

// system reports a program that is not one the project brings: only a
// trusted one may stand in for a program of the system.
func (at place) system(name string) bool {
	if at.trusted {
		return true
	}
	for _, dir := range filepath.SplitList(at.path) {
		if !filepath.IsAbs(dir) {
			return false
		}
		path := filepath.Join(dir, name)
		if _, err := exec.LookPath(path); err != nil {
			continue
		}
		real, err := filepath.EvalSymlinks(path)
		return err == nil && !files.Within(at.root, path) && !files.Within(at.root, real)
	}
	return true
}

// reads is the files that a program which only reads would read, false for
// one that may do more.
func (at place) reads(name string, args []word) ([]string, bool) {
	r, ok := readers[name]
	if name == git {
		if len(args) == 0 || !at.trusted || !slices.Contains(gitReaders, args[0].text) {
			return nil, false
		}
		r, ok, args = reader{bans: gitBans, here: true}, true, args[1:]
	}
	if !ok {
		return nil, false
	}
	operands, ended := 0, false
	for _, a := range args {
		if a.glob >= 0 && len(r.bans) > 0 && (a.glob == 0 || strings.HasPrefix(a.text, "-")) || banned(a.text, r.bans) {
			return nil, false
		}
		if ended && strings.HasPrefix(a.text, "-") {
			return nil, false
		}
		ended = ended || a.text == "--"
		if !strings.HasPrefix(a.text, "-") {
			operands++
		}
	}
	if r.operands > 0 && operands > r.operands {
		return nil, false
	}
	if r.words {
		return nil, true
	}
	var paths []string
	for _, a := range args {
		text := a.text
		if a.glob >= 0 {
			text = text[:strings.LastIndexByte(text[:a.glob], '/')+1]
			if text == "" {
				text = "."
			}
		}
		if text == "" || strings.HasPrefix(text, "-") {
			continue
		}
		path, ok := resolve(at.dir, text)
		if !ok {
			return nil, false
		}
		paths = append(paths, path)
	}
	existing := at.existing(args)
	if r.here && (name == git || len(existing) == 0) {
		paths = append(paths, at.dir)
	}
	paths = append(paths, existing...)
	slices.Sort(paths)
	return slices.Compact(paths), true
}

// banned reports a flag of bans, also one that is shortened, that has a value
// with it, or that is a letter among others.
func banned(arg string, bans []string) bool {
	name, _, _ := strings.Cut(strings.TrimLeft(arg, "-"), "=")
	if !strings.HasPrefix(arg, "-") || name == "" {
		return false
	}
	return slices.ContainsFunc(bans, func(ban string) bool {
		if len(ban) == 1 {
			return !strings.HasPrefix(arg, "--") && strings.Contains(arg, ban)
		}
		return name == ban || strings.HasPrefix(arg, "--") && strings.HasPrefix(ban, name)
	})
}

// existing is the files there are that args name, also as the value of a
// flag it is written together with.
func (at place) existing(args []word) []string {
	var out []string
	add := func(name string) {
		if name == "" {
			return
		}
		if !filepath.IsAbs(name) {
			name = filepath.Join(at.dir, name)
		}
		if _, err := os.Lstat(name); err != nil {
			return
		}
		if path, err := files.Resolve(at.dir, name); err == nil {
			out = append(out, path)
		}
	}
	for _, a := range args {
		switch {
		case a.glob >= 0:
		case !strings.HasPrefix(a.text, "-"):
			add(a.text)
			if _, value, ok := strings.Cut(a.text, "="); ok {
				add(value)
			}
		case strings.Contains(a.text, "="):
			_, value, _ := strings.Cut(a.text, "=")
			add(value)
		default:
			for i := 2; i < len(a.text); i++ {
				add(a.text[i:])
			}
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}
