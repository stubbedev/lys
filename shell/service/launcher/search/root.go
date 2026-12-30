package search

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/emoji"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/desktop/settingspage"
	libi18n "github.com/stubbedev/lys/lib/i18n"
	"github.com/stubbedev/lys/lib/kernfs"
	"github.com/stubbedev/lys/lib/logutil"
	"github.com/stubbedev/lys/lib/recentfiles"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/shell/service/contentindex"
	"github.com/stubbedev/lys/shell/service/fileindex"
	"github.com/stubbedev/lys/shell/service/focus"
	"github.com/stubbedev/lys/shell/service/launcher"
	"github.com/stubbedev/lys/shell/service/launcher/answer"
	"github.com/stubbedev/lys/shell/service/launcher/charnames"
	"github.com/stubbedev/lys/shell/service/launcher/modes"
)

// Deps are the shell services a search session draws on.
type Deps struct {
	Env Env
	// Clipboard is the history; nil without data-control.
	Clipboard modes.ClipboardHistory
	// Vault builds a vault level; nil without a vault.
	Vault func() launcher.Mode
	// SettingsPages asks lys-settings for its pages.
	SettingsPages *SettingsPages
	// Compositor is what the compositor offers: its windows, workspaces,
	// keybindings and own commands, each nil where it has none.
	Compositor modes.Compositor
	// Browser reads the browsers' bookmarks and history; nil offers neither.
	Browser *BrowserIndex
	// Toggles, Media and Capture read the rows of the shell's services; a
	// nil one offers none.
	Toggles, Media, Capture func(ctx context.Context) []Control
	// SkinTone is what person and hand emoji show in; SetSkinTone keeps a tone
	// picked from an emoji's actions as the new default (nil keeps none).
	SkinTone    emoji.SkinTone
	SetSkinTone KeepSkinTone
	// Emoji is the emoji table (emoji.Table).
	Emoji func() []emoji.Emoji
	// Rates are the currency reference rates, kept across sessions; nil
	// answers no currencies.
	Rates *answer.Rates
	// Sources keeps the stable sources' rows between sessions; nil loads
	// every source in every session.
	Sources *Sources
	// Files is the shell's file index; nil offers no files and no
	// projects.
	Files FileIndex
	// Contents is the text of the files under the content roots and of
	// the screenshots; nil finds nothing by its text.
	Contents ContentIndex
	// Getenv reads the session's environment: where the sources'
	// directories and the compositor's socket are found.
	Getenv func(string) string
	// Now is the clock the calculator's dates are read by.
	Now func() time.Time
	// After waits a length or until ctx ends, reporting whether the
	// length passed (Wait): a list script's debounce and an inline
	// script's schedule.
	After func(ctx context.Context, d time.Duration) bool
	// ScriptLines keeps the inline scripts' lines between sessions; nil
	// keeps them for the session alone.
	ScriptLines *ScriptLines
	// Mail is lys-mail and lys-mail-client; nil offers no mail rows and
	// no Send by Mail.
	Mail *Mail
	// Contacts is lys-contacts; nil offers no people.
	Contacts *People
	// Audio is the sound server; nil offers no audio rows and no volume.
	Audio Mixer
	// Inhibitor keeps the session awake; nil offers no caffeinate rows.
	Inhibitor Inhibitor
	// DND is do-not-disturb for a time; nil answers no `dnd 1h`.
	DND DNDTimer
	// Focus runs the Focus sessions; nil offers none and refuses no
	// launch.
	Focus FocusSessions
	// Power is what the power and battery sources read.
	Power PowerDeps
	// Display is what the brightness, night light, displays and
	// appearance sources read.
	Display DisplayDeps
	// Network is what the Wi-Fi, VPN and IP address sources read.
	Network NetworkDeps
	// Bluetooth is the paired Bluetooth devices; nil offers none.
	Bluetooth BluetoothDevices
	// Notifications is the notification history; nil offers none.
	Notifications NotificationHistory
	// Tray is the tray items and their menus; nil offers none.
	Tray TrayMenus
	// Drives is the removable drives; nil offers none.
	Drives Drives
	// Trash is the user's trash; nil offers no Empty Trash.
	Trash Trash
	// Timers runs the timers and stopwatches; nil offers none.
	Timers Timers
	// Reminders keeps the reminders; nil offers none.
	Reminders Reminders
	// Agents are the sessions of the agents; nil offers none.
	Agents *AgentDeps
	// Todos are the todos; nil offers none.
	Todos *TodoDeps
	// Spellers are the spelling dictionaries; nil offers no spelling.
	Spellers Spellers
	// Definitions are the offline dictionaries; nil offers no
	// definitions.
	Definitions DefinitionBooks
	// Translator is the configured translation server; nil offers no
	// translation.
	Translator Translator
	// Selection reads the primary selection; nil offers nothing to do
	// with it.
	Selection PrimarySelection
	// FileOps moves, copies, trashes and compresses files; nil offers
	// none of it for the file buffer or selected files.
	FileOps FileOps
	// Notes keeps the notes; nil offers none.
	Notes NoteStore
	// NoteWindows opens a note in a floating window of its own; nil
	// offers no Open Note Window.
	NoteWindows NoteWindows
	// NoteWall has a note on the wallpaper; nil offers none.
	NoteWall NoteWall
	// LayoutKeeper saves the layout of lys-wm's workspaces and restores
	// it; nil offers neither, as every compositor but lys-wm does.
	LayoutKeeper LayoutKeeper
	// Calendar is the configured calendars' events; nil offers none.
	Calendar *CalendarDeps
	// Captures is where screenshots and recordings are saved; no
	// directories offer none.
	Captures CaptureDeps
	// UserUnits is the session's systemd user manager; nil offers no
	// user services. PausedUnits names the user services lys-power
	// paused on battery; nil marks none.
	UserUnits   UserUnits
	PausedUnits func() []string
	// WorldZones are the zones the world clock names; nil answers no
	// `time`.
	WorldZones func() []*time.Location
	// Weather is what the Weather answer asks through; a nil Forecasts
	// answers none.
	Weather WeatherDeps
	// Machine is what the System answer reads; nil answers none.
	Machine *Machine
	// SwitchUser hands the seat to the display manager's greeter; nil
	// offers no Switch User.
	SwitchUser func(ctx context.Context) error
	// Background is the theme's background colors are measured against;
	// nil shows no contrast.
	Background ThemeBackground
	// Random draws the generated UUIDs and passwords (crypto/rand.Reader);
	// nil offers none.
	Random io.Reader
	// Calculations keeps the calculator's answers used; nil keeps none and
	// offers no Calculator History.
	Calculations CalculatorHistory
	// Keyring is the Secret Service's login collection; nil offers no
	// passwords.
	Keyring Keyring
	// Bitwarden is what the vault's codes, the password generator and
	// Bitwarden Send draw on; a nil Secrets offers none of them, nor the
	// keyring's passwords.
	Bitwarden BitwardenDeps
	// Config saves the aliases and favourites set from a row's actions
	// panel; nil offers none to set.
	Config ConfigWriter
	// ApplicationDirs are the applications directories the apps source
	// reads, in XDG search order (desktopentry.ApplicationDirs); none
	// leaves the source out.
	ApplicationDirs []string
	// AI is what the AI sources, chat and commands read and act through.
	AI AIDeps
}

// frecencyFileName is where the session remembers uses, under the state
// directory.
const frecencyFileName = "launcher-frecency.json"

// FrecencyPath is where uses are remembered, under env's state directory.
func FrecencyPath(env xdg.Env) (string, bool) {
	dir, ok := env.StateDir(identity.Name)
	if !ok {
		return "", false
	}
	return filepath.Join(dir, frecencyFileName), true
}

// rootEnv is the environment the root's directories are found in:
// getenv's, with home for its HOME.
func rootEnv(getenv func(string) string, home string) xdg.Env {
	return func(name string) string {
		if name == "HOME" {
			return home
		}
		return getenv(name)
	}
}

// NewRoot builds the root level from the configuration: one provider per
// enabled source, nothing loaded yet, and a scope for each source with
// rows of its own, in the configured order. A source whose directories
// neither the configuration nor the environment names is left out, and
// logged.
func NewRoot(cfg config.LauncherSearchConfig, power config.PowerConfig, d Deps, home string) *Level {
	has := func(p config.LauncherSearchProvider) bool { return slices.Contains(cfg.Providers, p) }
	env := rootEnv(d.Getenv, home)
	r := &rootBuilder{level: &Level{Placeholder: shelllocale.T("launcher-placeholder-search")}, from: map[config.LauncherSearchProvider][]Provider{}}
	add := func(p config.LauncherSearchProvider, make func() Provider) {
		if has(p) {
			r.add(p, make())
		}
	}
	installed := func() AppFinder {
		return InstalledApps(d.ApplicationDirs, libi18n.LocalesOf(libi18n.Languages(d.Getenv)))
	}
	if has(config.SearchFocusedApp) && d.Compositor.Windows != nil {
		r.add(config.SearchFocusedApp, NewFocusedApp(FocusedAppDeps{
			Windows: d.Compositor.Windows, Find: installed(), Tray: d.Tray, Env: d.Env,
		}))
	}
	var focusCheck FocusCheck
	if d.Focus != nil {
		focusCheck = FocusCheck{Gate: d.Focus, Now: d.Now}
		if has(config.SearchFocus) {
			profiles := focus.ProfilesOf(cfg.FocusProfiles)
			r.add(config.SearchFocus, NewFocusAnswer(d.Focus, profiles, d.Now), NewFocusRows(d.Focus, profiles, d.Now))
		}
	}
	add(config.SearchCalculator, func() Provider {
		return NewCalculator(CalculatorDeps{Loader: shelllocale.Desktop(), Rates: d.Rates, Currency: answer.NewCurrencyParser(SessionLanguage()), Zones: answer.NewZones(time.LoadLocation), Now: d.Now, History: d.Calculations})
	})
	if has(config.SearchWorldClock) && d.WorldZones != nil {
		if zones := d.WorldZones(); len(zones) > 0 {
			r.add(config.SearchWorldClock, NewWorldClock(zones, d.Now))
		}
	}
	if has(config.SearchWeather) && d.Weather.Forecasts != nil {
		r.add(config.SearchWeather, NewWeather(d.Weather))
	}
	add(config.SearchShell, func() Provider { return NewShell(d.Env) })
	add(config.SearchEncoding, func() Provider { return NewEncoding() })
	add(config.SearchHashes, func() Provider { return NewHashes() })
	var converts []Answerer
	if has(config.SearchTimestamps) {
		t := NewTimestamps(d.Now)
		converts = append(converts, t)
		r.add(config.SearchTimestamps, t)
	}
	if has(config.SearchColors) {
		c := NewColors(d.Background)
		converts = append(converts, c)
		r.add(config.SearchColors, c)
	}
	if has(config.SearchGenerators) && d.Random != nil {
		r.add(config.SearchGenerators, NewGenerators(d.Random))
	}
	var newestText ClipboardText
	if d.Clipboard != nil {
		newestText = NewestClipboardText(d.Clipboard)
	}
	if has(config.SearchTextTransforms) {
		r.add(config.SearchTextTransforms, NewTextTransforms(newestText))
	}
	if has(config.SearchSpelling) && d.Spellers != nil {
		r.add(config.SearchSpelling, NewSpelling(d.Spellers))
	}
	if has(config.SearchDictionary) && d.Definitions != nil {
		r.add(config.SearchDictionary, NewDefinitions(d.Definitions))
	}
	if has(config.SearchTranslate) && d.Translator != nil {
		r.add(config.SearchTranslate, NewTranslateAnswer(d.Translator))
	}
	if has(config.SearchTimers) && d.Timers != nil {
		r.add(config.SearchTimers, NewTimerAnswer(d.Timers), NewRunningTimers(d.Timers, d.Now))
	}
	todos := has(config.SearchTodos) && d.Todos != nil
	if has(config.SearchTimers) && d.Reminders != nil {
		r.add(config.SearchTimers, NewReminderAnswer(d.Reminders, d.Env.Undo, d.Now))
		if !todos {
			r.add(config.SearchTimers, NewComingReminders(d.Reminders, d.Env.Undo, d.Now, logutil.Logged("launcher")))
		}
	}
	if todos {
		r.add(config.SearchTodos, NewTodoAnswer(*d.Todos, d.Env.Undo, d.Now), NewTodos(*d.Todos, d.Env.Undo, d.Now, logutil.Logged("launcher")))
	}
	if has(config.SearchAgents) && d.Agents != nil {
		r.add(config.SearchAgents, NewAgentAnswer(*d.Agents), NewAgents(*d.Agents))
	}
	if has(config.SearchNotes) && d.Notes != nil {
		r.add(config.SearchNotes, NewNoteAnswer(d.Notes, d.Env.Undo), NewNotes(d.Notes, d.Env, d.NoteWindows, d.NoteWall))
	}
	aiDeps := d.AI
	aiDeps.Selection = d.Selection
	aiDeps.Clipboard = newestText
	aiDeps.Now = d.Now
	aiDeps.Open = d.Env.Open
	aiDeps.Files = NewFiles(d.Env, FilesConfig{Index: d.Files, Home: home, Previews: cfg.Previews})
	ai := NewAI(cfg.AI, aiDeps)
	if ai != nil {
		if has(config.SearchAI) {
			r.add(config.SearchAI, ai)
			r.level.QuickAI = func(_ context.Context, query string) Outcome { return ai.Ask(query) }
		}
		if has(config.SearchAICommands) {
			r.add(config.SearchAICommands, NewAICommands(cfg.AI.Commands, ai))
		}
	}
	var send SendByMail
	if has(config.SearchMail) && d.Mail != nil {
		send = NewSendByMail(*d.Mail)
		r.add(config.SearchMail, NewMailSearch(*d.Mail, d.Env), NewMailCommands(*d.Mail, d.Env))
	}
	if has(config.SearchCalendar) && d.Calendar != nil {
		r.add(config.SearchCalendar, NewEventAnswer(*d.Calendar, d.Env.Undo, d.Now), NewCalendar(*d.Calendar, d.Env, d.Mail, d.Now, logutil.Logged("launcher")))
	}
	if has(config.SearchContacts) && d.Contacts != nil {
		r.add(config.SearchContacts, NewContacts(*d.Contacts, d.Mail, d.Env))
	}
	var keys []string
	keep := func(key string, p source, spec keepSpec) Provider {
		if d.Sources == nil {
			return p.Loader
		}
		keys = append(keys, key)
		return d.Sources.keep(key, p, spec)
	}
	if dirs := d.ApplicationDirs; len(dirs) == 0 && has(config.SearchApps) {
		log.Print("launcher: no apps: no applications directories")
	} else {
		add(config.SearchApps, func() Provider {
			return keep("apps\x00"+strings.Join(dirs, "\x00"), wholeSource(NewApps(d.Env, dirs, libi18n.LocalesOf(libi18n.Languages(d.Getenv)), focusCheck)), keepSpec{watch: treesAt(dirs)})
		})
	}
	add(config.SearchWindows, func() Provider { return NewWindows(d.Compositor.Windows) })
	if has(config.SearchWindowPositions) && d.Compositor.Positions != nil {
		r.add(config.SearchWindowPositions, NewWindowPositions(d.Compositor.Positions))
	}
	if has(config.SearchWindowPositions) && d.LayoutKeeper != nil {
		r.add(config.SearchWindowPositions, NewWorkspaceLayouts(d.LayoutKeeper, installed()))
	}
	add(config.SearchWorkspaces, func() Provider { return NewWorkspaces(d.Compositor.Workspaces) })
	add(config.SearchKeybindings, func() Provider { return NewKeybindings(d.Compositor.Keybindings) })
	add(config.SearchCompositor, func() Provider { return NewCompositorCommands(d.Compositor.Commands) })
	add(config.SearchSystem, func() Provider { return NewSystem(d.Env, power, d.SwitchUser) })
	if has(config.SearchAudio) && d.Audio != nil {
		r.add(config.SearchAudio, NewAudio(d.Audio), NewVolumeAnswer(d.Audio))
	}
	if has(config.SearchKeyboardLayouts) && d.Compositor.Layouts != nil {
		r.add(config.SearchKeyboardLayouts, NewKeyboardLayouts(d.Compositor.Layouts))
	}
	if has(config.SearchCaffeinate) && d.Inhibitor != nil {
		r.add(config.SearchCaffeinate, NewCaffeinate(d.Inhibitor, d.Now), NewCaffeinateAnswer(d.Inhibitor, d.Now))
	}
	if has(config.SearchToggles) && d.DND != nil {
		r.add(config.SearchToggles, NewDNDAnswer(d.DND, d.Now))
	}
	if has(config.SearchBrightness) {
		r.add(config.SearchBrightness, NewBrightness(d.Display.Brightness, d.Display.KeyboardBacklight)...)
	}
	if has(config.SearchNightLight) && d.Display.NightLight != nil {
		r.add(config.SearchNightLight, NewNightLight(d.Display.NightLight))
	}
	if dd := d.Display; has(config.SearchDisplays) && dd.Outputs != nil && dd.Changes != nil {
		r.add(config.SearchDisplays, NewDisplays(dd.Outputs, dd.Changes))
	}
	if has(config.SearchAppearance) && d.Display.Appearance != nil {
		r.add(config.SearchAppearance, NewAppearance(d.Display.Appearance))
	}
	if p := d.Power; has(config.SearchPower) && (p.Profiles != nil || p.Charge != nil) {
		r.add(config.SearchPower, NewPower(p.Profiles, p.Charge))
	}
	if p := d.Power; has(config.SearchBattery) && (p.Batteries != nil || p.SleepReports != nil) {
		r.add(config.SearchBattery, NewBattery(p.Batteries, p.SleepReports))
	}
	if n := d.Network; has(config.SearchWifi) && n.Wifi != nil {
		r.add(config.SearchWifi, NewWifi(n.Wifi))
	}
	if n := d.Network; has(config.SearchVPN) && n.VPNs != nil {
		r.add(config.SearchVPN, NewVPN(n.VPNs))
	}
	if n := d.Network; has(config.SearchIPAddress) && n.Addresses != nil {
		r.add(config.SearchIPAddress, NewIPAddress(n.Addresses, n.Public))
	}
	if has(config.SearchBluetooth) && d.Bluetooth != nil {
		r.add(config.SearchBluetooth, NewBluetooth(d.Bluetooth))
	}
	if h := d.Notifications; has(config.SearchNotifications) && h != nil {
		r.add(config.SearchNotifications, keep("notifications", wholeSource(NewNotifications(h)), keepSpec{changes: h.Changes}))
	}
	if has(config.SearchTray) && d.Tray != nil {
		r.add(config.SearchTray, NewTray(d.Tray))
	}
	if has(config.SearchDrives) && d.Drives != nil {
		r.add(config.SearchDrives, NewDrives(d.Drives, d.Env))
	}
	if has(config.SearchTrash) && d.Trash != nil {
		r.add(config.SearchTrash, NewTrashWithEnv(d.Trash, d.Env))
	}
	if has(config.SearchProjects) && d.Files != nil {
		key := fmt.Sprintf("projects\x00%p\x00%s", d.Files, home)
		r.add(config.SearchProjects, keep(key, stagedSource(NewProjects(d.Env, d.Files, home, d.Getenv)), keepSpec{changes: d.Files.Changes}))
	}
	if c := d.Captures; has(config.SearchCaptures) && len(c.Dirs) > 0 && c.Files != nil {
		paths := make([]string, len(c.Dirs))
		for i, dir := range c.Dirs {
			paths[i] = dir.Path
		}
		key := fmt.Sprintf("captures\x00%s\x00%t", strings.Join(paths, "\x00"), send != nil)
		r.add(config.SearchCaptures, keep(key, wholeSource(NewCaptures(c.Dirs, c.Files, d.Env, send)), keepSpec{watch: filesAt(paths)}))
	}
	if b := d.Bitwarden; b.Secrets != nil {
		if has(config.SearchPasswords) && d.Keyring != nil {
			r.add(config.SearchPasswords, NewPasswords(d.Keyring, b.Secrets))
		}
		if has(config.SearchVerificationCodes) && b.Vault != nil {
			r.add(config.SearchVerificationCodes, NewVerificationCodes(b))
		}
		if has(config.SearchPasswordGenerator) && b.Presets != nil {
			r.add(config.SearchPasswordGenerator, NewPasswordGenerator(b))
		}
		if has(config.SearchBitwardenSend) && b.Vault != nil {
			r.add(config.SearchBitwardenSend, NewBitwardenSend(b))
		}
	}
	if has(config.SearchLinks) {
		r.add(config.SearchLinks, NewLinks(d.Env, cfg.Quicklinks), NewSnippets(SnippetsDeps{
			Snippets: cfg.Snippets, Previews: cfg.Previews, Clipboard: newestText, Now: d.Now, Random: d.Random,
		}))
	}
	var scripts *Scripts
	if has(config.SearchScripts) || slices.Contains(cfg.Fallbacks, config.FallbackScripts) {
		if dir, err := commandsDir(cfg.CommandsDir, home, env); err != nil {
			log.Printf("launcher: no scripts: %v", err)
		} else {
			scripts = NewScripts(ScriptsDeps{Env: d.Env, Dir: dir, Home: home, After: d.After, Now: d.Now})
		}
	}
	if has(config.SearchScripts) && scripts != nil {
		lines := d.ScriptLines
		if lines == nil {
			lines = NewScriptLines()
		}
		r.add(config.SearchScripts,
			keep("scripts\x00"+scripts.d.Dir, wholeSource(scripts), keepSpec{watch: filesAt([]string{scripts.d.Dir})}),
			NewInlineScripts(scripts, lines))
	}
	if has(config.SearchSettings) && d.SettingsPages != nil {
		r.add(config.SearchSettings, keep("settings", wholeSource(NewSettings(d.Env, d.SettingsPages)), keepSpec{}))
	}
	var sendFile FileSend
	if has(config.SearchBitwardenSend) && d.Bitwarden.Secrets != nil && d.Bitwarden.Vault != nil {
		if _, ok := d.Bitwarden.Vault.(FileVault); ok {
			sendFile = NewBitwardenFileSend(d.Bitwarden)
		}
	}
	filesCfg := FilesConfig{Home: home, Previews: cfg.Previews, Send: send, SendFile: sendFile, Ops: d.FileOps}
	if has(config.SearchHashes) {
		filesCfg.Hash = FileHashActions
	}
	if has(config.SearchFiles) && d.Files != nil {
		fc := filesCfg
		fc.Index = d.Files
		r.add(config.SearchFiles, NewFiles(d.Env, fc))
	}
	if d.Contents != nil && has(config.SearchFileContents) {
		r.add(config.SearchFileContents, NewFileContents(d.Env, filesCfg, d.Contents))
	}
	if d.Contents != nil && has(config.SearchScreenshotText) {
		r.add(config.SearchScreenshotText, NewScreenshotText(d.Env, filesCfg, d.Contents))
	}
	var clipboard *Clipboard
	if has(config.SearchClipboard) && d.Clipboard != nil {
		clipboard = NewClipboard(d.Clipboard, cfg.Previews)
		clipboard.send = send
		r.add(config.SearchClipboard, clipboard)
	}
	if has(config.SearchClipboardActions) && d.Clipboard != nil {
		r.add(config.SearchClipboardActions, NewClipboardActions(ClipboardActionsDeps{
			Newest: newestText, Home: home, Env: d.Env, Mail: d.Mail, Converts: converts,
		}))
	}
	add(config.SearchEmoji, func() Provider {
		return keep(fmt.Sprintf("emoji\x00%d", d.SkinTone), wholeSource(NewEmoji(d.Emoji, d.SkinTone, d.SetSkinTone)), keepSpec{})
	})
	add(config.SearchCharacters, func() Provider { return NewCharacters(charnames.Shared) })
	for _, group := range []struct {
		provider config.LauncherSearchProvider
		load     func(ctx context.Context) []Control
	}{{config.SearchToggles, d.Toggles}, {config.SearchMedia, d.Media}, {config.SearchCapture, d.Capture}} {
		if has(group.provider) && group.load != nil {
			r.add(group.provider, NewControls(group.load))
		}
	}
	if has(config.SearchSystemInfo) && d.Machine != nil {
		r.add(config.SearchSystemInfo, NewSystemInfo(*d.Machine, kernfs.Proc, func() *Level { return processesLevel(d.Getenv) }))
	}
	if has(config.SearchUserServices) && d.UserUnits != nil {
		r.add(config.SearchUserServices, NewUserServices(d.UserUnits, d.PausedUnits, d.Env))
	}
	levels := PickerLevels{}
	if has(config.SearchProcesses) {
		levels.Processes = func() *Level { return processesLevel(d.Getenv) }
	}
	if has(config.SearchCalculatorHistory) && d.Calculations != nil {
		levels.Calculations = func() *Level { return CalculationsLevel(d.Calculations) }
	}
	if d.Browser != nil {
		if has(config.SearchBookmarks) {
			r.add(config.SearchBookmarks, NewBookmarks(d.Env, d.Browser))
			levels.Bookmarks = func() *Level { return bookmarksLevel(d.Env, d.Browser) }
		}
		if has(config.SearchVisited) {
			r.add(config.SearchVisited, NewVisitedPages(d.Env, d.Browser, has(config.SearchBookmarks)))
			levels.Visited = func() *Level { return visitedLevel(d.Env, d.Browser) }
		}
		if has(config.SearchBrowserTabs) && d.Compositor.Windows != nil {
			r.add(config.SearchBrowserTabs, NewBrowserTabs(d.Env, d.Browser, d.Compositor.Windows))
		}
	}
	if has(config.SearchEmoji) {
		levels.Emoji = func() *Level { return EmojiLevel(d.Emoji, d.SkinTone, d.SetSkinTone) }
	}
	if has(config.SearchCharacters) {
		levels.Characters = func() *Level { return CharactersLevel(charnames.Shared) }
	}
	if has(config.SearchVault) && d.Vault != nil {
		levels.Vault = func() *Level { return ModeLevel(d.Vault(), shelllocale.T("launcher-picker-vault")) }
	}
	if pickers := NewPickers(clipboard, levels); len(pickers.items) > 0 {
		r.level.Providers = append(r.level.Providers, pickers)
	}
	r.level.Scopes, r.level.prefixScopes = r.scopes(cfg.Providers)
	r.level.Shortcuts = NewShortcuts(cfg, d.Config, func() { d.Env.Spawn(settingspage.Setting{Path: config.LauncherHotkeysPath}.Argv()) })
	if has(config.SearchWeb) {
		fc := FallbacksConfig{
			Env: d.Env, Order: cfg.Fallbacks, Web: NewWeb(cfg.WebEngine, cfg.WebURL), Quicklinks: cfg.Quicklinks,
			Narrows: func(source config.LauncherSearchProvider) bool { return scopeOf(r.level.Scopes, source) != nil },
		}
		if ai != nil && slices.Contains(cfg.Fallbacks, config.FallbackAI) {
			fc.AskAI = func(_ context.Context, query string) Outcome { return ai.Ask(query) }
		}
		var fallbacks Provider = NewFallbacks(fc)
		if slices.Contains(cfg.Fallbacks, config.FallbackScripts) && scripts != nil {
			fc.Scripts = scripts
			fallbacks = keep("fallback-scripts\x00"+scripts.d.Dir, wholeSource(NewFallbacks(fc)), keepSpec{watch: filesAt([]string{scripts.d.Dir})})
		}
		r.add(config.SearchWeb, fallbacks)
	}
	if d.Sources != nil {
		d.Sources.retain(keys)
	}
	return r.level
}

// NewSelectionRoot builds the level `lysctl launcher -show selection`
// opens on from the configuration: the selection's rows, their actions
// drawn from the sources enabled, or a message while the selection
// source is not.
func NewSelectionRoot(cfg config.LauncherSearchConfig, d Deps, home string) *Level {
	has := func(p config.LauncherSearchProvider) bool { return slices.Contains(cfg.Providers, p) }
	if !has(config.SearchSelection) || d.Selection == nil {
		return SelectionLevel(nil)
	}
	sd := SelectionDeps{Read: d.Selection, Env: d.Env, Home: home, Files: FileSet{Env: d.Env, Home: home, Ops: d.FileOps}}
	if has(config.SearchWeb) {
		sd.Web = NewWeb(cfg.WebEngine, cfg.WebURL)
	}
	if has(config.SearchTranslate) {
		sd.Translator = d.Translator
	}
	if has(config.SearchDictionary) {
		sd.Definitions = d.Definitions
	}
	if has(config.SearchNotes) {
		sd.Notes = d.Notes
	}
	if has(config.SearchMail) && d.Mail != nil {
		sd.Mail, sd.Files.Send = d.Mail, NewSendByMail(*d.Mail)
	}
	if has(config.SearchBitwardenSend) && d.Bitwarden.Secrets != nil && d.Bitwarden.Vault != nil {
		if _, ok := d.Bitwarden.Vault.(FileVault); ok {
			sd.Files.SendFile = NewBitwardenFileSend(d.Bitwarden)
		}
	}
	if has(config.SearchScripts) {
		if dir, err := commandsDir(cfg.CommandsDir, home, rootEnv(d.Getenv, home)); err != nil {
			log.Printf("launcher: no scripts for the selection: %v", err)
		} else {
			sd.Scripts = NewScripts(ScriptsDeps{Env: d.Env, Dir: dir, Home: home, After: d.After, Now: d.Now})
		}
	}
	return SelectionLevel(NewSelection(sd))
}

// rootBuilder collects the root's providers and the source each came
// from.
type rootBuilder struct {
	level *Level
	from  map[config.LauncherSearchProvider][]Provider
}

// add adds providers of source.
func (r *rootBuilder) add(source config.LauncherSearchProvider, providers ...Provider) {
	r.level.Providers = append(r.level.Providers, providers...)
	r.from[source] = append(r.from[source], providers...)
}

// scopes are the sources added with rows of their own and those with a
// prefix of their own, in order, each titled as the settings name it.
func (r *rootBuilder) scopes(order []config.LauncherSearchProvider) ([]Scope, []Scope) {
	var rows, prefixed []Scope
	for _, source := range order {
		providers := r.from[source]
		prefixes := prefixesOf(providers)
		lists := slices.ContainsFunc(providers, listsRows)
		if !lists && len(prefixes) == 0 {
			continue
		}
		sc := Scope{Source: source, Title: SourceTitle(source), Providers: providers, prefixes: prefixes}
		if lists {
			rows = append(rows, sc)
		}
		if len(prefixes) > 0 {
			prefixed = append(prefixed, sc)
		}
	}
	return rows, prefixed
}

// listsRows reports a provider with rows under a heading of their own.
func listsRows(p Provider) bool {
	s := p.Spec().Section
	return s != SectionAnswer && s != SectionNone
}

// commandsDir is where the scripts are: the configured directory, else
// launcher/commands under the shell's XDG config directory.
func commandsDir(configured, home string, env xdg.Env) (string, error) {
	if configured != "" {
		return xdg.ExpandHome(configured, home), nil
	}
	dir, ok := env.ConfigDir(identity.Name)
	if !ok {
		return "", errors.New("no commands directory: neither XDG_CONFIG_HOME nor HOME is an absolute path")
	}
	return filepath.Join(dir, "launcher", "commands"), nil
}

// IndexConfig is what the shell's file index covers: the configured
// roots, home without any, their exclusions, and the desktop's recent
// files under the XDG data home getenv names.
func IndexConfig(cfg config.LauncherSearchConfig, getenv func(string) string, home string) (fileindex.Config, error) {
	roots := make([]string, 0, max(len(cfg.FileRoots), 1))
	for _, r := range cfg.FileRoots {
		roots = append(roots, xdg.ExpandHome(r, home))
	}
	if len(roots) == 0 {
		roots = []string{home}
	}
	recent, err := recentfiles.DefaultPath(rootEnv(getenv, home))
	if err != nil {
		return fileindex.Config{}, fmt.Errorf("no list of recent files: %w", err)
	}
	return fileindex.Config{Roots: roots, Rules: fileindex.Rules{Exclude: cfg.FileExclude}, RecentPath: recent}, nil
}

// ContentConfig is what the shell's content index reads, for its
// sources in cfg: the content roots while file-contents is on, and
// shotDirs, the screenshot folders, while screenshot-text is; ok is
// false when it reads nothing. Its database and readers are the
// caller's.
func ContentConfig(cfg config.LauncherSearchConfig, shotDirs []string, home string) (c contentindex.Config, ok bool) {
	c.Rules = fileindex.Rules{Exclude: cfg.FileExclude}
	if slices.Contains(cfg.Providers, config.SearchFileContents) {
		for _, r := range cfg.ContentRoots {
			c.Roots = append(c.Roots, filepath.Clean(xdg.ExpandHome(r, home)))
		}
	}
	if slices.Contains(cfg.Providers, config.SearchScreenshotText) {
		c.ShotDirs = slices.Clone(shotDirs)
	}
	return c, len(c.Roots) > 0 || len(c.ShotDirs) > 0
}

// SessionLanguage is the language the session asks for first, "" for
// none.
func SessionLanguage() string {
	if langs := i18n.RequestedLanguages(); len(langs) > 0 {
		return langs[0].Language()
	}
	return ""
}
