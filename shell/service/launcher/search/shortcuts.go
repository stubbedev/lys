package search

import (
	"context"
	"slices"
	"strings"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"

	"github.com/stubbedev/lys/shell/service/launcher/rowid"
)

// The config keys the shortcuts are kept in.
const (
	aliasesPath    = "launcher.search.aliases"
	favouritesPath = "launcher.search.favourites"
	// HotkeysPath is where the rows a key runs are kept, and the setting
	// Settings records their keys at.
	HotkeysPath = "launcher.search.hotkeys"
)

// ConfigWriter saves config values, each write waited for until it is
// saved or refused.
type ConfigWriter interface {
	Write(ctx context.Context, writes []config.Write) error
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
	s := &Shortcuts{
		aliases: slices.Clone(cfg.Aliases), hotkeys: slices.Clone(cfg.Hotkeys), config: w, openHotkeys: openHotkeys,
		favourites: make([]rowid.ID, len(cfg.Favourites)),
	}
	for i, f := range cfg.Favourites {
		s.favourites[i] = rowid.ID(f)
	}
	return s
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
	out := []Action{{Title: i18n.T("launcher-action-set-alias"), Icon: "ld-hash-symbolic", Run: func(context.Context) Outcome {
		return Push{Level: s.aliasLevel(id, title)}
	}}}
	if alias := s.aliasOf(id); alias != "" {
		out = append(out, Action{Title: i18n.T("launcher-action-remove-alias", i18n.Str("alias", alias)), Icon: "ld-x-symbolic", Run: func(ctx context.Context) Outcome {
			return s.keepAliases(ctx, withoutAlias(s.aliases, id, ""), "")
		}})
	}
	at := slices.Index(s.favourites, id)
	if at < 0 {
		return append(out, Action{Title: i18n.T("launcher-action-add-favourite"), Icon: "ld-bookmark-symbolic", Run: func(ctx context.Context) Outcome {
			return s.keepFavourites(ctx, append(slices.Clone(s.favourites), id))
		}})
	}
	out = append(out, Action{Title: i18n.T("launcher-action-remove-favourite"), Icon: "ld-x-symbolic", Run: func(ctx context.Context) Outcome {
		return s.keepFavourites(ctx, slices.Delete(slices.Clone(s.favourites), at, at+1))
	}})
	if at > 0 {
		out = append(out, Action{Title: i18n.T("launcher-action-favourite-up"), Icon: "ld-arrow-up-symbolic", Run: func(ctx context.Context) Outcome {
			return s.keepFavourites(ctx, swapped(s.favourites, at, at-1))
		}})
	}
	if at < len(s.favourites)-1 {
		out = append(out, Action{Title: i18n.T("launcher-action-favourite-down"), Icon: "ld-arrow-down-symbolic", Run: func(ctx context.Context) Outcome {
			return s.keepFavourites(ctx, swapped(s.favourites, at, at+1))
		}})
	}
	return out
}

// aliasLevel takes the alias of id, titled title, as typed: Enter keeps
// it, in place of the one it had and of the row the alias named before.
func (s *Shortcuts) aliasLevel(id rowid.ID, title string) *Level {
	return &Level{
		Title: i18n.T("launcher-alias-title", i18n.Str("row", title)), Placeholder: i18n.T("launcher-alias-placeholder"),
		Query: s.aliasOf(id), SubmitTitle: i18n.T("launcher-action-set-alias"),
		Submit: func(ctx context.Context, text string) Outcome {
			alias := strings.TrimSpace(text)
			if alias == "" {
				return Stay{Message: i18n.T("launcher-alias-empty")}
			}
			return s.keepAliases(ctx, append(withoutAlias(s.aliases, id, alias), config.LauncherAlias{Alias: alias, Row: string(id)}), alias)
		},
	}
}

// withoutAlias is aliases less id's and any other spelling alias.
func withoutAlias(aliases []config.LauncherAlias, id rowid.ID, alias string) []config.LauncherAlias {
	return slices.DeleteFunc(slices.Clone(aliases), func(a config.LauncherAlias) bool {
		return rowid.ID(a.Row) == id || alias != "" && strings.EqualFold(a.Alias, alias)
	})
}

// swapped is ids with i and j swapped.
func swapped(ids []rowid.ID, i, j int) []rowid.ID {
	out := slices.Clone(ids)
	out[i], out[j] = out[j], out[i]
	return out
}

// keepAliases saves aliases and, once saved, goes back to the root with
// query typed.
func (s *Shortcuts) keepAliases(ctx context.Context, aliases []config.LauncherAlias, query string) Outcome {
	value := make([]any, len(aliases))
	for i, a := range aliases {
		value[i] = map[string]any{"alias": a.Alias, "row": a.Row}
	}
	if err := s.config.Write(ctx, []config.Write{{Path: aliasesPath, Value: value}}); err != nil {
		return failed(i18n.T("launcher-action-set-alias"), err)
	}
	s.aliases = aliases
	return RootQuery{Text: query}
}

// keepFavourites saves favourites and, once saved, goes back to the
// root, where they lead.
func (s *Shortcuts) keepFavourites(ctx context.Context, favourites []rowid.ID) Outcome {
	value := make([]any, len(favourites))
	for i, f := range favourites {
		value[i] = string(f)
	}
	if err := s.config.Write(ctx, []config.Write{{Path: favouritesPath, Value: value}}); err != nil {
		return failed(i18n.T("launcher-favourites-save"), err)
	}
	s.favourites = favourites
	return RootQuery{}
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
	return []Action{{Title: i18n.T(key), Icon: "ld-keyboard-symbolic", Run: func(ctx context.Context) Outcome {
		return s.keepHotkey(ctx, id, title)
	}}}
}

// hasHotkey reports a row with a hotkey.
func (s *Shortcuts) hasHotkey(id rowid.ID) bool {
	return slices.ContainsFunc(s.hotkeys, func(h config.LauncherHotkey) bool { return rowid.ID(h.Row) == id })
}

// keepHotkey saves id, titled title, among the hotkeys unless it is one
// already, then closes and opens Settings on them.
func (s *Shortcuts) keepHotkey(ctx context.Context, id rowid.ID, title string) Outcome {
	if !s.hasHotkey(id) {
		hotkeys := append(slices.Clone(s.hotkeys), config.LauncherHotkey{Row: string(id), Title: title})
		value := make([]any, len(hotkeys))
		for i, h := range hotkeys {
			value[i] = map[string]any{"row": h.Row, "title": h.Title}
		}
		if err := s.config.Write(ctx, []config.Write{{Path: HotkeysPath, Value: value}}); err != nil {
			return failed(i18n.T("launcher-hotkeys-save"), err)
		}
		s.hotkeys = hotkeys
	}
	return CloseThen{Run: s.openHotkeys}
}
