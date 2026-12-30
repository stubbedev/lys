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
	"github.com/stubbedev/lys/agents/tool/files"
)

// kind is a language server that lys, or the user, knows how to start.
type kind struct {
	name string
	// own is one that the user names.
	own     bool
	command []string
	// languages are the ids of the languages it reads, by the ending or the
	// whole name of their files.
	languages map[string]string
	// roots are the files that a project of it has at its top.
	roots []string
	// steers are the files of a project that decide which programs the server
	// runs, or which code it loads.
	steers []string
	env    []string
	// options are sent as it starts, to have it run less of the project.
	options map[string]any
	// settings are what it asks for once it runs, by their sections.
	settings map[string]any
}

const compileCommands = "compile_commands.json"

// rustRunsNothing has rust-analyzer run no code of the project's crates.
var rustRunsNothing = map[string]any{
	"cargo": map[string]any{"buildScripts": map[string]any{"enable": false}}, "procMacro": map[string]any{"enable": false}, "checkOnSave": false,
}

// kinds are those that lys knows, tried in order. The project adds none and changes none.
var kinds = []kind{
	{
		name: "gopls", command: []string{"gopls"},
		languages: map[string]string{".go": "go", "go.mod": "go.mod", "go.work": "go.work"},
		roots:     []string{"go.work", "go.mod"}, steers: []string{"go.work", "go.mod"},
		env: []string{"GOTOOLCHAIN=local"},
	},
	{
		name: "rust-analyzer", command: []string{"rust-analyzer"},
		languages: map[string]string{".rs": "rust"},
		roots:     []string{"Cargo.toml"},
		steers:    []string{"Cargo.toml", ".cargo/config.toml", ".cargo/config", "rust-toolchain.toml", "rust-toolchain"},
		options:   rustRunsNothing, settings: map[string]any{"rust-analyzer": rustRunsNothing},
	},
	{
		name: "clangd", command: []string{"clangd"},
		languages: map[string]string{".c": "c", ".h": "c", ".cc": "cpp", ".cpp": "cpp", ".cxx": "cpp", ".hh": "cpp", ".hpp": "cpp", ".m": "objective-c", ".mm": "objective-cpp"},
		roots:     []string{compileCommands, "compile_flags.txt", ".clangd", "CMakeLists.txt", "meson.build", "Makefile"},
		steers:    []string{compileCommands, "build/" + compileCommands, "compile_flags.txt", ".clangd"},
	},
	{
		name: "typescript-language-server", command: []string{"typescript-language-server", "--stdio"},
		languages: map[string]string{
			".ts": "typescript", ".mts": "typescript", ".cts": "typescript", ".tsx": "typescriptreact",
			".js": "javascript", ".mjs": "javascript", ".cjs": "javascript", ".jsx": "javascriptreact",
		},
		roots:   []string{"tsconfig.json", "jsconfig.json", "package.json"},
		steers:  []string{"tsconfig.json", "jsconfig.json", "package.json", "node_modules/typescript/lib/tsserver.js", "node_modules/typescript/lib/_tsserver.js", "node_modules/typescript/lib/typescript.js"},
		options: map[string]any{"disableAutomaticTypingAcquisition": true},
	},
	{
		name: "pyright", command: []string{"pyright-langserver", "--stdio"},
		languages: map[string]string{".py": "python", ".pyi": "python"},
		roots:     []string{"pyproject.toml", "pyrightconfig.json", "setup.py", "setup.cfg", "requirements.txt"},
		steers:    []string{"pyproject.toml", "pyrightconfig.json"},
	},
	{
		name: "zls", command: []string{"zls"},
		languages: map[string]string{".zig": "zig"},
		roots:     []string{"build.zig"}, steers: []string{"build.zig", "build.zig.zon", "zls.json"},
	},
	{
		name: "lua-language-server", command: []string{"lua-language-server"},
		languages: map[string]string{".lua": "lua"},
		roots:     []string{".luarc.json", ".luarc.jsonc"}, steers: []string{".luarc.json", ".luarc.jsonc"},
	},
	{
		name: "shell-lsp", command: []string{"shell-lsp"},
		languages: map[string]string{".sh": "shellscript", ".bash": "shellscript", ".zsh": "shellscript", "justfile": "just", "Dockerfile": "dockerfile", "Containerfile": "dockerfile"},
	},
}

func (k kind) language(path string) (string, bool) {
	if id, ok := k.languages[filepath.Base(path)]; ok {
		return id, true
	}
	id, ok := k.languages[strings.ToLower(filepath.Ext(path))]
	return id, ok
}

// kindOf is the server among kinds for the file at path.
func kindOf(kinds []kind, path string) (kind, error) {
	for _, k := range kinds {
		if _, ok := k.language(path); ok {
			return k, nil
		}
	}
	names := make([]string, len(kinds))
	for i, k := range kinds {
		names[i] = k.name
	}
	return kind{}, fmt.Errorf("no language server is known for %s; there are %s", filepath.Base(path), strings.Join(names, ", "))
}

// rootOf is the directory of the project of path that k works in: the
// nearest one with a file of its roots, no higher than the workspace, and
// else the workspace.
func (k kind) rootOf(workspace, path string) string {
	for dir := filepath.Dir(path); files.Within(workspace, dir); dir = filepath.Dir(dir) {
		if slices.ContainsFunc(k.roots, func(name string) bool {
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
	paths := steer.Upwards(workspace, root, k.steers)
	started := fmt.Sprintf("%q %q", program, k.command[1:])
	if k.own {
		said, err := json.Marshal([]any{k.options, k.settings})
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
	path, err := process.Find(k.command[0], workspace, env)
	if err != nil {
		return "", fmt.Errorf("%s is not installed", k.name)
	}
	for _, runs := range append(steer.Named(workspace, k.command[1:]), path) {
		switch part, err := steer.OfProject(workspace, runs); {
		case err != nil:
			return "", fmt.Errorf("find %s: %w", k.name, err)
		case part:
			return "", fmt.Errorf("%s is part of the project, and only an installed one is started", runs)
		}
	}
	return path, nil
}
