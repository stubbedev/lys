package shell

import (
	"cmp"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/stubbedev/lys/agents/internal/locale"
	"github.com/stubbedev/lys/agents/tool"
	"github.com/stubbedev/lys/agents/tool/files"
	"github.com/stubbedev/lys/agents/toolname"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/desktop/i18n"
)

const (
	// ruleShell is a command that is not told from its text. The rules of
	// programs begin with it.
	ruleShell = toolname.Shell

	nowhere = "/dev/null"
)

// opaque are the words that run what follows them, or change what the rest
// of a command means.
var opaque = strings.Fields("env sudo doas su xargs sh bash dash zsh fish ksh busybox eval source . exec command builtin nohup setsid time timeout nice ionice stdbuf watch ssh parallel script strace unshare chroot nsenter systemd-run flatpak-spawn " +
	"export unset set alias unalias trap shopt declare typeset local readonly read pushd popd hash enable " +
	"if then else elif fi for while until do done case esac function select in [[ coproc")

// place is where a command runs.
type place struct {
	files.Bounds
	dir     string
	path    string
	trusted bool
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
	from := at.dir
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
			if claim.Rule == "" {
				claim.Rule = exactly(p.words[0].text, command, from)
				claim.Allows = locale.Text("agents-always-exactly", i18n.Str("command", command), i18n.Str("dir", from))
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
// rest runs in it or not at all, or in the same one either way.
func changed(programs []simple, i int, from string) (string, bool) {
	words := programs[i].words
	if len(words) != 2 || words[1].glob >= 0 || strings.HasPrefix(words[1].text, "-") || i > 0 {
		return "", false
	}
	dir, ok := resolve(from, words[1].text)
	if !ok || dir == from {
		return dir, ok
	}
	for n, p := range programs[1:] {
		if p.after != andThen && (p.after != pipe || n == 0) {
			return "", false
		}
	}
	return dir, true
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
		claims = append(claims, at.ReadClaim(path))
	}
	for _, w := range p.writes {
		if w.text == nowhere {
			continue
		}
		path, ok := resolve(at.dir, w.text)
		if !ok {
			return nil, false
		}
		claims = append(claims, at.WriteClaim(path))
	}
	return claims, true
}

// program is the claim of one program, without a rule for one that is allowed
// only as part of this very command.
func (at place) program(words []word) (tool.Claim, bool) {
	name := words[0].text
	if name == "" || words[0].glob >= 0 || strings.ContainsAny(name, "= \t\n") || slices.Contains(opaque, filepath.Base(name)) {
		return tool.Claim{}, false
	}
	args := words[1:]
	if slices.ContainsFunc(args, func(a word) bool { return wanders(a.text) }) {
		return tool.Claim{}, false
	}
	claim := tool.Claim{Effect: op.Destructive}
	if !strings.Contains(name, "/") && at.system(name) {
		if rule, reads, ok := at.reads(name, args); ok {
			return at.ReadClaimBy(rule, reads...), true
		}
		if w, ok := writers[name]; ok {
			return at.writes(w, name, args), true
		}
		if names, ok := offered(words); ok && files.Within(at.Root, at.dir) && !files.InGit(at.dir) {
			claim.Rule = ruleOf(names...)
			claim.Allows = locale.Text("agents-always-command", i18n.Str("command", strings.Join(names, " ")))
			claim.EachTime = at.ReadEffect(at.existing(args)...) != op.Read
		}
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
		return err == nil && !files.Within(at.Root, path) && !files.Within(at.Root, real)
	}
	return true
}

// reads is the files that a program which only reads would read, with its
// rule, false for one that may do more.
func (at place) reads(name string, args []word) (string, []string, bool) {
	r, ok := readers[name]
	rule := ruleOf(name)
	if name == git {
		if args = withoutLeads(name, args); len(args) == 0 || !at.trusted || !files.Within(at.Root, at.dir) {
			return "", nil, false
		}
		r, ok = gitReaders[args[0].text]
		rule, args = ruleOf(name, args[0].text), args[1:]
	}
	if !ok {
		return "", nil, false
	}
	given, ok := r.read(args)
	if !ok || r.also != nil && !r.also(given) {
		return "", nil, false
	}
	names := given.reads
	if !r.words {
		for _, w := range given.operands {
			name := w.text
			if w.glob >= 0 {
				name = cmp.Or(name[:strings.LastIndexByte(name[:w.glob], '/')+1], ".")
			}
			if name != "" && name != "-" {
				names = append(names, name)
			}
		}
	}
	var paths []string
	for _, name := range names {
		path, ok := resolve(at.dir, name)
		if !ok {
			return "", nil, false
		}
		paths = append(paths, path)
	}
	if !r.words {
		existing := at.existing(args)
		if r.here && (name == git || len(existing) == 0) {
			paths = append(paths, at.dir)
		}
		paths = append(paths, existing...)
	}
	slices.Sort(paths)
	return rule, slices.Compact(paths), true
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
