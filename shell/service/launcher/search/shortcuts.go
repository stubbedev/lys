package search

import (
	"context"
	"slices"
	"strings"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
)

// RowID names a row of the root across sessions: the source it comes
// from, as launcher.search.providers names it, and its entry's ID, as
// `<source>/<id>`.
type RowID string

// rowIDSeparator parts a RowID's source from its entry's ID.
const rowIDSeparator = "/"

// NewRowID is the RowID of the entry id of source.
func NewRowID(source config.LauncherSearchProvider, id string) RowID {
	return RowID(string(source) + rowIDSeparator + id)
}

// parts are the source and the entry's ID id names; false for text that
// names no source.
func (id RowID) parts() (config.LauncherSearchProvider, string, bool) {
	source, entry, ok := strings.Cut(string(id), rowIDSeparator)
	return config.LauncherSearchProvider(source), entry, ok && source != "" && entry != ""
}

// The config keys the shortcuts are kept in.
const (
	aliasesPath    = "launcher.search.aliases"
	favouritesPath = "launcher.search.favourites"
)

// ConfigWriter saves config values, each write waited for until it is
// saved or refused.
type ConfigWriter interface {
	Write(ctx context.Context, writes []config.Write) error
}

// Shortcuts are the rows named at the root: an alias puts its row first
// when typed exactly, and the favourites lead an empty query, in their
// order. Each row's actions panel sets them, saved through the config.
// They are read and changed on the engine goroutine only.
type Shortcuts struct {
	aliases    []config.LauncherAlias
	favourites []RowID
	config     ConfigWriter
}

// NewShortcuts are aliases and favourites, changes saved through w (nil
// offers no change).
func NewShortcuts(aliases []config.LauncherAlias, favourites []string, w ConfigWriter) *Shortcuts {
	s := &Shortcuts{aliases: slices.Clone(aliases), config: w, favourites: make([]RowID, len(favourites))}
	for i, f := range favourites {
		s.favourites[i] = RowID(f)
	}
	return s
}

// aliased is the row query names by an alias, typed whole, whatever its
// case and the space around it.
func (s *Shortcuts) aliased(query string) (RowID, bool) {
	query = strings.TrimSpace(query)
	if query == "" {
		return "", false
	}
	for _, a := range s.aliases {
		if strings.EqualFold(a.Alias, query) {
			return RowID(a.Row), true
		}
	}
	return "", false
}

// aliasOf is id's alias, "" for none.
func (s *Shortcuts) aliasOf(id RowID) string {
	if i := slices.IndexFunc(s.aliases, func(a config.LauncherAlias) bool { return RowID(a.Row) == id }); i >= 0 {
		return s.aliases[i].Alias
	}
	return ""
}

// actions are what a row's actions panel offers to name id, titled
// title: set or remove its alias, add it to the favourites or take it
// out, and move it among them. None without a config to save to.
func (s *Shortcuts) actions(id RowID, title string) []Action {
	if s.config == nil {
		return nil
	}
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
func (s *Shortcuts) aliasLevel(id RowID, title string) *Level {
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
func withoutAlias(aliases []config.LauncherAlias, id RowID, alias string) []config.LauncherAlias {
	return slices.DeleteFunc(slices.Clone(aliases), func(a config.LauncherAlias) bool {
		return RowID(a.Row) == id || alias != "" && strings.EqualFold(a.Alias, alias)
	})
}

// swapped is ids with i and j swapped.
func swapped(ids []RowID, i, j int) []RowID {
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
func (s *Shortcuts) keepFavourites(ctx context.Context, favourites []RowID) Outcome {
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
