package bar

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/desktop/mime"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/shell/service/fileindex"
)

// The content index opens only while its sources read something, opens
// again once what they read changes, and closes with the panel.
func TestTheContentIndexOpensForWhatItsSourcesRead(t *testing.T) {
	home := t.TempDir()
	cache := filepath.Join(home, "cache")
	getenv := func(name string) string {
		switch name {
		case "HOME":
			return home
		case xdg.CacheHomeEnv:
			return cache
		}
		return ""
	}
	types := mime.Load(nil)
	cfg := config.Defaults()
	cfg.Launcher.Search.Providers = []config.LauncherSearchProvider{config.SearchFiles, config.SearchFileContents}
	c := &launcherContent{}
	t.Cleanup(c.close)
	if got := c.get(cfg, getenv, home, types); got != nil {
		t.Fatal("an index opened with no content roots and no screenshot text")
	}
	cfg.Launcher.Search.ContentRoots = []string{"~/Documents"}
	first := c.get(cfg, getenv, home, types)
	if first == nil || c.current.Load() == nil {
		t.Fatal("no index for a content root")
	}
	if _, err := os.Stat(filepath.Join(cache, identity.Name, "content-index.db")); err != nil {
		t.Errorf("the index is not under the cache directory: %v", err)
	}
	c.Touched(fileindex.Touched{All: true})
	if again := c.get(cfg, getenv, home, types); again != first {
		t.Error("the same config opened the index again")
	}
	if none := c.get(cfg, getenv, home, nil); none != nil || c.current.Load() != nil {
		t.Error("an index opened without a MIME database to tell formats by")
	}
	c.close()
	c.Touched(fileindex.Touched{All: true})
}
