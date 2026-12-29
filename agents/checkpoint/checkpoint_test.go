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
	id, err := p.Take(p.Context(), p.root, last, secret)
	if err != nil {
		p.Fatal(err)
	}
	return id
}

func (p project) restore(id ID) string {
	p.Helper()
	planned, err := p.Changes(p.Context(), p.root, id, secret)
	if err != nil {
		p.Fatal(err)
	}
	done, err := p.Restore(p.Context(), p.root, id, secret)
	if err != nil {
		p.Fatal(err)
	}
	if told(planned) != told(done) {
		p.Errorf("it would change %s and changed %s", told(planned), told(done))
	}
	return told(done)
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
	if _, err := p.Restore(t.Context(), p.root, id, secret); err != nil {
		t.Logf("it says %v", err)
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
	if err := p.Sweep([]ID{second}); err != nil {
		t.Fatal(err)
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
	if _, err := p.Restore(t.Context(), p.root, first, secret); err == nil {
		t.Error("what was swept is put back")
	}
	if err := p.Sweep(nil); err != nil || len(p.holds(p.dir)) > 0 {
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
	if _, err := p.Restore(t.Context(), p.root, id, secret); err == nil || !strings.Contains(err.Error(), "damaged") {
		t.Errorf("%v", err)
	}
	if got := p.holds(p.root); got["a"] != "x" {
		t.Errorf("a part was put back: %v", got)
	}
}

func sorted(of map[string]string) []string { return slices.Sorted(maps.Keys(of)) }
