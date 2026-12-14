package bar

import (
	"crypto/rand"
	"errors"
	"log"
	"path/filepath"
	"sync/atomic"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/desktopentry"
	"github.com/stubbedev/lys/desktop/dochelper"
	"github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/desktop/service/rfkill"
	"github.com/stubbedev/lys/desktop/settingspage"
	"github.com/stubbedev/lys/desktop/shell/apptheme"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/ui/app"

	"github.com/stubbedev/lys/shell/internal/launcheripc"
	"github.com/stubbedev/lys/shell/service/fileindex"
	engine "github.com/stubbedev/lys/shell/service/launcher"
	"github.com/stubbedev/lys/shell/service/launcher/answer"
	"github.com/stubbedev/lys/shell/service/launcher/modes"
	"github.com/stubbedev/lys/shell/service/launcher/search"
	"github.com/stubbedev/lys/shell/service/launcher/typetext"
	"github.com/stubbedev/lys/shell/service/timers"
	"github.com/stubbedev/lys/shell/service/udisks"
	"github.com/stubbedev/lys/shell/shell/filebrowser"
	"github.com/stubbedev/lys/shell/shell/launcher"
	"github.com/stubbedev/lys/shell/shell/notifyui"
	"github.com/stubbedev/lys/shell/shell/quicklook"
)

// startLauncher serves the launcher socket from the shell: `lys-shell
// launcher` sessions open the
// surface on the UI loop, which reads the live config on every session
// (so a reload reaches the next one). The returned stop closes the
// socket; open toggles the search panel in process, as a bare
// `lys-shell launcher` does.
// launcherShell is what the launcher draws on beyond the module context:
// the wallpaper picker's service (nil without one) and the compositor's
// focused output.
type launcherShell struct {
	wallpapers launcher.Wallpapers
	focused    func() (string, bool)
}

func startLauncher(ui shellUI, live func() ModuleContext, sh launcherShell) (stop, open func()) {
	application, outputs, current, font := ui.app, ui.outputs, ui.config, ui.font
	ctx := live()
	compositor := modes.CompositorOn(ctx.Compositor)
	deps := launcher.Deps{
		Home:          ui.home,
		Windows:       compositor.Windows,
		Now:           ui.clock.Now,
		Getenv:        ctx.Getenv,
		Emoji:         modes.EmojiTable(ctx.Getenv),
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
		Copy: func(text string) {
			if c := application.Clipboard(); c != nil {
				if err := c.WriteText(text); err != nil {
					log.Printf("launcher: copy: %v", err)
				}
			}
		},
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
			path, ok := search.FrecencyPath(xdg.Env(ctx.Getenv))
			if !ok {
				return nil, errors.New("launcher: no state directory: uses will not be remembered")
			}
			return search.OpenFrecency(path, ui.clock.Now)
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
		trash:  launcherTrash{dirs: filebrowser.SystemTrashDirs(ui.home, filebrowser.CurrentUser())},
		timers: newLauncherTimers(ui.clock), calculations: newCalculations(xdg.Env(ctx.Getenv), ui.clock.Now),
	}
	if sh.wallpapers != nil {
		extras.openWallpapers = func() { surface.Open(sessions.open(launcher.WallpaperMode)) }
	}
	deps.Search = panelDeps(current, live, extras)
	surface = launcher.New(deps)
	open = func() { surface.Open(sessions.open(launcher.SearchMode)) }
	stop, err := launcheripc.NewServer(surface).Listen()
	if err != nil {
		log.Printf("launcher: the launcher socket is unavailable: %v", err)
		return func() {}, open
	}
	return stop, open
}

// inProcessSessions numbers the sessions the shell opens itself.
type inProcessSessions struct{ last atomic.Uint64 }

// open is a session the shell opens itself, in mode.
func (s *inProcessSessions) open(mode string) *launcheripc.Session {
	sess, _ := launcheripc.NewSession(1<<63|s.last.Add(1), launcheripc.SessionOptions{Mode: &mode}, false, nil)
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
		d := search.Deps{
			Getenv:          ctx.Getenv,
			Now:             extras.now,
			Env:             search.RealEnv(ctx.Spawner, ctx.Apps.Wait, engine.FindTerminal(cfg.Launcher.Terminal, ctx.Getenv), ctx.RunPower),
			Compositor:      extras.compositor,
			Browser:         extras.browser,
			Toggles:         controls.toggles,
			Media:           controls.mediaControls,
			Capture:         controls.captureControls,
			SettingsPages:   settingsPages,
			ApplicationDirs: desktopentry.ApplicationDirs(xdg.OS),
		}
		d.SkinTone = search.SkinToneOf(cfg.Launcher.Emoji.SkinTone)
		if set := ctx.SetConfig; set != nil {
			d.SetSkinTone = func(tone modes.SkinTone, saved func(error)) {
				set(skinTonePath, string(search.SkinToneName(tone)), saved)
			}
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
		if ctx.Contacts != nil {
			if book := ctx.Contacts.current(); book != nil {
				d.Contacts = book
			}
		}
		if ctx.Pulse != nil {
			d.Audio = ctx.Pulse
		}
		if ctx.IdleInhibit != nil {
			d.Inhibitor = ctx.IdleInhibit
		}
		d.Network = networkDepsOf(ctx, extras.public)
		d.Timers, d.Random, d.Background, d.Calculations = extras.timers, rand.Reader, themeBackground(ctx.Style), extras.calculations
		if ctx.Bluetooth != nil {
			d.Bluetooth = launcherBluetooth{src: ctx.Bluetooth}
		}
		if ctx.Notifications != nil {
			d.DND = ctx.Notifications
			d.Notifications = &launcherNotifications{svc: ctx.Notifications, icons: cfg.Notification.IconSource, minter: notifyui.Minter(ctx.App)}
		}
		if ctx.SNI != nil && ctx.Tray != nil {
			d.Tray = launcherTray{store: ctx.SNI, tray: ctx.Tray}
		}
		if ctx.Drives != nil {
			d.Drives = launcherDrives{client: ctx.Drives, proc: udisks.ProcRoot}
		}
		d.Trash = extras.trash
		return d
	}
}

// panelExtras is what the search panel draws on beyond the module
// context: the browsers' bookmarks and history, the currency rates and
// what the compositor offers (each nil without one), the clipboard history
// and the vault mode (nil without them), the clock, how to open the wallpaper
// picker (nil without one), the kill switches Airplane Mode flips, the
// public address lookup and the trash (each nil without one), the
// launcher's timers, and the calculator history (nil without a state
// directory).
type panelExtras struct {
	browser        *search.BrowserIndex
	rates          *answer.Rates
	compositor     modes.Compositor
	clipboard      modes.ClipboardHistory
	vault          func() engine.Mode
	emoji          func() []modes.Emoji
	now            func() time.Time
	openWallpapers func()
	radios         airplaneSwitch
	public         search.PublicAddresses
	trash          search.Trash
	timers         *timers.Service
	calculations   search.CalculatorHistory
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
