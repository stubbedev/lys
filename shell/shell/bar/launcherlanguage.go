package bar

import (
	"context"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	libi18n "github.com/stubbedev/lys/lib/i18n"
	"github.com/stubbedev/lys/lib/xdg"
	timeclock "github.com/stubbedev/lys/shell/internal/clock"
	"github.com/stubbedev/lys/shell/service/dictionary"
	"github.com/stubbedev/lys/shell/service/launcher/search"
	"github.com/stubbedev/lys/shell/service/spell"
	"github.com/stubbedev/lys/shell/service/translate"
)

// shelfLife is how long after they were last asked for the dictionaries
// are kept: across a few openings of the panel, not for the session.
const shelfLife = 5 * time.Minute

// kept is a value opened the first time it is asked for under a key and
// kept until it is asked for under another, or not at all for shelfLife:
// the dictionaries, read once across the panel's sessions and again only
// when the configuration names others or they were let go. Askers
// meanwhile wait for the one opening, and may read on in a value let go.
type kept[T any] struct {
	clock timeclock.Clock

	mu    sync.Mutex
	key   string
	value T
	// lease is nil while nothing is held.
	lease *lease
}

// lease is one asker's claim on a kept value.
type lease struct{ stop func() bool }

// get is the value kept under key, opened now when there is none.
func (k *kept[T]) get(key string, open func() T) T {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.lease != nil {
		k.lease.stop()
	}
	if k.lease == nil || k.key != key {
		k.value, k.key = open(), key
	}
	claim := &lease{}
	claim.stop = k.clock.AfterFunc(shelfLife, func() { k.expire(claim) })
	k.lease = claim
	return k.value
}

// expire lets the value go, unless it was asked for since claim was made.
func (k *kept[T]) expire(claim *lease) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.lease != claim {
		return
	}
	var none T
	k.value, k.lease = none, nil
}

// languageShelves keep the spelling dictionaries and the offline
// dictionaries the panel reads, found in the environment env names.
type languageShelves struct {
	env      xdg.Env
	home     string
	spellers kept[[]search.Speller]
	books    kept[[]search.DefinitionBook]
}

func newLanguageShelves(env xdg.Env, home string, clock timeclock.Clock) *languageShelves {
	return &languageShelves{
		env: env, home: home,
		spellers: kept[[]search.Speller]{clock: clock},
		books:    kept[[]search.DefinitionBook]{clock: clock},
	}
}

// spellingLanguages are the languages spelling checks: those
// configured, else the session's.
func spellingLanguages(configured []string, getenv func(string) string) []string {
	if len(configured) > 0 {
		return configured
	}
	return libi18n.Languages(getenv)
}

// spellersFor opens the installed Hunspell dictionaries of the
// languages configured, else of those getenv names, when first asked:
// those that open; what does not is said in the log.
func (s *languageShelves) spellersFor(configured []string, getenv func(string) string) search.Spellers {
	return func(context.Context) []search.Speller {
		langs := spellingLanguages(configured, getenv)
		return s.spellers.get(strings.Join(langs, "\x00"), func() []search.Speller {
			installed, err := spell.List(spell.SearchDirs(s.env))
			if err != nil {
				log.Printf("launcher: spelling dictionaries: %v", err)
			}
			var out []search.Speller
			for _, d := range spell.Find(installed, langs) {
				dict, err := spell.Open(d)
				if err != nil {
					log.Printf("launcher: spelling dictionary %s: %v", d.Name, err)
					continue
				}
				out = append(out, dict)
			}
			if len(out) == 0 {
				log.Printf("launcher: no Hunspell dictionary installed for %q: spell suggests nothing", langs)
			}
			return out
		})
	}
}

// definitionBooks opens the installed dictd and StarDict dictionaries,
// those that open; what does not is said in the log.
func (s *languageShelves) definitionBooks(context.Context) []search.DefinitionBook {
	return s.books.get("", func() []search.DefinitionBook {
		sources, err := dictionary.Find(dictionary.SearchDirs(s.env, s.home))
		if err != nil {
			log.Printf("launcher: offline dictionaries: %v", err)
		}
		var out []search.DefinitionBook
		for _, src := range sources {
			b, err := dictionary.Open(src)
			if err != nil {
				log.Printf("launcher: offline dictionary %s: %v", src.Name, err)
				continue
			}
			out = append(out, b)
		}
		return out
	})
}

// translatorFor is the configured translation server, nil while none is
// configured or its address is one the text would cross the network to
// in the clear, which is said in the log.
func translatorFor(cfg config.LauncherTranslateConfig, client *http.Client) search.Translator {
	if cfg.URL == "" {
		return nil
	}
	key, unset := config.ResolveSecret(cfg.APIKey)
	if unset != "" {
		log.Print("launcher: no translation: the translation API key's environment variable is not set")
		return nil
	}
	c, err := translate.New(cfg.URL, key, client)
	if err != nil {
		log.Printf("launcher: no translation: %v", err)
		return nil
	}
	return c
}
