package configtest

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/configfile"
	"github.com/stubbedev/lys/desktop/identity"
)

// Saved is the configuration that files are, by their names in the folder of
// all configurations.
func Saved(t testing.TB, files map[string]string) *config.Service {
	t.Helper()
	home := t.TempDir()
	for name, text := range files {
		path := filepath.Join(home, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return config.Load(filepath.Join(home, identity.Name), config.DiscardDiagnostics)
}

// Main is the configuration whose main file is text.
func Main(t testing.TB, text string) *config.Service {
	t.Helper()
	return Saved(t, map[string]string{identity.Name + "/" + configfile.Main: text})
}
