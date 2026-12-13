package thumbnail

import (
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/xdg"

	"github.com/stubbedev/lys/desktop/mime"
)

func cacheEnv(cache string) xdg.Env {
	return func(name string) string {
		if name == "XDG_CACHE_HOME" {
			return cache
		}
		return ""
	}
}

func configIn(cache string) Config {
	return Defaults(cacheEnv(cache), mime.Load(xdg.OS.DataSearchPath()))
}

func (c Config) helper(path string) Config { c.DocumentHelper = path; return c }

func (c Config) timeout(d time.Duration) Config { c.RunTimeout = d; return c }

func (c Config) budget(b *Budget) Config { c.Budget = b; return c }

func (c Config) db(db *mime.Database) Config { c.MIME = db; return c }

func TestAConfigMissingWhatItMustHaveIsRefused(t *testing.T) {
	full := configIn(t.TempDir())
	for name, cfg := range map[string]Config{
		"no budget":      full.budget(nil),
		"no run timeout": full.timeout(0),
		"no database":    full.db(nil),
		"no environment": {Budget: full.Budget, RunTimeout: full.RunTimeout, MIME: full.MIME, Now: full.Now},
		"no clock":       {Budget: full.Budget, RunTimeout: full.RunTimeout, MIME: full.MIME, Env: full.Env},
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%s: New accepted it", name)
				}
			}()
			New(cfg)
		}()
	}
	if New(full) == nil {
		t.Error("a full config made no Thumbnailer")
	}
}
