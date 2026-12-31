package bar

import (
	"context"
	"crypto/rand"
	"log"
	"net/http"
	"os/exec"
	"path/filepath"
	"sync/atomic"
	"time"

	"github.com/stubbedev/lys/agents/model"
	"github.com/stubbedev/lys/agents/model/access"
	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/contacts/personcard"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/desktopentry"
	"github.com/stubbedev/lys/desktop/dochelper"
	"github.com/stubbedev/lys/desktop/emoji"
	"github.com/stubbedev/lys/desktop/fileops"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/desktop/mounttable"
	"github.com/stubbedev/lys/desktop/service/rfkill"
	"github.com/stubbedev/lys/desktop/settingspage"
	"github.com/stubbedev/lys/desktop/shell/apptheme"
	"github.com/stubbedev/lys/desktop/shell/barview"
	libi18n "github.com/stubbedev/lys/lib/i18n"
	"github.com/stubbedev/lys/lib/kernfs"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/mcp"
	"github.com/stubbedev/lys/secrets/client"
	timeclock "github.com/stubbedev/lys/shell/internal/clock"
	"github.com/stubbedev/lys/shell/service/fileindex"
	engine "github.com/stubbedev/lys/shell/service/launcher"
	"github.com/stubbedev/lys/shell/service/launcher/answer"
	"github.com/stubbedev/lys/shell/service/launcher/modes"
	"github.com/stubbedev/lys/shell/service/launcher/rowid"
	"github.com/stubbedev/lys/shell/service/launcher/search"
	"github.com/stubbedev/lys/shell/service/launcher/typetext"
	"github.com/stubbedev/lys/shell/service/launcherbus"
	"github.com/stubbedev/lys/shell/service/launcheripc"
	"github.com/stubbedev/lys/shell/service/layouts"
	"github.com/stubbedev/lys/shell/service/sysinfo"
	"github.com/stubbedev/lys/shell/service/timers"
	"github.com/stubbedev/lys/shell/service/weather"
	"github.com/stubbedev/lys/shell/shell/launcher"
	"github.com/stubbedev/lys/shell/shell/notifyui"
	"github.com/stubbedev/lys/shell/shell/quicklook"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/transfer"
)

// launcherShell is what the launcher draws on beyond the module context:
// the wallpaper picker's service (nil without one), the compositor's
// focused output and the session bus.
type launcherShell struct {
	wallpapers launcher.Wallpapers
	focused    func() (string, bool)
	// session is the shell's session bus, nil without one: the keyring
	// and the vault the launcher reads.
	session *dbus.Conn
	// system is the shell's system bus, nil without one.
	system *dbus.Conn
	// rules are the user's for what a chat may do.
	rules func() mcp.Settings
}

// launcherHost is the launcher started in process: stop closes the
// socket, open toggles the search panel, as `lysctl launcher -show search`
// does, run runs a row, as `lysctl launcher run` does, and served is
// the launcher for the bus.
type launcherHost struct {
	stop, open func()
	run        func(rowid.ID)
	served     launcherbus.Launcher
}

// startLauncher serves the launcher socket from the shell: `lys-shell
// launcher` sessions open the surface on the UI loop, which reads the
// live config on every session (so a reload reaches the next one).
func startLauncher(ui shellUI, live func() ModuleContext, sh launcherShell) launcherHost {
	application, outputs, current, font := ui.app, ui.outputs, ui.config, ui.font
	ctx := live()
	compositor := modes.CompositorOn(ctx.Compositor, ctx.WM)
	deps := launcher.Deps{
		Home:          ui.home,
		Windows:       compositor.Windows,
		Now:           ui.clock.Now,
		Getenv:        ctx.Getenv,
		Emoji:         emoji.Table(ctx.Getenv),
		Spawner:       ctx.Spawner,
		Apps:          ctx.Apps,
		MIME:          ctx.MIME,
		Invoke:        application.Invoke,
		FileIcons:     ui.fileIcons,
		Wallpapers:    sh.wallpapers,
		FocusedOutput: sh.focused,
		After: func(d time.Duration, fn func()) func() {
			stop := ui.clock.AfterFunc(d, func() { application.Invoke(fn) })
			return func() { stop() }
		},
		Config: current,
		Open: func(cfg app.LayerConfig) (launcher.Window, error) {
			w, err := application.NewLayer(cfg)
			if err != nil {
				return nil, err
			}
			return w, nil
		},
		Font:          font,
		Documents:     dochelper.Opener(""),
		ReadText:      ui.images.Read,
		Variants:      app.FontVariantsOf(font),
		Sheet:         ui.sheet,
		SheetPriority: apptheme.Priority,
		Outputs:       outputs,
		Watch:         application,
		MonitorWidth: func() int {
			if outs := outputs(); len(outs) > 0 {
				return int(outs[0].LogicalW)
			}
			return 0
		},
		Copy:          func(text string) error { return application.Clipboard().WriteText(text) },
		Type:          typetext.Type,
		Paste:         typetext.Paste,
		OpenFile:      quicklook.Opener(application),
		QuickLookMail: ui.mail,
		Fonts:         ui.fonts,
		QuickLook:     quicklook.Of(application, ui.sheet, func() *app.Output { return quicklook.FirstOutput(outputs()) }),
		OpenHistory:   func() (*engine.History, error) { return engine.OpenHistory(ui.clock.Now) },
		FireHook: func(command string, hook engine.HookContext) {
			engine.FireHook(ctx.Spawner, command, hook)
		},
		OpenFileIndex: fileindex.Open,
		ShowItem:      engine.ShowItem,
		OpenFrecency: func() (*search.Frecency, error) {
			return search.OpenLearned(xdg.Env(ctx.Getenv), ui.clock.Now)
		},
	}
	var surface *launcher.Surface
	var sessions inProcessSessions
	if ctx.Clipboard != nil {
		deps.Clipboard = ctx.Clipboard
	}
	if ctx.Bitwarden != nil {
		deps.Vault = func() engine.Mode { return newVaultMode(ctx.Bitwarden, application.Invoke, ui.clock.Now) }
	}
	extras := panelExtras{
		browser: newBrowserIndex(ui.home), rates: newCurrencyRates(ui.clock.Now), compositor: compositor,
		clipboard: deps.Clipboard, vault: deps.Vault, emoji: deps.Emoji, now: ui.clock.Now,
		radios: rfkill.New(rfkill.DevicePath), public: newPublicAddressLookup(),
		trash:  launcherTrash{dirs: func() []string { return fileops.SystemDirs(ui.home, mounttable.CurrentUser()) }},
		timers: timers.New(ui.clock, desktopNotifier{}), calculations: newCalculations(xdg.Env(ctx.Getenv), ui.clock.Now),
		scriptLines: search.NewScriptLines(),
		languages:   newLanguageShelves(xdg.Env(ctx.Getenv), ui.home, ui.clock), translation: &http.Client{},
		switchUser: switchUser(exec.LookPath),
		machine:    &search.Machine{Kernel: ctx.Kernel, Disk: ui.home, Sample: waitOn(ui.clock, sysinfo.SampleSpan)},
		outputs:    &launcherOutputs{compositor: ctx.Compositor, wm: ctx.WM}, displayChanges: search.NewDisplayChanges(ui.clock),
		content: &launcherContent{}, home: ui.home, token: tokensOf(application),
		layouts:    newLauncherLayouts(ctx.Compositor, xdg.Env(ctx.Getenv), ui.clock),
		aiRegistry: launcherAIRegistry(sh, ctx.Getenv), aiRules: sh.rules, aiChats: newLauncherAIChats(xdg.Env(ctx.Getenv), ui.clock.Now),
	}
	deps.FilesTouched = extras.content.Touched
	if sh.session != nil {
		extras.keyring = launcherKeyring{conn: sh.session}
		extras.calendars = calendarapi.NewClient(sh.session)
		extras.notes = newLauncherNotes(sh.session, application)
		extras.contacts = contactsapi.NewApp(sh.session)
		deps.People = func() *launcher.People { return launcherPeople(live(), extras.contacts) }
		extras.aiAccess = access.New(access.Effects{Keyring: client.NewKeychain(sh.session), Over: http.DefaultTransport, Now: ui.clock.Now, Env: xdg.Env(ctx.Getenv)}).Source
		if ctx.Bitwarden != nil {
			extras.bitwardenVault = launcherVault{host: ctx.Bitwarden, conn: sh.session}
		}
	}
	if sh.wallpapers != nil {
		extras.openWallpapers = func() { surface.Open(sessions.open(launcher.WallpaperMode)) }
	}
	deps.Search = panelDeps(current, live, extras)
	surface = launcher.New(deps)
	host := launcherHost{
		stop:   extras.close,
		open:   func() { surface.Open(sessions.open(launcher.SearchMode)) },
		run:    func(id rowid.ID) { surface.Open(launcher.RunSession(sessions.next(), id)) },
		served: surface.Served(),
	}
	stopSocket, err := launcheripc.NewServer(surface).Listen()
	if err != nil {
		log.Printf("launcher: the launcher socket is unavailable: %v", err)
		return host
	}
	host.stop = func() {
		stopSocket()
		extras.close()
	}
	return host
}

// inProcessSessions numbers the sessions the shell opens itself.
type inProcessSessions struct{ last atomic.Uint64 }

// next is the id of the next session the shell opens itself.
func (s *inProcessSessions) next() uint64 { return 1<<63 | s.last.Add(1) }

// open is a session the shell opens itself, in mode.
func (s *inProcessSessions) open(mode string) *launcheripc.Session {
	sess, _ := launcheripc.NewSession(s.next(), launcheripc.SessionOptions{Mode: &mode}, false, nil)
	return sess
}

// newBrowserIndex reads the browsers of this home directory; without one
// the panel offers neither bookmarks nor history.
func newBrowserIndex(home string) *search.BrowserIndex {
	configDir, configOK := xdg.OS.ConfigDir(identity.Name)
	cacheDir, cacheOK := xdg.OS.CacheDir(identity.Name)
	if !configOK || !cacheOK || !filepath.IsAbs(home) {
		log.Print("launcher: XDG_CONFIG_HOME, XDG_CACHE_HOME and HOME are not absolute paths: browser bookmarks and history are unavailable")
		return nil
	}
	return search.NewBrowserIndex(home, filepath.Dir(configDir), filepath.Join(cacheDir, "favicons"))
}

// panelDeps is what each search session draws on. It asks live each time,
// on the UI loop as a session opens: a service that started after the
// shell did is in the context by then.
func panelDeps(current func() *config.Config, live func() ModuleContext, extras panelExtras) func() search.Deps {
	settingsPages := search.NewSettingsPages(settingspage.NewLister())
	return func() search.Deps {
		cfg := current()
		ctx := live()
		controls := controlSourcesOf(ctx)
		controls.wallpaper = extras.openWallpapers
		controls.airplane = extras.radios
		terminal := engine.FindTerminal(cfg.Launcher.Terminal, ctx.Getenv)
		env := search.RealEnv(ctx.Spawner, ctx.Apps.Wait, terminal, ctx.RunPower)
		env.Undo = ctx.Undo
		d := search.Deps{
			Getenv:          ctx.Getenv,
			Now:             extras.now,
			Env:             env,
			Compositor:      extras.compositor,
			Browser:         extras.browser,
			Toggles:         controls.toggles,
			Media:           controls.mediaControls,
			Capture:         controls.captureControls,
			SettingsPages:   settingsPages,
			ApplicationDirs: desktopentry.ApplicationDirs(xdg.OS),
		}
		d.SkinTone = search.SkinToneOf(cfg.Launcher.Emoji.SkinTone)
		if write := ctx.WriteConfig; write != nil {
			d.SetSkinTone = func(tone emoji.SkinTone, saved func(error)) {
				write([]config.Change{config.Set(skinTonePath, string(search.SkinToneName(tone)))}, saved)
			}
			d.Config = launcherConfig{write: write}
		}
		if cfg.Launcher.Search.CurrencyRates && extras.rates != nil {
			d.Rates = extras.rates
		}
		d.Clipboard, d.Vault, d.Emoji = extras.clipboard, extras.vault, extras.emoji
		if ctx.Mailbox != nil {
			d.Mail = ctx.Mailbox.launcherMail(ctx)
		}
		d.Power = powerDeps(ctx)
		d.Display = displayDeps(ctx, current)
		if extras.outputs != nil {
			d.Display.Outputs, d.Display.Changes = extras.outputs, extras.displayChanges
		}
		if extras.content != nil {
			if c := extras.content.get(cfg, ctx.Getenv, extras.home, ctx.MIME); c != nil {
				d.Contents = c
			}
		}
		if ctx.Contacts != nil {
			d.Contacts = &search.People{Book: ctx.Contacts, Windows: personWindows{window: extras.contacts, token: extras.token}, Settle: search.MailSettle, After: search.Wait}
		}
		if ctx.Pulse != nil {
			d.Audio = ctx.Pulse
		}
		if ctx.IdleInhibit != nil {
			d.Inhibitor = ctx.IdleInhibit
		}
		d.Network = networkDepsOf(ctx, extras.public)
		d.Timers, d.Random, d.Background, d.Calculations = extras.timers, rand.Reader, themeBackground(ctx.Style), extras.calculations
		if extras.notes != nil {
			d.Notes, d.NoteWindows = extras.notes.store, extras.notes.windows
			if ctx.WriteConfig != nil {
				d.NoteWall = noteWall{current: current, write: ctx.WriteConfig}
			}
		}
		if extras.layouts != nil {
			d.LayoutKeeper = extras.layouts.keeper(ctx.WM, layouts.DesktopLauncher{
				Dirs: d.ApplicationDirs, Locales: libi18n.LocalesOf(libi18n.Languages(ctx.Getenv)), Context: engine.AppContext(ctx.Spawner, terminal, ""),
			})
		}
		d.Spellers = extras.languages.spellersFor(cfg.Launcher.Search.SpellingLanguages, ctx.Getenv)
		d.Definitions = extras.languages.definitionBooks
		if t := translatorFor(cfg.Launcher.Search.Translate, extras.translation); t != nil {
			d.Translator = t
		}
		d.After, d.ScriptLines = search.Wait, extras.scriptLines
		if ctx.Bluetooth != nil {
			d.Bluetooth = launcherBluetooth{src: ctx.Bluetooth}
		}
		if ctx.Focus != nil {
			d.Focus = ctx.Focus
		}
		if ctx.Notifications != nil {
			d.DND = ctx.Notifications
			d.Notifications = &launcherNotifications{svc: ctx.Notifications, icons: cfg.Notification.IconSource, minter: notifyui.Minter(ctx.App)}
		}
		if ctx.SNI != nil && ctx.Tray != nil {
			d.Tray = launcherTray{store: ctx.SNI, tray: ctx.Tray}
		}
		if ctx.Drives != nil || ctx.MTP != nil {
			d.Drives = launcherDrives{client: ctx.Drives, proc: kernfs.Proc, mtp: ctx.MTP}
		}
		d.Trash = extras.trash
		if ctx.Calendar != nil && ctx.Calendar.Available() {
			windows := calendarWindows{window: ctx.CalendarWindow, token: extras.token}
			writing := search.EventWriting{Store: extras.calendars, Words: calendarWords(ctx), To: ctx.Calendar.ForEvents, Locale: wordsLocale()}
			d.Calendar, d.Reminders = &search.CalendarDeps{Events: extras.calendars, Windows: windows, Writing: writing}, extras.calendars
			d.Todos = launcherTodos(ctx, extras.calendars, windows)
		}
		d.Agents = launcherAgents(ctx, extras.home, extras.token)
		d.SwitchUser, d.Machine = extras.switchUser, extras.machine
		d.WorldZones = func() []*time.Location { return worldClockZones(cfg.WorldClock.Format, extras.now()) }
		if ctx.Weather != nil && ctx.Forecasts != nil {
			d.Weather = search.WeatherDeps{Forecasts: launcherForecasts{
				source: ctx.Forecasts, settings: func() weather.Settings { return weatherSettings(cfg.Weather) }, cached: ctx.Weather.Weather,
				units: weatherUnitsIn(ctx), language: search.SessionLanguage(), now: extras.now,
			}, Settle: search.WeatherSettle, After: search.Wait}
		}
		if ctx.UserUnits != nil {
			d.UserUnits = ctx.UserUnits
		}
		if ctx.PausedUnits != nil {
			d.PausedUnits = func() []string { return pausedUserUnits(ctx.PausedUnits) }
		}
		d.Keyring = extras.keyring
		if ctx.Bitwarden != nil && ctx.App != nil {
			d.Bitwarden = search.BitwardenDeps{
				Vault: extras.bitwardenVault, Secrets: launcherSecrets{host: ctx.Bitwarden, invoke: ctx.App.Invoke},
				Presets: launcherPresets(ctx.Bitwarden), SendLifetime: bwSendLifetimes[bwSendDefaultLifetime], Now: extras.now,
			}
		}
		d.FileOps = launcherFileOps{bin: fileops.SystemBin}
		if ctx.App != nil {
			d.Selection = primarySelection{invoke: ctx.App.Invoke, offer: dataControlPrimary(ctx.App)}.read
		}
		tools := newLauncherAITools(extras.aiRegistry, extras.aiRules, extras.home)
		d.AI = search.AIDeps{Access: extras.aiAccess, Chats: extras.aiChats, Tools: tools, Judge: tools}
		if ctx.App != nil && ctx.MIME != nil {
			put := func(content transfer.Content) (func(), error) { return putOnClipboard(ctx.App, ctx.Clipboard, content) }
			d.Captures = search.CaptureDeps{
				Dirs:  captureDirs(cfg, ctx.Getenv),
				Files: launcherCaptures{put: awaitLoop(ctx.App, put), types: ctx.MIME, bin: fileops.SystemBin},
			}
		}
		return d
	}
}

// panelExtras is what the search panel draws on beyond the module
// context: the browsers' bookmarks and history, the currency rates and
// what the compositor offers (each nil without one), the clipboard history
// and the vault mode (nil without them), the clock, how to open the wallpaper
// picker (nil without one), the kill switches Airplane Mode flips, the
// public address lookup and the trash (each nil without one), the
// launcher's timers, the calculator history (nil without a state
// directory), the notes and their windows (nil without a data directory), Switch User (nil without lys-login), the machine the
// System answer reads, and the keyring and the vault the passwords and
// codes are read from (nil without a session bus), and the outputs
// the Displays source changes with the change of them waiting to be kept,
// the content index the content sources read, the home directory, and
// where Save Layout keeps lys-wm's layout (nil off lys-wm).
type panelExtras struct {
	browser        *search.BrowserIndex
	rates          *answer.Rates
	compositor     modes.Compositor
	clipboard      modes.ClipboardHistory
	vault          func() engine.Mode
	emoji          func() []emoji.Emoji
	now            func() time.Time
	openWallpapers func()
	radios         airplaneSwitch
	public         search.PublicAddresses
	trash          search.Trash
	timers         *timers.Service
	// calendars is lys-calendar, asked only where there is a session bus.
	calendars calendarapi.Client
	// contacts is the window of the people, nil without a session bus.
	contacts     personcard.Window
	token        tokenMinter
	calculations search.CalculatorHistory
	// notes are nil without a session bus.
	notes          *launcherNotes
	switchUser     func(ctx context.Context) error
	machine        *search.Machine
	keyring        search.Keyring
	scriptLines    *search.ScriptLines
	bitwardenVault search.Vault
	languages      *languageShelves
	translation    *http.Client
	outputs        *launcherOutputs
	displayChanges *search.DisplayChanges
	content        *launcherContent
	home           string
	layouts        *launcherLayouts
	aiRegistry     func() *mcp.Registry
	aiRules        func() mcp.Settings
	aiChats        search.AIChatStore
	aiAccess       func(config.LauncherAIProvider) model.CredentialSource
}

// close lets go of the connections, the notes and the index the panel kept.
func (e panelExtras) close() {
	e.outputs.close()
	e.content.close()
	if e.notes != nil {
		e.notes.close()
	}
}

// worldClockZones are the zones the world clock's format names, those
// that load; a format that does not render is logged.
func worldClockZones(format string, now time.Time) []*time.Location {
	clock := barview.NewWorldClock(format, shelllocale.ClockNames(), time.LoadLocation)
	if _, err := clock.Render(now); err != nil {
		log.Printf("launcher: the world clock's zones: %v", err)
	}
	return clock.Zones()
}

// waitOn waits d on clock.
func waitOn(clock timeclock.Clock, d time.Duration) func() {
	return func() {
		done := make(chan struct{})
		clock.AfterFunc(d, func() { close(done) })
		<-done
	}
}

// skinTonePath is where a skin tone picked from an emoji's actions is kept.
const skinTonePath = "launcher.emoji.skin-tone"

// newCurrencyRates keeps the ECB rates in the cache directory; without one
// the panel answers no currencies.
func newCurrencyRates(now func() time.Time) *answer.Rates {
	cacheDir, ok := xdg.OS.CacheDir(identity.Name)
	if !ok {
		log.Print("launcher: XDG_CACHE_HOME is not an absolute path: currency answers are unavailable")
		return nil
	}
	return answer.NewRates(answer.FeedURL, filepath.Join(cacheDir, "fx.xml"), now)
}
