package worktree

import (
	"context"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/lib/gitignore"
)

func (r *repo) copied(from string) agentsapi.Worktree {
	r.Helper()
	w, err := r.Copy(r.Context(), r.top, from)
	if err != nil {
		r.Fatal(err)
	}
	return w
}

func (r *repo) look(w agentsapi.Worktree) agentsapi.Copy {
	r.Helper()
	c, err := r.Look(r.Context(), r.top, w)
	if err != nil {
		r.Fatal(err)
	}
	for i, line := range c.Commits {
		_, c.Commits[i], _ = strings.Cut(line, " ")
	}
	return c
}

// commit commits all that w holds, and returns nothing that depends on when.
func (r *repo) commit(dir, message string) {
	r.Helper()
	r.git(dir, "add", "--all")
	r.git(dir, "commit", "--quiet", "--allow-empty", "--message="+message)
}

func TestTheBranchesACopyCanBeginWith(t *testing.T) {
	for name, tc := range map[string]struct {
		do   func(r *repo)
		want agentsapi.Branches
	}{
		"a branch": {func(r *repo) { r.git(r.top, "branch", "topic/x") }, agentsapi.Branches{Copies: true, Current: "main", Names: []string{"main", "topic/x"}}},
		"a detached head": {
			func(r *repo) { r.git(r.top, "checkout", "--quiet", "--detach") }, agentsapi.Branches{Copies: true, Names: []string{"main"}},
		},
		"no commit": {func(r *repo) { r.git(r.top, "checkout", "--quiet", "--orphan", "empty") }, agentsapi.Branches{}},
		"no repository": {func(r *repo) {
			if err := os.RemoveAll(filepath.Join(r.top, gitignore.Dir)); err != nil {
				r.Fatal(err)
			}
		}, agentsapi.Branches{}},
	} {
		t.Run(name, func(t *testing.T) {
			r := open(t)
			tc.do(r)
			got, err := r.Branches(t.Context(), r.top)
			slices.Sort(got.Names)
			if err != nil || got.Copies != tc.want.Copies || got.Current != tc.want.Current || !slices.Equal(got.Names, tc.want.Names) {
				t.Errorf("they are %+v, %v, want %+v", got, err, tc.want)
			}
		})
	}
	r := open(t)
	r.write(filepath.Join(r.top, gitignore.Dir), map[string]string{"config": "[broken"})
	if got, err := r.Branches(t.Context(), r.top); err == nil {
		t.Errorf("a repository that cannot be read has %+v", got)
	}
}

func TestACopyBeginsWithTheFilesOrABranch(t *testing.T) {
	r := open(t)
	r.git(r.top, "checkout", "--quiet", "-b", "topic")
	r.write(r.top, map[string]string{"t": "1"})
	r.commit(r.top, "topic")
	r.git(r.top, "checkout", "--quiet", "main")
	want := r.uncommitted()
	if w := r.copied(""); !maps.Equal(r.holds(w.Path), want) || w.Branch != "agent/copy-1" {
		t.Errorf("%+v holds %v, want %v", w, r.holds(w.Path), want)
	}
	w := r.copied("topic")
	if got := r.holds(w.Path); got["t"] != "1" || got["a"] != "1" || got["b"] != "1" || w.Branch != "agent/copy-2" || w.Base != r.git(r.top, "rev-parse", "topic") {
		t.Errorf("%+v holds %v", w, got)
	}
	if c := r.look(w); c.Holds() {
		t.Errorf("a new copy of a branch holds %+v", c)
	}
	r.git(r.top, "checkout", "--quiet", "--detach")
	r.git(r.top, "branch", "agent/copy-3")
	if w := r.copied(""); w.Branch != "agent/copy-4" {
		t.Errorf("beside a branch of its name it is %+v", w)
	}
	for _, from := range []string{"gone", "--help", "main~0"} {
		if w, err := r.Copy(t.Context(), r.top, from); err == nil {
			t.Errorf("from %q there is %+v", from, w)
		}
	}
	if got := r.git(r.top, "worktree", "list", "--porcelain"); strings.Count(got, "worktree ") != 4 {
		t.Errorf("there are %s", got)
	}
}

func TestWhatIsOnlyInACopy(t *testing.T) {
	for name, tc := range map[string]struct {
		do   func(r *repo, w agentsapi.Worktree)
		want agentsapi.Copy
	}{
		"nothing": {func(*repo, agentsapi.Worktree) {}, agentsapi.Copy{}},
		"files": {func(r *repo, w agentsapi.Worktree) {
			r.write(w.Path, map[string]string{"a": "3", "ü n": "1"})
			r.remove(filepath.Join(w.Path, "sub/c"))
		}, agentsapi.Copy{Files: []string{"a", "sub/c", "ü n"}}},
		"files that are the same in the project": {func(r *repo, w agentsapi.Worktree) {
			r.write(w.Path, map[string]string{"a": "3", "e": "1", "f": "1"})
			r.write(r.top, map[string]string{"a": "3", "e": "1", "f": "2"})
		}, agentsapi.Copy{Files: []string{"f"}}},
		"a commit": {func(r *repo, w agentsapi.Worktree) {
			r.git(w.Path, "commit", "--quiet", "--allow-empty", "--message=mine")
		}, agentsapi.Copy{Commits: []string{"mine"}}},
		"a commit without a branch": {func(r *repo, w agentsapi.Worktree) {
			r.git(w.Path, "checkout", "--quiet", "--detach")
			r.git(w.Path, "commit", "--quiet", "--allow-empty", "--message=mine")
		}, agentsapi.Copy{Commits: []string{"mine"}}},
		"a commit that is on another branch": {func(r *repo, w agentsapi.Worktree) {
			r.git(w.Path, "commit", "--quiet", "--allow-empty", "--message=mine")
			r.git(r.top, "branch", "taken", w.Branch)
		}, agentsapi.Copy{}},
		"what was built": {func(r *repo, w agentsapi.Worktree) { r.write(w.Path, map[string]string{"x.o": "1"}) }, agentsapi.Copy{Ignored: []string{"x.o"}}},
		"a commit of one whose folder is gone": {func(r *repo, w agentsapi.Worktree) {
			r.git(w.Path, "commit", "--quiet", "--allow-empty", "--message=mine")
			if err := os.RemoveAll(w.Path); err != nil {
				r.Fatal(err)
			}
		}, agentsapi.Copy{Gone: true, Commits: []string{"mine"}}},
	} {
		t.Run(name, func(t *testing.T) {
			r := open(t)
			r.uncommitted()
			w := r.copied("")
			fresh := r.look(w).Digest
			tc.do(r, w)
			got := r.look(w)
			if got.Gone != tc.want.Gone || got.Holds() != tc.want.Holds() ||
				!slices.Equal(got.Files, tc.want.Files) || !slices.Equal(got.Commits, tc.want.Commits) || !slices.Equal(got.Ignored, tc.want.Ignored) {
				t.Errorf("it is %+v, want %+v", got, tc.want)
			}
			if tc.want.Holds() && got.Digest == fresh {
				t.Error("its digest is that of a new one")
			}
			if tc.want.Holds() {
				if err := r.Drop(t.Context(), r.top, w, fresh); !errors.Is(err, ErrChanged) {
					t.Errorf("it goes with the digest of a new one: %v", err)
				}
				if r.git(r.top, "branch", "--list", w.Branch) == "" {
					t.Error("its branch is gone")
				}
			}
			if err := r.Drop(t.Context(), r.top, w, got.Digest); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(w.Path); !os.IsNotExist(err) || r.git(r.top, "branch", "--list", w.Branch) != "" {
				t.Errorf("there stays some of it: %v", err)
			}
			if got := r.git(r.top, "worktree", "list", "--porcelain"); strings.Count(got, "worktree ") != 1 {
				t.Errorf("there stays %s", got)
			}
		})
	}
}

func TestWhatIsBroughtOver(t *testing.T) {
	long := strings.Repeat("line\n", 20)
	for name, tc := range map[string]struct {
		copy, project map[string]string
		// files are those that change, and want what the project then holds of
		// them.
		files, clashes []string
		want           map[string]string
	}{
		"nothing": {},
		"changes beside those of the project": {
			copy: map[string]string{"a": "3", "new/x": "1"}, project: map[string]string{"sub/c": "5"},
			files: []string{"a", "new/x"}, want: map[string]string{"a": "3", "new/x": "1", "sub/c": "5"},
		},
		"another place of the same file": {
			copy: map[string]string{"long": "copy\n" + long}, project: map[string]string{"long": long + "project\n"},
			files: []string{"long"}, want: map[string]string{"long": "copy\n" + long + "project\n"},
		},
		"the same change": {copy: map[string]string{"a": "3"}, project: map[string]string{"a": "3"}, want: map[string]string{"a": "3"}},
		"another change": {
			copy: map[string]string{"a": "3", "sub/c": "3"}, project: map[string]string{"a": "4"},
			clashes: []string{"a"}, want: map[string]string{"a": "4", "sub/c": "1"},
		},
		"a file that the project has too": {
			copy: map[string]string{"e": "3"}, project: map[string]string{"e": "4"}, clashes: []string{"e"}, want: map[string]string{"e": "4"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			r := open(t)
			r.write(r.top, map[string]string{"long": long})
			r.commit(r.top, "long")
			r.uncommitted()
			w := r.copied("")
			r.write(w.Path, tc.copy)
			r.commit(w.Path, "mine")
			r.write(r.top, tc.project)
			before, status := r.holds(r.top), r.git(r.top, "status", "--short")
			over, brought, err := r.Bring(t.Context(), r.top, w)
			if err != nil || !slices.Equal(over.Files, tc.files) || !slices.Equal(over.Clashes, tc.clashes) {
				t.Fatalf("there comes %+v, %v", over, err)
			}
			want := maps.Clone(before)
			maps.Copy(want, tc.want)
			if got := r.holds(r.top); !maps.Equal(got, want) {
				t.Errorf("the project holds %v, want %v", got, want)
			}
			if staged := r.git(r.top, "diff", "--cached", "--name-only"); staged != "staged" {
				t.Errorf("there is staged %q", staged)
			}
			if len(tc.clashes) > 0 {
				return
			}
			w.Brought = brought
			if c := r.look(w); len(c.Files) > 0 && name != "another place of the same file" {
				t.Errorf("only the copy has %v", c.Files)
			}
			if again, _, err := r.Bring(t.Context(), r.top, w); err != nil || len(again.Files) > 0 {
				t.Errorf("again there comes %+v, %v", again, err)
			}
			if err := r.TakeBack(t.Context(), r.top, over.Undo); err != nil {
				t.Fatal(err)
			}
			if got := r.holds(r.top); !maps.Equal(got, before) || r.git(r.top, "status", "--short") != status {
				t.Errorf("taken back it holds %v, want %v", got, before)
			}
		})
	}
}

func TestChangesThatFollowAreBroughtOverToo(t *testing.T) {
	r := open(t)
	w := r.copied("")
	for _, text := range []string{"3", "4"} {
		r.write(w.Path, map[string]string{"a": text})
		over, brought, err := r.Bring(t.Context(), r.top, w)
		if err != nil || !slices.Equal(over.Files, []string{"a"}) || r.holds(r.top)["a"] != text {
			t.Fatalf("there comes %+v, %v", over, err)
		}
		w.Brought = brought
	}
	r.write(w.Path, map[string]string{"a": "5", "x": "1"})
	r.remove(filepath.Join(w.Path, "b"))
	over, _, err := r.Bring(t.Context(), r.top, w)
	if err != nil {
		t.Fatal(err)
	}
	if _, there := r.holds(r.top)["b"]; there {
		t.Error("a file that is deleted in the copy stays")
	}
	r.write(r.top, map[string]string{"a": "mine"})
	if err := r.TakeBack(t.Context(), r.top, over.Undo); !errors.Is(err, agentsapi.ErrInvalid) {
		t.Errorf("over what was written since it is taken back: %v", err)
	}
	if got := r.holds(r.top); got["a"] != "mine" || got["x"] != "1" {
		t.Errorf("it holds %v", got)
	}
	over.Undo.Before = "--output=x"
	if err := r.TakeBack(t.Context(), r.top, over.Undo); err == nil {
		t.Error("what is no tree is taken back")
	}
}

// A change of the same length, in the tick in which git wrote its index, shows
// in no size and no time.
func TestAChangeAsTheIndexIsWrittenIsSeen(t *testing.T) {
	r := open(t)
	r.git(r.top, "config", "core.trustctime", "false")
	w := r.copied("")
	file, index := filepath.Join(w.Path, "a"), r.git(w.Path, "rev-parse", "--path-format=absolute", "--git-path", "index")
	info, err := os.Stat(file)
	if err != nil {
		t.Fatal(err)
	}
	if c := r.look(w); len(c.Files) > 0 {
		t.Fatalf("before the change the copy has %v", c.Files)
	}
	r.write(w.Path, map[string]string{"a": "2"})
	for _, path := range []string{file, index} {
		if err := os.Chtimes(path, info.ModTime(), info.ModTime()); err != nil {
			t.Fatal(err)
		}
	}
	if c := r.look(w); len(c.Files) != 1 {
		t.Errorf("the copy has %v", c.Files)
	}
}

// An ignored file of the project is nobody's to write over.
func TestAnIgnoredFileOfTheProjectStays(t *testing.T) {
	r := open(t)
	w := r.copied("")
	r.write(r.top, map[string]string{"x.o": "mine"})
	r.write(w.Path, map[string]string{"x.o": "copy"})
	r.git(w.Path, "add", "--force", "x.o")
	r.git(w.Path, "commit", "--quiet", "--message=built")
	over, _, err := r.Bring(t.Context(), r.top, w)
	if err != nil || !slices.Equal(over.Clashes, []string{"x.o"}) || r.holds(r.top)["x.o"] != "mine" {
		t.Errorf("there comes %+v, %v, and it holds %q", over, err, r.holds(r.top)["x.o"])
	}
}

func TestSettingsThatRunProgramsNeedTrust(t *testing.T) {
	for key, harmless := range map[string]bool{
		"filter.x.smudge": false, "filter.x.y.clean": false, "merge.x.driver": false, "remote.origin.promisor": false,
		"filter.x.required": true, "remote.origin.url": true, "user.name": true,
	} {
		r := open(t)
		r.git(r.top, "config", key, "true")
		if err := r.Harmless(t.Context(), r.top); (err == nil) != harmless {
			t.Errorf("with %s: %v", key, err)
		}
	}
	r := open(t)
	r.git(r.top, "config", "--global", "filter.x.smudge", "cat")
	if err := r.Harmless(t.Context(), r.top); err != nil {
		t.Errorf("a setting of the user is refused: %v", err)
	}
	ctx, stop := context.WithCancel(t.Context())
	stop()
	if err := r.Harmless(ctx, r.top); err == nil {
		t.Error("one that is cancelled is harmless")
	}
}
