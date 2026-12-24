package config

import (
	"bufio"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/stubbedev/lys/lib/lazy"
)

// Secrets from .env files: `.env` and `.*.env` in the config directory
// load into the environment at startup and on change, and a config
// value of "$NAME" resolves to that variable. A variable already set in
// the environment is never overridden.

// isEnvFile reports whether path names a secrets file (".env",
// ".api.env", ...).
func isEnvFile(path string) bool {
	name := filepath.Base(path)
	return strings.HasPrefix(name, ".") && strings.HasSuffix(name, ".env")
}

func envFiles(dir string) []string {
	var files []string
	if st, err := os.Stat(filepath.Join(dir, ".env")); err == nil && st.Mode().IsRegular() {
		files = append(files, filepath.Join(dir, ".env"))
	}
	matches, _ := filepath.Glob(filepath.Join(dir, ".*.env"))
	files = append(files, matches...)
	sort.Strings(files)
	return files
}

// LoadEnvFiles loads the config directory's .env files, and is how many
// there were.
func LoadEnvFiles(dir string) int {
	files := envFiles(dir)
	for _, path := range files {
		if err := loadEnvFile(path); err != nil {
			log.Printf("config: cannot load env file %s: %v", path, err)
		}
	}
	return len(files)
}

// ReloadEnvFiles is LoadEnvFiles after a change, said in the log.
func ReloadEnvFiles(dir string) {
	if n := LoadEnvFiles(dir); n > 0 {
		log.Printf("config: secrets reloaded (%d files)", n)
	}
}

func loadEnvFile(path string) error {
	f, err := os.Open(path) //nolint:gosec // a .env file in the config dir
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	scan := bufio.NewScanner(f)
	for scan.Scan() {
		key, value, ok := parseEnvLine(scan.Text())
		if !ok {
			continue
		}
		if _, set := os.LookupEnv(key); set {
			continue
		}
		if err := os.Setenv(key, value); err != nil {
			return err
		}
	}
	return scan.Err()
}

// parseEnvLine reads KEY=VALUE, optionally `export`-prefixed, with a
// single- or double-quoted value or a bare one ending at a comment.
func parseEnvLine(line string) (key, value string, ok bool) {
	line = strings.TrimSpace(line)
	if line == "" || strings.HasPrefix(line, "#") {
		return "", "", false
	}
	line = strings.TrimPrefix(line, "export ")
	key, value, ok = strings.Cut(line, "=")
	if !ok {
		return "", "", false
	}
	key = strings.TrimSpace(key)
	value = strings.TrimSpace(value)
	switch {
	case len(value) >= 2 && value[0] == '"' && value[len(value)-1] == '"':
		value = strings.NewReplacer(`\n`, "\n", `\"`, `"`, `\\`, `\`).Replace(value[1 : len(value)-1])
	case len(value) >= 2 && value[0] == '\'' && value[len(value)-1] == '\'':
		value = value[1 : len(value)-1]
	default:
		if i := strings.Index(value, " #"); i >= 0 {
			value = strings.TrimSpace(value[:i])
		}
	}
	return key, value, key != ""
}

var variableReference = lazy.Regexp{Pattern: `^\$[A-Za-z_][A-Za-z0-9_]*$`}

// UnsetVariable is the name of an environment variable that a secret refers
// to and that is not set, "" for a secret that resolved.
type UnsetVariable string

// referredVariable is the environment variable that a secret names, when it is
// that name as "$NAME" and nothing else.
func referredVariable(value string) (name string, ok bool) {
	if !variableReference.Get().MatchString(value) {
		return "", false
	}
	return value[1:], true
}

// ResolveSecret resolves a "$NAME" config value from the environment;
// any other value is literal. An unset variable resolves to nothing, and
// logs a warning without the name, which is a literal secret that happens
// to start with "$" as often as it is a reference.
func ResolveSecret(value string) (resolved string, unset UnsetVariable) {
	name, ref := referredVariable(value)
	if !ref {
		return value, ""
	}
	resolved, ok := os.LookupEnv(name)
	if !ok {
		log.Print("config: a secret's \"$NAME\" environment variable is not set")
		return "", UnsetVariable(name)
	}
	return resolved, ""
}
