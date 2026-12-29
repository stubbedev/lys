// Package launcher is the launcher surface: a layer-shell overlay per `lysctl launcher` session,
// hosting the service/launcher engine. Sessions arrive over the
// launcher socket; the engine runs on its own goroutine and this
// package only renders and forwards input.
package launcher

import (
	"context"
	"log"
	"slices"
	"strings"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/emoji"
	"github.com/stubbedev/lys/desktop/launchermatch"
	"github.com/stubbedev/lys/desktop/opener"
	"github.com/stubbedev/lys/desktop/shell/launcherview"
	"github.com/stubbedev/lys/desktop/spawn"
	libi18n "github.com/stubbedev/lys/lib/i18n"
	"github.com/stubbedev/lys/lib/xdg"
	engine "github.com/stubbedev/lys/shell/service/launcher"
	"github.com/stubbedev/lys/shell/service/launcher/bindings"
	"github.com/stubbedev/lys/shell/service/launcher/modes"
	"github.com/stubbedev/lys/shell/service/launcher/search"
	"github.com/stubbedev/lys/shell/service/launcheripc"
)

// uiSettings are one session's resolved UI knobs.
type uiSettings struct {
	look launcherview.Look
	// widthOverride is -width, resolved late because percent and chars
	// need the monitor and the font.
	widthOverride *launcheripc.Width
	password      bool
	mesg          *string
	// errorMessage is -e: a message-only dialog.
	errorMessage *string
	filter       *string
	// prompt is -p; modes supply their own otherwise.
	prompt           *string
	displayNames     map[string]string
	keybindings      []config.LauncherBinding
	mouseBindings    []config.LauncherBinding
	hooks            engine.Hooks
	completer        string
	cycle            bool
	autoSelect       bool
	selectRow        *string
	selectedRow      *uint32
	display          launcherview.RowDisplay
	ballotSelected   string
	ballotUnselected string
	dump             bool
}

// sessionSetup is everything the surface needs to run one session.
type sessionSetup struct {
	modes       []engine.Mode
	initialMode int
	matcher     launchermatch.Options
	ui          uiSettings
	history     *engine.History
}

// setupDeps are the shell services a session's modes draw on.
type setupDeps struct {
	clipboard modes.ClipboardHistory
	// vault builds the vault mode (nil: none, so the mode is unknown).
	vault func() engine.Mode
	// openHistory opens the history database (a test seam).
	openHistory func() (*engine.History, error)
	// files is the file index the files mode searches (nil: none, so the
	// mode is unknown).
	files func() modes.FileIndex
	// showItem shows a file in the file manager (engine.ShowItem).
	showItem func(ctx context.Context, path string) error
	// spawner starts what the modes run.
	spawner *spawn.Spawner
	// apps is the index the modes find default and installed apps in.
	apps *opener.Index
	// home is what ~ stands for in the modes.
	home string
	// windows is the compositor's window IPC; nil without one.
	windows modes.WindowBackend
	// now stamps the launches the history counts.
	now func() time.Time
	// getenv reads the environment the terminal is found in.
	getenv func(string) string
	// emoji is the emoji table the emoji mode picks from.
	emoji func() []emoji.Emoji
}

// deref returns *p or fallback.
func deref[T any](p *T, fallback T) T {
	if p == nil {
		return fallback
	}
	return *p
}

// buildSession resolves a session from the CLI's options merged over
// the live config. rows is the dmenu row stream.
func buildSession(opts launcheripc.SessionOptions, cfg *config.Config, rows <-chan []string, deps setupDeps) sessionSetup {
	l := cfg.Launcher
	var history *engine.History
	if l.History.Enable && deps.openHistory != nil {
		history = engine.DeferHistory(deps.openHistory, deps.now)
	}
	keys := bindings.Keys(bindings.Merge(l.Keybindings, opts.KbOverrides))

	var ms []engine.Mode
	if opts.Dmenu {
		ms = append(ms, modes.NewDmenu(dmenuConfig(opts), rows))
	} else {
		builder := modeBuilder{opts: opts, cfg: cfg, history: history, bindings: keys, deps: deps}
		for _, name := range requestedModes(opts, l) {
			if m := builder.build(name); m != nil {
				ms = append(ms, m)
			} else {
				log.Printf("launcher: mode %q not available; skipped", name)
			}
		}
	}
	initial := 0
	if opts.Mode != nil {
		for i, m := range ms {
			if m.Name() == *opts.Mode {
				initial = i
				break
			}
		}
	}
	look := launcherview.LookOf(cfg)
	look.OffsetX = int(deref(opts.XOffset, 0))
	look.OffsetY = int(deref(opts.YOffset, 0))
	look.Lines = int(deref(opts.Lines, l.Lines))
	look.Fixed = look.Fixed && !opts.NoFixedNumLines
	if opts.Location != nil {
		if loc, ok := config.LauncherLocationFromRofi(int(*opts.Location)); ok {
			look.Location = loc
		}
	}
	look.ShowIcons = deref(opts.ShowIcons, look.ShowIcons)
	look.Sidebar = deref(opts.SidebarMode, look.Sidebar)
	look.Font = deref(opts.Font, look.Font)
	look.Style = stylePreset(opts, l)
	return sessionSetup{
		modes:       ms,
		initialMode: initial,
		matcher:     matcherOptions(opts, l),
		history:     history,
		ui: uiSettings{
			look:             look,
			widthOverride:    opts.Width,
			password:         opts.Password,
			mesg:             opts.Mesg,
			errorMessage:     opts.ErrorMessage,
			filter:           opts.Filter,
			prompt:           opts.Prompt,
			displayNames:     bindings.Merge(l.DisplayNames, opts.DisplayNames),
			keybindings:      keys,
			mouseBindings:    bindings.Mouse(bindings.Merge(l.MouseBindings, opts.MouseOverrides)),
			hooks:            hooksOf(opts),
			completer:        deref(opts.CompleterMode, ""),
			cycle:            deref(opts.Cycle, l.Cycle),
			autoSelect:       deref(opts.AutoSelect, l.AutoSelect),
			selectRow:        opts.Select,
			selectedRow:      opts.SelectedRow,
			display:          launcherview.RowDisplay{Columns: opts.DisplayColumns, Separator: deref(opts.DisplayColumnSeparator, "\t"), Ellipsize: ellipsize(opts)},
			ballotSelected:   markedBallot(opts),
			ballotUnselected: deref(opts.BallotUnselected, launcherview.BallotUnmarked),
			dump:             opts.Dump,
		},
	}
}

// markedBallot is the ballot a marked row shows: -ballot-selected-str,
// else the launcher's own.
func markedBallot(opts launcheripc.SessionOptions) string {
	return deref(opts.BallotSelected, launcherview.BallotMarked)
}

// ellipsize is -ellipsize-mode: start, middle, or anything else for end.
// -keep-right is start by another name.
func ellipsize(opts launcheripc.SessionOptions) launcherview.Ellipsize {
	if opts.KeepRight {
		return launcherview.EllipsizeStart
	}
	switch deref(opts.EllipsizeMode, "end") {
	case "start":
		return launcherview.EllipsizeStart
	case "middle":
		return launcherview.EllipsizeMiddle
	}
	return launcherview.EllipsizeEnd
}

// requestedModes is -modes, else [launcher] modes, with -show's mode
// guaranteed present (first) and the -completer-mode appended, so the
// key can reach it without it being the mode the session opens on.
func requestedModes(opts launcheripc.SessionOptions, l config.LauncherConfig) []string {
	names := append([]string(nil), l.Modes...)
	if opts.Modes != nil {
		names = append([]string(nil), opts.Modes...)
	}
	if opts.Mode != nil && !slices.Contains(names, *opts.Mode) {
		names = append([]string{*opts.Mode}, names...)
	}
	if c := deref(opts.CompleterMode, ""); c != "" && !slices.Contains(names, c) {
		names = append(names, c)
	}
	return names
}

// modeBuilder builds the modes a session names: from its options, the
// live config, the session's history and key bindings, and the
// surface's collaborators.
type modeBuilder struct {
	opts     launcheripc.SessionOptions
	cfg      *config.Config
	history  *engine.History
	bindings []config.LauncherBinding
	deps     setupDeps
}

// build is the mode name, nil when it is not available.
func (b modeBuilder) build(name string) engine.Mode {
	opts, cfg, history, bindings, deps := b.opts, b.cfg, b.history, b.bindings, b.deps
	l := cfg.Launcher
	switch name {
	case config.LauncherModeDrun:
		return modes.NewDrun(drunConfig(opts, l, deps), history, deps.apps.Wait)
	case config.LauncherModeRun:
		return modes.NewRun(runConfig(opts, l, deps), history)
	case config.LauncherModeWindow:
		return modes.NewWindow(windowConfig(opts, l, deps))
	case config.LauncherModeWindowCD:
		return modes.NewCurrentWorkspaceWindow(windowConfig(opts, l, deps))
	case config.LauncherModeSSH:
		return modes.NewSSH(sshConfig(opts, l, deps), history)
	case config.LauncherModeFileBrowser:
		return modes.NewFileBrowser(fileBrowserConfig(l, deps), deps.apps.Wait)
	case config.LauncherModeRecursiveBrowser:
		return modes.NewRecursiveBrowser(fileBrowserConfig(l, deps), deps.apps.Wait)
	case config.LauncherModeFiles:
		if deps.files == nil {
			return nil
		}
		index := deps.files()
		if index == nil {
			return nil
		}
		return modes.NewFiles(modes.FilesConfig{
			Spawner: deps.spawner, Index: index, Home: deps.home, Terminal: engine.FindTerminal(deref(opts.Terminal, l.Terminal), deps.getenv),
			Negate: matcherOptions(opts, l).NegationChar, ShowItem: deps.showItem,
		}, deps.apps.Wait)
	case config.LauncherModeKeys:
		return modes.NewKeys(bindings)
	case config.LauncherModeCalc:
		return modes.NewCalc()
	case config.LauncherModeClipboard:
		return modes.NewClipboard(deps.clipboard)
	case config.LauncherModeEmoji:
		return modes.NewEmoji(deps.emoji, search.SkinToneOf(l.Emoji.SkinTone))
	case config.LauncherModeVault:
		if deps.vault == nil {
			return nil
		}
		return deps.vault()
	case config.LauncherModeCombi:
		var children []engine.Mode
		names := l.Combi.Modes
		if l.Combi.Files && !slices.Contains(names, config.LauncherModeFiles) {
			names = append(slices.Clone(names), config.LauncherModeFiles)
		}
		for _, child := range names {
			if child == config.LauncherModeCombi || (child == config.LauncherModeFiles && !l.Combi.Files) {
				continue
			}
			if m := b.build(child); m != nil {
				children = append(children, m)
			}
		}
		if len(children) == 0 {
			return nil
		}
		return modes.NewCombi(children, deref(opts.CombiDisplayFormat, l.Combi.DisplayFormat))
	}
	// Custom script modes: name:script inline, or a [launcher.scripts] key.
	if n, script, ok := strings.Cut(name, ":"); ok {
		return modes.NewScript(n, xdg.ExpandHome(script, deps.home))
	}
	if script, ok := l.Scripts[name]; ok {
		return modes.NewScript(name, xdg.ExpandHome(script, deps.home))
	}
	return nil
}

func dmenuConfig(opts launcheripc.SessionOptions) modes.DmenuConfig {
	return modes.DmenuConfig{
		Prompt:      opts.Prompt,
		Message:     opts.Mesg,
		MarkupRows:  opts.MarkupRows,
		MultiSelect: opts.MultiSelect,
		NoCustom:    opts.NoCustom || opts.OnlyMatch,
		Urgent:      opts.Urgent,
		Active:      opts.Active,
	}
}

// matchEveryField is the word for every field in -window-match-fields and
// -drun-match-fields.
const matchEveryField = "all"

var windowFieldNames = map[config.LauncherWindowField]modes.WindowField{
	config.WindowFieldTitle:   modes.WindowFieldTitle,
	config.WindowFieldClass:   modes.WindowFieldClass,
	config.WindowFieldName:    modes.WindowFieldName,
	config.WindowFieldRole:    modes.WindowFieldRole,
	config.WindowFieldDesktop: modes.WindowFieldDesktop,
}

func windowConfig(opts launcheripc.SessionOptions, l config.LauncherConfig, deps setupDeps) modes.WindowConfig {
	var fields []modes.WindowField
	if opts.WindowMatchFields != nil {
		for _, raw := range opts.WindowMatchFields {
			if raw == matchEveryField {
				fields = append(fields, modes.AllWindowFields...)
			} else if f, ok := windowFieldNames[config.LauncherWindowField(raw)]; ok {
				fields = append(fields, f)
			}
		}
	} else {
		for _, f := range l.Window.MatchFields {
			fields = append(fields, windowFieldNames[f])
		}
	}
	return modes.WindowConfig{
		Spawner:       deps.spawner,
		Backend:       deps.windows,
		Format:        deref(opts.WindowFormat, l.Window.Format),
		MatchFields:   fields,
		HideActive:    deref(opts.HideActiveWindow, l.Window.HideActive),
		CloseOnDelete: l.Window.CloseOnDelete,
		WindowCommand: deref(opts.WindowCommand, ""),
	}
}

func sshConfig(opts launcheripc.SessionOptions, l config.LauncherConfig, deps setupDeps) modes.SSHConfig {
	return modes.SSHConfig{
		Spawner:         deps.spawner,
		Home:            deps.home,
		Client:          deref(opts.SSHClient, l.SSH.Client),
		Command:         deref(opts.SSHCommand, l.SSH.Command),
		ParseHosts:      deref(opts.ParseHosts, l.SSH.ParseHosts),
		ParseKnownHosts: deref(opts.ParseKnownHosts, l.SSH.ParseKnownHosts),
		Terminal:        engine.FindTerminal(deref(opts.Terminal, l.Terminal), deps.getenv),
		MaxHistory:      l.History.MaxSize,
	}
}

var fileSorts = map[config.LauncherFileSort]modes.FileSort{
	config.FileSortName:  modes.FileSortName,
	config.FileSortMtime: modes.FileSortMtime,
	config.FileSortAtime: modes.FileSortAtime,
	config.FileSortCtime: modes.FileSortCtime,
}

func fileBrowserConfig(l config.LauncherConfig, deps setupDeps) modes.FileBrowserConfig {
	return modes.FileBrowserConfig{
		Spawner:    deps.spawner,
		Home:       deps.home,
		Directory:  l.Filebrowser.Directory,
		Order:      modes.FileOrder{By: fileSorts[l.Filebrowser.SortingMethod], DirectoriesFirst: l.Filebrowser.DirectoriesFirst},
		ShowHidden: l.Filebrowser.ShowHidden,
		Command:    l.Filebrowser.Command,
		Terminal:   engine.FindTerminal(l.Terminal, deps.getenv),
	}
}

var drunFieldNames = map[config.LauncherDrunField]modes.DrunField{
	config.DrunFieldName:       modes.DrunFieldName,
	config.DrunFieldGeneric:    modes.DrunFieldGeneric,
	config.DrunFieldExec:       modes.DrunFieldExec,
	config.DrunFieldCategories: modes.DrunFieldCategories,
	config.DrunFieldComment:    modes.DrunFieldComment,
	config.DrunFieldKeywords:   modes.DrunFieldKeywords,
}

func drunConfig(opts launcheripc.SessionOptions, l config.LauncherConfig, deps setupDeps) modes.DrunConfig {
	var fields []modes.DrunField
	switch {
	case opts.DrunMatchFields != nil && slices.Contains(opts.DrunMatchFields, matchEveryField):
		fields = modes.AllDrunFields
	case opts.DrunMatchFields != nil:
		for _, raw := range opts.DrunMatchFields {
			if f, ok := drunFieldNames[config.LauncherDrunField(raw)]; ok {
				fields = append(fields, f)
			}
		}
	default:
		for _, f := range l.Drun.MatchFields {
			fields = append(fields, drunFieldNames[f])
		}
	}
	categories := l.Drun.Categories
	if opts.DrunCategories != nil {
		categories = opts.DrunCategories
	}
	exclude := l.Drun.ExcludeCategories
	if opts.DrunExcludeCategories != nil {
		exclude = opts.DrunExcludeCategories
	}
	return modes.DrunConfig{
		Spawner:           deps.spawner,
		Categories:        categories,
		ExcludeCategories: exclude,
		MatchFields:       fields,
		DisplayFormat:     deref(opts.DrunDisplayFormat, l.Drun.DisplayFormat),
		ShowActions:       deref(opts.DrunShowActions, l.Drun.ShowActions),
		URLLauncher:       deref(opts.DrunURLLauncher, l.Drun.URLLauncher),
		Terminal:          engine.FindTerminal(deref(opts.Terminal, l.Terminal), deps.getenv),
		MaxHistory:        l.History.MaxSize,
		FallbackIcon:      deref(opts.ApplicationFallbackIcon, ""),
		IgnoredPrefixes:   opts.IgnoredPrefixes,
		Locales:           libi18n.LocalesOf(libi18n.Languages(deps.getenv)),
	}
}

func runConfig(opts launcheripc.SessionOptions, l config.LauncherConfig, deps setupDeps) modes.RunConfig {
	return modes.RunConfig{
		Spawner:         deps.spawner,
		Path:            deps.getenv("PATH"),
		RunCommand:      deref(opts.RunCommand, l.Run.RunCommand),
		ShellCommand:    deref(opts.RunShellCommand, l.Run.ShellCommand),
		ListCommand:     deref(opts.RunListCommand, l.Run.ListCommand),
		Terminal:        engine.FindTerminal(deref(opts.Terminal, l.Terminal), deps.getenv),
		MaxHistory:      l.History.MaxSize,
		IgnoredPrefixes: opts.IgnoredPrefixes,
	}
}

// matcherOptions merges the matching flags over [launcher]. An unknown
// -matching is normal, an unknown -sorting-method levenshtein.
func matcherOptions(opts launcheripc.SessionOptions, l config.LauncherConfig) launchermatch.Options {
	o := launchermatch.OptionsOf(l)
	if opts.Matching != nil {
		o.Method = launchermatch.MethodOf(config.LauncherMatching(*opts.Matching))
	}
	switch {
	case deref(opts.CaseInsensitive, false):
		o.Case = launchermatch.CaseModeInsensitive
	case deref(opts.CaseSmart, false):
		o.Case = launchermatch.CaseModeSmart
	case deref(opts.CaseSensitive, false):
		o.Case = launchermatch.CaseModeSensitive
	}
	if opts.SortingMethod != nil {
		o.SortMethod = launchermatch.SortMethodOf(*opts.SortingMethod)
	}
	if opts.NegateChar != nil {
		o.NegationChar = launchermatch.NegationCharOf(*opts.NegateChar, o.NegationChar)
	}
	o.Tokenize = deref(opts.Tokenize, o.Tokenize)
	o.Normalize = deref(opts.NormalizeMatch, o.Normalize)
	o.Sort = deref(opts.Sort, o.Sort)
	return o
}

func hooksOf(opts launcheripc.SessionOptions) engine.Hooks {
	return engine.Hooks{
		SelectionChanged: deref(opts.OnSelectionChanged, ""),
		EntryAccepted:    deref(opts.OnEntryAccepted, ""),
		ModeChanged:      deref(opts.OnModeChanged, ""),
		MenuCanceled:     deref(opts.OnMenuCanceled, ""),
		MenuError:        deref(opts.OnMenuError, ""),
	}
}

// stylePreset is the CSS of the -style preset, "" without one. A preset
// name that does not exist is a typo in a bind, logged rather than
// silently rendering the default look.
func stylePreset(opts launcheripc.SessionOptions, l config.LauncherConfig) string {
	if opts.Style == nil {
		return ""
	}
	preset, ok := l.Styles[*opts.Style]
	if !ok {
		log.Printf("launcher: no such [launcher.styles] preset %q", *opts.Style)
	}
	return preset
}
