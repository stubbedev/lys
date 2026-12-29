package gitignore

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestWalkGoesThroughWhatGitTracks(t *testing.T) {
	root := t.TempDir()
	for name, text := range map[string]string{
		".gitignore": "*.log\n/out/\n", ".git/config": "", "a.go": "", "a.log": "", "out/b": "", "sub/.gitignore": "c\n", "sub/c": "", "sub/d": "",
	} {
		path := filepath.Join(root, name)
		if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o700), os.WriteFile(path, []byte(text), 0o600)); err != nil {
			t.Fatal(err)
		}
	}
	enough := errors.New("enough")
	for name, tc := range map[string]struct {
		which Which
		most  int
		want  []string
		err   error
	}{
		"tracked": {Tracked, 9, []string{".gitignore", "a.go", "sub/.gitignore", "sub/d"}, nil},
		"all":     {All, 9, []string{".gitignore", "a.go", "a.log", "out/b", "sub/.gitignore", "sub/c", "sub/d"}, nil},
		"ended":   {Tracked, 1, []string{".gitignore"}, enough},
	} {
		var got []string
		err := Walk(t.Context(), root, tc.which, func(path string) error {
			if len(got) == tc.most {
				return enough
			}
			below, err := filepath.Rel(root, path)
			got = append(got, below)
			return err
		}, func(dir string) { t.Errorf("%s is not read", dir) })
		if !errors.Is(err, tc.err) || !slices.Equal(got, tc.want) {
			t.Errorf("%s: %q, %v", name, got, err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := Walk(ctx, root, All, func(string) error { return nil }, func(string) {}); !errors.Is(err, context.Canceled) {
		t.Errorf("after it was cancelled: %v", err)
	}
}
