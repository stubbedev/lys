package process

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

// Find is the path of the program called name on the PATH in env. A name with
// a slash is a path from dir.
func Find(name, dir string, env []string) (string, error) {
	if strings.ContainsRune(name, filepath.Separator) {
		if !filepath.IsAbs(name) {
			name = filepath.Join(dir, name)
		}
		return exec.LookPath(name)
	}
	for _, in := range filepath.SplitList(Variable(env, "PATH")) {
		if !filepath.IsAbs(in) {
			continue
		}
		if path, err := exec.LookPath(filepath.Join(in, name)); err == nil {
			return path, nil
		}
	}
	return "", fmt.Errorf("%w: %s", exec.ErrNotFound, name)
}

// Variable is what name is set to in env, "" for nothing.
func Variable(env []string, name string) string {
	for _, v := range slices.Backward(env) {
		if value, ok := strings.CutPrefix(v, name+"="); ok {
			return value
		}
	}
	return ""
}
