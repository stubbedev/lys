package search

import (
	"context"
	"slices"
	"strings"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/shell/service/launcher/rowid"
)

// The config keys the shortcuts are kept in.
const (
	aliasesPath    = "launcher.search.aliases"
	favouritesPath = "launcher.search.favourites"
)

// ConfigWriter makes a config change and returns once it is saved or
// refused.
type ConfigWriter interface {
	Write(ctx context.Context, change config.Change) error
}

// Shortcuts are the rows named at the root: an alias puts its row first
// when typed exactly, the favourites lead an empty query, in their
// order, and a hotkey runs its row from anywhere. Each row's actions
// panel sets them, saved through the config. They are read and changed
// on the engine goroutine only.
type Shortcuts struct {
	aliases    []config.LauncherAlias
	favourites []rowid.ID
	hotkeys    []config.LauncherHotkey
	config     ConfigWriter
	// openHotkeys opens Settings on the hotkeys, where a key is recorded.
	openHotkeys func()
}

// NewShortcuts are the aliases, favourites and hotkeys cfg names, changes
// saved through w (nil offers no change); openHotkeys opens Settings on
// the hotkeys, nil offering none to set.
func NewShortcuts(cfg config.LauncherSearchConfig, w ConfigWriter, openHotkeys func()) *Shortcuts {
	return &Shortcuts{
		aliases: slices.Clone(cfg.Aliases), hotkeys: slices.Clone(cfg.Hotkeys), favourites: rowIDs(cfg.Favourites),
		config: w, openHotkeys: openHotkeys,
	}
}

// aliased is the row query names by an alias, typed whole, whatever its
// case and the space around it.
func (s *Shortcuts) aliased(query string) (rowid.ID, bool) {
	query = strings.TrimSpace(query)
	if query == "" {
		return "", false
	}
	for _, a := range s.aliases {
		if strings.EqualFold(a.Alias, query) {
			return rowid.ID(a.Row), true
		}
	}
	return "", false
}

// aliasOf is id's alias, "" for none.
func (s *Shortcuts) aliasOf(id rowid.ID) string {
	if i := slices.IndexFunc(s.aliases, func(a config.LauncherAlias) bool { return rowid.ID(a.Row) == id }); i >= 0 {
		return s.aliases[i].Alias
	}
	return ""
}

// actions are what a row's actions panel offers to name id, titled
// title: set or remove its alias, add it to the favourites or take it
// out, move it among them, and set its hotkey. None without a config to
// save to.
func (s *Shortcuts) actions(id rowid.ID, title string) []Action {
	if s.config == nil {
		return nil
	}
	return append(s.favouriteActions(id, title), s.hotkeyActions(id, title)...)
}

// favouriteActions are the alias's and favourites' actions of id.
func (s *Shortcuts) favouriteActions(id rowid.ID, title string) []Action {
	out := []Action{{Title: shelllocale.T("launcher-action-set-alias"), Icon: symbolic.Hash, Run: func(context.Context) Outcome {
		return Push{Level: s.aliasLevel(id, title)}
	}}}
	if alias := s.aliasOf(id); alias != "" {
		out = append(out, Action{Title: shelllocale.T("launcher-action-remove-alias", i18n.Str("alias", alias)), Icon: symbolic.Close, Run: func(ctx context.Context) Outcome {
			return s.keepAliases(ctx, "", func(now []config.LauncherAlias) []config.LauncherAlias { return withoutAlias(now, id, "") })
		}})
	}
	at := slices.Index(s.favourites, id)
	if at < 0 {
		return append(out, Action{Title: shelllocale.T("launcher-action-add-favourite"), Icon: symbolic.Bookmark, Run: func(ctx context.Context) Outcome {
			return s.keepFavourites(ctx, func(now []string) []string { return with(now, id) })
		}})
	}
	out = append(out, Action{Title: shelllocale.T("launcher-action-remove-favourite"), Icon: symbolic.Close, Run: func(ctx context.Context) Outcome {
		return s.keepFavourites(ctx, func(now []string) []string { return without(now, id) })
	}})
	if at > 0 {
		out = append(out, Action{Title: shelllocale.T("launcher-action-favourite-up"), Icon: symbolic.ArrowUp, Run: func(ctx context.Context) Outcome {
			return s.keepFavourites(ctx, func(now []string) []string { return moved(now, id, -1) })
		}})
	}
	if at < len(s.favourites)-1 {
		out = append(out, Action{Title: shelllocale.T("launcher-action-favourite-down"), Icon: symbolic.ArrowDown, Run: func(ctx context.Context) Outcome {
			return s.keepFavourites(ctx, func(now []string) []string { return moved(now, id, 1) })
		}})
	}
	return out
}

// aliasLevel takes the alias of id, titled title, as typed: Enter keeps
// it, in place of the one it had and of the row the alias named before.
func (s *Shortcuts) aliasLevel(id rowid.ID, title string) *Level {
	return &Level{
		Title: shelllocale.T("launcher-alias-title", i18n.Str("row", title)), Placeholder: shelllocale.T("launcher-alias-placeholder"),
		Query: s.aliasOf(id), SubmitTitle: shelllocale.T("launcher-action-set-alias"),
		Submit: func(ctx context.Context, text string) Outcome {
			alias := strings.TrimSpace(text)
			if alias == "" {
				return Stay{Message: shelllocale.T("launcher-alias-empty")}
			}
			return s.keepAliases(ctx, alias, func(now []config.LauncherAlias) []config.LauncherAlias {
				return append(withoutAlias(now, id, alias), config.LauncherAlias{Alias: alias, Row: string(id)})
			})
		},
	}
}

// withoutAlias is aliases less id's and any other spelling alias.
func withoutAlias(aliases []config.LauncherAlias, id rowid.ID, alias string) []config.LauncherAlias {
	return slices.DeleteFunc(slices.Clone(aliases), func(a config.LauncherAlias) bool {
		return rowid.ID(a.Row) == id || alias != "" && strings.EqualFold(a.Alias, alias)
	})
}

// with is favourites with id, last unless it is among them already.
func with(favourites []string, id rowid.ID) []string {
	if slices.Contains(favourites, string(id)) {
		return favourites
	}
	return append(slices.Clone(favourites), string(id))
}

// without is favourites less id.
func without(favourites []string, id rowid.ID) []string {
	return slices.DeleteFunc(slices.Clone(favourites), func(f string) bool { return rowid.ID(f) == id })
}

// moved is favourites with id by places further on, unless id is not among
// them or already at that end.
func moved(favourites []string, id rowid.ID, by int) []string {
	out := slices.Clone(favourites)
	from := slices.Index(out, string(id))
	if to := from + by; from >= 0 && to >= 0 && to < len(out) {
		out[from], out[to] = out[to], out[from]
	}
	return out
}

// keep saves what next makes of the list the config holds at path, and is
// that list once saved.
func keep[T any](ctx context.Context, w ConfigWriter, path string, in func(*config.LauncherSearchConfig) []T, next func(now []T) []T) ([]T, error) {
	var kept []T
	err := w.Write(ctx, config.Change{Path: path, To: func(cur *config.Config) (any, bool) {
		kept = next(in(&cur.Launcher.Search))
		return config.Encode(kept), true
	}})
	if err != nil {
		return nil, err
	}
	return kept, nil
}

// keepAliases saves what next makes of the aliases and, once saved, goes
// back to the root with query typed.
func (s *Shortcuts) keepAliases(ctx context.Context, query string, next func(now []config.LauncherAlias) []config.LauncherAlias) Outcome {
	kept, err := keep(ctx, s.config, aliasesPath, func(c *config.LauncherSearchConfig) []config.LauncherAlias { return c.Aliases }, next)
	if err != nil {
		return failed(shelllocale.T("launcher-action-set-alias"), err)
	}
	s.aliases = kept
	return RootQuery{Text: query}
}

// keepFavourites saves what next makes of the favourites and, once saved,
// goes back to the root, where they lead.
func (s *Shortcuts) keepFavourites(ctx context.Context, next func(now []string) []string) Outcome {
	kept, err := keep(ctx, s.config, favouritesPath, func(c *config.LauncherSearchConfig) []string { return c.Favourites }, next)
	if err != nil {
		return failed(shelllocale.T("launcher-favourites-save"), err)
	}
	s.favourites = rowIDs(kept)
	return RootQuery{}
}

func rowIDs(names []string) []rowid.ID {
	ids := make([]rowid.ID, len(names))
	for i, name := range names {
		ids[i] = rowid.ID(name)
	}
	return ids
}

// hotkeyActions are Set Hotkey…, or Change Hotkey… for a row with one:
// the row joins the hotkeys, and Settings opens on them, where its key is
// recorded. None without a way to open Settings.
func (s *Shortcuts) hotkeyActions(id rowid.ID, title string) []Action {
	if s.openHotkeys == nil {
		return nil
	}
	key := "launcher-action-set-hotkey"
	if s.hasHotkey(id) {
		key = "launcher-action-change-hotkey"
	}
	return []Action{{Title: shelllocale.T(key), Icon: symbolic.Keyboard, Run: func(ctx context.Context) Outcome {
		return s.keepHotkey(ctx, id, title)
	}}}
}

// hasHotkey reports a row with a hotkey.
func (s *Shortcuts) hasHotkey(id rowid.ID) bool { return hotkeyed(s.hotkeys, id) }

func hotkeyed(hotkeys []config.LauncherHotkey, id rowid.ID) bool {
	return slices.ContainsFunc(hotkeys, func(h config.LauncherHotkey) bool { return rowid.ID(h.Row) == id })
}

// keepHotkey saves id, titled title, among the hotkeys unless it is one
// already, then closes and opens Settings on them.
func (s *Shortcuts) keepHotkey(ctx context.Context, id rowid.ID, title string) Outcome {
	if !s.hasHotkey(id) {
		kept, err := keep(ctx, s.config, config.LauncherHotkeysPath, func(c *config.LauncherSearchConfig) []config.LauncherHotkey { return c.Hotkeys }, func(now []config.LauncherHotkey) []config.LauncherHotkey {
			if hotkeyed(now, id) {
				return now
			}
			return append(slices.Clone(now), config.LauncherHotkey{Row: string(id), Title: title})
		})
		if err != nil {
			return failed(shelllocale.T("launcher-hotkeys-save"), err)
		}
		s.hotkeys = kept
	}
	return CloseThen{Run: s.openHotkeys}
}
