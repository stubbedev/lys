package checkpoint

import (
	"bytes"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

type project struct {
	*testing.T
	top, root string
	Store
}

func newProject(t *testing.T) project {
	t.Helper()
	top, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return project{t, top, filepath.Join(top, "w"), At(filepath.Join(top, "kept"))}
}

func (p project) write(files map[string]string) {
	p.Helper()
	for name, text := range files {
		path := filepath.Join(p.root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			p.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			p.Fatal(err)
		}
	}
}

func (p project) remove(names ...string) {
	p.Helper()
	for _, name := range names {
		if err := os.RemoveAll(filepath.Join(p.root, name)); err != nil {
			p.Fatal(err)
		}
	}
}

func (p project) link(to, name string) {
	p.Helper()
	if err := os.Symlink(to, filepath.Join(p.root, name)); err != nil {
		p.Fatal(err)
	}
}

// holds are the files below dir with what is in them, or where they lead.
func (p project) holds(dir string) map[string]string {
	p.Helper()
	out := map[string]string{}
	if err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		name, _ := filepath.Rel(dir, path)
		if d.Type() == fs.ModeSymlink {
			to, err := os.Readlink(path)
			out[name] = "-> " + to
			return err
		}
		data, err := os.ReadFile(path)
		out[name] = string(data)
		return err
	}); err != nil {
		p.Fatal(err)
	}
	return out
}

func secret(content []byte) bool { return bytes.Contains(content, []byte("hunter2")) }

func (p project) take(last ID) ID {
	p.Helper()
	taken, err := p.Take(p.Context(), p.root, last, secret)
	if err != nil {
		p.Fatal(err)
	}
	return taken.ID
}

func (p project) restore(id ID) string {
	p.Helper()
	planned, err := p.Changes(p.Context(), p.root, id, secret)
	if err != nil {
		p.Fatal(err)
	}
	done, err := p.Restore(p.Context(), p.root, id, p.take(id))
	if err != nil {
		p.Fatal(err)
	}
	if told(planned) != told(done.Changed) || len(done.Left) > 0 {
		p.Errorf("it would change %s, changed %s and left %v", told(planned), told(done.Changed), done.Left)
	}
	return told(done.Changed)
}

func told(changes []Change) string {
	marks := map[string]string{}
	for _, c := range changes {
		mark := "~"
		switch {
		case c.New:
			mark = "+"
		case c.Gone:
			mark = "-"
		}
		marks[c.Path] = mark
	}
	var out []string
	for _, path := range sorted(marks) {
		out = append(out, marks[path]+path)
	}
	return strings.Join(out, " ")
}

func TestAProjectIsPutBack(t *testing.T) {
	p := newProject(t)
	p.write(map[string]string{"a": "1", "d/b": "2", "d/e/c": "3", "run": "4", "was-dir/x": "5"})
	p.link("a", "l")
	if err := os.Chmod(filepath.Join(p.root, "run"), 0o755); err != nil {
		t.Fatal(err)
	}
	before := p.holds(p.root)
	first := p.take("")
	if got := p.restore(first); got != "" {
		t.Errorf("a project that did not change is changed: %s", got)
	}
	p.write(map[string]string{"a": "one", "d/b": "two", "new/deep/f": "x", "run": "4"})
	p.remove("d/e", "l", "was-dir")
	p.link("/elsewhere", "l")
	p.write(map[string]string{"was-dir": "a file now"})
	if err := os.Chmod(filepath.Join(p.root, "run"), 0o600); err != nil {
		t.Fatal(err)
	}
	second := p.take(first)
	between := p.holds(p.root)
	if got, want := p.restore(first), "~a ~d/b -d/e/c ~l +new/deep/f ~run +was-dir -was-dir/x"; got != want {
		t.Errorf("it changed %s, want %s", got, want)
	}
	if got := p.holds(p.root); !maps.Equal(got, before) {
		t.Errorf("it holds %v, want %v", got, before)
	}
	if info, err := os.Stat(filepath.Join(p.root, "run")); err != nil || info.Mode().Perm() != 0o755 {
		t.Errorf("the mode is %v, %v", info.Mode(), err)
	}
	if _, err := os.Stat(filepath.Join(p.root, "new")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("an empty directory stays: %v", err)
	}
	p.restore(second)
	if got := p.holds(p.root); !maps.Equal(got, between) {
		t.Errorf("it holds %v, want %v", got, between)
	}
}

func TestWhatIsNotKeptIsLeftAlone(t *testing.T) {
	p := newProject(t)
	p.write(map[string]string{
		".gitignore": "build\n*.log\n", "a": "1", "build/out": "b1", "x.log": "l1", ".git/config": "g1", ".env": "TOKEN=1", "sub/.env.local": "2", "server.key": "k1",
		"conf": "password hunter2", "large": strings.Repeat("a", maxFile+1),
	})
	id := p.take("")
	for name, text := range p.holds(p.dir) {
		for _, held := range []string{"b1", "g1", "k1", "l1", "hunter2", "TOKEN=1"} {
			if text == held || strings.Contains(text, "hunter2") {
				t.Errorf("%s was kept in %s", held, name)
			}
		}
	}
	p.write(map[string]string{
		".gitignore": "", "a": "2", "build/out": "b2", "x.log": "l2", ".git/config": "g2", ".env": "TOKEN=2", "sub/.env.local": "3", "server.key": "k2",
		"conf": "password", "large": "small", "new": "password hunter2",
	})
	if got, want := p.restore(id), "~.gitignore ~a"; got != want {
		t.Errorf("it changed %s, want %s", got, want)
	}
	now := p.holds(p.root)
	for name, want := range map[string]string{"a": "1", "build/out": "b2", "x.log": "l2", ".git/config": "g2", ".env": "TOKEN=2", "server.key": "k2", "conf": "password", "large": "small", "new": "password hunter2"} {
		if now[name] != want {
			t.Errorf("%s holds %q, want %q", name, now[name], want)
		}
	}
}

func TestNothingOutsideOfTheProjectIsWritten(t *testing.T) {
	p := newProject(t)
	p.write(map[string]string{"d/a": "1", "../out/a": "theirs"})
	id := p.take("")
	p.remove("d")
	p.link("../out", "d")
	p.restore(id)
	if got := p.holds(p.root); len(got) != 1 || got["d/a"] != "1" {
		t.Errorf("the project holds %v", got)
	}
	if got := p.holds(filepath.Join(p.top, "out")); len(got) != 1 || got["a"] != "theirs" {
		t.Errorf("outside there is %v", got)
	}
}

func TestOnlyTheUserReadsWhatIsKept(t *testing.T) {
	p := newProject(t)
	p.write(map[string]string{"a": "1"})
	p.take("")
	if err := filepath.WalkDir(p.dir, func(path string, _ fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := os.Stat(path)
		if err == nil && info.Mode().Perm()&0o077 != 0 {
			t.Errorf("%s is open to others: %v", path, info.Mode())
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

func TestSweepKeepsWhatIsStillNamed(t *testing.T) {
	p := newProject(t)
	p.write(map[string]string{"a": "only first", "b": "both"})
	first := p.take("")
	p.write(map[string]string{"a": "only second"})
	second := p.take(first)
	size := func() (sum int64) {
		for _, text := range p.holds(p.dir) {
			sum += int64(len(text))
		}
		return sum
	}
	whole := size()
	frees, err := p.Frees([]ID{first, second, second})
	if err != nil || frees[1] != 0 || frees[0]+frees[2] != whole {
		t.Errorf("of %d bytes dropping each frees %v, %v", whole, frees, err)
	}
	if stays, err := p.Sweep([]ID{second}); err != nil || stays != size() || stays != whole-frees[0] {
		t.Errorf("of %d bytes %d stay, %v", whole, stays, err)
	}
	var texts []string
	for _, text := range p.holds(p.dir) {
		texts = append(texts, text)
	}
	if all := strings.Join(texts, "\n"); strings.Contains(all, "only first") || !strings.Contains(all, "only second") || !strings.Contains(all, "both") {
		t.Errorf("what is kept is %s", all)
	}
	p.write(map[string]string{"a": "3"})
	if got := p.restore(second); got != "~a" {
		t.Errorf("it changed %s", got)
	}
	if _, err := p.Restore(t.Context(), p.root, first, second); err == nil {
		t.Error("what was swept is put back")
	}
	if stays, err := p.Sweep(nil); err != nil || stays != 0 || len(p.holds(p.dir)) > 0 {
		t.Errorf("after all went %v is kept, %v", p.holds(p.dir), err)
	}
}

func TestDamageChangesNothing(t *testing.T) {
	p := newProject(t)
	p.write(map[string]string{"a": "1", "b": "2"})
	id := p.take("")
	for name, text := range p.holds(p.dir) {
		if text == "2" {
			if err := os.WriteFile(filepath.Join(p.dir, name), []byte("3"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	p.write(map[string]string{"a": "x", "b": "x"})
	if _, err := p.Restore(t.Context(), p.root, id, p.take(id)); err == nil || !strings.Contains(err.Error(), "damaged") {
		t.Errorf("%v", err)
	}
	if got := p.holds(p.root); got["a"] != "x" {
		t.Errorf("a part was put back: %v", got)
	}
}

// change writes a file with a mode.
func (p project) change(name, text string, mode os.FileMode) {
	p.Helper()
	p.write(map[string]string{name: text})
	if err := os.Chmod(filepath.Join(p.root, name), mode); err != nil {
		p.Fatal(err)
	}
}

func TestWhatChangedSinceItWasKeptIsLeft(t *testing.T) {
	for name, tc := range map[string]struct {
		since func(p project)
		left  []string
		want  map[string]string
	}{
		"written":             {func(p project) { p.write(map[string]string{"a": "by hand"}) }, []string{"a"}, map[string]string{"a": "by hand", "d/b": "1"}},
		"written alike":       {func(p project) { p.write(map[string]string{"a": "2"}) }, nil, map[string]string{"a": "1", "d/b": "1"}},
		"another mode":        {func(p project) { p.change("a", "2", 0o640) }, []string{"a"}, map[string]string{"a": "2", "d/b": "1"}},
		"new one written":     {func(p project) { p.write(map[string]string{"new/x": "by hand"}) }, []string{"new/x"}, map[string]string{"a": "1", "d/b": "1", "new/x": "by hand"}},
		"made again":          {func(p project) { p.write(map[string]string{"d/b": "by hand"}) }, []string{"d/b"}, map[string]string{"a": "1", "d/b": "by hand"}},
		"deleted":             {func(p project) { p.remove("a", "new") }, []string{"new/x", "a"}, map[string]string{"d/b": "1"}},
		"a directory now":     {func(p project) { p.remove("a"); p.write(map[string]string{"a/c": "by hand"}) }, []string{"a"}, map[string]string{"a/c": "by hand", "d/b": "1"}},
		"below a file":        {func(p project) { p.write(map[string]string{"d": "by hand"}) }, []string{"d/b"}, map[string]string{"a": "1", "d": "by hand"}},
		"below a link":        {func(p project) { p.write(map[string]string{"e/f": "e"}); p.link("e", "d") }, []string{"d/b"}, map[string]string{"a": "1", "d": "-> e", "e/f": "e"}},
		"a link in its place": {func(p project) { p.remove("a"); p.link("d", "a") }, []string{"a"}, map[string]string{"a": "-> d", "d/b": "1"}},
	} {
		t.Run(name, func(t *testing.T) {
			p := newProject(t)
			p.write(map[string]string{"a": "1", "d/b": "1"})
			id := p.take("")
			p.write(map[string]string{"a": "2", "new/x": "2"})
			p.remove("d")
			now := p.take(id)
			tc.since(p)
			done, err := p.Restore(t.Context(), p.root, id, now)
			if err != nil || !slices.Equal(done.Left, tc.left) {
				t.Errorf("it left %v, want %v; %v", done.Left, tc.left, err)
			}
			if got := p.holds(p.root); !maps.Equal(got, tc.want) {
				t.Errorf("it holds %v, want %v", got, tc.want)
			}
		})
	}
}

// TestAWriteAtTheMomentOfARestoreSurvives takes the last step of a restore
// alone, which has looked at the file before: what is there now was written
// since.
func TestAWriteAtTheMomentOfARestoreSurvives(t *testing.T) {
	was := entry{Path: "a", Mode: 0o600, Hash: Digest([]byte("kept"))}
	restored := entry{Path: "a", Mode: 0o644, Hash: Digest([]byte("restored"))}
	for name, tc := range map[string]struct {
		since func(p project)
		was   entry
		want  map[string]string
		did   bool
	}{
		"nothing":                 {func(project) {}, was, map[string]string{"a": "kept"}, true},
		"written":                 {func(p project) { p.write(map[string]string{"a": "by hand"}) }, was, map[string]string{"a": "by hand"}, false},
		"another mode":            {func(p project) { p.change("a", "kept", 0o640) }, was, map[string]string{"a": "kept"}, false},
		"a link":                  {func(p project) { p.remove("a"); p.link("x", "a") }, was, map[string]string{"a": "-> x"}, false},
		"a directory":             {func(p project) { p.remove("a"); p.write(map[string]string{"a/b": "by hand"}) }, was, map[string]string{"a/b": "by hand"}, false},
		"deleted":                 {func(p project) { p.remove("a") }, was, map[string]string{}, false},
		"made, where nothing was": {func(p project) { p.write(map[string]string{"a": "by hand"}) }, entry{}, map[string]string{"a": "by hand"}, false},
	} {
		for step, take := range map[string]func(p project, f folder) (bool, error){
			"write": func(p project, f folder) (bool, error) {
				if _, err := p.put(restored.Hash, []byte("restored")); err != nil {
					return false, err
				}
				if err := p.writeNew(f, "tmp", restored); err != nil {
					return false, err
				}
				return f.put("tmp", "a", restored, tc.was)
			},
			"withdraw": func(_ project, f folder) (bool, error) { return f.withdraw("a", tc.was) },
		} {
			if step == "withdraw" && tc.was == (entry{}) {
				continue
			}
			t.Run(step+" "+name, func(t *testing.T) {
				p := newProject(t)
				p.write(map[string]string{"a": "kept"})
				tc.since(p)
				root, err := openRoot(p.root)
				if err != nil {
					t.Fatal(err)
				}
				defer func() { _ = root.Close() }()
				f, err := root.folder(".")
				if err != nil {
					t.Fatal(err)
				}
				defer func() { _ = f.Close() }()
				did, err := take(p, f)
				if err != nil || did != tc.did {
					t.Errorf("it did %v, %v", did, err)
				}
				want := tc.want
				if did {
					want = map[string]string{}
					if step == "write" {
						want["a"] = "restored"
					}
				}
				if got := p.holds(p.root); !maps.Equal(got, want) {
					t.Errorf("there is %v, want %v", got, want)
				}
				if info, err := os.Lstat(filepath.Join(p.root, "a")); name == "another mode" && (err != nil || info.Mode().Perm() != 0o640) {
					t.Errorf("the mode is %v, %v", info.Mode(), err)
				}
			})
		}
	}
}

func TestALinkInThePathOfAFileIsNotFollowed(t *testing.T) {
	p := newProject(t)
	p.write(map[string]string{"in/a": "1", "../out/a": "1"})
	p.link("../out", "l")
	p.link("in", "m")
	root, err := openRoot(p.root)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()
	for _, path := range []string{"l", "m", "m/deeper", "in/a", "in/a/b"} {
		if f, err := root.makeFolder(path); !blocked(err) {
			t.Errorf("%s opens as %v, %v", path, f, err)
		}
	}
	if _, err := root.makeFolder("../out"); err == nil {
		t.Error("a path out of the project opens")
	}
	f, err := root.makeFolder("in/new/deep")
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Error(err)
	}
	root.prune("in/new/deep")
	if got := p.holds(p.root); got["in/a"] != "1" {
		t.Errorf("there is %v", got)
	}
	if _, err := os.Stat(filepath.Join(p.root, "in", "new")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("an empty directory stays: %v", err)
	}
}

func TestARestoreThatStopsHalfWaySaysHowFarItCame(t *testing.T) {
	p := newProject(t)
	p.write(map[string]string{"a": "1", "locked/b": "1", "z": "1"})
	id := p.take("")
	p.write(map[string]string{"a": "by hand", "locked/b": "2", "z": "2"})
	now, before := p.take(id), p.holds(p.root)
	locked := filepath.Join(p.root, "locked")
	open := func(mode os.FileMode) {
		if err := os.Chmod(locked, mode); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() { open(0o700) })
	open(0o500)
	if os.WriteFile(filepath.Join(locked, "probe"), nil, 0o600) == nil {
		t.Skip("this user writes where nobody may")
	}
	done, err := p.Restore(t.Context(), p.root, id, now)
	if err == nil || !strings.Contains(err.Error(), "1 of 3 were changed") || !strings.Contains(err.Error(), "locked/b") || told(done.Changed) != "~a" {
		t.Errorf("it changed %v and says %v", told(done.Changed), err)
	}
	open(0o700)
	if _, err := p.Restore(t.Context(), p.root, now, p.take(now)); err != nil {
		t.Fatal(err)
	}
	if got := p.holds(p.root); !maps.Equal(got, before) {
		t.Errorf("undone it holds %v, want %v", got, before)
	}
}

func TestNothingIsReplacedThatCannotBePutBack(t *testing.T) {
	p := newProject(t)
	p.write(map[string]string{"a": "1"})
	id := p.take("")
	p.write(map[string]string{"a": "by hand"})
	now := p.take(id)
	if err := os.Remove(p.path(Digest([]byte("by hand")))); err != nil {
		t.Fatal(err)
	}
	if done, err := p.Restore(t.Context(), p.root, id, now); err == nil || len(done.Changed) > 0 {
		t.Errorf("it changed %v, %v", done.Changed, err)
	}
	if got := p.holds(p.root)["a"]; got != "by hand" {
		t.Errorf("the file holds %q", got)
	}
}

func sorted(of map[string]string) []string { return slices.Sorted(maps.Keys(of)) }
