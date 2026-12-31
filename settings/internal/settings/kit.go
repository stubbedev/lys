package settings

import (
	"context"
	"log"
	"math"
	"net/http"
	"time"

	"github.com/stubbedev/lys/desktop/colors"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/geo"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/mime"
	"github.com/stubbedev/lys/desktop/region"
	"github.com/stubbedev/lys/desktop/service/outputs"
	"github.com/stubbedev/lys/desktop/service/pulse"
	"github.com/stubbedev/lys/desktop/service/recorder/devicechoice"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/useraccount"
	"github.com/stubbedev/lys/lib/hibernate"
	"github.com/stubbedev/lys/lib/icons"
	"github.com/stubbedev/lys/lib/render"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/secrets/client"
	"github.com/stubbedev/lys/settings/internal/accounts"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/settings/internal/wmconfig"
	"github.com/stubbedev/lys/settings/internal/wmstate"
	"github.com/stubbedev/lys/shell/service/sysinfo"
	"github.com/stubbedev/lys/shell/service/widgetipc"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// kit builds the window's widgets: the text face every label starts
// from (the stylesheet then sizes and weighs it) and the store the
// controls write to.
type kit struct {
	face render.Font
	// mono and monoVariants are the code views' monospace face and its
	// bold and italic faces.
	mono         render.Font
	monoVariants widget.VariantFunc
	store        store
	parts        parts
	nav          []navSection
	openPage     func(id string)
	// env is the environment the XDG directories and the current
	// desktops are read in.
	env xdg.Env
	// mime is the mimetype database files are typed and described by.
	mime *mime.Database
	// invoke runs a function on the loop (the slider's trailing commit).
	invoke func(func())
	// fileIcons shows the previews' icon files through invoke.
	fileIcons *widgets.FileIcons
	// clock times every delayed callback, whose work goes through invoke.
	clock widgets.Clock
	// pickers opens popovers and dialogs; nil without a window.
	pickers pickers
	// toast shows text in a toast over the window for life; undoing is
	// the toast whose Undo puts the latest removal back (offerUndo).
	toast   func(text string, life time.Duration) (*widget.Toast, error)
	undoing *widget.Toast
	// wm is lys-wm's config once it was opened off the loop, read again
	// once per page build: builds counts the builds begun, wmReadIn the
	// one it was read in; wmErr is why it could not be opened, wmOpening
	// that it is being opened, through wmConfigured, the lys-wm it is
	// the config of. onWMOpened builds again the pages built while it was
	// opening; onWMChange refreshes the window when a change to it
	// settled.
	wm           *wmBackend
	wmErr        error
	wmOpening    bool
	wmConfigured wmconfig.LysWM
	// lysWM answers what the pages ask of the running lys-wm.
	lysWM      wmstate.LysWM
	onWMOpened func()
	installed  *installedCache
	listed     *listedLocales
	builds     int
	wmReadIn   int
	onWMChange func()
	// wmChanges is what changed in lys-wm's config, or was asked to.
	wmChanges *config.Journal
	// background runs blocking work off the loop (a D-Bus query);
	// nil runs it in place, the tests' synchronous loop.
	background   func(func())
	systemBus    func() (*dbus.Conn, error)
	network      func() (netControl, error)
	statuses     map[string]tileStatus
	power        func() (powerControl, error)
	pausing      func() (pauseControl, error)
	battery      *batteryPresence
	bluetooth    func() (btControl, error)
	mailAccounts func() (mailControl, func(), error)
	// onlineAccounts opens lys-accounts, for the Accounts page.
	onlineAccounts func() (accountsControl, error)
	// calendar opens lys-calendar, for the Calendar page.
	calendar func() (calendarControl, error)
	// agents reaches lys-agentd, for the Agents page.
	agents func() (agentsControl, error)
	// contacts opens lys-contacts, for the Contacts page.
	contacts func() (contactsControl, error)
	// notes opens lys-notes, for the Notes page.
	notes      func() (notesControl, error)
	dnd        func() (dndControl, error)
	nightlight func() (nightlightControl, error)
	// nightLocation is the time zone's place the night light follows
	// without a pinned one.
	nightLocation func() (geo.Coordinates, error)
	// region is the session's region, which the fields following it
	// resolve against.
	region            func() (region.Prefs, error)
	brightness        func() (brightnessControl, error)
	vault             func() (vaultControl, error)
	cameras           func() (cameraSource, func(), error)
	sound             func(ctx context.Context) (*pulse.Service, error)
	alertSound        func(name string) (path string, err error)
	microphoneChoices func() []devicechoice.DeviceChoice
	cameraChoices     func() ([]devicechoice.DeviceChoice, error)
	disks             func() []sysinfo.Disk
	trayItems         func() trayListing
	iconNames         func() []string
	themes            func(configDir string) []config.ThemeEntry
	grants            func() (grantStore, func(), error)
	keyring           func(ctx context.Context) (*client.Client, func(), error)
	// signInOver carries the requests of a sign-in to an AI provider, and getenv
	// says where other programs keep theirs.
	signInOver      http.RoundTripper
	getenv          func(name string) string
	userManager     func() (userManager, func(), error)
	fingers         func() (int, error)
	connectDisplays func(onHeads func([]outputs.Head)) (displayManager, error)
	greeter         greeterTarget
	host            host
	lists           map[string]lister
	scanApps        appScanner
	defaults        defaultsWriter
	screenShares    func() (shareSource, func(), error)
	// iconCache is the icon theme cache the window's icons are drawn
	// from, which the icon editors ask whether an icon has states.
	iconCache *icons.Cache
	// i2c says which I2C buses there are and which this user may open.
	i2c func() i2cAccess
	// hibernation names what keeps the system from hibernating.
	hibernation func() ([]hibernate.Blocker, error)
	copySecret  func(text string) error
	copyText    func(text string) error
	// notify sends a desktop notification.
	notify func(summary, body string) error
	// showToast shows a toast of lys-shell's.
	showToast func(widgetipc.Toast) error
	// clearHistory has lys-shell's launcher forget what was launched.
	clearHistory func() error
	// previewPicker opens lys-shell's share picker for nobody.
	previewPicker func() error
	// chooseWallpaperNote has lys-shell's launcher ask which note lies on the
	// wallpaper, until one was chosen or the user left.
	chooseWallNote func() error
	checkPAM       func(ctx context.Context, service string) error
	// readAccounts reads the user accounts; changeAccount makes a change
	// to them through lys-users.
	readAccounts  func() (accounts.Database, error)
	changeAccount func(ctx context.Context, r accounts.Request) error
	// currentAccount is the account lys-settings runs as, from the
	// user database.
	currentAccount func() (useraccount.Account, error)
	// openURI opens a URI with the user's default app for it.
	openURI func(uri string) error
	// overlays shows content on the output named on top of everything,
	// placed at; nil without a session.
	overlays func(output string, content widget.Widget, at overlayPlacement) (close func(), err error)
	// barFont loads the face lys-shell's bar labels in, for the previews.
	barFont func(cfg *config.Config) (render.Font, error)
	// familyFont loads a font family, for the samples of the font rows.
	familyFont func(family string) (render.Font, error)
	fontFile   func(family string) (string, error)
	fileFamily func(path string) (string, error)
	// spins makes the spins of the page being built one width; nil
	// outside a page.
	spins *spinWidths
	// page is the page whose build or layout began the work off the loop
	// now running, whose release stops it from writing into the page;
	// nil outside a page's build.
	page *settingsPage
	// forgetImage drops a raster's GPU copy before its pixels are freed.
	forgetImage func(render.ImageID)
	lockBg      *lockBackdrop
	backdrop    *previewBackdrop
}

// async runs work off the loop and hands its result to done on it,
// unless the page whose build began it was released meanwhile: a result
// a dropped page would append to and write into belongs to no one.
func async[T any](k *kit, work func() T, done func(T)) {
	if page := k.page; page != nil {
		land := done
		done = func(v T) {
			if !page.closed {
				land(v)
			}
		}
	}
	asyncAlways(k, work, done)
}

// asyncAlways runs work off the loop and hands its result to done on it
// whatever became of the page that began it: done releases what work
// opened when the part that asked for it was dropped. What done reads of the
// config is read for the part that asked.
func asyncAlways[T any](k *kit, work func() T, done func(T)) {
	held, land := k.store.log.held(), done
	done = func(v T) { k.store.log.within(held, func() { land(v) }) }
	if k.background == nil {
		done(work())
		return
	}
	k.background(func() {
		v := work()
		k.invoke(func() { done(v) })
	})
}

// palette is the render palette the stored styling resolves to, the
// colors the token swatches show; a provider that fails is logged and
// leaves the configured palette.
func (k *kit) palette() colors.Palette {
	p, err := styling.ConfigPalette(k.store.config("styling").Styling)
	if err != nil {
		log.Printf("settings: palette: %v", err)
	}
	return *p
}

// textPx is the body size at the styling scale, which every label and
// control of the window takes.
func (k *kit) textPx() float64 {
	return widgets.TextPx(styling.Body, float64(k.store.config(stylingScalePath).Styling.Scale))
}

// px is n logical pixels at the styling scale.
func (k *kit) px(n int) int {
	return int(math.Round(float64(n) * float64(k.store.config(stylingScalePath).Styling.Scale)))
}

// label is a styled label; color, size and weight come from the
// stylesheet.
func (k *kit) label(text string, classes ...string) *widget.Label {
	l := widget.NewLabel(widget.TextFace{Font: k.face, Px: k.textPx()}, text, 0)
	l.AddClass(classes...)
	return l
}

// captionTile is body under its caption, as close as a tile sets them.
func captionTile(caption, body widget.Widget) *widget.Box {
	tile := widget.NewBox(widget.Column, choiceCardGap/2, 0)
	tile.Append(caption, false)
	tile.Append(body, false)
	return tile
}

// captioned is body under text, a dim caption.
func (k *kit) captioned(text string, body widget.Widget) *widget.Box {
	return captionTile(k.label(text, css.Caption, css.DimLabel), body)
}

// entry is a text field sized the way a GtkEntry is: a fixed width
// the text pans inside, whatever it holds.
func (k *kit) entry() *widget.Entry {
	e := widget.NewEntry(widget.TextFace{Font: k.face, Px: k.textPx()}, 0)
	e.SetTextWidth(widget.GTKTextWidth())
	return e
}

func chipRemoveName(tr *i18n.Loader) func(text string) string {
	return func(text string) string { return tr.Get("settings-chip-remove", i18n.Str("name", text)) }
}

// searchField is a picker's search entry: an entry showing the
// placeholder key's text that hands every edit to onChange.
func (k *kit) searchField(placeholder string, onChange func(query string)) *widget.Entry {
	e := k.entry()
	e.SetPlaceholder(locale.T().Get(placeholder))
	e.OnChanged = onChange
	return e
}

// icon is a theme icon the stylesheet sizes and tints (an image node).
func (k *kit) icon(name string, classes ...string) *widget.Icon {
	ic := widget.NewThemeIcon(name, k.px(16))
	ic.AddClass(classes...)
	return ic
}

// gapBox lines widgets up along axis a theme's spacing apart, the one
// gap between the controls of a group, the fields of a form and the
// rows of a list.
func gapBox(axis widget.Axis) *widget.Box {
	return widget.NewBox(axis, widget.Current().Spacing, 0)
}

func cardInsets() render.Insets {
	th := widget.Current()
	return render.Insets{Top: th.Padding, Right: 2 * th.Padding, Bottom: th.Padding, Left: 2 * th.Padding}
}

// insetRow is a row of its card that holds content rather than a
// setting, inset like the rows around it: a list's search field, a
// note, a preview.
type insetRow struct{ onBox }

func newInsetRow(w widget.Widget) *insetRow { return insetRowOf(w, true) }

// newInsetAction is an insetRow holding an action at its own width, at
// the start of the row: a list's add button under its entries.
func newInsetAction(w widget.Widget) *insetRow { return insetRowOf(w, false) }

func insetRowOf(w widget.Widget, fill bool) *insetRow {
	row := &insetRow{}
	row.root = rootBox{widget.NewBox(widget.Row, 0, 0), owned{row}}
	row.root.SetElement("item")
	row.root.Append(w, fill)
	return row
}

// badge is lys-ui's quiet badge reading text; a status class
// (success, warning, error, info) tints it.
func (k *kit) badge(text string, classes ...string) *widget.Badge {
	b := widget.NewBadge(k.face, text)
	b.SetVariant(widget.BadgeSecondary)
	b.AddClass(classes...)
	return b
}

// badgeStatuses are the status classes a badge's tint comes from.
var badgeStatuses = []string{css.Success, css.Warning, css.Error, "info"}

// errorText is a caption in the error color, wrapping: why something
// failed.
func (k *kit) errorText(text string) *widget.Label {
	return wrapped(k.label(text, css.Caption, css.Error))
}

// note is a dim caption, wrapping, with classes: a status, a hint.
func (k *kit) note(text string, classes ...string) *widget.Label {
	return wrapped(k.label(text, append(classes, css.Caption, css.DimLabel)...))
}

// homePath is how a path is shown: what is in the user's folder from ~ on.
func (k *kit) homePath(path string) string {
	home, _ := k.host.env.Home()
	return xdg.CollapseHome(path, home)
}
