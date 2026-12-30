package worktree

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/stubbedev/lys/agents/agentsapi"
)

const (
	// copies begins the names of the worktrees that are copies for the user.
	copies = "copy-"
	// maxBranches is how many branches are told of.
	maxBranches = 100

	heads = "refs/heads/"
	// foreign is what git says outside of a repository.
	foreign = "not a git repository"
	// nowhere is what it says in one without files.
	nowhere = "must be run in a work tree"
)

// ErrChanged is a copy that holds something else than what was looked at.
var ErrChanged = errors.New("the copy changed since")

// limited is ctx for one call, whose errors tell what was done.
func limited(ctx context.Context, err *error, format string, args ...any) (context.Context, func()) {
	ctx, cancel := context.WithTimeoutCause(ctx, patience, fmt.Errorf("it took longer than %v", patience))
	return ctx, func() {
		cancel()
		if *err != nil {
			*err = fmt.Errorf(format+": %w", append(args, *err)...)
		}
	}
}

// Branches are those of the repository that dir is in. Outside of one, and
// before its first commit, there is nothing to copy.
func (g Git) Branches(ctx context.Context, dir string) (b agentsapi.Branches, err error) {
	ctx, done := limited(ctx, &err, "read the branches of %s", dir)
	defer done()
	_, err = g.repository(ctx, dir)
	refused, failed := errors.AsType[failure](err)
	switch {
	case errors.Is(err, errNoCommit), failed && (strings.Contains(refused.said, foreign) || strings.Contains(refused.said, nowhere)):
		return b, nil
	case err != nil:
		return b, err
	}
	b.Copies = true
	b.Current, err = g.line(ctx, dir, "symbolic-ref", "--quiet", "--short", "HEAD")
	if refused, ok := errors.AsType[failure](err); ok && refused.exit == 1 {
		err = nil
	}
	if err != nil {
		return b, err
	}
	out, err := g.line(ctx, dir, "for-each-ref", "--sort=-committerdate", fmt.Sprintf("--count=%d", maxBranches), "--format=%(refname:lstrip=2)", heads)
	b.Names = strings.Fields(out)
	return b, err
}

// runs matches the settings of git that name programs which it runs as it
// copies files, or looks at them.
func runs(key string) bool {
	section, name := key[:strings.IndexByte(key+".", '.')], key[strings.LastIndexByte(key, '.')+1:]
	switch section {
	case "filter":
		return name == "clean" || name == "smudge" || name == "process"
	case "merge":
		return name == "driver"
	case "remote":
		return name == "promisor" || name == "uploadpack" || name == "vcs"
	case "core":
		return name == "sshcommand" || name == "gitproxy"
	}
	return false
}

// Harmless refuses a repository whose own settings name programs that git
// would run, for a project that is not trusted.
func (g Git) Harmless(ctx context.Context, dir string) (err error) {
	ctx, done := limited(ctx, &err, "read the settings of git in %s", dir)
	defer done()
	out, err := g.in(ctx, dir, "config", "--list", "--show-scope", "--name-only", "-z")
	if err != nil {
		return err
	}
	for entry := range slices.Chunk(names(out), 2) {
		if len(entry) == 2 && (entry[0] == "local" || entry[0] == "worktree") && runs(entry[1]) {
			return agentsapi.Errorf(agentsapi.CodeInvalid, "%s has git run a program; trust the project first", entry[1])
		}
	}
	return nil
}

// Copy makes a worktree for the user of the repository that root is in, under
// the next name that is free. It begins with a branch, or for "" with the
// files as they are.
func (g Git) Copy(ctx context.Context, root, from string) (w agentsapi.Worktree, err error) {
	ctx, done := limited(ctx, &err, "make a copy of %s", root)
	defer done()
	r, err := g.repository(ctx, root)
	if err != nil {
		return w, err
	}
	for n := 1; ; n++ {
		name := fmt.Sprint(copies, n)
		taken, err := g.taken(ctx, r, name)
		if err != nil {
			return w, err
		}
		if !taken {
			return g.make(ctx, r, root, name, from)
		}
	}
}

func (g Git) taken(ctx context.Context, r repository, name string) (bool, error) {
	if _, err := os.Lstat(filepath.Join(r.main, folder, name)); !errors.Is(err, fs.ErrNotExist) {
		return true, err
	}
	at, err := g.tip(ctx, r.main, branches+name)
	return at != "", err
}

// tip is the commit a branch is at, "" when there is no such branch.
func (g Git) tip(ctx context.Context, dir, branch string) (string, error) {
	return g.line(ctx, dir, "for-each-ref", "--format=%(objectname)", heads+branch)
}

// changedIn are the paths that differ between two trees.
func (g Git) changedIn(ctx context.Context, dir, from, to string) ([]string, error) {
	out, err := g.in(ctx, dir, "diff-tree", "-r", "-z", "--name-only", "--no-renames", from, to)
	return names(out), err
}

// holding is the tree of the repository at top with the files at paths as they
// are, whether git knows them or not.
func (g Git) holding(ctx context.Context, top string, paths []string) (tree string, err error) {
	err = g.apart(ctx, top, func(g Git) error {
		if _, err := g.fed(ctx, top, strings.Join(paths, "\x00"), "update-index", "--add", "--remove", "-z", "--stdin"); err != nil {
			return err
		}
		tree, err = g.line(ctx, top, "write-tree")
		return err
	})
	return tree, err
}

// Look tells what is only in the copy w of project.
func (g Git) Look(ctx context.Context, project string, w agentsapi.Worktree) (c agentsapi.Copy, err error) {
	ctx, done := limited(ctx, &err, "look at the copy %s", w.Path)
	defer done()
	return g.look(ctx, project, w)
}

func (g Git) look(ctx context.Context, project string, w agentsapi.Worktree) (c agentsapi.Copy, err error) {
	r, err := g.repository(ctx, project)
	if err != nil {
		return c, err
	}
	tip, err := g.tip(ctx, r.main, w.Branch)
	if err != nil {
		return c, err
	}
	at, tree := r.main, ""
	var ends []string
	if tip != "" {
		ends = append(ends, tip)
	}
	if _, err := os.Lstat(w.Path); errors.Is(err, fs.ErrNotExist) {
		c.Gone = true
	} else {
		own, err := g.own(ctx, w)
		if err != nil {
			return c, err
		}
		at, ends = w.Path, append(ends, own.head)
		if tree, err = g.files(ctx, w.Path); err != nil {
			return c, err
		}
		if c.Files, err = g.only(ctx, r.top, w.Start, tree); err != nil {
			return c, err
		}
		ignored, err := g.in(ctx, w.Path, "ls-files", "-z", "--others", "--ignored", "--exclude-standard", "--directory")
		if err != nil {
			return c, err
		}
		c.Ignored = names(ignored)
	}
	if len(ends) > 0 {
		log := slices.Concat([]string{"log", "--format=%h %s"}, ends, []string{"--not", w.Base, "--exclude=" + w.Branch, "--branches", "--tags", "--remotes"})
		out, err := g.line(ctx, at, log...)
		if err != nil {
			return c, err
		}
		if out != "" {
			c.Commits = strings.Split(out, "\n")
		}
	}
	sum := sha256.New()
	for _, part := range [][]string{{tree}, ends, c.Files, c.Commits, c.Ignored} {
		_, _ = fmt.Fprintf(sum, "%d %q\n", len(part), part)
	}
	c.Digest = hex.EncodeToString(sum.Sum(nil))
	return c, nil
}

// own is the repository of a copy, which has to be its own still.
func (g Git) own(ctx context.Context, w agentsapi.Worktree) (repository, error) {
	r, err := g.repository(ctx, w.Path)
	if err == nil && r.top != w.Path {
		err = fmt.Errorf("it belongs to %s now", r.top)
	}
	return r, err
}

// only are the paths that changed between two trees and are not in the
// repository at top as they are in the second.
func (g Git) only(ctx context.Context, top, from, to string) ([]string, error) {
	changed, err := g.changedIn(ctx, top, from, to)
	if err != nil || len(changed) == 0 {
		return nil, err
	}
	there, err := g.holding(ctx, top, changed)
	if err != nil {
		return nil, err
	}
	differs, err := g.changedIn(ctx, top, there, to)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(changed, func(name string) bool {
		_, found := slices.BinarySearch(differs, name)
		return !found
	}), nil
}

// Bring changes the files of project as those of its copy w were since it was
// made or last brought over, and returns the tree that was. It writes no file
// when any was changed in both so that the changes do not go together.
func (g Git) Bring(ctx context.Context, project string, w agentsapi.Worktree) (over agentsapi.BroughtOver, brought string, err error) {
	ctx, done := limited(ctx, &err, "bring the changes in %s over to %s", w.Path, project)
	defer done()
	r, err := g.repository(ctx, project)
	if err != nil {
		return over, "", err
	}
	if _, err := g.own(ctx, w); err != nil {
		return over, "", err
	}
	if brought, err = g.files(ctx, w.Path); err != nil {
		return over, "", err
	}
	base := cmp.Or(w.Brought, w.Start)
	changed, err := g.changedIn(ctx, r.top, base, brought)
	if err != nil {
		return over, "", err
	}
	before, err := g.holding(ctx, r.top, changed)
	if err != nil {
		return over, "", err
	}
	after, clashes, err := g.merged(ctx, r.top, base, before, brought)
	if err != nil || len(clashes) > 0 {
		return agentsapi.BroughtOver{Clashes: clashes}, "", err
	}
	if over.Files, err = g.changedIn(ctx, r.top, before, after); err != nil {
		return over, "", err
	}
	over.Undo = agentsapi.TakeBack{Before: before, After: after, Brought: w.Brought}
	return over, brought, g.turn(ctx, r.top, before, after)
}

// TakeBack undoes a Bring, unless the files changed since.
func (g Git) TakeBack(ctx context.Context, project string, undo agentsapi.TakeBack) (err error) {
	ctx, done := limited(ctx, &err, "take back what was brought over to %s", project)
	defer done()
	r, err := g.repository(ctx, project)
	if err != nil {
		return err
	}
	for _, tree := range []string{undo.Before, undo.After} {
		if _, err := g.line(ctx, r.top, "rev-parse", "--quiet", "--verify", "--end-of-options", tree+"^{tree}"); err != nil {
			return err
		}
	}
	changed, err := g.changedIn(ctx, r.top, undo.Before, undo.After)
	if err != nil {
		return err
	}
	now, err := g.holding(ctx, r.top, changed)
	if err != nil {
		return err
	}
	since, err := g.changedIn(ctx, r.top, undo.After, now)
	if err != nil {
		return err
	}
	since = slices.DeleteFunc(since, func(name string) bool { return !slices.Contains(changed, name) })
	if len(since) > 0 {
		return agentsapi.Errorf(agentsapi.CodeInvalid, "%s changed since", strings.Join(since, ", "))
	}
	return g.turn(ctx, r.top, undo.After, undo.Before)
}

// merged is the tree of what became of base in both ours and theirs, or the
// files in which that does not go together.
func (g Git) merged(ctx context.Context, dir, base, ours, theirs string) (tree string, clashes []string, err error) {
	g.environ = append(slices.Clone(g.environ),
		"GIT_AUTHOR_NAME=lys", "GIT_AUTHOR_EMAIL=lys@localhost", "GIT_COMMITTER_NAME=lys", "GIT_COMMITTER_EMAIL=lys@localhost")
	from, err := g.line(ctx, dir, "commit-tree", "-m", "base", base)
	if err != nil {
		return "", nil, err
	}
	var ends [2]string
	for i, tree := range []string{ours, theirs} {
		if ends[i], err = g.line(ctx, dir, "commit-tree", "-m", "end", "-p", from, tree); err != nil {
			return "", nil, err
		}
	}
	ended, err := g.run(ctx, dir, "", "merge-tree", "--write-tree", "--strategy-option=no-renames", "--name-only", "--no-messages", "-z", ends[0], ends[1])
	switch {
	case err != nil:
		return "", nil, err
	case ended.Exit > 1:
		return "", nil, failure{[]string{"merge-tree"}, ended.Exit, ended.Said}
	}
	out := names(string(ended.Out))
	if len(out) == 0 {
		return "", nil, errors.New("git merge-tree wrote nothing")
	}
	if ended.Exit == 1 {
		return "", out[1:], nil
	}
	return out[0], nil, nil
}

// turn changes the files of the repository at top from one tree to another.
// Git looks at all of them first, and changes none when one is not as it is in
// the tree from, or in the way.
func (g Git) turn(ctx context.Context, top, from, to string) error {
	return g.apart(ctx, top, func(g Git) error {
		for _, args := range [][]string{{"read-tree", from}, {"update-index", "-q", "--refresh"}, {"read-tree", "-m", "-u", from, to}} {
			if _, err := g.in(ctx, top, args...); err != nil {
				return err
			}
		}
		return nil
	})
}

// Drop deletes the copy w of project and its branch, as long as it holds what
// has the digest.
func (g Git) Drop(ctx context.Context, project string, w agentsapi.Worktree, digest string) (err error) {
	ctx, done := limited(ctx, &err, "delete the copy %s", w.Path)
	defer done()
	now, err := g.look(ctx, project, w)
	if err != nil {
		return err
	}
	if now.Digest != digest {
		return ErrChanged
	}
	r, err := g.repository(ctx, project)
	if err != nil {
		return err
	}
	remove := []string{"worktree", "remove", "--force", w.Path}
	if now.Gone {
		remove = []string{"worktree", "prune"}
	}
	if _, err := g.in(ctx, r.main, remove...); err != nil {
		return err
	}
	tip, err := g.tip(ctx, r.main, w.Branch)
	if err != nil || tip == "" {
		return err
	}
	_, err = g.in(ctx, r.main, "update-ref", "-d", heads+w.Branch, tip)
	return err
}
