package worktree

import (
	"context"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/lib/gitignore"
)

type repo struct {
	*testing.T
	top     string
	environ []string
	Git
}

func open(t *testing.T) *repo {
	t.Helper()
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	r := &repo{T: t, top: filepath.Join(base, "repo"), environ: []string{
		"PATH=" + os.Getenv("PATH"), "HOME=" + base, "GIT_CONFIG_NOSYSTEM=1", "GIT_AUTHOR_NAME=a", "GIT_AUTHOR_EMAIL=a@example.org", "GIT_COMMITTER_NAME=a", "GIT_COMMITTER_EMAIL=a@example.org",
	}}
	r.Git = New(append(r.environ, "GIT_DIR=/gone"), filepath.Join(base, "scratch"))
	r.write(r.top, map[string]string{".gitignore": "*.o\n", "a": "1", "b": "1", "sub/c": "1"})
	r.git(r.top, "init", "--quiet", "--initial-branch=main")
	r.git(r.top, "add", ".")
	r.git(r.top, "commit", "--quiet", "--message=first")
	return r
}

func (r *repo) git(dir string, args ...string) string {
	r.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir, cmd.Env = dir, r.environ
	out, err := cmd.CombinedOutput()
	if err != nil {
		r.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func (r *repo) write(dir string, files map[string]string) {
	r.Helper()
	for name, text := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			r.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			r.Fatal(err)
		}
	}
}

func (r *repo) remove(path string) {
	r.Helper()
	if err := os.Remove(path); err != nil {
		r.Fatal(err)
	}
}

// holds are the files below dir, but those of git and of other worktrees.
func (r *repo) holds(dir string) map[string]string {
	r.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Name() == gitignore.Dir || d.Name() == folder {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		data, err := os.ReadFile(path)
		out[strings.TrimPrefix(path, dir+"/")] = string(data)
		return err
	})
	if err != nil {
		r.Fatal(err)
	}
	return out
}

func (r *repo) make(root, name string) agentsapi.Worktree {
	r.Helper()
	w, err := r.Make(r.Context(), root, name)
	if err != nil {
		r.Fatal(err)
	}
	return w
}

func (r *repo) finish(w agentsapi.Worktree) Left {
	r.Helper()
	left, err := r.Finish(r.Context(), w)
	if err != nil {
		r.Fatal(err)
	}
	return left
}

// uncommitted changes the repository without committing.
func (r *repo) uncommitted() map[string]string {
	r.Helper()
	r.write(r.top, map[string]string{"a": "2", "staged": "1", "new/d": "1", "out.o": "1"})
	r.git(r.top, "add", "staged")
	r.remove(filepath.Join(r.top, "b"))
	return map[string]string{".gitignore": "*.o\n", "a": "2", "staged": "1", "new/d": "1", "sub/c": "1"}
}

func TestAWorktreeHasWhatIsNotCommitted(t *testing.T) {
	r := open(t)
	want := r.uncommitted()
	before := r.git(r.top, "status", "--short")
	w := r.make(filepath.Join(r.top, "sub"), "x")
	if got := r.holds(w.Path); !maps.Equal(got, want) {
		t.Errorf("it holds %v, want %v", got, want)
	}
	if w.Path != filepath.Join(r.top, folder, "x") || w.Root != filepath.Join(w.Path, "sub") || r.git(w.Path, "branch", "--show-current") != w.Branch || r.git(w.Path, "rev-parse", "HEAD") != w.Base {
		t.Errorf("it is %+v", w)
	}
	if after := r.git(r.top, "status", "--short"); after != before {
		t.Errorf("the repository changed from\n%s\nto\n%s", before, after)
	}
	if left := r.finish(w); !left.Removed {
		t.Errorf("nothing was done in it, and it leaves %+v", left)
	}
	if got := r.git(r.top, "branch", "--list", branches+"*"); got != "" {
		t.Errorf("there stays the branch %s", got)
	}
	if got := r.git(r.top, "worktree", "list", "--porcelain"); strings.Count(got, "worktree ") != 1 {
		t.Errorf("there stays %s", got)
	}
	if _, err := os.Stat(w.Path); !os.IsNotExist(err) {
		t.Errorf("there stays its directory: %v", err)
	}
	if after := r.git(r.top, "status", "--short"); after != before {
		t.Errorf("the repository is\n%s\nwant\n%s", after, before)
	}
}

func TestAWorktreeThatHoldsAnythingStays(t *testing.T) {
	for name, tc := range map[string]struct {
		do   func(r *repo, w agentsapi.Worktree)
		want Left
	}{
		"a change":        {func(r *repo, w agentsapi.Worktree) { r.write(w.Path, map[string]string{"a": "3"}) }, Left{Files: []string{"M a"}}},
		"a new file":      {func(r *repo, w agentsapi.Worktree) { r.write(w.Path, map[string]string{"e": "3"}) }, Left{Files: []string{"A e"}}},
		"a deletion":      {func(r *repo, w agentsapi.Worktree) { r.remove(filepath.Join(w.Path, "staged")) }, Left{Files: []string{"D staged"}}},
		"an ignored file": {func(r *repo, w agentsapi.Worktree) { r.write(w.Path, map[string]string{"e.o": "3"}) }, Left{Ignored: true}},
		"a commit": {func(r *repo, w agentsapi.Worktree) {
			r.git(w.Path, "commit", "--quiet", "--allow-empty", "--message=mine")
		}, Left{Commits: []string{"mine"}}},
		"a commit elsewhere": {func(r *repo, w agentsapi.Worktree) {
			r.git(w.Path, "checkout", "--quiet", "-b", "other")
			r.git(w.Path, "commit", "--quiet", "--allow-empty", "--message=mine")
		}, Left{Commits: []string{"mine"}}},
		"a commit left behind": {func(r *repo, w agentsapi.Worktree) {
			r.git(w.Path, "commit", "--quiet", "--allow-empty", "--message=mine")
			r.git(w.Path, "checkout", "--quiet", "--detach", w.Base)
		}, Left{Commits: []string{"mine"}}},
	} {
		t.Run(name, func(t *testing.T) {
			r := open(t)
			r.uncommitted()
			w := r.make(r.top, "x")
			tc.do(r, w)
			got := r.finish(w)
			for i, c := range got.Commits {
				_, got.Commits[i], _ = strings.Cut(c, " ")
			}
			if got.Removed || got.Ignored != tc.want.Ignored || !slices.Equal(got.Commits, tc.want.Commits) || !slices.Equal(got.Files, tc.want.Files) {
				t.Errorf("it leaves %+v, want %+v", got, tc.want)
			}
			if _, err := os.Stat(w.Path); err != nil {
				t.Error(err)
			}
			if r.git(r.top, "branch", "--list", w.Branch) == "" {
				t.Error("its branch is gone")
			}
		})
	}
}

func TestWhatIsWrittenWhileAWorktreeIsRemovedStays(t *testing.T) {
	for name, text := range map[string]string{"a": "late", "late": "1"} {
		r := open(t)
		r.uncommitted()
		w := r.make(r.top, "x")
		r.write(w.Path, map[string]string{name: text})
		if err := r.takeAway(w); err == nil {
			t.Errorf("a worktree with a late %s is removed", name)
		}
		if got := r.holds(w.Path)[name]; got != text {
			t.Errorf("%s holds %q", name, got)
		}
		if r.git(r.top, "branch", "--list", w.Branch) == "" {
			t.Error("its branch is gone")
		}
	}
}

func (r *repo) takeAway(w agentsapi.Worktree) error { return r.Git.remove(r.Context(), r.top, w) }

func TestNoWorktreeIsMadeOf(t *testing.T) {
	for name, tc := range map[string]struct {
		do   func(r *repo)
		want string
	}{
		"no repository": {func(r *repo) {
			if err := os.RemoveAll(filepath.Join(r.top, gitignore.Dir)); err != nil {
				r.Fatal(err)
			}
		}, "not a git repository"},
		"no commit": {func(r *repo) { r.git(r.top, "checkout", "--quiet", "--orphan", "empty") }, "no commit"},
		"another repository in it": {func(r *repo) {
			r.write(r.top, map[string]string{"in/a": "1"})
			r.git(filepath.Join(r.top, "in"), "init", "--quiet")
		}, "in is a repository"},
		"a submodule": {func(r *repo) {
			r.git(r.top, "update-index", "--add", "--cacheinfo", "160000,"+r.git(r.top, "rev-parse", "HEAD")+",module")
			if err := os.Mkdir(filepath.Join(r.top, "module"), 0o700); err != nil {
				r.Fatal(err)
			}
		}, "module is a repository"},
		"a folder that is a link": {func(r *repo) {
			if err := os.Symlink(r.scratch, filepath.Join(r.top, folder)); err != nil {
				r.Fatal(err)
			}
		}, "is no directory"},
	} {
		t.Run(name, func(t *testing.T) {
			r := open(t)
			tc.do(r)
			if w, err := r.Make(t.Context(), r.top, "x"); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("it is %+v, %v, want %s", w, err, tc.want)
			}
		})
	}
	r := open(t)
	r.make(r.top, "x")
	if w, err := r.Make(t.Context(), r.top, "x"); err == nil {
		t.Errorf("a second one of the name is %+v", w)
	}
	ctx, stop := context.WithCancel(t.Context())
	stop()
	if w, err := r.Make(ctx, r.top, "y"); err == nil {
		t.Errorf("one that was cancelled is %+v", w)
	}
}

func TestNothingOfTheRepositoryRuns(t *testing.T) {
	r := open(t)
	ran := filepath.Join(r.top, "..", "ran")
	for _, name := range []string{"post-checkout", "post-index-change", "reference-transaction"} {
		path := filepath.Join(r.top, gitignore.Dir, "hooks", name)
		r.write(filepath.Dir(path), map[string]string{name: "#!/bin/sh\necho >> " + ran + "\n"})
		if err := os.Chmod(path, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	r.git(r.top, "config", "core.fsmonitor", filepath.Join(r.top, gitignore.Dir, "hooks", "post-checkout"))
	r.finish(r.make(r.top, "x"))
	if _, err := os.Stat(ran); !os.IsNotExist(err) {
		t.Errorf("a hook of the repository ran: %v", err)
	}
}

func TestAWorktreeOfAWorktreeIsBesideIt(t *testing.T) {
	r := open(t)
	first := r.make(r.top, "x")
	r.write(first.Path, map[string]string{"a": "3"})
	second := r.make(first.Path, "y")
	if second.Path != filepath.Join(r.top, folder, "y") || r.holds(second.Path)["a"] != "3" {
		t.Errorf("it is %+v and holds %v", second, r.holds(second.Path))
	}
}
