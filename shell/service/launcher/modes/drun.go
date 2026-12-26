package modes

import (
	"context"
	"fmt"
	"log"
	"slices"
	"strings"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/desktopentry"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/opener"
	"github.com/stubbedev/lys/desktop/pango"
	"github.com/stubbedev/lys/desktop/shlex"
	"github.com/stubbedev/lys/desktop/spawn"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/shell/service/launcher"
)

// DrunField is a desktop-entry field fed to the matcher
// (-drun-match-fields).
type DrunField uint8

// drun match fields.
const (
	DrunFieldName DrunField = iota
	DrunFieldGeneric
	DrunFieldExec
	DrunFieldCategories
	DrunFieldComment
	DrunFieldKeywords
)

// AllDrunFields is -drun-match-fields all.
var AllDrunFields = []DrunField{
	DrunFieldName, DrunFieldGeneric, DrunFieldExec, DrunFieldCategories, DrunFieldComment, DrunFieldKeywords,
}

// DrunConfig is drun's knobs (rofi's -drun-* family).
type DrunConfig struct {
	// Spawner starts what the mode runs.
	Spawner *spawn.Spawner
	// Categories shows only apps in these categories (empty = all).
	Categories []string
	// ExcludeCategories hides apps in these.
	ExcludeCategories []string
	MatchFields       []DrunField
	// DisplayFormat is the row template over {name} {generic} {exec}
	// {categories} {comment}, [..] optional.
	DisplayFormat string
	// ShowActions adds desktop actions as rows.
	ShowActions bool
	// URLLauncher opens Type=Link entries; empty is the built-in opener.
	URLLauncher string
	// Terminal runs Terminal=true apps (launcher.FindTerminal).
	Terminal   launcher.TerminalFinder
	MaxHistory uint32
	// FallbackIcon is the icon for entries naming none
	// (-application-fallback-icon); empty is no icon.
	FallbackIcon    string
	IgnoredPrefixes []string
	// Locales are the locales the entries' names are read for, most
	// specific first.
	Locales []string
}

// DefaultDrunConfig is the drun mode without any flag or config,
// starting what it runs through sp, a terminal app in the terminal term
// finds.
func DefaultDrunConfig(sp *spawn.Spawner, term launcher.TerminalFinder) DrunConfig {
	return DrunConfig{
		Spawner:       sp,
		Terminal:      term,
		MatchFields:   []DrunField{DrunFieldName, DrunFieldGeneric, DrunFieldExec, DrunFieldCategories, DrunFieldKeywords},
		DisplayFormat: "{name} [<span weight='light' size='small'><i>({generic})</i></span>]",
		MaxHistory:    25,
	}
}

// drunEntry is what a row launches: an app (or one of its actions), or
// a link.
type drunEntry struct {
	desktopID string
	action    string
	app       *desktopentry.App
	url       string
	isLink    bool
}

// shownName is the entry as a message names it: its app's name, or
// the link it opens.
func (e drunEntry) shownName() string {
	if e.app != nil {
		return e.app.DisplayName()
	}
	return e.url
}

type drunRow struct {
	item  launcher.Item
	entry drunEntry
}

// Drun launches applications from desktop entries.
type Drun struct {
	cfg     DrunConfig
	history *launcher.History
	entries []drunEntry
	// dirs is the application search path (tests point it elsewhere).
	dirs []string
	// desktops are the current desktops, which decide the apps shown.
	desktops []string
	resolve  func() opener.Resolver
}

// NewDrun builds the mode, opening a link with the default app resolve
// gives; a nil history disables frecency and recording.
func NewDrun(cfg DrunConfig, history *launcher.History, resolve func() opener.Resolver) *Drun {
	return &Drun{cfg: cfg, history: history, dirs: desktopentry.ApplicationDirs(xdg.OS), desktops: desktopentry.CurrentDesktops(xdg.OS), resolve: resolve}
}

// Name is "drun".
func (*Drun) Name() string { return config.LauncherModeDrun }

func (d *Drun) record(id string) {
	if IsIgnored(id, d.cfg.IgnoredPrefixes) || d.history == nil {
		return
	}
	if err := d.history.Record(config.LauncherModeDrun, id, d.cfg.MaxHistory); err != nil {
		log.Printf("launcher: drun history record failed: %v", err)
	}
}

func (d *Drun) launch(e drunEntry) error {
	switch {
	case e.isLink:
		return d.openLink(e.url)
	case e.action != "":
		return e.app.LaunchAction(e.action, launcher.AppContext(d.cfg.Spawner, d.cfg.Terminal, ""))
	}
	return e.app.Launch(launcher.AppContext(d.cfg.Spawner, d.cfg.Terminal, ""))
}

// Load lists the apps (and links), frecency first, then by name.
func (d *Drun) Load(context.Context) launcher.ModeState {
	var frecency map[string]float64
	if d.history != nil {
		var err error
		if frecency, err = d.history.Frecency(config.LauncherModeDrun); err != nil {
			log.Printf("launcher: drun history read failed: %v", err)
		}
	}
	installed := desktopentry.Installed(d.dirs, d.cfg.Locales)
	rows := append(d.appRows(installed.Apps), d.linkRows(installed.Links)...)
	slices.SortStableFunc(rows, func(a, b drunRow) int {
		wa, wb := frecency[a.entry.desktopID], frecency[b.entry.desktopID]
		if wa != wb {
			if wb > wa {
				return 1
			}
			return -1
		}
		return strings.Compare(strings.ToLower(a.item.Display), strings.ToLower(b.item.Display))
	})
	items := make([]launcher.Item, len(rows))
	d.entries = make([]drunEntry, len(rows))
	for i, r := range rows {
		items[i], d.entries[i] = r.item, r.entry
	}
	return launcher.ModeState{Items: items, Prompt: config.LauncherModeDrun, MarkupRows: true}
}

// Activate launches the row (recording it); a row that does not launch,
// one that runs in a terminal with none to run it in included, stays open
// and says why. Custom input runs as a command, as rofi's drun does.
func (d *Drun) Activate(ctx context.Context, target launcher.Target, kind launcher.ActivateKind, _ string) launcher.Action {
	if i, ok := target.Row(); ok {
		if int(i) >= len(d.entries) {
			return launcher.ActionNothing{}
		}
		e := d.entries[i]
		if err := d.launch(e); err != nil {
			return failed(d.Load(ctx), RanFailed(e.shownName(), err), fmt.Errorf("launch %s: %w", e.desktopID, err))
		}
		d.record(e.desktopID)
		return launcher.ActionClose{}
	}
	if custom, ok := kind.(launcher.ActivateCustom); ok {
		launcher.RunShell(d.cfg.Spawner, custom.Text)
		return launcher.ActionClose{}
	}
	return launcher.ActionNothing{}
}

// Delete forgets the row's history entry and reloads.
func (d *Drun) Delete(ctx context.Context, index uint32) launcher.Action {
	if d.history == nil || int(index) >= len(d.entries) {
		return launcher.ActionNothing{}
	}
	if err := d.history.Remove(config.LauncherModeDrun, d.entries[index].desktopID); err != nil {
		log.Printf("launcher: drun history delete failed: %v", err)
	}
	return launcher.ActionReload{State: d.Load(ctx)}
}

// RowActions open the row's app, and forget it from the history when
// there is one.
func (d *Drun) RowActions(index uint32) []launcher.RowAction {
	if int(index) >= len(d.entries) {
		return nil
	}
	return withForget(d.history, launcher.RowAction{Label: shelllocale.T("launcher-action-open"), Verb: launcher.ActivateDefault{}})
}

// categoryAllowed is -drun-categories / -drun-exclude-categories.
func categoryAllowed(categories string, cfg DrunConfig) bool {
	var list []string
	for c := range strings.SplitSeq(categories, ";") {
		if c != "" {
			list = append(list, c)
		}
	}
	for _, c := range list {
		if slices.Contains(cfg.ExcludeCategories, c) {
			return false
		}
	}
	if len(cfg.Categories) == 0 {
		return true
	}
	for _, c := range list {
		if slices.Contains(cfg.Categories, c) {
			return true
		}
	}
	return false
}

func (d *Drun) appRows(apps []desktopentry.App) []drunRow {
	var rows []drunRow
	for _, app := range apps {
		if !app.ShouldShow(d.desktops) || !categoryAllowed(app.Categories(), d.cfg) {
			continue
		}
		a := app
		rows = append(rows, drunRow{item: appItem(a, "", d.cfg), entry: drunEntry{desktopID: a.ID, app: &a}})
		if d.cfg.ShowActions {
			for _, action := range a.Actions() {
				rows = append(rows, drunRow{item: appItem(a, action, d.cfg), entry: drunEntry{desktopID: a.ID, action: action, app: &a}})
			}
		}
	}
	return rows
}

func appItem(app desktopentry.App, action string, cfg DrunConfig) launcher.Item {
	name := app.DisplayName()
	if action != "" {
		name += " (" + app.ActionName(action) + ")"
	}
	t := drunText{name: name, generic: app.GenericName(), exec: app.Exec(), categories: app.Categories(), comment: app.Comment()}
	keywords := strings.Join(app.Keywords(), " ")
	display := launcher.Render(cfg.DisplayFormat, launcher.Values(t.vars()))
	item := launcher.Item{
		Display: display,
		MatchText: buildMatchText(cfg.MatchFields, []fieldValue{
			{DrunFieldName, t.name},
			{DrunFieldGeneric, t.generic},
			{DrunFieldExec, t.exec},
			{DrunFieldCategories, t.categories},
			{DrunFieldComment, t.comment},
			{DrunFieldKeywords, keywords},
		}),
		Flags: launcher.FlagMarkup,
	}
	if raw, ok := app.String("Icon"); ok {
		item.Icon = iconSource(raw)
	} else if cfg.FallbackIcon != "" {
		item.Icon = iconSource(cfg.FallbackIcon)
	}
	return item
}

type fieldValue struct {
	field DrunField
	value string
}

func buildMatchText(fields []DrunField, values []fieldValue) string {
	var parts []string
	for _, v := range values {
		if slices.Contains(fields, v.field) && v.value != "" {
			parts = append(parts, v.value)
		}
	}
	return strings.Join(parts, " ")
}

func iconSource(raw string) launcher.Icon {
	if strings.HasPrefix(raw, "/") {
		return launcher.IconFile(raw)
	}
	return launcher.IconName(raw)
}

// linkRows are the Type=Link entries, which rofi shows and opens with
// -drun-url-launcher.
func (d *Drun) linkRows(links []desktopentry.Link) []drunRow {
	var rows []drunRow
	for _, l := range links {
		item := launcher.Item{
			Display:   launcher.Render(d.cfg.DisplayFormat, launcher.Values(map[string]string{"name": pango.Escape(l.Name)})),
			MatchText: l.Name + " " + l.URL,
			Flags:     launcher.FlagMarkup,
		}
		if l.Icon != "" {
			item.Icon = iconSource(l.Icon)
		}
		rows = append(rows, drunRow{item: item, entry: drunEntry{desktopID: l.ID, url: l.URL, isLink: true}})
	}
	return rows
}

// drunText is what an app's row shows of it: its name (with the action's),
// generic name, command line, categories and comment.
type drunText struct {
	name, generic, exec, categories, comment string
}

// vars are the display format's placeholders.
func (t drunText) vars() map[string]string {
	return map[string]string{
		"name": pango.Escape(t.name), "generic": pango.Escape(t.generic), "exec": pango.Escape(t.exec),
		"categories": pango.Escape(t.categories), "comment": pango.Escape(t.comment),
	}
}

func (d *Drun) openLink(url string) error {
	if strings.TrimSpace(d.cfg.URLLauncher) != "" {
		launcher.RunShell(d.cfg.Spawner, d.cfg.URLLauncher+" "+shlex.MustQuote(url))
		return nil
	}
	return d.resolve().Open(url, launcher.AppContext(d.cfg.Spawner, d.cfg.Terminal, ""))
}
