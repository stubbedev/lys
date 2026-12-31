package lsp

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/stubbedev/lys/agents/internal/process"
	"github.com/stubbedev/lys/agents/internal/steer"
	"github.com/stubbedev/lys/agents/programs"
	"github.com/stubbedev/lys/agents/tool/files"
)

// kind is a language server as a session starts it.
type kind struct{ programs.LanguageServer }

// kindOf is the server among kinds for the file at path.
func kindOf(known []programs.LanguageServer, path string) (kind, error) {
	for _, k := range known {
		if _, ok := k.Language(path); ok {
			return kind{k}, nil
		}
	}
	names := make([]string, len(known))
	for i, k := range known {
		names[i] = k.Name
	}
	return kind{}, fmt.Errorf("no language server is known for %s; there are %s", filepath.Base(path), strings.Join(names, ", "))
}

// rootOf is the directory of the project of path that k works in: the
// nearest one with a file of its roots, no higher than the workspace, and
// else the workspace.
func (k kind) rootOf(workspace, path string) string {
	for dir := filepath.Dir(path); files.Within(workspace, dir); dir = filepath.Dir(dir) {
		if slices.ContainsFunc(k.Roots, func(name string) bool {
			_, err := os.Lstat(filepath.Join(dir, name))
			return err == nil
		}) {
			return dir
		}
		if dir == workspace {
			break
		}
	}
	return workspace
}

// digest is of all that steers the server k in root, up to the workspace.
func (k kind) digest(workspace, root, program string) (string, error) {
	paths := steer.Upwards(workspace, root, k.Steers)
	started := fmt.Sprintf("%q %q", program, k.Command[1:])
	if k.Own {
		said, err := json.Marshal([]any{k.Options, k.Settings})
		if err != nil {
			return "", err
		}
		started += " " + string(said)
		paths = slices.DeleteFunc(paths, isDir)
	}
	return steer.Digest(started, paths)
}

// isDir reports a directory, which the user may name as a root, as .git.
func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// program is where the server is installed. One in the project is not taken,
// and neither is one that is told to run a file of it: that would be code of the
// project.
func (k kind) program(workspace string, env []string) (string, error) {
	path, err := process.Find(k.Command[0], workspace, env)
	if err != nil {
		return "", fmt.Errorf("%s is not installed", k.Name)
	}
	for _, runs := range append(steer.Named(workspace, k.Command[1:]), path) {
		switch part, err := steer.OfProject(workspace, runs); {
		case err != nil:
			return "", fmt.Errorf("find %s: %w", k.Name, err)
		case part:
			return "", fmt.Errorf("%s is part of the project, and only an installed one is started", runs)
		}
	}
	return path, nil
}
