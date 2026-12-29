package steer

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stubbedev/lys/ctl/op"
)

func TestADigestTellsWhatChanged(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a"), filepath.Join(dir, "b")
	seen := map[string]string{}
	differs := func(name, what string, paths ...string) {
		t.Helper()
		got, err := Digest(what, paths)
		if err != nil {
			t.Fatal(err)
		}
		if again, err := Digest(what, paths); err != nil || again != got {
			t.Errorf("%s: a second digest is %s, %v", name, again, err)
		}
		if other, ok := seen[got]; ok {
			t.Errorf("%s has the digest of %s", name, other)
		}
		seen[got] = name
	}
	write := func(path, text string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	differs("none", "x", a, b)
	differs("another start", "y", a, b)
	write(a, "")
	differs("an empty file", "x", a, b)
	write(a, "1")
	differs("a file that changed", "x", a, b)
	write(b, "1")
	differs("another file", "x", a, b)
	if err := os.Remove(a); err != nil {
		t.Fatal(err)
	}
	differs("a file that went", "x", a, b)
	if got, err := Digest("x", []string{dir}); err == nil {
		t.Errorf("a directory has the digest %s", got)
	}
}

func TestUpwardsStopsAtTheTop(t *testing.T) {
	if got, want := Upwards("/a/b", "/a/b/c", []string{"x", "y/z"}), []string{"/a/b/c/x", "/a/b/c/y/z", "/a/b/x", "/a/b/y/z"}; !slices.Equal(got, want) {
		t.Errorf("%v, want %v", got, want)
	}
	if got := Upwards("/a/b", "/a", []string{"x"}); len(got) > 0 {
		t.Errorf("above the top there is %v", got)
	}
}

func TestAProgramOfTheProject(t *testing.T) {
	top := t.TempDir()
	root := filepath.Join(top, "w")
	if err := os.Mkdir(root, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{filepath.Join(root, "in"), filepath.Join(top, "out")} {
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for from, to := range map[string]string{filepath.Join(top, "leads-in"): filepath.Join(root, "in"), filepath.Join(root, "leads-out"): filepath.Join(top, "out")} {
		if err := os.Symlink(to, from); err != nil {
			t.Fatal(err)
		}
	}
	for path, want := range map[string]bool{"w/in": true, "out": false, "leads-in": true, "w/leads-out": true} {
		if got, err := OfProject(root, filepath.Join(top, path)); err != nil || got != want {
			t.Errorf("%s: %v, %v", path, got, err)
		}
	}
	if _, err := OfProject(root, filepath.Join(top, "none")); err == nil {
		t.Error("a program that is not there is told of")
	}
}

type consents map[string]string

func (c consents) Consented(_ context.Context, to, digest string) (bool, error) {
	return c[to] == digest, nil
}

func (c consents) Consent(_ context.Context, to, digest string) error {
	c[to] = digest
	return nil
}

func TestAStartIsAskedAboutUntilItIsAllowedAsItIs(t *testing.T) {
	held, now := consents{}, "1"
	plan := func() Start {
		t.Helper()
		s, err := Plan(t.Context(), held, "x", func() (string, error) { return now, nil })
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	asked := func(want bool) Start {
		t.Helper()
		s := plan()
		if c := s.Claim("r"); c.EachTime != want || (c.Effect == op.Destructive) != want || c.Rule != "r" {
			t.Errorf("it claims %+v", c)
		}
		return s
	}
	first := asked(true)
	asked(true)
	now = "2"
	if err := first.Allowed(t.Context()); err == nil || len(held) > 0 {
		t.Errorf("what changed while it was asked about is allowed: %v", err)
	}
	if err := asked(true).Allowed(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := asked(false).Allowed(t.Context()); err != nil {
		t.Fatal(err)
	}
	now = "3"
	asked(true)
}
