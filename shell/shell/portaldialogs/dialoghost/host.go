package dialoghost

import (
	"cmp"
	"context"
	"errors"
	"log"
	"slices"
	"strings"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/desktopentry"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/imagedecode/helped"
	"github.com/stubbedev/lys/desktop/opener"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/layers"
	"github.com/stubbedev/lys/desktop/shell/reveal"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/lib/fileuri"
	"github.com/stubbedev/lys/lib/portaldialogs"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/shell/shell/dialogqueue"
	"github.com/stubbedev/lys/shell/shell/dialogsurface"
	"github.com/stubbedev/lys/shell/shell/keys"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// The surface's sizes: widths, pixel sizes, the app list's
// min-content-height.
const (
	surfaceWidth = 420
	headerPx     = 64
	// requesterIconPx is the requester's app icon, at the caption's
	// size.
	requesterIconPx = 16
	// requesterChars caps the requester's name in the card header, so a
	// long one ellipsizes instead of squeezing the title.
	requesterChars = 24
	wallpaperPx    = 180
	appIconPx      = 32
	appListHeight  = 360

	// consentArming is how long a consent's granting button ignores
	// activation after the dialog maps: a key or click meant for what
	// was there before cannot grant (Firefox arms its prompts after
	// about a second).
	consentArming = 750 * time.Millisecond
)

// Window is the overlay surface the dialog maps (app.LayerWindow).
type Window interface {
	Close()
	SetFocus(w widget.Widget) error
}

// Deps are the dialogs' collaborators.
type Deps struct {
	// Config is the live config (the dialog animation).
	Config func() *config.Config
	// Now is the loop's clock, which arms a consent's granting button.
	Now func() time.Time
	// Open maps the dialog; Invoke runs on the UI loop; KeySym reads
	// its keys through the seat's keymap.
	Open   func(dialogsurface.Spec) (Window, error)
	Invoke func(func())
	KeySym keys.Translator
	// Font shapes the text; Sheet styles the surface, the labels'
	// and entries' ink included; Icons shows an icon file.
	Font  render.Font
	Sheet *widget.Stylesheet
	Icons *widgets.FileIcons
	// Candidates are the apps offered for a type (desktopentry's
	// RecommendedFor, else every app), asked on the goroutine of the
	// request, never on the loop, since it reads the application
	// directories; SetDefault records the
	// "always use" choice: the app of desktop id id becomes the
	// default for contentType, and the choice the portal remembers for
	// requester, the app that asked (opener.SetDefaults).
	Candidates func(choices []string, contentType string) []desktopentry.App
	SetDefault func(id, contentType, requester string) error
	// PickImage lets the user choose an image file (the shell's file
	// chooser) and calls chosen with its path on the loop; never on a
	// cancel. It returns at once.
	PickImage func(chosen func(path string))
	// Describe names the app a request comes from: its display name, ""
	// without an app id, and icon (desktopentry.Describe), asked on the goroutine of the
	// request, never on the loop, since it reads the application
	// directories.
	Describe func(appID string) (name, icon string)
	// Signal reports what the user did in an authentication dialog
	// while no Authenticate call waits on it (portaldialogs.Emitter).
	Signal func(handle string, action portaldialogs.AuthAction)
}

// Dialogs is the dev.stubbe.lys.PortalDialogs1 host: one overlay showing
// one request, naming the app that asks; requests arriving meanwhile
// wait their turn, and dismissing a request answers it no (or "" for
// an app chooser), showing or waiting. Its portaldialogs.Host methods may be called
// from any goroutine; the rest runs on the loop.
type Dialogs struct {
	d       Deps
	win     Window
	rev     *widget.Revealer
	answer  func(confirmed bool, choice string)
	queue   dialogqueue.Queue
	closing bool
	// app and appIcon name the requester of the dialog showing.
	app, appIcon string
	// choosers are the app chooser requests open, showing or waiting,
	// by handle.
	choosers map[string]*appChooser
	// auths are the authentication dialogs open, showing or waiting,
	// by handle.
	auths map[string]*authDialog
	// focus is the widget the dialog being built starts the keyboard on
	// (the entry it types into, else its default button): its surface
	// takes the keyboard and focuses it. Dialogs without one take the
	// keyboard only when clicked, unless grab is set.
	focus     widget.Widget
	grab      bool
	accepting *widget.Button
	// escape is what Escape does in the dialog showing.
	escape func()
	// armedAt is when the granting button of the consent showing
	// starts taking activation.
	armedAt time.Time
}

// appChooser is one open app chooser request: the request and the apps
// it offers, kept current by UpdateChoices, while it shows the refresh
// refilling its list from them, and once answered the desktop id the
// user chose to always use, "" for none.
type appChooser struct {
	req     portaldialogs.ChooserRequest
	apps    []desktopentry.App
	refresh func()
	always  string
}

// requester is the app a request comes from, as Describe names it.
type requester struct{ name, icon string }

// describe names c's app, off the loop.
func (h *Dialogs) describe(c portaldialogs.Caller) requester {
	name, icon := h.d.Describe(c.AppID)
	return requester{cmp.Or(name, shelllocale.T("portal-unnamed-app")), icon}
}

// New builds the host; nothing maps until a request.
func New(d Deps) *Dialogs {
	return &Dialogs{d: d, choosers: map[string]*appChooser{}, auths: map[string]*authDialog{}}
}

// ask shows a dialog for c on the loop and waits for its answer.
func (h *Dialogs) ask(c portaldialogs.Caller, build func(answer func(bool, string)) *widget.Card) (bool, string) {
	return h.askUntil(context.Background(), c, build)
}

// askUntil is ask for a request that ctx ending dismisses, even one that
// has not come to the loop yet.
func (h *Dialogs) askUntil(ctx context.Context, c portaldialogs.Caller, build func(answer func(bool, string)) *widget.Card) (bool, string) {
	type result struct {
		ok     bool
		choice string
	}
	ch := make(chan result, 1)
	who := h.describe(c)
	h.d.Invoke(func() {
		if ctx.Err() != nil {
			ch <- result{}
			return
		}
		h.queue.Enqueue(c.Handle, func() {
			h.answer = func(ok bool, choice string) { ch <- result{ok, choice} }
			h.app, h.appIcon = who.name, who.icon
			h.escape = h.decline
			h.show(c, build(h.finish))
		}, func() { ch <- result{} })
	})
	defer context.AfterFunc(ctx, func() { h.Dismiss(c.Handle) })()
	r := <-ch
	return r.ok, r.choice
}

// Dismiss answers no to the request at handle: the dialog showing for
// it is taken down, a waiting one never shows. Another request's
// dialog stays.
func (h *Dialogs) Dismiss(handle string) {
	h.d.Invoke(func() {
		if h.queue.Dismiss(handle) {
			h.decline()
		}
	})
}

// decline declines the dialog showing.
func (h *Dialogs) decline() { h.finish(false, "") }

// finish answers the dialog showing with its verdict and choice, plays
// its exit, and shows the next request waiting.
func (h *Dialogs) finish(ok bool, choice string) {
	if h.answer == nil {
		return
	}
	answer := h.answer
	h.answer = nil
	answer(ok, choice)
	h.hide()
	h.queue.Done()
}

// Access is the grant/deny prompt: the permission's icon above the
// title, the subtitle and body below it.
func (h *Dialogs) Access(c portaldialogs.Caller, r portaldialogs.AccessRequest) (bool, []portaldialogs.Selection) {
	return h.access(context.Background(), c, r)
}

func (h *Dialogs) access(ctx context.Context, c portaldialogs.Caller, r portaldialogs.AccessRequest) (bool, []portaldialogs.Selection) {
	var picked []portaldialogs.Selection
	ok, _ := h.askUntil(ctx, c, func(answer func(bool, string)) *widget.Card {
		detail := strings.Join(nonEmpty(r.Subtitle, r.Body), "\n")
		rows, collect := widgets.ChoiceRows(h.d.Font, r.Choices, "portal-dialog-choice")
		grant := func(ok bool, s string) {
			if ok {
				picked = collect()
			}
			answer(ok, s)
		}
		return h.confirm(grant, h.headerIcon(r.Icon), consentText{title: r.Title, body: detail, decline: r.DenyLabel, grant: r.GrantLabel}, rows...)
	})
	if !ok {
		return false, nil
	}
	return true, picked
}

// Account asks to share the user's name and avatar, previewing it.
func (h *Dialogs) Account(c portaldialogs.Caller, reason string, info portaldialogs.AccountInfo) (bool, portaldialogs.AccountInfo) {
	shared := info
	ok, _ := h.ask(c, func(answer func(bool, string)) *widget.Card {
		if reason == "" {
			reason = shelllocale.T("portal-account-reason")
		}
		picture := widget.NewBox(widget.Column, 0, 0)
		var image string
		setImage := func(path string) {
			image = path
			picture.Clear()
			if header := h.headerFile(path, headerPx); header != nil {
				picture.Append(header, false)
			} else {
				picture.Append(h.headerIcon(symbolic.CircleUserRound), false)
			}
		}
		setImage(info.Image)
		name := widget.NewEntry(widget.TextFace{Font: h.d.Font, Px: widgets.TextPx(styling.Body, 1)}, 0)
		name.AddClass("portal-dialog-entry")
		name.SetText(info.Name)
		choose := widgets.DialogButton(h.d.Font, shelllocale.T("portal-account-choose-picture"), "portal-dialog-picture", css.Outline, func() {
			if h.d.PickImage != nil {
				h.d.PickImage(setImage)
			}
		})
		remove := widgets.DialogButton(h.d.Font, shelllocale.T("portal-account-remove-picture"), "portal-dialog-picture", css.Outline, func() { setImage("") })
		share := func(ok bool, s string) {
			if ok {
				shared = portaldialogs.AccountInfo{Name: strings.TrimSpace(name.Text()), Image: image}
				if shared.Name == "" {
					shared.Name = info.Name
				}
			}
			answer(ok, s)
		}
		pictureRow := widget.NewBox(widget.Row, widget.Current().Spacing, 0)
		pictureRow.Append(widget.NewSpacer(0, 0), true)
		pictureRow.Append(choose, false)
		pictureRow.Append(remove, false)
		pictureRow.Append(widget.NewSpacer(0, 0), true)
		return h.confirm(share, picture, consentText{title: shelllocale.T("portal-account-title"), body: reason, decline: shelllocale.T("portal-cancel"), grant: shelllocale.T("portal-account-share")}, name, pictureRow)
	})
	if !ok {
		return false, portaldialogs.AccountInfo{}
	}
	return true, shared
}

// Password asks for a password in a masked entry; with Confirm it asks
// twice and accepts only matching, non-empty entries. The request's
// choices sit under the entries, and its labels name the buttons. Enter
// submits.
func (h *Dialogs) Password(c portaldialogs.Caller, r portaldialogs.PasswordRequest) (bool, string, []portaldialogs.Selection) {
	var picked []portaldialogs.Selection
	ok, password := h.ask(c, func(answer func(bool, string)) *widget.Card {
		entry := h.passwordEntry(shelllocale.T("portal-password"))
		rows := []widget.Widget{entry}
		var again *widget.Entry
		if r.Confirm {
			again = h.passwordEntry(shelllocale.T("portal-password-repeat"))
			rows = append(rows, again)
		}
		choices, collect := widgets.ChoiceRows(h.d.Font, r.Choices, "portal-dialog-choice")
		rows = append(rows, choices...)
		status := h.label("", "portal-dialog-error")
		if r.Retry {
			status.SetText(shelllocale.T("portal-password-wrong"))
		}
		rows = append(rows, status)
		h.focus = entry
		submit := func() {
			switch {
			case entry.Text() == "":
				status.SetText(shelllocale.T("portal-password-empty"))
			case again != nil && again.Text() != entry.Text():
				status.SetText(shelllocale.T("portal-password-mismatch"))
			default:
				picked = collect()
				answer(true, entry.Text())
			}
		}
		entry.OnActivate = func(string) {
			if again == nil {
				submit()
			}
		}
		if again != nil {
			again.OnActivate = func(string) { submit() }
		}
		action := "portal-password-unlock"
		if r.Confirm {
			action = "portal-password-continue"
		}
		return h.surface(r.Title, r.Body, rows, h.cancel(cmp.Or(r.CancelLabel, shelllocale.T("portal-cancel")), answer), h.accept(cmp.Or(r.AcceptLabel, shelllocale.T(action)), submit))
	})
	if !ok {
		return false, "", nil
	}
	return true, password, picked
}

// passwordEntry is a masked dialog entry.
func (h *Dialogs) passwordEntry(placeholder string) *widget.Entry {
	e := widget.NewEntry(widget.TextFace{Font: h.d.Font, Px: widgets.TextPx(styling.Body, 1)}, 0)
	e.AddClass("portal-dialog-entry")
	e.SetEcho(widget.EchoPassword)
	e.SetPlaceholder(placeholder)
	return e
}

// ConfirmWallpaper previews a file:// image before it is set.
func (h *Dialogs) ConfirmWallpaper(c portaldialogs.Caller, uri string) bool {
	ok, _ := h.ask(c, func(answer func(bool, string)) *widget.Card {
		path, _ := fileuri.Path(uri)
		return h.confirm(answer, h.headerFile(path, wallpaperPx), consentText{title: shelllocale.T("portal-wallpaper-title"), decline: shelllocale.T("portal-cancel"), grant: shelllocale.T("portal-wallpaper-set")})
	})
	return ok
}

// ChooseDevices asks which USB devices the app may open: a check
// button per device, all checked, naming it and the access asked for.
func (h *Dialogs) ChooseDevices(c portaldialogs.Caller, devices []portaldialogs.Device) (bool, []string) {
	picked := []string{}
	ok, _ := h.ask(c, func(answer func(bool, string)) *widget.Card {
		checks := make([]*widget.CheckButton, len(devices))
		rows := make([]widget.Widget, len(devices))
		for i, d := range devices {
			line := "portal-usb-read-only"
			if d.Writable {
				line = "portal-usb-read-write"
			}
			check := widget.NewCheckButton(true)
			check.AddClass("portal-dialog-choice")
			check.SetChild(h.label(shelllocale.T(line, i18n.Str("device", d.Name)), "portal-dialog-choice-label"))
			checks[i], rows[i] = check, check
		}
		allow := func(ok bool, s string) {
			if ok {
				for i, check := range checks {
					if check.Checked() {
						picked = append(picked, devices[i].ID)
					}
				}
			}
			answer(ok, s)
		}
		return h.confirm(allow, h.headerIcon(symbolic.USB), consentText{
			title: shelllocale.T("portal-usb-title"), body: shelllocale.T("portal-usb-body"),
			decline: shelllocale.T("portal-deny"), grant: shelllocale.T("portal-allow"),
		}, rows...)
	})
	if !ok {
		return false, nil
	}
	return true, picked
}

// BindShortcuts is the global shortcuts editor (GNOME's and KDE's
// portal dialogs): a row per shortcut, its description beside a
// recorder that starts at its trigger, and the compositor's refusal of
// that trigger under it. A key another row holds is refused while the
// user records. Saving answers the trigger each row was left with.
func (h *Dialogs) BindShortcuts(c portaldialogs.Caller, r portaldialogs.ShortcutsRequest) (bool, []portaldialogs.ShortcutTrigger) {
	var triggers []portaldialogs.ShortcutTrigger
	ok, _ := h.ask(c, func(answer func(bool, string)) *widget.Card {
		recorders := make([]*widget.ShortcutRecorder, len(r.Rows))
		rows := make([]widget.Widget, len(r.Rows))
		for i, row := range r.Rows {
			rec := widget.NewShortcutRecorder(widget.TextFace{Font: h.d.Font, Px: widgets.TextPx(styling.Body, 1)}, row.Trigger)
			rec.AddClass("portal-dialog-shortcut")
			rec.SetAccessibleName(row.Description)
			rec.SetError(row.Refusal)
			rec.Validate = func(accel string) error {
				for j, other := range recorders {
					if j != i && other.Accel() == accel {
						return errors.New(shelllocale.T("portal-shortcuts-used-here", i18n.Str("shortcut", r.Rows[j].Description), i18n.Str("keys", accel)))
					}
				}
				return nil
			}
			recorders[i] = rec
			line := widget.NewBox(widget.Row, widget.Current().Spacing, 0)
			line.AddClass("portal-dialog-shortcut-row")
			line.AppendAligned(h.label(row.Description, "portal-dialog-shortcut-label"), true, widget.AlignCenter)
			line.AppendAligned(rec, false, widget.AlignStart)
			rows[i] = line
		}
		h.focus = widget.FirstFocusable(recorders[0])
		save := func() {
			triggers = make([]portaldialogs.ShortcutTrigger, len(r.Rows))
			for i, row := range r.Rows {
				triggers[i] = portaldialogs.ShortcutTrigger{ID: row.ID, Trigger: recorders[i].Accel()}
			}
			answer(true, "")
		}
		return h.surface(r.Title, r.Note, rows, h.cancel(shelllocale.T("portal-cancel"), answer), h.accept(shelllocale.T("portal-shortcuts-save"), save))
	})
	if !ok {
		return false, nil
	}
	return true, triggers
}

// ConfirmInstall confirms a dynamic launcher: its icon, the URL a web
// app opens, and its name, in an entry when it is editable. An emptied
// name installs under the default one.
func (h *Dialogs) ConfirmInstall(c portaldialogs.Caller, r portaldialogs.LauncherRequest) (bool, string) {
	chosen := r.Name
	ok, _ := h.ask(c, func(answer func(bool, string)) *widget.Card {
		var extra []widget.Widget
		title := shelllocale.T("portal-install-title", i18n.Str("name", r.Name))
		var entry *widget.Entry
		if r.EditableName {
			title = shelllocale.T("portal-install-title-unnamed")
			entry = widget.NewEntry(widget.TextFace{Font: h.d.Font, Px: widgets.TextPx(styling.Body, 1)}, 0)
			entry.AddClass("portal-dialog-entry")
			entry.SetText(r.Name)
			extra = append(extra, entry)
		}
		body := ""
		if r.Target != "" {
			body = shelllocale.T("portal-install-target", i18n.Str("address", r.Target))
		}
		install := func(ok bool, s string) {
			if ok && entry != nil {
				if name := strings.TrimSpace(entry.Text()); name != "" {
					chosen = name
				}
			}
			answer(ok, s)
		}
		return h.confirm(install, h.headerBytes(r.Icon), consentText{title: title, body: body, decline: shelllocale.T("portal-cancel"), grant: shelllocale.T("portal-install")}, extra...)
	})
	if !ok {
		return false, ""
	}
	return true, chosen
}

// ChooseApplication is the app chooser: icon + name rows with a live
// search filter, and "always use" when the type is known. Its choices
// follow UpdateChoices while it is open. An app chosen to always use
// is made the default before the choice is answered, off the loop, so
// the portal finds its choice remembered before it records the pick.
func (h *Dialogs) ChooseApplication(c portaldialogs.Caller, r portaldialogs.ChooserRequest) string {
	ac := &appChooser{req: r, apps: h.d.Candidates(r.Choices, r.ContentType)}
	if c.Handle != "" {
		h.d.Invoke(func() { h.choosers[c.Handle] = ac })
		defer h.d.Invoke(func() { delete(h.choosers, c.Handle) })
	}
	_, choice := h.ask(c, func(answer func(bool, string)) *widget.Card { return h.chooser(answer, ac) })
	if ac.always != "" {
		if err := h.d.SetDefault(ac.always, r.ContentType, c.AppID); err != nil {
			log.Printf("appchooser: set-default %s for %s: %v", ac.always, r.ContentType, err)
		}
	}
	return choice
}

// UpdateChoices replaces the choices of the app chooser open for
// handle, refilling its list when it shows.
func (h *Dialogs) UpdateChoices(handle string, choices []string) bool {
	type open struct {
		contentType string
		ok          bool
	}
	asked := make(chan open, 1)
	h.d.Invoke(func() {
		ac, ok := h.choosers[handle]
		if !ok {
			asked <- open{}
			return
		}
		asked <- open{ac.req.ContentType, true}
	})
	o := <-asked
	if !o.ok {
		return false
	}
	apps := h.d.Candidates(choices, o.contentType)
	found := make(chan bool, 1)
	h.d.Invoke(func() {
		ac, ok := h.choosers[handle]
		if ok {
			ac.req.Choices, ac.apps = choices, apps
			if ac.refresh != nil {
				ac.refresh()
			}
		}
		found <- ok
	})
	return <-found
}

func nonEmpty(parts ...string) []string {
	var out []string
	for _, p := range parts {
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

// label is a wrapping line at the body size.
func (h *Dialogs) label(text string, classes ...string) *widget.Label {
	return widgets.DialogText(h.d.Font, text, classes...)
}

// icon is a themed icon (or an icon file), nil for none.
func (h *Dialogs) icon(name string, px int) *widget.Icon {
	return h.d.Icons.AppIcon(name, px)
}

// headerIcon is the header image slot showing a themed icon.
func (h *Dialogs) headerIcon(name string) widget.Widget {
	icon := h.icon(name, headerPx)
	if icon == nil {
		return nil
	}
	icon.AddClass("portal-dialog-image")
	return icon
}

// headerBytes is the header image slot showing an encoded image (PNG
// or JPEG, else SVG) fitted into the header square, nil for none.
func (h *Dialogs) headerBytes(data []byte) widget.Widget {
	if len(data) == 0 {
		return nil
	}
	decoded, err := helped.Decode(data)
	if err != nil {
		icon := widget.NewSVGIcon(data, headerPx)
		icon.AddClass("portal-dialog-image")
		return icon
	}
	img := widget.NewImage(decoded)
	img.AddClass("portal-dialog-image")
	return widgets.Pin(img, headerPx, headerPx)
}

// headerFile is the header image slot showing an image file fitted
// into a px square, nil for none.
func (h *Dialogs) headerFile(path string, px int) widget.Widget {
	if path == "" {
		return nil
	}
	img := widget.NewFileImage(path)
	img.AddClass("portal-dialog-image")
	return widgets.Pin(img, px, px)
}

// requester is the row naming the app that asks: its icon and name.
func (h *Dialogs) requester() widget.Widget {
	row := widget.NewBox(widget.Row, widget.Current().Spacing/2, 0)
	row.AddClass("portal-dialog-requester-row")
	if icon := h.icon(h.appIcon, requesterIconPx); icon != nil {
		row.AppendAligned(icon, false, widget.AlignCenter)
	}
	l := h.label(h.app, "portal-dialog-requester", css.Caption, css.DimLabel)
	l.SetWrap(false)
	l.SetEllipsize(widget.EllipsizeEnd)
	l.SetMaxWidthChars(requesterChars)
	row.AppendAligned(l, false, widget.AlignCenter)
	return row
}

// surface is the dialog card: the title over the muted body ("" for
// none) with the requester at the header's end, the rows as its content
// and the buttons in its footer.
func (h *Dialogs) surface(title, body string, rows []widget.Widget, buttons ...*widget.Button) *widget.Card {
	card := widgets.DialogCard(h.d.Font, title, "portal-dialog-surface", surfaceWidth)
	card.SetDescription(body)
	card.SetAction(h.requester())
	if content := widgets.DialogBody(rows...); len(content.Children()) > 0 {
		card.SetContent(content)
	}
	for _, b := range buttons {
		card.AppendFooter(b)
	}
	return card
}

// confirm is a consent an app asks for, granted or declined. It maps
// with the keyboard on its declining button, so a key meant for another
// window declines rather than grants: Return and Escape decline at
// once, Tab reaches the granting button and the dialog's controls. The
// granting button ignores activation, by key or click, for
// consentArming after the dialog maps. A press that began before it
// mapped never becomes a click on it: the pointer's implicit grab keeps
// the release with the surface pressed.
func (h *Dialogs) confirm(answer func(bool, string), header widget.Widget, text consentText, extra ...widget.Widget) *widget.Card {
	var rows []widget.Widget
	if header != nil {
		rows = append(rows, widgets.Center(header))
	}
	rows = append(rows, extra...)
	decline := h.cancel(text.decline, answer)
	grant := h.accept(text.grant, func() {
		if h.d.Now().Before(h.armedAt) {
			return
		}
		answer(true, "")
	})
	h.focus = decline
	return h.surface(text.title, text.body, rows, decline, grant)
}

// consentText is what a consent says: its title and body, and the
// labels of its declining and granting buttons.
type consentText struct {
	title, body    string
	decline, grant string
}

// cancel is the outline button that declines.
func (h *Dialogs) cancel(text string, answer func(bool, string)) *widget.Button {
	return widgets.DialogButton(h.d.Font, text, "portal-dialog-cancel", css.Outline, func() { answer(false, "") })
}

// accept is the suggested action that confirms.
func (h *Dialogs) accept(text string, onClick func()) *widget.Button {
	h.accepting = widgets.DialogButton(h.d.Font, text, "portal-dialog-confirm", css.SuggestedAction, onClick)
	return h.accepting
}

func logAcceptPlacement(accepting *widget.Button) {
	if accepting == nil {
		return
	}
	b := accepting.Bounds()
	log.Printf("portal dialogs: confirm at (%d,%d)", b.X+b.W/2, b.Y+b.H/2)
}

// chooser lists the request's apps in a ListBox of icon + name rows,
// the last choice selected; activating one answers its app id. The
// search hides the rows whose name lacks the query; it has the keyboard
// once the chooser maps, so typing searches and Escape cancels even
// when the app that asked has no window of its own (xdg-open).
func (h *Dialogs) chooser(answer func(bool, string), ac *appChooser) *widget.Card {
	contentType := ac.req.ContentType
	list := widget.NewListBox()
	list.AddClass("portal-dialog-app-list")
	var apps []desktopentry.App
	var names []string
	ac.refresh = func() {
		selected := ac.req.LastChoice
		if i := list.Selected(); i >= 0 {
			selected = apps[i].AppID()
		}
		for list.Len() > 0 {
			list.RemoveAt(list.Len() - 1)
		}
		apps = ac.apps
		names = make([]string, len(apps))
		for i, a := range apps {
			names[i] = strings.ToLower(a.DisplayName())
			list.Append(h.appRow(a))
		}
		list.Select(slices.IndexFunc(apps, func(a desktopentry.App) bool { return a.AppID() == selected }))
		list.InvalidateFilter()
	}
	remember := widget.NewCheckButton(false)
	remember.AddClass("portal-dialog-remember")
	remember.SetChild(h.label(shelllocale.T("portal-open-always"), "portal-dialog-remember-label", css.DimLabel))
	list.OnActivate = func(i int) {
		if remember.Checked() && contentType != "" {
			ac.always = apps[i].ID
		}
		answer(true, apps[i].AppID())
	}
	query := ""
	list.SetFilterFunc(func(r *widget.ListBoxRow) bool {
		return query == "" || strings.Contains(names[r.Index()], query)
	})
	ac.refresh()
	// The list filters on search-changed, after the default delay.
	search := widget.NewSearchEntry(widget.TextFace{Font: h.d.Font, Px: widgets.TextPx(styling.Body, 1)}, shelllocale.T("portal-open-search"))
	search.AddClass("portal-dialog-search")
	h.focus = search
	search.OnSearchChanged = func(q string) {
		query = strings.ToLower(q)
		list.InvalidateFilter()
	}
	scroll := widget.NewScroll(list)
	scroll.FillX, scroll.FillY = true, true
	scroll.SetSizeRequest(0, appListHeight)
	scroll.SetMaxContentHeight(appListHeight)
	var rememberRow widget.Widget
	if contentType != "" {
		rememberRow = remember
	}
	target := ""
	if ac.req.Target != "" {
		target = shelllocale.T("portal-open-target", i18n.Str("target", ac.req.Target))
	}
	open := h.accept(shelllocale.T("portal-open"), func() {
		if i := list.Selected(); i >= 0 {
			list.OnActivate(i)
		}
	})
	return h.surface(shelllocale.T("portal-open-title"), target, []widget.Widget{search, scroll, rememberRow}, h.cancel(shelllocale.T("portal-cancel"), answer), open)
}

// appRow is the app icon and its name over the ellipsized
// description, inset by the theme's padding.
func (h *Dialogs) appRow(a desktopentry.App) widget.Widget {
	th := widget.Current()
	row := widget.NewBox(widget.Row, th.Spacing, 0)
	row.SetMargin(render.Insets{Top: th.Padding, Right: th.Padding + th.Padding/2, Bottom: th.Padding, Left: th.Padding + th.Padding/2})
	icon := h.icon(a.Icon(), appIconPx)
	if icon == nil {
		icon = widget.NewThemeIcon(symbolic.AppWindow, appIconPx)
	}
	icon.AddClass("portal-dialog-app-icon")
	row.Append(icon, false)
	text := widget.NewBox(widget.Column, 0, 0)
	text.SetVAlign(widget.AlignCenter)
	name := h.label(a.DisplayName(), "portal-dialog-app-name")
	name.SetWrap(false)
	text.Append(name, false)
	if desc := a.Comment(); desc != "" {
		// The GTK scrolled window keeps a long description from
		// widening the dialog: it ellipsizes at the width it is given.
		d := h.label(desc, "portal-dialog-app-desc", css.Caption, css.DimLabel)
		d.SetWrap(false)
		d.SetEllipsize(widget.EllipsizeEnd)
		d.SetMaxWidthChars(1)
		text.Append(d, false)
	}
	row.Append(text, true)
	return row
}

// show maps card and plays its entry.
func (h *Dialogs) show(caller portaldialogs.Caller, card *widget.Card) {
	if h.win != nil {
		h.win.Close()
		h.win, h.closing = nil, false
	}
	focus, grab, accepting := h.focus, h.grab, h.accepting
	h.focus, h.grab, h.accepting = nil, false, nil
	h.armedAt = h.d.Now().Add(consentArming)
	keyboard := app.KeyboardOnDemand
	if focus != nil || grab {
		keyboard = app.KeyboardExclusive
	}
	win, err := h.d.Open(dialogsurface.Spec{
		Caller: caller, Title: h.app,
		Root: func(s dialogsurface.Surface) widget.Widget {
			root, rev := dialogsurface.CardRoot(s, card, "portal-dialog-window", h.d.Sheet)
			h.rev = rev
			reveal.Show(rev, h.d.Config().Animations, config.AnimDialog)
			return root
		},
		Layer: app.LayerConfig{
			Layer:         app.LayerOverlay,
			ExclusiveZone: -1,
			Keyboard:      keyboard,
			Namespace:     layers.PortalDialog.Name(),
			OnKey:         keys.OnEscape(h.d.KeySym, func() { h.escape() }),
			OnPresented:   func() { logAcceptPlacement(accepting) },
		},
		Failed: func() { h.decline() },
	})
	if err != nil {
		log.Printf("portal dialogs: cannot map the overlay: %v", err)
		h.decline()
		return
	}
	h.win = win
	if focus != nil {
		if err := win.SetFocus(focus); err != nil {
			log.Printf("portal dialogs: cannot focus the entry: %v", err)
		}
	}
}

// hide plays the exit and closes the surface.
func (h *Dialogs) hide() {
	if h.win == nil || h.closing {
		return
	}
	h.closing = true
	win := h.win
	reveal.Hide(h.rev, h.d.Config().Animations, config.AnimDialog, func() {
		win.Close()
		if h.win == win {
			h.win, h.rev, h.closing = nil, nil, false
		}
	})
}

// CandidateApps is the chooser's list from the installed apps r: the
// given app ids' entries, else the apps that open the type, else every
// app.
func CandidateApps(r opener.Resolver, choices []string, contentType string) []desktopentry.App {
	if len(choices) > 0 {
		apps := make([]desktopentry.App, 0, len(choices))
		for _, id := range choices {
			if a, ok := r.App(desktopentry.FileID(id)); ok {
				apps = append(apps, a)
			}
		}
		return apps
	}
	if contentType != "" {
		if apps := r.Apps(contentType); len(apps) > 0 {
			return apps
		}
	}
	return r.All()
}
