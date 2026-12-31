package settings

import (
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"slices"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/desktopentry"
	"github.com/stubbedev/lys/desktop/mime"
	"github.com/stubbedev/lys/desktop/opener"
	"github.com/stubbedev/lys/desktop/service/clipboard"
	"github.com/stubbedev/lys/desktop/service/recorder/devicechoice"
	"github.com/stubbedev/lys/desktop/settingspage"
	"github.com/stubbedev/lys/desktop/shell/apptheme"
	"github.com/stubbedev/lys/desktop/shell/barview"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/spawn"
	"github.com/stubbedev/lys/desktop/useraccount"
	"github.com/stubbedev/lys/lib/hibernate"
	"github.com/stubbedev/lys/lib/icons"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/wmipc/wmclient"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/login/dmsocket"
	"github.com/stubbedev/lys/settings/internal/accounts"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/settings/internal/wmconfig"
	"github.com/stubbedev/lys/shell/service/sysinfo"
	"github.com/stubbedev/lys/shell/service/widgetipc"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

const fontPx = 14

// Run loads the config and shows the settings window until it closes.
// A config that cannot load is an error: the window edits
// it, so there is nothing to show without it.
func Run(page, setting string) error {
	// raise is set once the window exists; forwarded launches buffer
	// until Bind, after it.
	var raise func(args []string)
	ins, primary, err := claimInstance(app.OSInvocation(os.Args[1:]), func(args []string) { raise(args) })
	switch {
	case err != nil:
		// No socket for the guard: run anyway, as GApplication does
		// without a bus.
		log.Printf("settings: single instance: %v", err)
	case !primary:
		// The running window was raised in this launch's stead.
		return nil
	}
	system := osHost()
	installed := system.installedParts()
	svc, err := config.Open(os.Getenv)
	if err != nil {
		return fmt.Errorf("cannot load config: %w", err)
	}
	defer svc.Close()
	if page != "" {
		if _, ok := pageByID(layout(svc.Config(), installed), page); !ok {
			return fmt.Errorf("settings: no page %q", page)
		}
	}
	started, err := apptheme.Start(apptheme.App{Program: settingspage.Program, ID: settingspage.AppID}, svc, fontPx)
	if err != nil {
		return fmt.Errorf("settings: %w", err)
	}
	defer started.Close()
	application, theme, face := started.App, started.Theme, started.Face
	// The code views are GtkTextView's monospace (the family alias).
	mono, err := app.Font("monospace", fontPx)
	if err != nil {
		log.Printf("settings: monospace font: %v", err)
		mono = face
	}
	edited := newStore(svc)
	defer edited.writer.Flush(config.FlushTimeout)
	env := xdg.OS
	db := mime.Load(env.DataSearchPath())
	apps := opener.NewIndex(env, db)
	defer apps.Close()
	lysWM := runningLysWM(os.Getenv)
	k := &kit{
		env:  env,
		mime: db,
		face: app.FontFallback(face), mono: app.FontFallback(mono), monoVariants: app.FontVariants(mono),
		store: edited, wmChanges: &config.Journal{}, invoke: application.Invoke, fileIcons: widgets.NewFileIcons(application.Invoke), parts: installed,
		background:        func(fn func()) { go fn() },
		wmConfigured:      wmconfig.Over(lysWM),
		lysWM:             lysWM,
		systemBus:         dialSystemBus,
		network:           func() (netControl, error) { return openNetwork(dialSystemBus) },
		statuses:          tileStatuses,
		power:             func() (powerControl, error) { return openPower(dialSystemBus) },
		pausing:           func() (pauseControl, error) { return openPausing(dialSystemBus, dialSessionBus) },
		bluetooth:         func() (btControl, error) { return openBluetooth(dialSystemBus) },
		dnd:               func() (dndControl, error) { return openDND(dialSessionBus) },
		nightlight:        func() (nightlightControl, error) { return openNightlight(dialSessionBus) },
		nightLocation:     timeZonePlace,
		host:              system,
		lists:             hostLists(system, wallClock{}),
		scanApps:          desktopentry.AllApps,
		iconCache:         icons.Default(),
		region:            system.region,
		brightness:        func() (brightnessControl, error) { return openBrightness(dialSessionBus) },
		vault:             func() (vaultControl, error) { return openVault(dialSessionBus) },
		cameras:           watchCameras(apps),
		sound:             connectSound,
		alertSound:        themeAlertSound(env),
		microphoneChoices: microphoneChoices,
		cameraChoices:     devicechoice.Cameras,
		disks:             sysinfo.Linux().Disks,
		trayItems:         runningTrayItems,
		iconNames:         installedIconNames,
		themes:            loadThemes,
		grants:            openGrants,
		keyring:           openKeyring,
		signInOver:        http.DefaultTransport,
		getenv:            os.Getenv,
		userManager:       openUserManager,
		fingers:           func() (int, error) { return fingersEnrolled(dialSystemBus) },
		defaults:          portalDefaults{dial: dialSessionBus},
		greeter:           greeterTarget{runtimeDir: dmsocket.DefaultRuntimeDir, run: wmconfig.Exec},
		connectDisplays:   connectOutputs,
		screenShares:      func() (shareSource, func(), error) { return followShares(dialSessionBus) },
		notify:            sendNotification,
		showToast:         func(toast widgetipc.Toast) error { return showToastOver(dialSessionBus, toast) },
		clearHistory:      func() error { return clearHistoryOver(dialSessionBus) },
		previewPicker:     func() error { return previewSharePicker(dialSessionBus) },
		chooseWallNote:    chooseWallpaperNote,
		checkPAM:          checkPAMService,
		readAccounts:      accounts.ReadDatabase,
		changeAccount:     changeAccountOver(dialSystemBus),
		currentAccount:    useraccount.Current,
		openURI:           openWithDefaultApp(apps, spawn.New()),
		i2c:               system.i2cAccess,
		hibernation:       func() ([]hibernate.Blocker, error) { return hibernate.Blockers(os.DirFS("/")) },
		mailAccounts:      openMailAccounts,
		onlineAccounts:    openOnlineAccounts,
		calendar:          openCalendar,
		agents:            openAgents,
		contacts:          openContacts,
		notes:             openNotes,
		barFont:           barview.Font,
		familyFont:        loadFamily,
		fontFile:          app.FontFile,
		fileFamily:        readFontFamily,
		forgetImage:       application.ForgetImage,
		clock:             wallClock{},
	}
	w, win, stop, err := openSettingsWindow(application, started.Outputs, k, theme)
	if err != nil {
		return err
	}
	defer stop()
	if installed.wm {
		k.openWM()
	}
	w.request(launch{page: page, setting: setting})
	w.focusPage()
	if err := application.AddAccel("ctrl+f", widget.NewAction("settings.search", w.focusSearch)); err != nil {
		return fmt.Errorf("settings: search shortcut: %w", err)
	}
	if ins != nil {
		// A second launch raises this window (connect_activate's
		// present): its activation token focuses it when the launcher
		// gave one, else the window asks for attention.
		raise = func(args []string) {
			w.request(parseLaunch(args))
			win.RequestAttention()
		}
		ins.Bind(application)
	}
	return app.Ended(application.Run())
}

// openSettingsWindow builds the settings window over application for k,
// styled by theme: the window, its pickers, toasts, output overlays,
// clipboard and reset-all wired to it, and a change to the config from
// any source - a row, the reset buttons, the config file, another
// lys-shell - restyling it and refreshing its page. stop ends that
// following.
func openSettingsWindow(application *app.Application, outputs func() []*app.Output, k *kit, theme *apptheme.Theme) (w *window, win *app.Window, stop func(), err error) {
	cfg := k.store.svc.Config()
	after := func(d time.Duration, fn func()) {
		time.AfterFunc(d, func() { application.Invoke(fn) })
	}
	w = newWindow(k, cfg, after)
	k.onWMChange = w.refresh
	theme.Attach(w.root)
	win, err = application.NewWindow(app.WindowConfig{
		Title: locale.T().Get("settings-title"), AppID: settingspage.AppID,
		Width: uint32(k.px(windowWidth)), Height: uint32(k.px(windowHeight)), //nolint:gosec // sizes are positive and within an output
		Root: w.root, Background: theme.RenderPalette().Surface,
		OnPresented: w.presentedFirst,
	})
	if err != nil {
		return nil, nil, nil, fmt.Errorf("settings: window: %w", err)
	}
	w.onClose = win.Close
	w.focus = func(target widget.Widget) {
		app.Trace("settings", "focus %T", target)
		if err := win.SetFocus(target); err != nil {
			log.Printf("settings: focus %T: %v", target, err)
		}
	}
	k.pickers = windowPickers{app: application, win: win, theme: theme}
	k.toast = func(text string, life time.Duration) (*widget.Toast, error) {
		return application.ShowToast(text, life, &app.ToastConfig{Host: win, Over: w.stack, CloseOnPress: true})
	}
	k.overlays = func(output string, content widget.Widget, at overlayPlacement) (func(), error) {
		return outputOverlays{app: application, outputs: outputs(), theme: theme}.open(output, content, at)
	}
	k.copySecret = func(text string) error {
		return application.Clipboard().WriteExpiring(clipboard.SecretContent(text), copiedSecretLife)
	}
	k.copyText = func(text string) error { return application.Clipboard().WriteText(text) }
	w.onResetAll = func() { confirmResetAll(application, win, k) }
	stop = theme.Follow(k.store.svc.Subscribe, func(apply func()) {
		application.Invoke(func() {
			apply()
			w.refresh()
		})
	})
	return w, win, stop, nil
}

// confirmResetAll asks, then drops every runtime override
// (ConfirmResetAll, ExecuteResetAll).
func confirmResetAll(application *app.Application, parent *app.Window, k *kit) {
	if _, err := application.NewDialog(parent, resetAllDialog(k)); err != nil {
		log.Printf("settings: reset-all dialog: %v", err)
	}
}

// claimInstance is the dev.stubbe.lys.settings single-instance guard
// (set_application_id): the first launch is the primary, a later one
// forwards its invocation and exits.
// onRelaunch runs on the loop for each later launch.
func claimInstance(inv app.Invocation, onRelaunch func(args []string)) (*app.Instance, bool, error) {
	return app.ClaimInstance(app.InstanceConfig{
		AppID:         settingspage.AppID,
		OnCommandLine: func(args []string, _ string) { onRelaunch(args) },
		OnOpen:        func([]string, string) { onRelaunch(nil) },
	}, inv)
}

// windowPickers opens the editors' popovers and dialogs over the
// settings window, styled by its stylesheet.
type windowPickers struct {
	app   *app.Application
	win   *app.Window
	theme *apptheme.Theme
}

// popover opens content beside anchor, focus (its search entry)
// taking the keys as it opens, so typing filters at once.
func (p windowPickers) popover(anchor, content, focus widget.Widget) (closePopover func()) {
	bound, ok := anchor.(widget.Boundser)
	if !ok {
		return func() {}
	}
	p.style(content)
	pop, err := p.app.OpenPopover(p.win, pickerPopoverConfig(bound, content, focus))
	if err != nil {
		log.Printf("settings: popover: %v", err)
		return func() {}
	}
	return pop.Dismiss
}

// style puts the app's stylesheet on content, which a popover hosts
// outside the window's tree; a dialog takes it from the window itself.
func (p windowPickers) style(content widget.Widget) {
	if root, ok := content.(interface{ AttachStylesheet(*widget.Stylesheet) }); ok {
		p.theme.Attach(root)
	}
}

func (p windowPickers) dialog(cfg app.DialogConfig) (closeDialog func()) {
	d, err := p.app.NewDialog(p.win, cfg)
	if err != nil {
		log.Printf("settings: dialog %q: %v", cfg.Title, err)
		return func() {}
	}
	return d.Close
}

func loadFamily(family string) (render.Font, error) {
	face, err := app.Font(family, fontSamplePx)
	if err != nil {
		return nil, err
	}
	return app.FontFallback(face), nil
}

// font opens lys-ui's font dialog for families alone (FontButton's
// family-only level), monospace ones only when monospace.
func (p windowPickers) font(family string, monospace bool, fn func(string)) {
	if err := p.app.FontChooserDialog(p.win, app.FontChooserConfig{
		Family: family, FamilyOnly: true, MonospaceOnly: monospace,
		OnFont: func(picked string, _ float64) { fn(picked) },
	}); err != nil {
		log.Printf("settings: font dialog: %v", err)
	}
}

// openFile asks lys-ui's file picker for one file: a settings app runs where no
// portal does, on lys-wm without the shell.
func (p windowPickers) openFile(fn func(path string)) {
	if err := p.app.OpenFileDialog(p.win, app.FileDialogConfig{
		OnOpen: func(paths []string) {
			if len(paths) > 0 {
				fn(paths[0])
			}
		},
	}); err != nil {
		log.Printf("settings: file chooser: %v", err)
	}
}

func (p windowPickers) openFolder(fn func(path string)) {
	if err := p.app.OpenFolderDialog(p.win, app.FileDialogConfig{
		OnOpen: func(paths []string) {
			if len(paths) > 0 {
				fn(paths[0])
			}
		},
	}); err != nil {
		log.Printf("settings: folder chooser: %v", err)
	}
}

// pickerPopoverConfig is an editor's popover: it opens from the editor
// at lys-ui's popover gap, focus inside it taking the keys.
func pickerPopoverConfig(anchor widget.Boundser, content, focus widget.Widget) app.PopoverConfig {
	return app.PopoverConfig{Anchor: anchor, Content: content, Focus: focus, Gap: widget.PopoverGap()}
}

// overlayCornerMargin is how far a corner overlay sits in from its
// output's edges, in logical pixels.
const overlayCornerMargin int32 = 32

// overlayPlacement is where an overlay sits on its output and whether it
// takes the keys.
type overlayPlacement uint8

const (
	// overlayCorner is a label naming the output, in its top-left corner
	// clear of the windows centred on it, taking no keys.
	overlayCorner overlayPlacement = iota
	// overlayCentred is a question asked on the output, centred, taking
	// the keys when clicked.
	overlayCentred
)

// layer is the anchor, the margins and the keyboard mode of an overlay
// layer placed at p.
func (p overlayPlacement) layer() (app.Anchor, app.Margins, app.KeyboardMode) {
	switch p {
	case overlayCorner:
		return app.AnchorTop | app.AnchorLeft, app.Margins{Top: overlayCornerMargin, Left: overlayCornerMargin}, app.KeyboardNone
	case overlayCentred:
		return 0, app.Margins{}, app.KeyboardOnDemand
	}
	log.Panicf("settings: no overlay placement %d", p)
	return 0, app.Margins{}, app.KeyboardNone
}

// outputOverlays open overlay layers over application's outputs, styled
// by the window's stylesheet.
type outputOverlays struct {
	app     *app.Application
	outputs []*app.Output
	theme   *apptheme.Theme
}

// open opens content as an overlay layer on the output named, placed at;
// the returned close may run more than once.
func (o outputOverlays) open(name string, content widget.Widget, at overlayPlacement) (func(), error) {
	i := slices.IndexFunc(o.outputs, func(out *app.Output) bool { return out.Name == name })
	if i < 0 {
		return nil, fmt.Errorf("no output %s", name)
	}
	anchor, margins, keys := at.layer()
	root := widget.NewBox(widget.Column, 0, widget.Current().Padding*2)
	root.AddClass("display-overlay")
	root.Append(content, false)
	o.theme.Attach(root)
	layer, err := o.app.NewLayer(app.LayerConfig{
		Output: o.outputs[i], Layer: app.LayerOverlay, Namespace: "lys-settings-displays",
		Title:  locale.T().Get("settings-nav-displays"),
		Anchor: anchor, Margin: margins, Keyboard: keys, Root: root, Background: o.theme.RenderPalette().Surface,
	})
	if err != nil {
		return nil, fmt.Errorf("open an overlay on %s: %w", name, err)
	}
	return func() {
		if !layer.Closed() {
			layer.Close()
		}
	}, nil
}

// runningLysWM asks the lys-wm whose socket getenv finds; without one,
// every request answers wmclient.ErrNotRunning.
func runningLysWM(getenv func(string) string) *wmclient.Client {
	path, err := wmclient.Find(getenv)
	if err != nil && !errors.Is(err, wmclient.ErrNotRunning) {
		log.Printf("settings: %v", err)
	}
	return wmclient.New(path)
}
