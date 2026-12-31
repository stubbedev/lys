package programs

import (
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"github.com/stubbedev/lys/desktop/config"
)

// LanguageServer is one that lys, or the user, knows how to start.
type LanguageServer struct {
	Name string
	// Own is one that the user names.
	Own     bool
	Command []string
	// Languages are the ids of the languages it reads, by the ending or the
	// whole name of their files.
	Languages map[string]string
	// Roots are the files that a project of it has at its top.
	Roots []string
	// Steers are the files of a project that decide which programs the server
	// runs, or which code it loads.
	Steers []string
	Env    []string
	// Options are sent as it starts, to have it run less of the project.
	Options map[string]any
	// Settings are what it asks for once it runs, by their sections.
	Settings map[string]any
}

const compileCommands = "compile_commands.json"

// rustRunsNothing has rust-analyzer run no code of the project's crates.
var rustRunsNothing = map[string]any{
	"cargo": map[string]any{"buildScripts": map[string]any{"enable": false}}, "procMacro": map[string]any{"enable": false}, "checkOnSave": false,
}

// languageServers are those that lys knows, tried in order. The project adds none and changes none.
var languageServers = []LanguageServer{
	{
		Name: "gopls", Command: []string{"gopls"},
		Languages: map[string]string{".go": "go", "go.mod": "go.mod", "go.work": "go.work"},
		Roots:     []string{"go.work", "go.mod"}, Steers: []string{"go.work", "go.mod"},
		Env: []string{"GOTOOLCHAIN=local"},
	},
	{
		Name: "rust-analyzer", Command: []string{"rust-analyzer"},
		Languages: map[string]string{".rs": "rust"},
		Roots:     []string{"Cargo.toml"},
		Steers:    []string{"Cargo.toml", ".cargo/config.toml", ".cargo/config", "rust-toolchain.toml", "rust-toolchain"},
		Options:   rustRunsNothing, Settings: map[string]any{"rust-analyzer": rustRunsNothing},
	},
	{
		Name: "clangd", Command: []string{"clangd"},
		Languages: map[string]string{".c": "c", ".h": "c", ".cc": "cpp", ".cpp": "cpp", ".cxx": "cpp", ".hh": "cpp", ".hpp": "cpp", ".m": "objective-c", ".mm": "objective-cpp"},
		Roots:     []string{compileCommands, "compile_flags.txt", ".clangd", "CMakeLists.txt", "meson.build", "Makefile"},
		Steers:    []string{compileCommands, "build/" + compileCommands, "compile_flags.txt", ".clangd"},
	},
	{
		Name: "typescript-language-server", Command: []string{"typescript-language-server", "--stdio"},
		Languages: map[string]string{
			".ts": "typescript", ".mts": "typescript", ".cts": "typescript", ".tsx": "typescriptreact",
			".js": "javascript", ".mjs": "javascript", ".cjs": "javascript", ".jsx": "javascriptreact",
		},
		Roots:   []string{"tsconfig.json", "jsconfig.json", "package.json"},
		Steers:  []string{"tsconfig.json", "jsconfig.json", "package.json", "node_modules/typescript/lib/tsserver.js", "node_modules/typescript/lib/_tsserver.js", "node_modules/typescript/lib/typescript.js"},
		Options: map[string]any{"disableAutomaticTypingAcquisition": true},
	},
	{
		Name: "pyright", Command: []string{"pyright-langserver", "--stdio"},
		Languages: map[string]string{".py": "python", ".pyi": "python"},
		Roots:     []string{"pyproject.toml", "pyrightconfig.json", "setup.py", "setup.cfg", "requirements.txt"},
		Steers:    []string{"pyproject.toml", "pyrightconfig.json"},
	},
	{
		Name: "zls", Command: []string{"zls"},
		Languages: map[string]string{".zig": "zig"},
		Roots:     []string{"build.zig"}, Steers: []string{"build.zig", "build.zig.zon", "zls.json"},
	},
	{
		Name: "lua-language-server", Command: []string{"lua-language-server"},
		Languages: map[string]string{".lua": "lua"},
		Roots:     []string{".luarc.json", ".luarc.jsonc"}, Steers: []string{".luarc.json", ".luarc.jsonc"},
	},
	{
		Name: "shell-lsp", Command: []string{"shell-lsp"},
		Languages: map[string]string{".sh": "shellscript", ".bash": "shellscript", ".zsh": "shellscript", "justfile": "just", "Dockerfile": "dockerfile", "Containerfile": "dockerfile"},
	},
}

// KnownLanguageServers are those that lys knows, which nobody changes.
func KnownLanguageServers() []LanguageServer { return slices.Clone(languageServers) }

// Language is the id of the language of the file at path, and whether the server
// reads it.
func (k LanguageServer) Language(path string) (string, bool) {
	if id, ok := k.Languages[filepath.Base(path)]; ok {
		return id, true
	}
	id, ok := k.Languages[strings.ToLower(filepath.Ext(path))]
	return id, ok
}

// LanguageServers are those that the user named, and those that lys knows and
// they did not replace.
func LanguageServers(named map[string]config.AgentLanguageServer) ([]LanguageServer, error) {
	if err := Few("servers", len(named)); err != nil {
		return nil, fmt.Errorf("%s: %w", config.AgentLanguageServersPath, err)
	}
	out, readBy := make([]LanguageServer, 0, len(named)+len(languageServers)), map[string]string{}
	for _, name := range slices.Sorted(maps.Keys(named)) {
		k, err := languageServerOf(name, named[name])
		if err := errors.Join(CheckName(name), err); err != nil {
			return nil, fmt.Errorf("read %s.%s: %w", config.AgentLanguageServersPath, name, err)
		}
		for _, file := range slices.Sorted(maps.Keys(k.Languages)) {
			if other, ok := readBy[file]; ok {
				return nil, fmt.Errorf("both %s and %s of %s read %s; leave it to one", other, name, config.AgentLanguageServersPath, file)
			}
			readBy[file] = name
		}
		out = append(out, k)
	}
	for _, k := range languageServers {
		if _, replaced := named[k.Name]; !replaced {
			out = append(out, k)
		}
	}
	return out, nil
}

// languageServerOf is the server c of the user, called name. Of one that lys knows
// what is left out stays as it is known.
func languageServerOf(name string, c config.AgentLanguageServer) (LanguageServer, error) {
	k := LanguageServer{Name: name}
	if i := slices.IndexFunc(languageServers, func(k LanguageServer) bool { return k.Name == name }); i >= 0 {
		k = languageServers[i]
	}
	k.Own = true
	if c.Command != nil {
		k.Command = c.Command
	}
	if c.Languages != nil {
		k.Languages = make(map[string]string, len(c.Languages))
		for file, id := range c.Languages {
			if file == "" || id == "" || strings.ContainsRune(file, filepath.Separator) {
				return k, fmt.Errorf("%q: %q is no ending or name of a file with its language", file, id)
			}
			k.Languages[lookedUp(file)] = id
		}
	}
	if c.Roots != nil {
		for _, file := range c.Roots {
			if !filepath.IsLocal(file) {
				return k, fmt.Errorf("the root %q is no file in a project", file)
			}
		}
		k.Roots, k.Steers = c.Roots, slices.Concat(k.Steers, c.Roots)
	}
	if c.Options != nil {
		k.Options = c.Options
	}
	if c.Settings != nil {
		k.Settings = c.Settings
	}
	if len(k.Languages) == 0 {
		return k, errors.New("it reads no languages")
	}
	if err := CheckCommand(k.Command); err != nil {
		return k, err
	}
	return k, CheckOwn(k.Command)
}

// lookedUp is file as it is looked up: an ending in small letters, or a whole
// name.
func lookedUp(file string) string {
	if strings.HasPrefix(file, ".") && strings.Count(file, ".") == 1 {
		return strings.ToLower(file)
	}
	return file
}
