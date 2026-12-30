// Package worktree gives a subagent, or a session of the user, a worktree of
// its own of a git repository, with what is not committed in the one it is made
// from. It takes away only a worktree that nothing was done in, or that holds
// just what the user said may go.
package worktree

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/process"
	"github.com/stubbedev/lys/lib/atomicfile"
	"github.com/stubbedev/lys/lib/gitignore"
	"github.com/stubbedev/lys/lib/posixlocale"
)

const (
	// folder is where the worktrees of a repository are, and branches what the
	// names of their branches begin with.
	folder   = ".worktrees"
	branches = "agent/"

	// patience is how long making a worktree or looking at one may take.
	patience = 60 * time.Second
	// maxOutput is how much git may write at once.
	maxOutput = 64 << 20
	// maxCarried and maxLoose bound the files git does not know that are
	// taken along.
	maxCarried = 256 << 20
	maxLoose   = 20_000
	// maxTold is how many commits and files are told of.
	maxTold = 50
)

// Git runs git with an environment, and keeps its indexes in a directory.
type Git struct {
	environ []string
	scratch string
}

// New is git in the environment of a session; scratch is a directory of the
// session.
func New(environ []string, scratch string) Git {
	env := slices.DeleteFunc(slices.Clone(environ), func(v string) bool { return strings.HasPrefix(v, "GIT_") })
	return Git{environ: append(env, "GIT_TERMINAL_PROMPT=0", posixlocale.AllEnv+"=C"), scratch: scratch}
}

// failure is git that ended with another status than 0.
type failure struct {
	args []string
	exit int
	said string
}

func (f failure) Error() string {
	return fmt.Sprintf("git %s ended with status %d: %s", f.args[0], f.exit, f.said)
}

// in runs git in dir and returns what it wrote. No hook runs, and no program
// that watches the files.
func (g Git) in(ctx context.Context, dir string, args ...string) (string, error) {
	return g.fed(ctx, dir, "", args...)
}

// fed is in with an input.
func (g Git) fed(ctx context.Context, dir, input string, args ...string) (string, error) {
	ended, err := g.run(ctx, dir, input, args...)
	if err == nil && ended.Exit != 0 {
		err = failure{args, ended.Exit, ended.Said}
	}
	if err != nil {
		return "", err
	}
	return string(ended.Out), nil
}

func (g Git) run(ctx context.Context, dir, input string, args ...string) (process.Ended, error) {
	program, err := process.Find("git", dir, g.environ)
	if err != nil {
		return process.Ended{}, err
	}
	all := append([]string{"-c", "core.hooksPath=" + os.DevNull, "-c", "core.fsmonitor=false"}, args...)
	ended, err := process.Run(ctx, process.Command{Path: program, Args: all, Dir: dir, Env: g.environ}, []byte(input), maxOutput)
	if err != nil {
		return ended, fmt.Errorf("git %s: %w", args[0], err)
	}
	return ended, nil
}

// line is what git writes as one line.
func (g Git) line(ctx context.Context, dir string, args ...string) (string, error) {
	out, err := g.in(ctx, dir, args...)
	return strings.TrimSuffix(out, "\n"), err
}

func names(out string) []string {
	return strings.FieldsFunc(out, func(r rune) bool { return r == 0 })
}

// errNoCommit is a repository that a worktree cannot be made of.
var errNoCommit = errors.New("the repository has no commit yet")

// repository is where a worktree is made from.
type repository struct {
	// top is the top of the worktree that is there, and main that of the
	// repository, whose folder holds the others.
	top, main string
	head      string
}

func (g Git) repository(ctx context.Context, dir string) (repository, error) {
	top, err := g.line(ctx, dir, "rev-parse", "--path-format=absolute", "--show-toplevel")
	if err != nil {
		return repository{}, err
	}
	r := repository{top: top, main: top}
	common, err := g.line(ctx, dir, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return r, err
	}
	if filepath.Base(common) == gitignore.Dir {
		r.main = filepath.Dir(common)
	}
	if r.head, err = g.line(ctx, dir, "rev-parse", "--quiet", "--verify", "HEAD^{commit}"); err != nil {
		return r, errNoCommit
	}
	return r, nil
}

// Make makes the worktree called name of the repository that root is in, on a
// branch of its own, and returns it with where root is in it. Either there is
// a whole one or none.
func (g Git) Make(ctx context.Context, root, name string) (w agentsapi.Worktree, err error) {
	ctx, done := limited(ctx, &err, "make a worktree of %s", root)
	defer done()
	r, err := g.repository(ctx, root)
	if err != nil {
		return w, err
	}
	return g.make(ctx, r, root, name, "")
}

// begins is the commit and the files that a worktree begins with: those of a
// branch, or for "" those there are.
func (g Git) begins(ctx context.Context, r repository, from string) (base, start string, err error) {
	if from == "" {
		if err := g.loose(ctx, r.top); err != nil {
			return "", "", err
		}
		start, err = g.files(ctx, r.top)
		return r.head, start, err
	}
	if base, err = g.tip(ctx, r.main, from); err == nil && base == "" {
		err = fmt.Errorf("there is no branch %s", from)
	}
	if err != nil {
		return "", "", err
	}
	start, err = g.line(ctx, r.main, "rev-parse", base+"^{tree}")
	return base, start, err
}

func (g Git) make(ctx context.Context, r repository, root, name, from string) (w agentsapi.Worktree, err error) {
	below, err := filepath.Rel(r.top, root)
	if err != nil {
		return w, err
	}
	base, start, err := g.begins(ctx, r, from)
	if err != nil {
		return w, err
	}
	if err := g.room(ctx, r.main); err != nil {
		return w, err
	}
	w = agentsapi.Worktree{Path: filepath.Join(r.main, folder, name), Branch: branches + name, Base: base, Start: start}
	w.Root = filepath.Join(w.Path, below)
	if _, err := os.Lstat(w.Path); !errors.Is(err, fs.ErrNotExist) {
		return w, fmt.Errorf("%s is there already", w.Path)
	}
	if _, err := g.in(ctx, r.main, "worktree", "add", "--quiet", "--no-track", "-b", w.Branch, w.Path, w.Base); err != nil {
		return w, err
	}
	if err := g.fill(ctx, w); err != nil {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), patience)
		defer cancel()
		_, removing := g.in(ctx, r.main, "worktree", "remove", "--force", w.Path)
		return w, errors.Join(err, removing, g.forget(ctx, r.main, w))
	}
	return w, nil
}

// fill gives a new worktree what is not committed.
func (g Git) fill(ctx context.Context, w agentsapi.Worktree) error {
	if _, err := g.in(ctx, w.Path, "read-tree", "-m", "-u", w.Base, w.Start); err != nil {
		return err
	}
	if _, err := g.in(ctx, w.Path, "reset", "--quiet", "--mixed", w.Base); err != nil {
		return err
	}
	info, err := os.Stat(w.Root)
	if err == nil && !info.IsDir() {
		err = unix.ENOTDIR
	}
	if err != nil {
		return fmt.Errorf("the directory of the session is not in the repository: %w", err)
	}
	return nil
}

// forget deletes the branch of w while nothing was committed to it.
func (g Git) forget(ctx context.Context, main string, w agentsapi.Worktree) error {
	_, err := g.in(ctx, main, "update-ref", "-d", heads+w.Branch, w.Base)
	return err
}

// loose reports files that git does not know and that are too many or too
// large to take along.
func (g Git) loose(ctx context.Context, top string) error {
	out, err := g.in(ctx, top, "ls-files", "-z", "--others", "--exclude-standard", "--", ".", outside)
	if err != nil {
		return err
	}
	held, size := names(out), int64(0)
	if len(held) > maxLoose {
		return fmt.Errorf("there are %d files that git does not know, more than %d", len(held), maxLoose)
	}
	for _, name := range held {
		if strings.HasSuffix(name, "/") {
			return nested(name)
		}
		info, err := os.Lstat(filepath.Join(top, name))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if size += info.Size(); size > maxCarried {
			return fmt.Errorf("the files that git does not know hold more than %d bytes", maxCarried)
		}
	}
	return nil
}

func nested(name string) error {
	return fmt.Errorf("%s is a repository in this one, which a worktree would not have", strings.TrimSuffix(name, "/"))
}

// outside leaves the other worktrees out.
const outside = ":(exclude,top)" + folder

// linkMode is how git tells a commit of another repository from a file.
const linkMode = "160000 "

// files is the tree of the files in the worktree at top as they are, but
// those that git ignores. It changes no index.
func (g Git) files(ctx context.Context, top string) (string, error) {
	var tree string
	err := g.apart(ctx, top, func(g Git) error {
		if _, err := g.in(ctx, top, "add", "--all", "--", ".", outside); err != nil {
			return err
		}
		staged, err := g.in(ctx, top, "ls-files", "-z", "--stage")
		if err != nil {
			return err
		}
		for entry := range strings.SplitSeq(staged, "\x00") {
			if _, name, ok := strings.Cut(entry, "\t"); ok && strings.HasPrefix(entry, linkMode) {
				return nested(name)
			}
		}
		tree, err = g.line(ctx, top, "write-tree")
		return err
	})
	return tree, err
}

// apart has do work with a copy of the index of the worktree at top.
func (g Git) apart(ctx context.Context, top string, do func(Git) error) error {
	if err := os.MkdirAll(g.scratch, 0o700); err != nil {
		return err
	}
	dir, err := os.MkdirTemp(g.scratch, "index-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	index := filepath.Join(dir, "index")
	own, err := g.line(ctx, top, "rev-parse", "--path-format=absolute", "--git-path", "index")
	if err != nil {
		return err
	}
	if err := copyIndex(own, index); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	g.environ = append(slices.Clone(g.environ), "GIT_INDEX_FILE="+index)
	return do(g)
}

// copyIndex copies an index with its time: git compares the content of the
// files that are not older than the index, as their size and times do not
// tell of a change made while it was written.
func copyIndex(from, to string) error {
	src, err := os.Open(from)
	if err != nil {
		return err
	}
	defer func() { _ = src.Close() }()
	info, err := src.Stat()
	if err != nil {
		return err
	}
	held, err := io.ReadAll(src)
	if err != nil {
		return err
	}
	if err := os.WriteFile(to, held, 0o600); err != nil {
		return err
	}
	return os.Chtimes(to, info.ModTime(), info.ModTime())
}

// room makes the folder for the worktrees, which git is to ignore.
func (g Git) room(ctx context.Context, main string) error {
	dir := filepath.Join(main, folder)
	if err := os.Mkdir(dir, 0o750); err != nil && !errors.Is(err, fs.ErrExist) {
		return err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("%s is no directory", dir)
	}
	_, err = g.in(ctx, main, "check-ignore", "--quiet", "--", filepath.Join(folder, "x"))
	if refused, ok := errors.AsType[failure](err); !ok || refused.exit != 1 {
		return err
	}
	err = atomicfile.CreateFile(filepath.Join(dir, gitignore.File), []byte("*\n"), 0o644)
	if errors.Is(err, fs.ErrExist) {
		return nil
	}
	return err
}

// Left is what an agent left in its worktree.
type Left struct {
	// Removed is a worktree that nothing was done in and that is gone.
	Removed bool
	// Commits are the latest of its commits, and Files the files that are
	// not as they were given to it, each with a letter for how it changed.
	Commits, Files []string
	// More is that there are more of either.
	More bool
	// Ignored are files that git ignores.
	Ignored bool
}

// Finish looks at what was done in a worktree, and takes away one that holds
// nothing but what it was made with.
func (g Git) Finish(ctx context.Context, w agentsapi.Worktree) (left Left, err error) {
	ctx, done := limited(ctx, &err, "look at the worktree %s, which is kept", w.Path)
	defer done()
	r, err := g.own(ctx, w)
	if err != nil {
		return left, err
	}
	now, err := g.files(ctx, w.Path)
	if err != nil {
		return left, err
	}
	ignored, err := g.in(ctx, w.Path, "ls-files", "-z", "--others", "--ignored", "--exclude-standard", "--directory")
	if err != nil {
		return left, err
	}
	left.Ignored = ignored != ""
	branch, err := g.tip(ctx, w.Path, w.Branch)
	if err != nil {
		return left, err
	}
	if r.head == w.Base && branch == w.Base && now == w.Start && !left.Ignored {
		err := g.remove(ctx, r.main, w)
		left.Removed = err == nil
		return left, err
	}
	log := []string{"log", "--format=%h %s", fmt.Sprintf("--max-count=%d", maxTold+1), "HEAD", "^" + w.Base}
	if branch != "" {
		log = append(log, branch)
	}
	commits, err := g.line(ctx, w.Path, log...)
	if err != nil {
		return left, err
	}
	changed, err := g.line(ctx, w.Path, "diff-tree", "-r", "--name-status", "--no-renames", w.Start, now)
	if err != nil {
		return left, err
	}
	var moreCommits, moreFiles bool
	left.Commits, moreCommits = first(commits)
	left.Files, moreFiles = first(strings.ReplaceAll(changed, "\t", " "))
	left.More = moreCommits || moreFiles
	return left, nil
}

func first(text string) ([]string, bool) {
	if text == "" {
		return nil, false
	}
	lines := strings.Split(text, "\n")
	return lines[:min(len(lines), maxTold)], len(lines) > maxTold
}

// remove takes a worktree away that holds what it was made with. Git does
// each step only while that is so: what is written meanwhile stays, with the
// worktree.
func (g Git) remove(ctx context.Context, main string, w agentsapi.Worktree) error {
	for _, args := range [][]string{
		{"read-tree", w.Start}, {"update-index", "--refresh"}, {"read-tree", "-m", "-u", w.Start, w.Base},
	} {
		if _, err := g.in(ctx, w.Path, args...); err != nil {
			return err
		}
	}
	if _, err := g.in(ctx, main, "worktree", "remove", w.Path); err != nil {
		return err
	}
	return g.forget(ctx, main, w)
}
