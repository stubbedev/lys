// Package lockview draws the login screen from a config, without PAM,
// input grabbing or a session: one screen the greeter shows before login
// and the lock screen shows over a locked session, built by the same code
// (Build) and styled by the same lock.css rules, so the two look and
// behave alike, and lys-settings previews it from a draft config. A Mode
// adds only what genuinely differs: the greeter's user list, username
// entry, session picker and power buttons.
//
// The layout is the macOS lock screen's: the date over a large clock at
// the top, and at the bottom the account being asked for, the password
// pill under it, the caps lock warning and the error line, and under
// all of it the greeter's power buttons. A chip in the top right corner
// shows the keyboard layout when there are several.
package lockview

import (
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/xcursor"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// entryChars is the entries' width-chars.
const entryChars = 18

const layoutChars = 4

// The password entry's peek icons: the
// eye reveals masked text, the crossed eye masks it again.
const (
	fingerprintIcon = symbolic.Fingerprint
)

// Icons are the theme icons the prompt draws.
func Icons() []string { return []string{symbolic.Reveal, symbolic.Conceal, fingerprintIcon} }

// Fingerprint is the fingerprint prompt, shown in place of
// the password entry while the reader listens: Text beside the glyph, and
// OnPassword, run when the person clicks it or types, before the typed
// character reaches the password entry.
type Fingerprint struct {
	Text       string
	OnPassword func()
}

// NewFingerprint is the fingerprint prompt in the desktop locale, its
// password choice running onPassword.
func NewFingerprint(onPassword func()) *Fingerprint {
	return &Fingerprint{Text: shelllocale.T("lock-fingerprint-touch"), OnPassword: onPassword}
}

// FingerprintPrompt is the built fingerprint prompt. It takes keyboard
// focus while shown, so the first character typed switches to the
// password entry and lands in it.
type FingerprintPrompt struct {
	*widget.Button
	typed func(rune)
}

// InsertRune hands r to the password entry once OnPassword has run.
func (f *FingerprintPrompt) InsertRune(r rune) { f.typed(r) }

// Options configure one prompt.
type Options struct {
	// Font is the face the labels and entries shape with; the
	// stylesheet sets their sizes and weights.
	Font render.Font
	// ShowClock shows the clock and date.
	ShowClock bool
	// Username is the placeholder of a visible username entry above the
	// secret one (the greeter); empty leaves the entry out (the lock
	// screen authenticates the session user).
	Username string
	// Identity goes above the entries: the lock screen's account, the
	// greeter's user list. Extra goes between the caps lock warning and
	// the error line (the greeter's session picker), Footer at the
	// bottom of the screen under all of it (the greeter's power
	// buttons). Any may be nil.
	Identity, Extra, Footer widget.Widget
	// Event and Status go under the clock, Corner in the corner.
	Event, Status, Corner widget.Widget
	// Password is the secret entry's placeholder, CapsLock the caps
	// lock warning's text.
	Password, CapsLock string
	// Focus moves keyboard focus; the username entry's Enter uses it
	// to move on to the secret entry.
	Focus      func(widget.Widget)
	NextLayout func()
	// Fingerprint adds the fingerprint prompt; nil leaves it out.
	Fingerprint *Fingerprint
	// glass fills the clock's glyphs with the backdrop; without a
	// backdrop the clock is drawn in ink.
	glass glassSource
}

// glassSource is the backdrop the clock's glass shows and the widget
// it is drawn over, whose box its cover placement is worked out in.
type glassSource struct {
	bg    *Backdrop
	under Placed
}

// Prompt is a built credential prompt and the handles its screen
// drives.
type Prompt struct {
	// Reveal is the root: everything over the background, hidden until
	// the screen shows it (CredentialBox::reveal).
	Reveal *widget.Revealer
	// Username is the visible username entry; nil without
	// Options.Username.
	Username *widget.Entry
	// Entry is the secret entry; Enter submits it.
	Entry *widget.Entry
	// Fingerprint stands in for Entry while SetFingerprint shows it; nil
	// without Options.Fingerprint.
	Fingerprint *FingerprintPrompt
	// Clock and Date are hidden without ShowClock.
	Clock, Date *widget.Label
	// glass fills Clock's glyphs; nil while the clock is drawn in ink.
	glass *glassClock
	// Caps is the caps lock warning, hidden until SetCapsLock shows it.
	Caps *widget.Label
	// Error is the error and info line, hidden until it has text.
	Error      *widget.Label
	Layout     *widget.Button
	layoutText *widget.Label
	peeked     bool
	iconPx     int
	// scaleWatch learns the device scale the tree presents at, which is
	// fractional where the compositor says so.
	scaleWatch *widget.ScaleWatch
}

// newPrompt assembles a prompt (CredentialBox::build); onSubmit fires with
// the secret entry's text each time the user presses Enter in it.
func newPrompt(o Options, onSubmit func(string)) *Prompt {
	textPx := widgets.TextPx(styling.Body, 1)
	p := &Prompt{
		Clock: label(o.Font, textPx*styling.Poster.Ratio(), "lock-clock", css.Heading, css.Numeric),
		Date:  label(o.Font, textPx*styling.Title.Ratio(), "lock-date"),
		Entry: entry(o.Font, textPx, o.Password),
		Caps:  label(o.Font, textPx, "lock-caps", css.Warning),
		Error: label(o.Font, textPx, "lock-error", css.Error),
	}
	p.Caps.SetText(o.CapsLock)
	p.Caps.SetVisible(false)
	p.Clock.SetVisible(o.ShowClock)
	p.Date.SetVisible(o.ShowClock)
	p.Entry.AddClass("lock-secret")
	p.Entry.SetEcho(widget.EchoPassword)
	p.iconPx = int(textPx)
	p.Entry.SetTrailingIcon(symbolic.Reveal, textPx, p.togglePeek)
	p.scaleWatch = widget.NewScaleWatch(p.preloadAt)
	p.Entry.OnActivate = onSubmit
	p.Error.SetVisible(false)
	p.layoutText = label(o.Font, textPx)
	p.layoutText.SetWidthChars(layoutChars)
	p.Layout = widget.NewButton(p.layoutText, 0, 0)
	p.Layout.AddClass("lock-layout", css.Pill, css.Ghost, css.Small)
	p.Layout.SetVisible(false)
	if o.NextLayout != nil {
		p.Layout.SetCursorName(xcursor.ShapePointer)
		p.Layout.OnClick = o.NextLayout
	}

	th := widget.Current()
	credentials := widget.NewBox(widget.Column, th.Spacing, 0)
	credentials.AddClass("lock-credentials")
	credentials.SetHAlign(widget.AlignCenter)
	if o.Identity != nil {
		credentials.AppendAligned(o.Identity, false, widget.AlignCenter)
	}
	if o.Username != "" {
		p.Username = entry(o.Font, textPx, o.Username)
		p.Username.AddClass("lock-user")
		p.Username.OnActivate = func(string) {
			if o.Focus != nil {
				o.Focus(p.Entry)
			}
		}
		credentials.AppendAligned(p.Username, false, widget.AlignCenter)
	}
	credentials.AppendAligned(p.Entry, false, widget.AlignCenter)
	if o.Fingerprint != nil {
		p.Fingerprint = newFingerprintPrompt(o.Font, textPx, *o.Fingerprint, p.Entry)
		credentials.AppendAligned(p.Fingerprint, false, widget.AlignCenter)
	}
	credentials.Append(p.Caps, false)
	if o.Extra != nil {
		credentials.AppendAligned(o.Extra, false, widget.AlignCenter)
	}
	credentials.Append(p.Error, false).Append(p.scaleWatch, false)

	clock := widget.NewBox(widget.Column, 0, 0)
	clock.AddClass("lock-time")
	clock.AppendAligned(p.Date, false, widget.AlignCenter)
	if o.glass.bg != nil {
		var shown widget.Widget
		p.glass, shown = newGlassClock(p.Clock, o.glass.bg, o.glass.under)
		clock.AppendAligned(shown, false, widget.AlignCenter)
	} else {
		clock.AppendAligned(p.Clock, false, widget.AlignCenter)
	}
	if o.Event != nil {
		clock.AppendAligned(o.Event, false, widget.AlignCenter)
	}
	if o.Status != nil {
		clock.AppendAligned(o.Status, false, widget.AlignCenter)
	}
	stack := widget.NewBox(widget.Column, 2*th.Spacing, 0)
	stack.AddClass("lock-stack")
	stack.Append(clock, false).Append(widget.NewBox(widget.Column, 0, 0), true)
	stack.AppendAligned(credentials, false, widget.AlignCenter)
	if o.Footer != nil {
		stack.AppendAligned(o.Footer, false, widget.AlignCenter)
	}
	corner := widget.NewBox(widget.Row, th.Spacing, 0)
	corner.AddClass("lock-corner")
	if o.Corner != nil {
		corner.AppendAligned(o.Corner, false, widget.AlignCenter)
	}
	corner.AppendAligned(p.Layout, false, widget.AlignCenter)
	corner.SetMargin(render.Insets{Top: 2 * th.Spacing, Right: 2 * th.Spacing})
	p.Reveal = widget.NewRevealer(widget.NewOverlay().Append(stack).AppendAligned(corner, widget.AlignEnd, widget.AlignStart))
	return p
}

func newFingerprintPrompt(font render.Font, px float64, f Fingerprint, entry *widget.Entry) *FingerprintPrompt {
	b := widget.NewButton(widget.NewButtonContent(widget.TextFace{Font: font, Px: px}, fingerprintIcon, f.Text), 0, 0)
	b.AddClass("lock-fingerprint", css.Pill, css.Ghost)
	b.SetAccessibleName(f.Text)
	b.SetCursorName(xcursor.ShapePointer)
	b.OnClick = f.OnPassword
	b.SetVisible(false)
	return &FingerprintPrompt{Button: b, typed: func(r rune) {
		f.OnPassword()
		entry.InsertRune(r)
	}}
}

// SetFingerprint shows the fingerprint prompt in place of the password
// entry, or the entry again; a prompt without one keeps its entry.
func (p *Prompt) SetFingerprint(on bool) {
	if p.Fingerprint == nil {
		return
	}
	p.Entry.SetVisible(!on)
	p.Fingerprint.SetVisible(on)
}

// FocusTarget is what keyboard focus belongs on: the fingerprint prompt
// while it shows, else the password entry.
func (p *Prompt) FocusTarget() widget.Widget {
	if p.Fingerprint != nil && p.Fingerprint.Visible() {
		return p.Fingerprint
	}
	return p.Entry
}

// entry is one of the prompt's pill entries, showing placeholder while
// empty.
func entry(font render.Font, px float64, placeholder string) *widget.Entry {
	e := widget.NewEntry(widget.TextFace{Font: font, Px: px}, 0)
	e.AddClass("lock-entry")
	e.SetPlaceholder(placeholder)
	e.SetAccessibleName(placeholder)
	e.SetWidthChars(entryChars, 0)
	return e
}

// label is a label in the column: it fills the row, its text
// centered.
func label(font render.Font, px float64, classes ...string) *widget.Label {
	l := widget.NewLabel(widget.TextFace{Font: font, Px: px}, "", 0)
	l.AddClass(classes...)
	l.SetAlignment(render.AlignCenter)
	return l
}

// PreloadIcons decodes the prompt's icons for the device scale.
func (p *Prompt) PreloadIcons(scale render.DeviceScale) error {
	var errs []error
	for _, name := range Icons() {
		if err := widget.PreloadThemeIcon(name, p.iconPx, scale); err != nil {
			errs = append(errs, fmt.Errorf("screen: preload the %s icon at %dpx for scale %d/%d: %w", name, p.iconPx, scale.Num, scale.Denom, err))
		}
	}
	return errors.Join(errs...)
}

// preloadAt decodes both peek icons for scale the first time the tree presents at it,
// since the first click would otherwise read and rasterize one on the UI loop. It reads
// the disk, so it runs off it.
func (p *Prompt) preloadAt(scale render.DeviceScale) {
	go func() {
		if err := p.PreloadIcons(scale); err != nil {
			log.Print(err)
		}
	}()
}

// togglePeek is the peek icon's click: the masked text shows, or hides
// again.
func (p *Prompt) togglePeek() {
	p.peeked = !p.peeked
	p.Entry.EchoReveal(p.peeked)
	icon := symbolic.Reveal
	if p.peeked {
		icon = symbolic.Conceal
	}
	p.Entry.SetTrailingIcon(icon, float64(p.iconPx), p.togglePeek)
}

// SetCapsLock shows or hides the caps lock warning.
func (p *Prompt) SetCapsLock(on bool) {
	if p.Caps.Visible() != on {
		p.Caps.SetVisible(on)
	}
}

// ShowLayout shows the layout chip reading label, named name.
func (p *Prompt) ShowLayout(label, name string) {
	p.layoutText.SetText(label)
	p.Layout.SetAccessibleName(name)
	p.Layout.SetVisible(true)
}

// HideLayout hides the layout chip.
func (p *Prompt) HideLayout() { p.Layout.SetVisible(false) }

// TimeTexts are the clock and the date c shows at now.
func TimeTexts(c config.LoginConfig, now time.Time) (clock, date string) {
	names := shelllocale.ClockNames()
	return c.ClockFormat.Layout().FormatIn(now, names), c.DateFormat.Layout().FormatIn(now, names)
}

// SetTime shows clock and date.
func (p *Prompt) SetTime(clock, date string) {
	p.Clock.SetText(clock)
	p.Date.SetText(date)
}

// SetMessage shows text on the error line, or hides it when empty.
func (p *Prompt) SetMessage(text string) {
	p.Error.SetText(text)
	p.Error.SetVisible(text != "")
}

// Window is a lock or greeter surface's root (the node the
// .lock-window rules select), styled by sheet, holding the layers
// bottom to top.
func Window(sheet *widget.Stylesheet, layers ...widget.Widget) widget.Widget {
	overlay := widget.NewOverlay()
	for _, l := range layers {
		overlay.Append(l)
	}
	root := widget.NewBox(widget.Column, 0, 0)
	root.SetElement("window")
	root.AddClass("background", "lock-window")
	if sheet != nil {
		root.AttachStylesheet(sheet)
	}
	root.Append(overlay, true)
	return root
}

// Scrim is the blank-screen blackout (.lock-scrim), hidden until the
// blank timer shows it.
func Scrim() *widget.Box {
	s := widget.NewBox(widget.Column, 0, 0)
	s.AddClass("lock-scrim")
	s.SetVisible(false)
	return s
}
