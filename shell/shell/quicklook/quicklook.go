// Package quicklook is Quick Look, as macOS has it: the shared preview
// of one file at a time in a floating window of its own, which lys-wm
// moves and resizes, shows over the launcher, and opens again where the
// last one was left (wmipc.QuickLookAppID). It opens centred on its
// host's output, fitted to what it shows within most of the output, and
// every item it steps to takes a window of its own shape around the
// window's centre. Space and Escape close it, the arrows step through
// its host's items, or through the selection it opened on, Ctrl+F
// finds in a document's pages, whose links open out of it through its
// host, or open a file the document carries in its place, which Escape
// goes back from, and its title strip drags it. The file browser, the launcher, the notifications and the
// screenshot thumbnail show it.
//
// Opened on a selection of several items (OpenSelection), it shows them
// as an index sheet too, as macOS does: a grid of their thumbnails and
// names, which the button in its title strip or Ctrl+2 shows and the
// button in the sheet's strip or Ctrl+1 leaves for the item focused.
// In the sheet the arrows move the focus, and Return, Space or a click
// shows the item focused.
//
// A message file shows laid out as the mail client shows mail
// (mail/bodyview), with Deps.Fonts. With Deps.Mail it also shows a
// message lys-mail holds (Item.Message), as lys-mail's Display makes it
// safe to show: at once with its remote pictures blocked, then with
// them fetched, its attachments with their sizes, each shown in the message's place until Escape goes back,
// opened in its default app or saved where MailDeps.SaveAs asks, and
// Reply, Reply All, Forward, Archive, Move to Trash, Mark Read or
// Unread and Open in Mail above it. Archive and trash step on to the
// next item and toast an Undo. Over a file it offers Send by Mail, and
// over a .eml file whose Message-ID lys-mail holds Reply and Forward. None
// of these is offered while lys-mail is not on the bus, and a message
// stays unread unless MailDeps.MarksRead says otherwise. LookMessages steps
// through a list of messages, as the mail dropdown and a burst of
// new-mail notifications show them.
package quicklook

import (
	"context"
	"errors"
	"fmt"
	"image"
	"log"
	"math"
	"slices"
	"time"

	"github.com/stubbedev/lys/desktop/dochelper"
	"github.com/stubbedev/lys/desktop/htmlview"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/mime"
	"github.com/stubbedev/lys/desktop/shell/preview"
	"github.com/stubbedev/lys/desktop/thumbnail"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/shell/internal/handoff"
	"github.com/stubbedev/lys/shell/shell/keys"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// Share is the part of its output's logical size, along each axis,
// Quick Look's window opens fitted into.
const Share = 0.7

// The window's sizes, in logical pixels at scale 1: the least it opens
// at and resizes to (MinW by MinH), the most text and documents open
// wide (PageW), and the size of what has no size of its own, an icon, a
// folder or a message (PlainW by PlainH).
const (
	MinW   = 360
	MinH   = 240
	PageW  = 760
	PlainW = 480
	PlainH = 360
)

// The icon's size, the name's characters, and the class styling the
// window.
const (
	iconPx       = 128
	nameChars    = 56
	contentClass = "quick-look"
)

// Patience is how long Quick Look waits for what it shows to load
// before its window opens showing it loading.
const Patience = 500 * time.Millisecond

// Window is Quick Look's mapped toplevel (*app.Window).
type Window interface {
	Close()
	SetTitle(title string)
	BeginMove()
}

// Resizer is a Window that asks its compositor for a size of the
// client's choosing, as a floating window's first commit does: the
// window keeps its centre where it is, and follows where the
// compositor puts it. A Window that is no Resizer keeps the size it
// has.
type Resizer interface {
	SetSize(width, height int)
}

// Windows are where Quick Look opens its windows: an application's
// (Of), or None for a host that offers no Quick Look. Every field is
// set but None's.
type Windows struct {
	// Open maps a window (app.Application.NewWindow).
	Open func(app.WindowConfig) (Window, error)
	// KeySym reads a key code through the seat's keymap.
	KeySym keys.Translator
	// After runs fn on the loop once d passed, unless stop ran first.
	After func(d time.Duration, fn func()) (stop func())
	// Sheet styles the windows.
	Sheet *widget.Stylesheet
	// Output is the output the host shows on, which a window opens
	// fitted to; nil when it shows on none yet, fitted to the least size.
	Output func() *app.Output
	// OpenURI opens a link out of a document Quick Look shows in its
	// default handler; nil leaves such links inert.
	OpenURI func(uri string)
}

// None is the Windows of a host that offers no Quick Look.
var None = &Windows{}

// Of are a's windows, styled by sheet, fitted to the output output
// names.
func Of(a *app.Application, sheet *widget.Stylesheet, output func() *app.Output) *Windows {
	return &Windows{
		Open:   func(cfg app.WindowConfig) (Window, error) { return a.NewWindow(cfg) },
		KeySym: a.KeySym,
		After: func(d time.Duration, fn func()) func() {
			t := time.AfterFunc(d, func() { a.Invoke(fn) })
			return func() { t.Stop() }
		},
		Sheet:  sheet,
		Output: output,
		OpenURI: func(uri string) {
			a.OpenURL(uri, func(err error) {
				if err != nil {
					log.Printf("quick look: open %s: %v", uri, err)
				}
			})
		},
	}
}

// On is w fitting its windows to the output output names instead; None
// stays None.
func (w *Windows) On(output func() *app.Output) *Windows {
	if w == None {
		return None
	}
	on := *w
	on.Output = output
	return &on
}

// Offered reports a host with Quick Look: any Windows but None.
func (w *Windows) Offered() bool { return w != None }

// Check is why w cannot open Quick Look's windows, nil when it can or
// is None.
func (w *Windows) Check() error {
	switch {
	case w == nil:
		return errors.New("quicklook: no Windows; pass quicklook.Of(app, sheet, output), or quicklook.None for a host without Quick Look")
	case w == None:
		return nil
	case w.Open == nil, w.KeySym == nil, w.After == nil, w.Sheet == nil, w.Output == nil:
		return fmt.Errorf("quicklook: Windows %+v leave Open, KeySym, After, Sheet or Output unset", *w)
	}
	return nil
}

// Deps are Quick Look's collaborators.
type Deps struct {
	// Windows open its window; None offers no Quick Look.
	Windows *Windows
	// Invoke runs fn on the loop goroutine, Spawn off it.
	Invoke, Spawn func(fn func())
	// Font paints the window.
	Font render.Font
	// Scale is the styling scale the window's sizes follow.
	Scale func() float64
	// MIME names files' types.
	MIME *mime.Database
	// Fonts lay out the message files shown, when Load is nil; nil shows
	// them as other documents.
	Fonts *htmlview.Fonts
	// Load finds out what to show of a file, off the loop; nil loads it
	// through preview.Load with MIME, Thumbnails and the pictures Quick
	// Look holds.
	Load func(context.Context, preview.Request) preview.Content
	// Thumbnails makes the thumbnails of the index sheet, and what a
	// file that is neither picture, video nor text shows when Load is
	// nil; nil shows icons in their place.
	Thumbnails *thumbnail.Thumbnailer
	// ReadText reads the text in a picture shown, for it to be selected,
	// copied and found (preview.Config's ReadText); nil reads none.
	ReadText func(ctx context.Context, path string) (dochelper.ImageText, error)
	// ForgetImage drops the renderer's copy of a thumbnail the index
	// sheet no longer draws (app.Application.ForgetImage); set with
	// Thumbnails.
	ForgetImage func(render.ImageID)
	// Pages shows a document whole, its pages one under another, as
	// Load's Sources.Documents opens it.
	Pages bool
	// OpenFile opens the file shown in its default app, from the Open
	// button; nil shows no button.
	OpenFile func(path string)
	// Mail shows lys-mail's messages and acts on them, and sends files
	// by mail; the zero MailDeps shows no message and offers no mail
	// action.
	Mail MailDeps
}

// MailDeps are what Quick Look shows lys-mail's messages and acts on
// them through.
type MailDeps struct {
	// Box is lys-mail and its client; nil offers no mail.
	Box Mail
	// Token mints an activation token for the press that asked, so the
	// mail client raises its window; nil hands it "".
	Token func(then func(token string))
	// Toast says what a mail action did, with Undo when undo is not
	// nil; nil only logs it.
	Toast func(text string, undo func())
	// MarksRead reports whether showing an unread message marks it read;
	// nil never does, as peeking is not reading it.
	MarksRead func() bool
	// SaveAs asks the user, in a dialog titled title, where to save a
	// file named name and hands chosen the path picked, on the loop,
	// nothing on a cancel; nil offers no Save on an attachment.
	SaveAs func(title, name string, chosen func(path string))
}

// ForApp is Quick Look with d's font, scale and mimetype database on
// a's windows, styled by sheet and fitted to its first output, opening
// files in their default apps through a; it shows pictures, videos,
// text and folders, and any other file as its icon.
func ForApp(a *app.Application, sheet *widget.Stylesheet, d Deps) *QuickLook {
	d.Windows = Of(a, sheet, func() *app.Output { return FirstOutput(a.Session().Outputs()) })
	d.Invoke = a.Invoke
	d.Spawn = func(fn func()) { go fn() }
	d.OpenFile = Opener(a)
	d.ForgetImage = a.ForgetImage
	return New(d)
}

// FirstOutput is the first of outs, nil for none.
func FirstOutput(outs []*app.Output) *app.Output {
	if len(outs) == 0 {
		return nil
	}
	return outs[0]
}

// Opener opens a file in its default app through a, raised by an
// activation token for the press that asked; a failure is logged.
func Opener(a *app.Application) func(path string) {
	return func(path string) {
		a.OpenPath(path, func(err error) {
			if err != nil {
				log.Printf("quick look: open %s: %v", path, err)
			}
		})
	}
}

// Item is what Quick Look shows: the file at Path, the picture Picture
// holds in memory, or the lys-mail message Message, as Deps.Mail shows
// it.
type Item struct {
	Path    string
	Picture *preview.Memory
	Message *Message
}

// Look is one opening of Quick Look: Arrow, the host stepping to the
// item before or after on an arrow key, then showing it through Show
// (nil: the arrows do nothing), while Quick Look shows no selection of
// its own, and Closed, run once when the window went, however it went
// (nil: nothing).
type Look struct {
	Arrow  func(sym xkb.Keysym)
	Closed func()
}

// QuickLook shows one item at a time; its methods run on the loop
// goroutine. Its widgets are built once.
type QuickLook struct {
	d         Deps
	pictures  *preview.Pictures
	view      *preview.View
	item      *widget.Box
	root      *widget.Box
	mail      *mailPanel
	sheet     *indexSheet
	toSheet   *widget.Button
	thumbWork handoff.Handoffs
	cur       *opening
}

// opening is one Look open: the output it fits, its window, nil while
// it awaits what it shows, and that wait: the patience left (wait),
// whether it ran out (patient), the shape the file's header gave
// before it loaded (probed), nil until it did, and the size the window
// was last asked to take for what it shows (sized), zero while that is
// still to come. A selection of several items it steps through itself
// is items, at the one showing or focused in the index sheet, which
// shows while indexed.
type opening struct {
	Look
	output  *app.Output
	win     Window
	wait    func()
	patient bool
	probed  *preview.Shape
	sized   image.Point
	items   []Item
	at      int
	indexed bool
}

// New builds Quick Look; nothing opens until Open.
func New(d Deps) *QuickLook {
	if err := d.Windows.Check(); err != nil {
		panic(err)
	}
	if d.Thumbnails != nil && d.ForgetImage == nil {
		panic("quicklook: Deps.Thumbnails without ForgetImage would leave the index sheet's thumbnails in the renderer")
	}
	q := &QuickLook{d: d, pictures: preview.NewPictures(preview.PictureBudget)}
	load := d.Load
	if load == nil {
		src := preview.Sources{MIME: d.MIME, Thumbnails: d.Thumbnails, Fonts: d.Fonts, Pictures: q.pictures}
		load = func(ctx context.Context, req preview.Request) preview.Content { return preview.Load(ctx, src, req) }
	}
	q.toSheet = q.toggleButton(sheetIcon, "quick-look-index-sheet", q.showSheet)
	q.toSheet.SetVisible(false)
	cfg := preview.Config{
		Controls: []widget.Widget{q.toSheet},
		Font:     d.Font, Class: contentClass, NameChars: nameChars, Autoplay: true, Frame: preview.Titled, Sizing: preview.Fitted, Pages: d.Pages, Scale: d.Scale,
		IconPx: q.px(iconPx), MIME: d.MIME, Invoke: d.Invoke, Spawn: d.Spawn, Load: load,
		OnClose: q.Close, OpenURI: d.Windows.OpenURI, ReadText: d.ReadText,
		OnRender: func(preview.Renderer) {
			if c := q.cur; c != nil {
				if c.win != nil {
					c.win.SetTitle(q.title())
				}
				q.settle(c)
			}
		},
	}
	if open := d.OpenFile; open != nil {
		cfg.Open = func(path string) {
			q.Close()
			open(path)
		}
	}
	view, err := preview.New(cfg)
	if err != nil {
		panic(err)
	}
	q.view = view
	q.item = q.view.Root()
	if d.Mail.Box != nil {
		q.mail = newMailPanel(q)
		q.item = q.mail.root
	}
	q.sheet = newIndexSheet(q)
	q.root = widget.NewBox(widget.Column, 0, 0)
	q.root.Append(q.item, true)
	q.root.Append(q.sheet.root, true)
	q.root.SetElement("window")
	if d.Windows.Sheet != nil {
		q.root.AttachStylesheet(d.Windows.Sheet)
	}
	widget.LinkBelow(q.root)
	return q
}

// Offered reports Quick Look able to open: its Windows are not None.
func (q *QuickLook) Offered() bool { return q.d.Windows.Offered() }

// ShowsMail reports Quick Look showing lys-mail's messages: its Deps
// had Mail.
func (q *QuickLook) ShowsMail() bool { return q.mail != nil }

// Open shows it on screen: in a new window opened for l, or, while a
// window is open, in that one, as Show. The window opens at its final
// size: once what it shows loaded, or once Patience passed if the
// file's header gave its size before then, else as soon as it loads.
// It does nothing without Windows to open.
func (q *QuickLook) Open(it Item, l Look) {
	if !q.Offered() {
		return
	}
	if q.cur != nil {
		q.Show(it)
		return
	}
	c := &opening{Look: l, output: q.d.Windows.Output()}
	q.cur = c
	q.fit(c.output)
	q.show(it)
	q.await(c, it)
}

// OpenSelection opens Quick Look on items at the one at at, as Open
// does. Of several items Quick Look steps through them itself, in their
// order, and offers their index sheet; of one it is Open, l's Arrow
// stepping the host. Nothing opens for at outside items.
func (q *QuickLook) OpenSelection(items []Item, at int, l Look) {
	if at < 0 || at >= len(items) {
		return
	}
	if q.cur != nil {
		q.ShowSelection(items, at)
		return
	}
	q.Open(items[at], l)
	if c := q.cur; c != nil {
		q.adopt(c, items, at)
	}
}

// ShowSelection shows items at the one at at in the window open, as
// OpenSelection opens it: in the index sheet while it shows and items
// are several, else the item; nothing while no window is open or at is
// outside items.
func (q *QuickLook) ShowSelection(items []Item, at int) {
	c := q.cur
	if c == nil || at < 0 || at >= len(items) {
		return
	}
	q.adopt(c, items, at)
	if c.indexed {
		q.sheet.show(c.items, at)
		return
	}
	q.present(c, items[at])
}

// adopt makes items, at the one at at, the selection c steps through
// and offers the index sheet of; one item is none, and leaves the
// sheet.
func (q *QuickLook) adopt(c *opening, items []Item, at int) {
	c.items, c.at = nil, at
	if len(items) > 1 {
		c.items = slices.Clone(items)
	}
	q.toSheet.SetVisible(c.items != nil)
	if c.items == nil && c.indexed {
		q.leaveSheet(c)
	}
}

// await takes c's item as the one to size its window for: settled now
// when it shows already, else once it loads or Patience passes with
// the shape its header gave. Until then the window keeps its size, so
// stepping through items does not flicker through sizes.
func (q *QuickLook) await(c *opening, it Item) {
	if c.wait != nil {
		c.wait()
		c.wait = nil
	}
	c.patient, c.probed, c.sized = false, nil, image.Point{}
	if q.view.Renderer() != preview.Loading {
		q.settle(c)
		return
	}
	c.wait = q.d.Windows.After(Patience, func() {
		if q.cur == c {
			c.patient = true
			q.settle(c)
		}
	})
	if it.Path != "" {
		q.probe(c, it.Path)
	}
}

// probe reads the shape of the file at path off the loop for c, which
// waits for it while the file loads.
func (q *QuickLook) probe(c *opening, path string) {
	q.d.Spawn(func() {
		s, err := preview.ProbeShape(q.d.MIME, path)
		q.d.Invoke(func() {
			if err != nil {
				log.Printf("quick look: %v", err)
				return
			}
			if q.cur == c && q.view.Path() == path {
				c.probed = &s
				q.settle(c)
			}
		})
	})
}

// settle sizes c's window for what it shows once that is known: what
// it shows has loaded, or Patience passed and the file's header gave
// the size. A probed picture of unknown size waits for its load. The
// window opens at that size, or, already open, takes it around the
// centre it kept.
func (q *QuickLook) settle(c *opening) {
	if c.indexed {
		return
	}
	shape := q.view.Shape()
	loading := shape.Renderer == preview.Loading
	if loading {
		if !c.patient || c.probed == nil {
			return
		}
		shape = *c.probed
	}
	content, known := shape.Fitted(q.fit(c.output), q.px(PageW))
	if !known && loading {
		return
	}
	if c.win != nil {
		q.reframe(c, content)
		return
	}
	q.mapWindow(c, content)
}

// reframe takes c's open window to the size size gives for what it
// shows now, unless it has it already: a size the user dragged the
// window to applies to the item shown, never to the next one.
func (q *QuickLook) reframe(c *opening, content image.Point) {
	size, _ := q.size(c.output, content)
	q.resize(c, size)
}

// resize asks c's open window to take size, unless it was last asked
// to, ending the wait for what it shows.
func (q *QuickLook) resize(c *opening, size image.Point) {
	r, ok := c.win.(Resizer)
	if !ok {
		return
	}
	if size == c.sized {
		return
	}
	if c.wait != nil {
		c.wait()
		c.wait = nil
	}
	c.sized = size
	r.SetSize(size.X, size.Y)
}

// Show shows it in the window open, as its host's selection moves,
// reframing that window around its centre once the item's shape is
// known; nothing while no window is open. A selection Quick Look
// stepped through itself goes, with its index sheet.
func (q *QuickLook) Show(it Item) {
	c := q.cur
	if c == nil {
		return
	}
	q.adopt(c, nil, 0)
	q.present(c, it)
}

// present shows it in c's window, titled and framed for it.
func (q *QuickLook) present(c *opening, it Item) {
	q.show(it)
	if c.win != nil {
		c.win.SetTitle(q.title())
	}
	q.await(c, it)
}

func (q *QuickLook) show(it Item) {
	switch {
	case it.Message != nil && q.mail != nil:
		q.mail.showMessage(*it.Message)
	case it.Picture != nil:
		q.offerFile("")
		q.view.ShowPicture(*it.Picture)
	default:
		q.offerFile(it.Path)
		q.view.Show(it.Path)
	}
}

// offerFile offers the mail actions on the file at path, none on a
// picture in memory ("").
func (q *QuickLook) offerFile(path string) {
	if q.mail == nil {
		return
	}
	if path == "" {
		q.mail.reset()
		return
	}
	q.mail.showFile(path)
}

// landed reframes the window for what a message, or an attachment
// shown in its place, loaded off the loop.
func (q *QuickLook) landed() {
	c := q.cur
	if c == nil {
		return
	}
	if c.win != nil {
		c.win.SetTitle(q.title())
	}
	q.await(c, Item{Path: q.view.Path()})
}

// step goes on to the next item, after the one showing went.
func (q *QuickLook) step() {
	if c := q.cur; c != nil {
		q.arrow(c, xkb.KeyDown)
	}
}

// arrow steps c on an arrow key: through its selection, Up and Left to
// the item before and Down and Right to the one after, never past its
// ends; else through the host, by its Arrow.
func (q *QuickLook) arrow(c *opening, sym xkb.Keysym) {
	if c.items == nil {
		if c.Arrow != nil {
			c.Arrow(sym)
		}
		return
	}
	next := c.at + 1
	if sym == xkb.KeyUp || sym == xkb.KeyLeft {
		next = c.at - 1
	}
	if next < 0 || next >= len(c.items) {
		return
	}
	c.at = next
	q.present(c, c.items[next])
}

// showSheet shows the index sheet of the selection open, at the item
// showing, in a window of most of the output; nothing without one.
func (q *QuickLook) showSheet() {
	c := q.cur
	if c == nil || c.items == nil || c.indexed {
		return
	}
	c.indexed = true
	if c.wait != nil {
		c.wait()
		c.wait = nil
	}
	if q.mail != nil {
		q.mail.reset()
	}
	q.view.Close()
	q.item.SetVisible(false)
	q.sheet.show(c.items, c.at)
	if c.win != nil {
		c.win.SetTitle(q.title())
	}
	q.resize(c, within(c.output, q.box(c.output)))
}

// showItem leaves the index sheet for the item focused in it.
func (q *QuickLook) showItem() {
	c := q.cur
	if c == nil || !c.indexed {
		return
	}
	q.leaveSheet(c)
	q.present(c, c.items[c.at])
}

// leaveSheet takes the index sheet down for the item view.
func (q *QuickLook) leaveSheet(c *opening) {
	c.indexed = false
	q.sheet.hide()
	q.item.SetVisible(true)
}

// selected records the item focused in the index sheet as the one
// showing.
func (q *QuickLook) selected(i int) {
	if c := q.cur; c != nil && c.indexed && i >= 0 {
		c.at = i
	}
}

// toggleButton is a flat icon button of the title strips, named by the
// string key, doing do.
func (q *QuickLook) toggleButton(icon, key string, do func()) *widget.Button {
	b := widget.NewButton(widget.NewThemeIcon(icon, toggleIconPx), 0, 0)
	b.AddClass(css.Flat, "quick-look-toggle")
	b.SetTooltip(shelllocale.T(key))
	b.SetAccessibleName(shelllocale.T(key))
	b.OnClick = do
	return b
}

// toast says text through the host, with Undo running undo when it is
// not nil.
func (q *QuickLook) toast(text string, undo func()) {
	if q.d.Mail.Toast == nil {
		log.Printf("quick look: %s", text)
		return
	}
	q.d.Mail.Toast(text, undo)
}

// Shown reports Quick Look open, from Open until its window went.
func (q *QuickLook) Shown() bool { return q.cur != nil }

// View is the preview Quick Look shows its item in.
func (q *QuickLook) View() *preview.View { return q.view }

// Look replaces whatever Quick Look shows with the file at path, in a
// window of its own, closed running once it went: for a host with no
// items to step through.
func (q *QuickLook) Look(path string, closed func()) error {
	q.Close()
	q.Open(Item{Path: path}, Look{Closed: closed})
	return nil
}

// Close takes Quick Look down, its window and what it showed.
func (q *QuickLook) Close() {
	c := q.cur
	if c == nil {
		return
	}
	q.cur = nil
	if c.wait != nil {
		c.wait()
	}
	if c.indexed {
		q.leaveSheet(c)
	}
	q.toSheet.SetVisible(false)
	if q.mail != nil {
		q.mail.reset()
	}
	q.view.Close()
	if c.win != nil {
		c.win.Close()
	}
	if c.Closed != nil {
		c.Closed()
	}
}

// mapWindow opens c's window, sized to content, what it shows fitted
// (zero for what has no size of its own).
func (q *QuickLook) mapWindow(c *opening, content image.Point) {
	if c.wait != nil {
		c.wait()
		c.wait = nil
	}
	size, least := q.size(c.output, content)
	var win Window
	win, err := q.d.Windows.Open(app.WindowConfig{
		Title: q.title(), AppID: wmipc.QuickLookAppID,
		Width: uint32(size.X), Height: uint32(size.Y), //nolint:gosec // sizes are positive and within an output
		MinWidth: uint32(least.X), MinHeight: uint32(least.Y), //nolint:gosec // as above
		Root:  q.root,
		OnKey: keys.OnKey(q.d.Windows.KeySym, q.key),
		OnPress: func(_ uint32, over widget.Widget) {
			if q.cur == c && (q.view.Drags(over) || q.sheet.drags(over)) {
				win.BeginMove()
			}
		},
		OnClosed: func() {
			if q.cur == c {
				c.win = nil
				q.Close()
			}
		},
	})
	if err != nil {
		log.Printf("quick look: open the window for %q: %v", q.title(), err)
		q.Close()
		return
	}
	c.win = win
	c.sized = size
}

// key is what a key pressed in the window does: Ctrl+F finds in a
// document's pages, Ctrl+G and F3 step to the next match and with
// Shift to the one before, Escape goes back from a file a document
// carries to the document, Space and Escape close it, and the arrows
// step through the selection or the host's items; Ctrl+2 and Ctrl+1
// show and leave the index sheet, which takes its own keys (sheetKey).
func (q *QuickLook) key(r *widget.Router, sym xkb.Keysym, mods app.Mods) {
	c := q.cur
	if c == nil {
		return
	}
	if q.sheetToggleKey(r, sym, mods) {
		return
	}
	if c.indexed {
		q.sheetKey(r, sym, mods)
		return
	}
	if q.findKey(r, sym, mods) {
		return
	}
	if mods != 0 && sym != xkb.KeyEscape {
		return
	}
	if sym == xkb.KeyEscape && mods == 0 && q.mail != nil && !q.view.Typing() && q.mail.back() {
		return
	}
	if q.view.Key(sym) {
		return
	}
	if q.mail != nil && mods == 0 && (sym == xkb.KeyEscape || sym == xkb.KeySpace) {
		q.Close()
		return
	}
	if slices.Contains(arrows, sym) {
		q.arrow(c, sym)
	}
}

// sheetToggleKey handles the keys showing the index sheet, Ctrl+2, and
// leaving it, Ctrl+1, as the file browser's grid and list, and reports
// whether sym with mods is one.
func (q *QuickLook) sheetToggleKey(r *widget.Router, sym xkb.Keysym, mods app.Mods) bool {
	if mods != app.ModCtrl {
		return false
	}
	switch sym {
	case '2':
		q.showSheet()
		if q.cur != nil && q.cur.indexed {
			if err := r.SetFocus(q.sheet.grid); err != nil {
				log.Printf("quick look: focus the index sheet: %v", err)
			}
		}
		return true
	case '1':
		q.showItem()
		return true
	}
	return false
}

// sheetKey is what a key does in the index sheet: Escape closes Quick
// Look, Space shows the item focused, and the arrows and Return move
// the focus and show the item focused, as the grid does with the
// keyboard, when the grid does not hold it.
func (q *QuickLook) sheetKey(r *widget.Router, sym xkb.Keysym, mods app.Mods) {
	if mods != 0 && sym != xkb.KeyEscape {
		return
	}
	switch sym {
	case xkb.KeyEscape:
		q.Close()
		return
	case xkb.KeySpace:
		q.showItem()
		return
	}
	if r.Focused() == widget.Widget(q.sheet.grid) {
		return
	}
	if a, ok := widget.KeyActionForSym(sym); ok && (a == widget.KeyEnter || slices.Contains(arrows, sym)) {
		q.sheet.grid.KeyAction(a, 0)
	}
}

var arrows = []xkb.Keysym{xkb.KeyUp, xkb.KeyDown, xkb.KeyLeft, xkb.KeyRight}

// findKey handles the keys finding in a document's pages and reports
// whether sym with mods is one: Ctrl+F shows the find bar and gives its
// field the keyboard, Ctrl+G and F3 step forward, with Shift back.
func (q *QuickLook) findKey(r *widget.Router, sym xkb.Keysym, mods app.Mods) bool {
	step := 1
	if mods&app.ModShift != 0 {
		step = -1
	}
	switch {
	case mods == app.ModCtrl && sym == 'f':
		if field := q.view.Find(); field != nil {
			if err := r.SetFocus(field); err != nil {
				log.Printf("quick look: focus the find field: %v", err)
			}
		}
		return true
	case mods&^app.ModShift == app.ModCtrl && sym == 'g', mods&^app.ModShift == 0 && sym == xkb.KeyF3:
		q.view.FindNext(step)
		return true
	}
	return false
}

// title is the window's title: the name of what shows, or how many
// items the index sheet shows.
func (q *QuickLook) title() string {
	if c := q.cur; c != nil && c.indexed {
		return q.sheet.title()
	}
	return q.view.Name()
}

func (q *QuickLook) px(n int) int { return int(math.Round(float64(n) * q.d.Scale())) }

// outputSize is out's logical size, zero for none.
func outputSize(out *app.Output) image.Point {
	if out == nil {
		return image.Point{}
	}
	return image.Pt(int(out.LogicalW), int(out.LogicalH))
}

// box is what Quick Look's window fits into on out: Share of it, at
// least the least size; the least size without an output.
func (q *QuickLook) box(out *app.Output) image.Point {
	o := outputSize(out)
	least := image.Pt(q.px(MinW), q.px(MinH))
	return image.Pt(max(least.X, int(float64(o.X)*Share)), max(least.Y, int(float64(o.Y)*Share)))
}

// rows is the size the rows Quick Look shows over its view take at
// width wide: their heights stacked, and the widest's own width; zero
// without Mail.
func (q *QuickLook) rows(width int) image.Point {
	if q.mail == nil {
		return image.Point{}
	}
	return q.mail.rows(width)
}

// fit fits Quick Look's view on out into box less the rows over the
// view, and is that size.
func (q *QuickLook) fit(out *app.Output) image.Point {
	box := q.box(out)
	inner := image.Pt(box.X, max(q.px(MinH), box.Y-q.rows(box.X).Y))
	q.view.Fit(inner, inner)
	return inner
}

// size is the window's size on out around content, what it shows
// fitted into fit (zero for what has no size of its own, which takes
// the plain size), its title strip on top and the rows over the view
// above that, at least as wide as those rows, and the least it resizes
// to, neither past the output.
func (q *QuickLook) size(out *app.Output, content image.Point) (size, least image.Point) {
	box := q.box(out)
	if content == (image.Point{}) {
		content = image.Pt(min(box.X, q.px(PlainW)), min(box.Y, q.px(PlainH)))
	}
	least = image.Pt(q.px(MinW), q.px(MinH))
	size = q.view.Framed(content)
	rows := q.rows(size.X)
	size = image.Pt(max(size.X, rows.X, least.X), max(size.Y+rows.Y, least.Y))
	return within(out, size), within(out, least)
}

// within is p no larger than out, p itself without an output.
func within(out *app.Output, p image.Point) image.Point {
	o := outputSize(out)
	if o == (image.Point{}) {
		return p
	}
	return image.Pt(min(p.X, o.X), min(p.Y, o.Y))
}
