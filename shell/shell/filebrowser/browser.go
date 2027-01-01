// Package filebrowser is the shell's file browser: places and drives,
// list and grid views with thumbnails, history, the location entry,
// type-ahead and search, live listings, bookmarks, Quick Look and
// dragging files out. A host maps it and decides what a browse is for:
// the portal file chooser answers a request with it, a standalone
// window (Standalone) just browses.
package filebrowser

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"log"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/stubbedev/lys/desktop/dochelper"
	"github.com/stubbedev/lys/desktop/htmlview"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/mime"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/preview"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/thumbnail"
	"github.com/stubbedev/lys/desktop/vfs"
	"github.com/stubbedev/lys/desktop/vfs/localcopy"
	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/text"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/shell/internal/handoff"
	"github.com/stubbedev/lys/shell/internal/thumbset"
	"github.com/stubbedev/lys/shell/service/udisks"
	"github.com/stubbedev/lys/shell/shell/quicklook"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/transfer"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// ListRowH is a row of the list view's height.
const ListRowH = 34

// The browser's geometry (shell/file_chooser: column widths, icon
// sizes).
const (
	searchW       = 150
	rowIconPx     = 24
	previewIconPx = 96
	navIconPx     = 16
	emptyIconPx   = 64
	minColumnW    = 50
	nameMinW      = 160
	maxColumnW    = 400
	crumbMaxChars = 16
)

// defaultColumns are the size, modified and kind columns' widths
// until the user drags them: the kind names a type in words, the
// modification time reads as a day or a short date.
var defaultColumns = [3]int{80, 110, 140}

// uriListMime is what a file drag offers.
const uriListMime = mediatype.URIList

// itemKey is a folder as counted: its path and when it last changed,
// so a folder changed since is counted again.
type itemKey struct {
	path     string
	modified int64
}

func itemKeyOf(e Entry) itemKey { return itemKey{e.Path, e.Modified.UnixNano()} }

// itemSet is one browse's folder counts: found (-1 for a folder that
// cannot be read), waiting the cells each count in flight fills, and
// the context the counts run under, cancelled when the browse ends.
type itemSet struct {
	found   map[itemKey]int
	waiting map[itemKey][]func(int)
	ctx     context.Context
	cancel  context.CancelFunc
}

func newItemSet() *itemSet {
	ctx, cancel := context.WithCancel(context.Background())
	return &itemSet{found: map[itemKey]int{}, waiting: map[itemKey][]func(int){}, ctx: ctx, cancel: cancel}
}

// countWorkers bounds the folders counted at once.
const countWorkers = 4

// Deps are the browser's collaborators, shared by every browse.
type Deps struct {
	// Invoke runs on the UI loop.
	Invoke func(func())
	// Now is the time the Modified column reads days against.
	Now func() time.Time
	// Font shapes the text.
	Font render.Font
	// MIME guesses types for icons and previews.
	MIME *mime.Database
	// Home is where a browse without a folder starts and what the
	// breadcrumbs shorten to Home.
	Home string
	// Places and Locations fill the sidebar for each browse;
	// WatchLocations calls changed (off the loop) whenever the
	// locations may have changed (a mount came or went) until its stop
	// is called; nil watches nothing.
	Places, Locations func() []Place
	WatchLocations    func(changed func()) (stop func())
	// Drives is the UDisks2 client the Locations list the volumes of,
	// mounted or not, through; nil, or a nil client while the system
	// bus is not up, lists the mounts alone.
	Drives func() *udisks.Client
	// Look is how the browser shows files, which every browser given it
	// shares; nil is one of its own, kept in memory.
	Look *Look
	// BookmarksFile is the GTK bookmarks file Ctrl+D and a folder
	// dropped on the sidebar add to, and a bookmark's menu removes
	// from (BookmarksFile); "" offers no editing.
	BookmarksFile string
	// RecentFile is the recently-used list the Recent place lists
	// (RecentFile()); "" offers no Recent.
	RecentFile string
	// TrashDirs are the trash directories the Trash place lists
	// (fileops.SystemDirs); nil offers no Trash.
	TrashDirs func() []string
	// ForgetImage drops the renderer's copy of a thumbnail nothing
	// draws any more (app.Application.ForgetImage).
	ForgetImage func(render.ImageID)
	// QuickLook is where Space opens Quick Look's window: the
	// application's (quicklook.Of), or quicklook.None for a host that
	// offers no Quick Look; New refuses a nil one.
	QuickLook *quicklook.Windows
	// Mail is what Quick Look shows lys-mail's messages and sends files
	// by mail through; the zero MailDeps offers no mail.
	Mail quicklook.MailDeps
	// OpenFile opens a file in its default app, from Quick Look's Open
	// button; nil shows no button.
	OpenFile func(path string)
	// Fonts lay out the message files previews show; nil shows them as
	// other documents.
	Fonts *htmlview.Fonts
	// Documents opens a document for Quick Look to show whole
	// (dochelper.Opener); nil shows a document's thumbnail.
	Documents func(doc dochelper.Opening) *dochelper.Client
	// ReadText reads the text in a picture Quick Look shows, for it to
	// be selected, copied and found; nil reads none.
	ReadText func(ctx context.Context, path string) (dochelper.ImageText, error)
	// Mounts are the filesystems the browser lists: the local disk and
	// the locations connected; nil lists the local disk alone.
	Mounts *vfs.Mounts
	// Network connects to network locations, from Connect to Server and
	// an address typed into the location entry; nil offers neither.
	Network *Network
	// Devices are the phones and cameras plugged in, which Locations
	// lists to open; nil lists none.
	Devices Devices
	// Copies keeps the local copies of files on network locations their
	// thumbnails and previews are made from; nil makes none, so such a
	// file shows its type's icon.
	Copies *localcopy.Cache
	// RemoteCheck is how often a folder shown on a network location is
	// listed again to follow its changes; zero is DefaultRemoteCheck.
	RemoteCheck time.Duration
}

// DefaultRemoteCheck is how often a folder on a network location is
// listed again unless Deps says otherwise.
const DefaultRemoteCheck = 5 * time.Second

// Options are one browse: where it starts, what it lists and offers,
// and what its host adds to it and hears from it.
type Options struct {
	// Title heads the browser.
	Title string
	// Folder is the folder to start in, one UsableFolder passed; ""
	// starts at home.
	Folder string
	// Kinds is what the listings hold.
	Kinds Kinds
	// Selection is how many rows can be selected at once.
	Selection widget.SelectionMode
	// Gathered offers the places that gather files from elsewhere:
	// Recent and Trash.
	Gathered bool
	// NewFolder offers Create Folder.
	NewFolder bool
	// Files is the type filter a file passes to be listed; nil lists
	// every file. SetFiles changes it.
	Files func(name string) bool
	// Above and Below are the host's rows under the files, before and
	// after the notice.
	Above, Below []widget.Widget
	// Action is the button the notice offers with a question (Ask);
	// nil asks none.
	Action *widget.Button
	// OnFile hears a file activated (a double-click, Enter); nil
	// ignores it.
	OnFile func(Entry)
	// OnTypedPath hears a path typed into the location entry that
	// names no folder, and whether a file is there; nil, or false,
	// warns that nothing is there.
	OnTypedPath func(path string, exists bool) bool
	// OnEscape hears Escape while Quick Look is closed; nil ignores it.
	OnEscape func()
	// ContextMenu builds the menu a right click on the file views, or
	// the Menu key, opens for the selection: a right click on a row
	// outside the selection selects that row alone first, and one below
	// the rows clears the selection. nil, or no items, opens none.
	ContextMenu func(selected []Entry) []widget.MenuItem
	// OnDrop takes the local files dropped on the browse in place of
	// opening the folder of the first (nil opens it): the folder they
	// drop into, which is the folder row they were dropped on - ringed
	// while a file drag is over it, in a folder that is no Recent or
	// Trash listing - else the folder shown, and how the drop finished.
	OnDrop func(paths []string, into string, how widget.Dropped)
	// DragActions are what dragging rows out offers another app; zero
	// offers copy alone, so a drop cannot take the files away.
	DragActions transfer.Action
	// OnDir hears the folder the browse shows (Dir) as it starts and
	// each time it moves to another; nil ignores it.
	OnDir func(dir string)
	// OnSelection hears the selection of the view showing (Selected)
	// each time it changes, and each time the rows it indexes change;
	// nil ignores it.
	OnSelection func(selected []Entry)
	// OnOpenInNewTab hears a middle click on a folder row, which then
	// neither selects nor opens it; a middle click on a file does
	// nothing. nil leaves the middle button to the views.
	OnOpenInNewTab func(Entry)
}

// Browser is the file browser: one browse at a time, Begin to End, on
// whatever surface its host maps Header and Main on. What the user
// chose of the view (its Look and the subfolder toggle) sticks across
// browses. It runs on the
// loop.
type Browser struct {
	// checking counts the disk checks out off the loop.
	checking int
	d        Deps
	// setFocus moves the host surface's keyboard focus.
	setFocus func(widget.Widget) error
	o        Options
	// active is set from Begin to End: the browse takes gestures.
	active bool
	s      *session
	ui     *ui

	// look and recursive stick across browses.
	look      *Look
	recursive bool
	// cut are the files shown as cut (SetCut).
	cut map[string]struct{}

	stopWalk context.CancelFunc
	// watcher follows the folder shown on disk, stopMounts the
	// locations; reloading marks a listing read again for a change, which
	// keeps the scroll and the selection.
	watcher    watchSource
	stopMounts func()
	reloading  bool
	// selectNext are the paths to select once the coming listing lands (a
	// dropped file, the files Reveal shows).
	selectNext []string
	// renaming is the inline rename showing, nil for none.
	renaming *rename
	// dropInto is the folder row a file drag over the browse was last
	// on, "" for the folder shown.
	dropInto string
	// navigating is set while one gesture's activations are being
	// applied: after the first descended, the rest index a listing
	// that is gone.
	navigating bool

	// mounts are the filesystems the folders shown lie on; pc completes
	// the location entry.
	mounts *vfs.Mounts
	pc     pathCompletion
	// previewLoader is what the previews load a file with off the loop,
	// and pictures holds the pictures they decode.
	previewLoader func(context.Context, preview.Request) preview.Content
	pictures      *preview.Pictures
	// thumbnailer makes the thumbnails; thumbs are those of the folder
	// thumbsDir the browse shows, at most thumbBudget bytes of them, thumbWork the
	// lookups running and the thumbnails they made that the loop has not
	// taken yet, and spawnThumb what starts a lookup's worker.
	thumbnailer *thumbnail.Thumbnailer
	thumbs      *thumbset.Set
	thumbsDir   string
	thumbBudget int
	thumbWork   handoff.Handoffs
	spawnThumb  func(func())
	// kinds names the types the Kind column shows; items are the
	// browse's folder counts the Size column shows, counted
	// countWorkers at a time through countSlots.
	kinds      kindNamer
	items      *itemSet
	countSlots chan struct{}
	// counting counts the folder counts out off the loop.
	counting int
	offLoop  sync.WaitGroup
}

// New builds the browser; nothing shows until Begin. setFocus moves
// the keyboard focus of the surface its host shows it on. Deps without
// QuickLook, or with Windows that cannot open (quicklook.Windows.Check),
// or without Mounts panic: a host left unwired would drop Quick Look
// unseen, or browse mounts other than the ones it shares.
func New(d Deps, setFocus func(widget.Widget) error) *Browser {
	if err := d.QuickLook.Check(); err != nil {
		panic(fmt.Sprintf("filebrowser: Deps.QuickLook: %v", err))
	}
	if d.Mounts == nil {
		panic("filebrowser: Deps.Mounts is nil: the host passes the mounts it browses")
	}
	look := d.Look
	if look == nil {
		look = LoadLook("")
	}
	c := &Browser{
		d: d, setFocus: setFocus, look: look, thumbnailer: thumbnail.New(thumbnail.Defaults(xdg.OS, d.MIME)), thumbBudget: defaultThumbBudget,
		mounts: d.Mounts, pictures: preview.NewPictures(preview.PictureBudget),
		kinds: newKindNamer(d.MIME), items: newItemSet(), countSlots: make(chan struct{}, countWorkers),
	}
	c.previewLoader = c.loadPreview
	c.spawnThumb = c.offLoop.Go
	c.thumbs = c.newThumbs("")
	return c
}

// OffLoop runs check off the loop and then, on the loop, hands what it
// found to then, unless the browse it started in ended: for what a
// dead mount could hang.
func OffLoop[T any](c *Browser, check func() T, then func(T)) {
	offLoopOr(c, check, then, func(T) {})
}

// offLoopOr is OffLoop handing what check found to dropped instead of
// then once the browse it started in ended: for what must be let go.
func offLoopOr[T any](c *Browser, check func() T, then, dropped func(T)) {
	u := c.ui
	c.checking++
	c.offLoop.Go(func() {
		v := check()
		c.d.Invoke(func() {
			c.checking--
			if c.ui == u && c.active {
				then(v)
				return
			}
			dropped(v)
		})
	})
}

// Begin starts a browse as o says, building its tree and reading its
// folder and sidebar; the browse before it ended (End), and its
// thumbnails were let go of (Release).
func (c *Browser) Begin(o Options) {
	c.o, c.active = o, true
	c.items = newItemSet()
	c.s = newSession(c.mounts, browse{
		kinds: o.Kinds, folder: o.Folder, home: c.d.Home, files: o.Files, view: c.look.view,
		cols:   columns{kind: c.kinds.kind, items: c.itemCount},
		hidden: c.look.hidden, recursive: c.recursive, recentFile: c.d.RecentFile, trashDirs: c.d.TrashDirs,
		request: c.requestListing,
	})
	c.thumbs = c.newThumbs(c.s.dir)
	c.build()
	c.s.refresh()
	c.relist()
	c.stopMounts = c.watchLocations()
	c.shownDir()
}

// shownDir marks the sidebar's place for the folder shown and tells
// the host the folder (OnDir).
func (c *Browser) shownDir() {
	c.markPlaces()
	if c.o.OnDir != nil {
		c.o.OnDir(c.s.dir)
	}
}

// End ends the browse: its search, its thumbnail lookups and folder
// counts, its folder watch and its locations watch stop, and it takes no more gestures.
// Its tree stays, for the host to hide, until Release; ending twice is
// ending once.
func (c *Browser) End() {
	c.active = false
	c.cancelWalk()
	c.thumbs.End()
	c.items.cancel()
	c.unwatch()
	if c.stopMounts != nil {
		c.stopMounts()
		c.stopMounts = nil
	}
}

// Close ends the browser once the loop has ended: the browse ends, the
// thumbnails found are freed, and so is every one a lookup still
// running makes. It returns once the work it ran off the loop has, or,
// for a check a hung mount holds, after closeTimeout.
func (c *Browser) Close() {
	c.End()
	c.Release()
	c.thumbWork.Close()
	c.awaitOffLoop()
	c.look.Wait()
}

// Header is the browse's header bar: the title, when the browse has
// one, over Back, Forward, Up, Create Folder when offered, the
// breadcrumbs, the search and the view toggles. The host's surface may
// drag by it.
func (c *Browser) Header() widget.Widget { return c.ui.header }

// Main is the browse's body under the header: the new folder row, the
// sidebar, the files and the preview, then the host's rows around the
// notice. A file dropped on it opens its folder.
func (c *Browser) Main() widget.Widget { return c.ui.main }

// FileView is the file view showing, which takes typing: where a host
// puts the focus first.
func (c *Browser) FileView() widget.Widget { return c.focusView() }

// Dir is the folder shown.
func (c *Browser) Dir() string { return c.s.dir }

// Entries are the rows shown, in order.
func (c *Browser) Entries() []Entry { return c.s.entries }

// Selected are the rows selected in the view showing, in the order
// they were selected.
func (c *Browser) Selected() []Entry {
	var sel []Entry
	for _, i := range c.activeView().Selection() {
		if i >= 0 && i < len(c.s.entries) {
			sel = append(sel, c.s.entries[i])
		}
	}
	return sel
}

// GoTo shows dir.
func (c *Browser) GoTo(dir string) { c.goTo(dir) }

// Reveal shows dir with paths selected, those of them it lists, once
// its listing lands; the folder shown is read again, so what was just
// made in it is listed.
func (c *Browser) Reveal(dir string, paths []string) {
	c.selectNext = slices.Clone(paths)
	if dir == c.s.dir && !c.s.searching() && !VirtualLocation(dir) {
		if !c.s.loading {
			c.s.reload()
		}
		return
	}
	c.goTo(dir)
	if !c.s.loading {
		c.applySelectNext()
	}
}

// SetFiles makes files the type filter (Options.Files).
func (c *Browser) SetFiles(files func(name string) bool) {
	c.s.setFiles(files)
	c.relist()
}

// Busy reports work out: a check off the loop or a listing being read.
func (c *Browser) Busy() bool { return c.checking > 0 || c.s != nil && c.s.loading }

// Focus moves the keyboard focus to w; a refusal is logged.
func (c *Browser) Focus(w widget.Widget) {
	if err := c.setFocus(w); err != nil {
		log.Printf("file browser: cannot focus %T: %v", w, err)
	}
}

// Warn shows a warning in the notice.
func (c *Browser) Warn(text string) {
	c.ui.asking = ""
	c.ui.noticeLabel.SetText(text)
	if c.ui.action != nil {
		c.ui.action.SetVisible(false)
	}
	c.ui.notice.SetVisible(true)
}

// Ask shows a question in the notice with the browse's Action, which
// the host answers; about names what it asks about, which Asking
// reports until the notice changes.
func (c *Browser) Ask(text, about string) {
	if c.ui.action == nil {
		panic("filebrowser: Ask in a browse without an Action")
	}
	c.ui.asking = about
	c.ui.noticeLabel.SetText(text)
	c.ui.action.SetVisible(true)
	c.ui.notice.SetVisible(true)
}

// Asking is what the question showing asks about, "" for none.
func (c *Browser) Asking() string { return c.ui.asking }

// ClearNotice takes the notice down.
func (c *Browser) ClearNotice() {
	c.ui.asking = ""
	c.ui.notice.SetVisible(false)
}

// failed shows summary, what failed in the browser's words, in the
// notice; the notice is one line with no room for a detail, so err goes
// to the log.
func (c *Browser) failed(summary string, err error) {
	log.Printf("file browser: %s %v", summary, err)
	c.Warn(summary)
}

// Label is a one-line label at the body size.
func (c *Browser) Label(text string, classes ...string) *widget.Label {
	l := widget.NewLabel(widget.TextFace{Font: c.d.Font, Px: widgets.TextPx(styling.Body, 1)}, text, 0)
	l.AddClass(classes...)
	return l
}

// TextButton is a text button in lys-ui's variant (css.Ghost,
// css.Outline), carrying class and its label class+"-label".
func (c *Browser) TextButton(text, class, variant string, onClick func()) (*widget.Button, *widget.Label) {
	l := c.Label(text, class+"-label")
	l.SetAlignment(render.AlignCenter)
	b := widget.NewButton(l, 0, 0)
	b.AddClass(class, variant)
	b.OnClick = onClick
	return b, l
}

// Section is a band of the browser padded by the theme: a bar of
// controls between the separators.
func Section(dir widget.Axis, class string) *widget.Box {
	th := widget.Current()
	b := widget.NewBox(dir, th.Spacing, 0)
	b.SetPadding(render.Insets{Top: th.Padding, Right: 2 * th.Padding, Bottom: th.Padding, Left: 2 * th.Padding})
	b.AddClass(class)
	return b
}

func (c *Browser) build() {
	u := &ui{places: map[*widget.Button]string{}}
	c.ui = u
	o := c.o

	// Header: the title, when there is one, over one row of the
	// history and up, the breadcrumbs (or the location entry), the
	// search and the view toggles. The bar is the panel's drag handle.
	th := widget.Current()
	header := Section(widget.Column, "file-chooser-header")
	if o.Title != "" {
		titleLabel := widget.NewLabel(widget.TextFace{Font: c.d.Font, Px: widgets.TextPx(styling.Subtitle, 1)}, o.Title, 0)
		titleLabel.AddClass("file-chooser-title", css.Heading)
		titleLabel.SetAlignment(render.AlignCenter)
		titleLabel.SetEllipsize(widget.EllipsizeEnd)
		header.Append(titleLabel, false)
	}
	nav := widget.NewBox(widget.Row, th.Spacing, 0)
	nav.AddClass("file-chooser-navbar")
	moves := widget.NewBox(widget.Row, th.Spacing/4, 0)
	u.back = c.iconButton(symbolic.ArrowLeft, shelllocale.T("file-chooser-nav-back"), func() { c.goBack() })
	u.forward = c.iconButton(symbolic.ArrowRight, shelllocale.T("file-chooser-nav-forward"), func() { c.goForward() })
	u.up = c.iconButton(symbolic.ArrowUp, shelllocale.T("file-chooser-nav-up"), c.goUp)
	for _, b := range []*widget.Button{u.back, u.forward, u.up} {
		moves.Append(b, false)
	}
	if o.NewFolder {
		moves.Append(c.iconButton(symbolic.FolderPlus, shelllocale.T("file-chooser-nav-new-folder"), c.showNewFolder), false)
	}
	nav.AppendAligned(moves, false, widget.AlignCenter)
	u.crumbs = newCrumbTrail(th.Spacing / 4)
	u.crumbs.AddClass("file-chooser-crumbs")
	nav.AppendAligned(u.crumbs, true, widget.AlignCenter)
	combo := widget.NewComboEntry(widget.TextFace{Font: c.d.Font, Px: widgets.TextPx(styling.Body, 1)}, nil, "")
	combo.SetTrailingIcon("", 0, nil)
	u.location = &locationEntry{ComboEntry: combo, tab: c.tabLocation}
	u.location.OnChanged = c.completeLocation
	u.location.AddClass("file-chooser-location")
	u.location.SetPlaceholder(shelllocale.T("file-chooser-placeholder-location"))
	u.location.OnActivate = c.goToLocation
	u.location.OnEscape = func() bool { c.HideLocation(); return true }
	u.location.SetVisible(false)
	nav.AppendAligned(u.location, true, widget.AlignCenter)
	// No debounce: filtering the cached listing
	// is an in-memory scan, and a recursive walk is cancelled by its
	// generation instead.
	u.search = widget.NewSearchEntry(widget.TextFace{Font: c.d.Font, Px: widgets.TextPx(styling.Body, 1)}, shelllocale.T("file-chooser-placeholder-search"))
	u.search.AddClass("file-chooser-search")
	u.search.SetDelay(0)
	u.search.OnSearchChanged = c.setSearch
	u.search.SetSizeRequest(searchW, 0)
	nav.AppendAligned(u.search, false, widget.AlignCenter)
	toggles := widget.NewBox(widget.Row, th.Spacing/4, 0)
	u.viewToggle, u.viewIcon = c.swappableIconButton(viewIcon(c.look.view.grid), shelllocale.T("file-chooser-nav-grid"), c.toggleView)
	u.previewToggle = c.iconToggle(symbolic.PanelRight, shelllocale.T("file-chooser-nav-preview"), c.look.preview, c.togglePreview)
	u.recursiveToggle = c.iconToggle(symbolic.FolderSearch, shelllocale.T("file-chooser-nav-recursive"), c.recursive, c.toggleRecursive)
	toggles.Append(u.viewToggle, false)
	for _, b := range []*widget.ToggleButton{u.previewToggle, u.recursiveToggle} {
		toggles.Append(b, false)
	}
	u.viewMenu = c.iconButton(symbolic.Ellipsis, shelllocale.T("file-chooser-nav-menu"), c.openViewMenu)
	toggles.Append(u.viewMenu, false)
	nav.AppendAligned(toggles, false, widget.AlignCenter)
	header.Append(nav, false)

	// Body: sidebar, the file views, the preview pane, each side's width
	// the user's.
	u.pv = c.newPreviewPane()
	u.preview = u.pv.Root()
	u.preview.SetSizeRequest(minPreviewW, 0)
	u.preview.SetVisible(c.look.preview)
	u.panes = widget.NewPaned(widget.Row, c.views(u), u.preview)
	u.panes.SetEndSize(c.look.previewW)
	u.panes.OnPositionChanged = func(int) { u.pv.Fit(previewBoxes(u.panes.EndSize())) }
	u.panes.OnMoved = func() { c.look.previewW = u.panes.EndSize(); c.look.save() }
	u.body = widget.NewPaned(widget.Row, c.sidebar(u), u.panes)
	u.body.AddClass("file-chooser-body")
	u.body.SetPosition(c.look.sidebarW)
	u.body.OnMoved = func() { c.look.sidebarW = u.body.Position(); c.look.save() }

	// The notice: a warning, or a question with the host's action.
	u.notice = Section(widget.Row, "file-chooser-notice")
	u.noticeLabel = c.Label("", "file-chooser-notice-label", css.Warning)
	u.noticeLabel.SetWrap(true)
	u.notice.AppendAligned(u.noticeLabel, true, widget.AlignCenter)
	if u.action = o.Action; u.action != nil {
		u.notice.AppendAligned(u.action, false, widget.AlignCenter)
	}
	u.notice.SetVisible(false)

	// The new folder row, a name and Create, with the separator under
	// it.
	newFolderRow := Section(widget.Row, "file-chooser-new-folder")
	u.newFolderName = widget.NewEntry(widget.TextFace{Font: c.d.Font, Px: widgets.TextPx(styling.Body, 1)}, 0)
	u.newFolderName.SetPlaceholder(shelllocale.T("file-chooser-placeholder-folder-name"))
	u.newFolderName.OnActivate = func(string) { c.createFolder() }
	u.newFolderName.OnEscape = func() bool { c.ui.newFolder.SetVisible(false); return true }
	newFolderRow.Append(u.newFolderName, true)
	create, _ := c.TextButton(shelllocale.T("file-chooser-button-create"), "file-chooser-create-folder", css.SuggestedAction, c.createFolder)
	newFolderRow.Append(create, false)
	u.newFolder = widget.NewBox(widget.Column, 0, 0)
	u.newFolder.Append(newFolderRow, false)
	u.newFolder.Append(widget.NewSeparator(widget.Horizontal), false)
	u.newFolder.SetVisible(false)
	if c.d.Network != nil {
		u.connect = c.newConnectPanel()
	}

	main := &dropZone{Box: widget.NewBox(widget.Column, 0, 0), onDrop: c.droppedOnMain, over: c.dragOverMain, left: c.dragLeftMain}
	main.Append(widget.NewSeparator(widget.Horizontal), false)
	main.Append(u.newFolder, false)
	if u.connect != nil {
		main.Append(u.connect.box, false)
	}
	main.Append(u.body, true)
	main.Append(widget.NewSeparator(widget.Horizontal), false)
	for _, row := range o.Above {
		main.Append(row, false)
	}
	main.Append(u.notice, false)
	for _, row := range o.Below {
		main.Append(row, false)
	}

	u.header, u.main = header, main
	c.updateSortLabels()
}

// Key binds GTK's chooser keys: Escape closes Quick Look, then goes to
// the host (OnEscape); plain Space toggles Quick Look, whose arrows step
// through the view (quicklookArrow); Backspace and Alt+Up go up,
// Alt+Left and Alt+Right walk the history, and the view menu's keys run
// its commands (viewMenuKey; none of these while a text field has the
// key); Ctrl+H shows hidden files, Ctrl+L the location entry, Ctrl+F
// the search, Ctrl+D bookmarks the folder.
func (c *Browser) Key(r *widget.Router, sym xkb.Keysym, mods app.Mods) {
	if !c.active {
		return
	}
	typing := widget.Editable(r.Focused())
	ctrl, alt := mods&app.ModCtrl != 0, mods&app.ModAlt != 0
	held := mods & (app.ModCtrl | app.ModAlt | app.ModSuper | app.ModShift)
	plain := held == 0
	switch {
	case plain && !typing && c.quicklookKey(r, sym):
	case !typing && c.viewMenuKey(sym, held):
	case sym == xkb.KeyEscape:
		c.escape()
	case sym == xkb.KeySpace && plain && !typing:
		c.toggleQuicklook()
	case sym == xkb.KeyBackSpace && plain && !typing, sym == xkb.KeyUp && alt:
		c.goUp()
	case sym == xkb.KeyLeft && alt:
		c.goBack()
	case sym == xkb.KeyRight && alt:
		c.goForward()
	case sym == 'h' && ctrl:
		c.flipHidden()
	case sym == 'l' && ctrl:
		c.showLocation("")
	case sym == 'f' && ctrl:
		c.Focus(c.ui.search)
	case sym == 'd' && ctrl:
		c.bookmark(c.s.dir)
	}
}

func (c *Browser) escape() {
	if c.quicklookOpen() {
		c.closeQuicklook()
		return
	}
	if c.o.OnEscape != nil {
		c.o.OnEscape()
	}
}

// Press walks the history on the mouse's thumb buttons.
func (c *Browser) Press(button uint32) {
	if !c.active {
		return
	}
	switch button {
	case evdev.BTNSide:
		c.goBack()
	case evdev.BTNExtra:
		c.goForward()
	}
}

// activate is a double-click or Enter on row i: a folder opens, a file
// goes to the host (OnFile).
func (c *Browser) activate(i int) {
	if !c.active || c.navigating || i < 0 || i >= len(c.s.entries) {
		return
	}
	e := c.s.entries[i]
	if !e.IsDir {
		if c.o.OnFile != nil {
			c.o.OnFile(e)
		}
		return
	}
	c.s.goTo(e.Path)
	c.afterNavigate()
	c.navigating = true
	c.d.Invoke(func() { c.navigating = false })
}

// goToLocation goes where the location entry names: a folder opens;
// anything else goes to the host (OnTypedPath), which warns when it
// takes nothing.
func (c *Browser) goToLocation(text string) {
	base := c.s.dir
	if VirtualLocation(base) {
		base = c.d.Home
	}
	path := ResolvePath(strings.TrimSpace(text), base, c.d.Home)
	if path == "" {
		return
	}
	OffLoop(c, statPath(c.mounts, path), func(st pathStat) {
		if st.err == nil && st.info.IsDir {
			c.HideLocation()
			c.goTo(path)
			return
		}
		if c.d.Network != nil && (errors.Is(st.err, vfs.ErrNotMounted) || errors.Is(st.err, vfs.ErrScheme)) {
			c.HideLocation()
			c.ShowConnect(path)
			c.connectTyped(path)
			return
		}
		if c.o.OnTypedPath == nil || !c.o.OnTypedPath(path, st.err == nil) {
			c.Warn(shelllocale.T("file-chooser-location-missing", i18n.Str("path", path)))
		}
	})
}

type pathStat struct {
	info vfs.Info
	err  error
}

// statPath states loc on whatever filesystem it lies on, for off the
// loop.
func statPath(mounts *vfs.Mounts, loc string) func() pathStat {
	return func() pathStat {
		fsys, p, err := mounts.Resolve(loc)
		if err != nil {
			return pathStat{err: err}
		}
		ctx, cancel := context.WithTimeout(context.Background(), vfs.CallTimeout)
		defer cancel()
		info, err := fsys.Stat(ctx, p)
		return pathStat{info, err}
	}
}

// requestListing reads dir off the loop and lists it once read, unless
// the browse moved on; it starts following dir on disk.
func (c *Browser) requestListing(s *session, dir string) {
	c.showThumbsOf(dir)
	c.offLoop.Go(func() {
		l := s.read(dir)
		c.d.Invoke(func() {
			if c.s != s {
				return
			}
			if !s.setListing(dir, l) {
				return
			}
			if l.err != nil {
				log.Printf("file browser: read %s: %v", dir, l.err)
			}
			show := c.relist
			if c.reloading {
				c.reloading, show = false, c.follow
			}
			if !show() {
				c.selectionChanged()
			}
			c.applySelectNext()
		})
	})
	c.watch(dir)
}

// watch follows dir, applying each change to its listing row by row,
// and reading it again only when changes were lost: on the local disk
// through inotify, on a network location by listing it every
// RemoteCheck. Recent, Trash and a folder that cannot be watched are
// not followed.
func (c *Browser) watch(dir string) {
	c.unwatch()
	if VirtualLocation(dir) {
		return
	}
	if vfs.IsRemote(dir) {
		every := c.d.RemoteCheck
		if every == 0 {
			every = DefaultRemoteCheck
		}
		w := pollFolder(c.mounts, dir, every)
		c.watcher = w
		s := c.s
		c.offLoop.Go(func() { c.followWatched(w, dir, s) })
		return
	}
	w, err := watchDir(dir)
	if err != nil {
		log.Printf("file browser: cannot follow %s: %v", dir, err)
		return
	}
	c.watcher = w
	s := c.s
	c.offLoop.Go(func() { c.followWatched(w, dir, s) })
}

func (c *Browser) followWatched(w watchSource, dir string, s *session) {
	followDir(w, watchedDir{c.mounts, dir, s.kinds}, func(u dirUpdate) <-chan struct{} {
		ran := make(chan struct{})
		c.d.Invoke(func() {
			defer close(ran)
			if c.s != s || c.watcher != w || s.dir != dir {
				return
			}
			if u.rescan {
				if !s.loading {
					c.reloading = true
					s.reload()
				}
				return
			}
			if s.applyChanges(dir, u.changes) {
				c.follow()
			}
		})
		return ran
	})
}

// changeSource is a named watch: a tick per burst, and what changed.
type changeSource interface {
	Changed() <-chan struct{}
	Take() watchBatch
}

// dirUpdate is one burst of changes to a folder, stated; rescan when
// they cannot be applied name by name.
type dirUpdate struct {
	changes []dirChange
	rescan  bool
}

// followDir states every burst of changes src reports in w, off the
// loop, and hands it to apply, until src closes. It takes the next
// burst only once the channel apply returns closes, the update applied:
// changes coming meanwhile merge in src, so a stream of them is applied
// at the rate the loop applies them, never queued one apply each.
func followDir(src changeSource, w watchedDir, apply func(dirUpdate) <-chan struct{}) {
	ticks := src.Changed()
	for range ticks {
		for {
			u, ok := w.stateBatch(src.Take())
			if !ok {
				break
			}
			more, open := awaitApplied(apply(u), ticks)
			if !open {
				return
			}
			if !more {
				break
			}
		}
	}
}

// stateBatch is the update a batch makes, false for an empty one.
func (w watchedDir) stateBatch(b watchBatch) (dirUpdate, bool) {
	switch {
	case b.Rescan:
		return dirUpdate{rescan: true}, true
	case len(b.Events) > 0:
		names := make([]string, len(b.Events))
		for i, e := range b.Events {
			names[i] = filepath.Base(e.Path)
		}
		return dirUpdate{changes: w.statChanges(names)}, true
	}
	return dirUpdate{}, false
}

// awaitApplied waits for applied to close, taking the ticks that come
// meanwhile: more when one did, open false when ticks closed first. An
// update applied already takes no tick, so a burst that came after it
// is taken as its own.
func awaitApplied(applied <-chan struct{}, ticks <-chan struct{}) (more, open bool) {
	for {
		select {
		case <-applied:
			return more, true
		default:
		}
		select {
		case <-applied:
			return more, true
		case _, ok := <-ticks:
			if !ok {
				return false, false
			}
			more = true
		}
	}
}

func (c *Browser) unwatch() {
	if c.watcher != nil {
		_ = c.watcher.Close()
		c.watcher = nil
	}
}

// --- the tree -------------------------------------------------------

// ui holds the widgets a browse updates.
type ui struct {
	header, main      widget.Widget
	back, forward, up *widget.Button
	crumbs            *crumbTrail
	// crumbsOf is the folder the crumbs lead to.
	crumbsOf string
	search   *widget.SearchEntry
	list     *widget.List
	grid     *widget.GridView
	// listed and celled are the entries the list and the grid hold, the one
	// not showing none; holds is what they are of.
	listed, celled     *widget.KeyedRows[Entry, string]
	holds              listingShown
	listView, gridView *typeAhead
	colHeader          *columnRow
	sortButtons        [4]*widget.Button
	sortLabels         [4]*widget.Label
	columns            [3]widget.Widget
	// body splits the sidebar from panes, which splits the file views
	// from the preview; iconPx is the icons' side the grid is laid out
	// for.
	body, panes *widget.Paned
	iconPx      int
	empty       *emptyState
	// ql is Quick Look, preview the preview pane and pv what shows in
	// it.
	preview         *widget.Box
	ql              *quicklook.QuickLook
	pv              *preview.View
	viewToggle      *widget.Button
	viewIcon        *widget.Icon
	previewToggle   *widget.ToggleButton
	recursiveToggle *widget.ToggleButton
	// viewMenu opens the view menu: the layout, the sort, hidden files,
	// the reload and the selection commands.
	viewMenu *widget.Button
	// notice is a warning or a question with the host's action, and
	// asking what the question showing asks about.
	notice      *widget.Box
	noticeLabel *widget.Label
	action      *widget.Button
	asking      string
	// location is the typed path entry (Ctrl+L) the crumbs give way to.
	location *locationEntry
	// newFolder is the row naming a folder to create.
	newFolder     *widget.Box
	newFolderName *widget.Entry
	// connect is the band connecting to a server, nil without a
	// network.
	connect *connectPanel
	// sidebar holds the places, places the folder each of its rows
	// opens; favorites is its Favorites list.
	sidebar   widget.Widget
	places    map[*widget.Button]string
	favorites *sidebarList
	// placesRead numbers the latest reading of the places favorites lists.
	placesRead int
	// locations is the sidebar's Locations list, unlock the passphrase
	// prompt of a locked volume under it.
	locations *sidebarList
	unlock    *unlockRow
}

// iconToggle is a toggle button with an icon: on starts it
// active, and onToggled hears every later change.
func (c *Browser) iconToggle(icon, tooltip string, on bool, onToggled func(bool)) *widget.ToggleButton {
	b := widget.NewToggleButton(widgets.Center(widget.NewThemeIcon(icon, navIconPx)), 0, 0)
	b.AddClass("toggle", "file-chooser-nav", css.Ghost, css.Icon, css.Small)
	b.SetTooltip(tooltip)
	b.SetActive(on)
	b.OnToggled = onToggled
	return b
}

func (c *Browser) iconButton(icon, tooltip string, onClick func()) *widget.Button {
	b, _ := c.swappableIconButton(icon, tooltip, onClick)
	return b
}

// swappableIconButton is an icon button, and its icon to give another
// name.
func (c *Browser) swappableIconButton(icon, tooltip string, onClick func()) (*widget.Button, *widget.Icon) {
	shown := widget.NewThemeIcon(icon, navIconPx)
	b := widget.NewButton(widgets.Center(shown), 0, 0)
	b.AddClass("file-chooser-nav", css.Ghost, css.Icon, css.Small)
	b.SetTooltip(tooltip)
	b.OnClick = onClick
	return b, shown
}

func viewIcon(grid bool) string {
	if grid {
		return symbolic.List
	}
	return symbolic.LayoutGrid
}

// sidebar is Favorites (the user's places) and Locations (/ and the
// mounts, which refreshLocations rebuilds).
func (c *Browser) sidebar(u *ui) widget.Widget {
	th := widget.Current()
	box := &dropZone{Box: widget.NewBox(widget.Column, th.Spacing/4, th.Padding), onDrop: c.droppedOnSidebar}
	box.AddClass("file-chooser-sidebar")
	u.sidebar = box
	section := func(title string, rows []sidebarPlace) *sidebarList {
		header := widget.NewBox(widget.Row, 0, 0)
		header.SetPadding(render.Insets{Top: th.Padding / 2, Right: th.Padding, Bottom: th.Padding / 2, Left: th.Padding})
		header.Append(c.Label(title, "file-chooser-sidebar-header", css.CaptionHeading, css.DimLabel), true)
		box.Append(header, false)
		list := c.newSidebarList()
		list.become(rows)
		box.Append(list.Box, false)
		return list
	}
	u.favorites = section(shelllocale.T("file-chooser-section-favorites"), c.favorites(nil))
	u.locations = section(shelllocale.T("file-chooser-section-locations"), nil)
	u.unlock = c.newUnlockRow()
	box.Append(u.unlock.box, false)
	read := u.beginPlacesRead()
	c.offLoop.Go(func() {
		places, locations := c.d.Places(), c.readLocations()
		c.d.Invoke(func() {
			if c.ui != u {
				return
			}
			c.fillFavorites(read, places)
			c.fillLocations(locations)
		})
	})
	box.Append(widget.NewSpacer(0, 0), true)
	scroll := widget.NewScroll(box)
	// Filled, so the sections pack at the top instead of floating mid-view.
	scroll.FillX, scroll.FillY = true, true
	scroll.VerticalOnly = true
	scroll.AddClass("file-chooser-sidebar-scroll")
	scroll.SetSizeRequest(minSidebarW, 0)
	return scroll
}

// beginPlacesRead numbers a reading of the user's places about to start.
func (u *ui) beginPlacesRead() int {
	u.placesRead++
	return u.placesRead
}

// fillFavorites lists the places a reading found, unless a later one
// started since: what it found is then out of date.
func (c *Browser) fillFavorites(read int, places []Place) {
	if read == c.ui.placesRead {
		c.ui.favorites.become(c.favorites(places))
	}
}

// favorites are the rows of the Favorites list around the user's places.
func (c *Browser) favorites(places []Place) []sidebarPlace {
	var favorites []Place
	if c.d.RecentFile != "" && c.o.Gathered {
		favorites = append(favorites, Place{Label: shelllocale.T("file-chooser-place-recent"), Path: recentLocation, Icon: symbolic.History})
	}
	favorites = append(favorites, places...)
	if c.d.TrashDirs != nil && c.o.Gathered {
		favorites = append(favorites, Place{Label: shelllocale.T("file-chooser-place-trash"), Path: TrashLocation, Icon: symbolic.Delete})
	}
	rows := make([]sidebarPlace, len(favorites))
	for i, p := range favorites {
		rows[i] = c.folderPlace(p)
		if p.Bookmark && c.d.BookmarksFile != "" {
			rows[i].actions = []placeAction{{label: shelllocale.T("file-chooser-remove-bookmark"), do: func() { c.unbookmark(p.Path) }}}
		}
	}
	return rows
}

// placeAction is what a sidebar row offers besides opening its place:
// its context menu entry and, with an icon, the button after the row
// running it.
type placeAction struct {
	icon, label string
	do          func()
}

// sidebarPlace is a row of the sidebar: its place, what opens it, and what
// else it offers.
type sidebarPlace struct {
	Place
	open    func()
	actions []placeAction
}

// folderPlace is a sidebar row that shows the folder at p.
func (c *Browser) folderPlace(p Place) sidebarPlace {
	return sidebarPlace{Place: p, open: func() { c.goTo(p.Path) }}
}

// placeKey tells the rows of a list of the sidebar apart: nth counts those
// alike before it.
type placeKey struct {
	path, label string
	nth         int
}

// shownPlace is a sidebar row as it reads, which its widget follows from;
// what it does is looked up as it does it, nothing once the row is gone.
type shownPlace struct {
	Place
	key     placeKey
	actions []shownAction
}

type shownAction struct{ icon, label string }

// sidebarList is a list of the sidebar.
type sidebarList struct {
	*widget.Box
	rows *widgets.BoxRows[shownPlace, placeKey]
	held map[placeKey]sidebarPlace
}

func (c *Browser) newSidebarList() *sidebarList {
	l := &sidebarList{Box: widget.NewBox(widget.Column, 0, 0)}
	l.AddClass("file-chooser-places")
	l.rows = widgets.NewBoxRows(l.Box, func(r shownPlace) placeKey { return r.key }, func(r shownPlace) widget.Widget { return c.placeRow(l, r) })
	return l
}

// become has the list hold places: a row that reads as it did stays.
func (l *sidebarList) become(places []sidebarPlace) {
	l.held = make(map[placeKey]sidebarPlace, len(places))
	rows := make([]shownPlace, len(places))
	for i, p := range places {
		key := placeKey{path: p.Path, label: p.Label}
		for _, taken := l.held[key]; taken; _, taken = l.held[key] {
			key.nth++
		}
		l.held[key] = p
		rows[i] = shownPlace{Place: p.Place, key: key}
		for _, a := range p.actions {
			rows[i].actions = append(rows[i].actions, shownAction{a.icon, a.label})
		}
	}
	l.rows.Become(rows)
}

// placeRow is a sidebar row: the place's button and a button per action
// with an icon, under a context menu offering to open the place and
// every action.
func (c *Browser) placeRow(l *sidebarList, r shownPlace) widget.Widget {
	open := func() {
		if p, held := l.held[r.key]; held {
			p.open()
		}
	}
	items := []widget.MenuItem{{Label: shelllocale.T("file-chooser-button-open"), OnClick: open}}
	row := widget.NewBox(widget.Row, 0, 0)
	row.Append(c.placeButton(r.Place, open), true)
	for i, a := range r.actions {
		do := func() {
			if offers := l.held[r.key].actions; i < len(offers) {
				offers[i].do()
			}
		}
		items = append(items, widget.MenuItem{Label: a.label, OnClick: do})
		if a.icon != "" {
			row.AppendAligned(c.iconButton(a.icon, a.label, do), false, widget.AlignCenter)
		}
	}
	return widget.NewContextMenu(c.d.Font, row, items...)
}

// placeIcon is a place's icon, through GTK's dash fallbacks as the GTK
// sidebar's GThemedIcon resolves it.
func placeIcon(p Place) *widget.Icon {
	icon := widget.NewThemeIconFallback(p.Icon, navIconPx)
	icon.AddClass("file-chooser-place-icon")
	return icon
}

// placeButton is a sidebar row: the place's icon and label, open on a
// click, marked current while its folder shows (markPlaces).
func (c *Browser) placeButton(p Place, open func()) *widget.Button {
	row := widget.NewBox(widget.Row, widget.Current().Spacing, 0)
	row.AppendAligned(placeIcon(p), false, widget.AlignCenter)
	l := c.Label(p.Label)
	l.SetEllipsize(widget.EllipsizeEnd)
	row.AppendAligned(l, true, widget.AlignCenter)
	b := widget.NewButton(row, 0, 0)
	b.AddClass("file-chooser-place", css.Ghost)
	b.OnClick = open
	if p.Path != "" {
		c.ui.places[b] = p.Path
		b.SetClass("current", c.s != nil && p.Path == c.s.dir)
	}
	return b
}

// markPlaces marks current the sidebar rows that open the folder
// shown, and forgets the rows the sidebar no longer holds.
func (c *Browser) markPlaces() {
	held := make(map[*widget.Button]string, len(c.ui.places))
	eachButton(c.ui.sidebar, func(b *widget.Button) {
		if path, ok := c.ui.places[b]; ok {
			held[b] = path
			b.SetClass("current", path == c.s.dir)
		}
	})
	c.ui.places = held
}

// views is the column header over the list and grid, with the empty
// label and the quick look card over them.
func (c *Browser) views(u *ui) widget.Widget {
	th := widget.Current()
	lead := c.sortButton(u, SortName)
	var cols, grips [3]widget.Widget
	for i := range cols {
		grips[i], cols[i] = c.columnGrip(i), c.sortButton(u, intconv.Clamp[SortColumn](i+1))
	}
	u.columns = cols
	u.colHeader = newColumnRow("file-chooser-colheader", rowShape{pad: viewsInset() + th.Padding, spacing: columnGap(), overhang: headerPad()}, rowCells{lead: lead, cols: cols, gaps: grips}, c.look.columns)

	u.listed, u.list = widget.NewKeyedList(byPath, c.fileRow, ListRowH)
	u.list.AddClass("file-chooser-list")
	u.list.DragContent = c.dragOut
	u.celled, u.grid = c.newGrid()
	u.listView, u.gridView = &typeAhead{List: u.list, typed: c.typeAhead}, &typeAhead{List: &u.grid.List, typed: c.typeAhead}
	for _, l := range []*widget.List{u.list, &u.grid.List} {
		l.SetSelectionMode(c.o.Selection)
		l.SetModifierClicks(true)
		l.OnActivate = c.activate
		l.OnSelectionChanged = func([]int) {
			c.refreshPreview()
			if l == c.activeView() {
				c.selectionChanged()
			}
		}
		l.OnPointer = c.rowPress(l)
	}
	u.grid.OnScroll = c.zoomScroll

	u.empty = c.newEmptyState()
	u.ql = c.newQuicklook()

	stack := widget.NewOverlay()
	stack.Append(u.listView)
	stack.Append(u.gridView)
	stack.AppendAligned(u.empty, widget.AlignCenter, widget.AlignCenter)

	inset := widget.NewBox(widget.Column, 0, 0)
	pad := viewsInset()
	inset.SetPadding(render.Insets{Top: pad, Right: pad, Bottom: pad, Left: pad})
	inset.Append(stack, true)

	col := widget.NewBox(widget.Column, 0, 0)
	col.Append(widget.NewContextMenuFunc(c.d.Font, u.colHeader, c.sortItems), false)
	col.Append(inset, true)
	if c.o.ContextMenu == nil {
		return col
	}
	return widget.NewContextMenuFunc(c.d.Font, col, c.contextMenuItems)
}

// rowPress is what a press on a file view does before the view: with
// the host's menu, a right click selects the row it lands on, alone,
// unless it is selected already, and one below the rows clears the
// selection, the press going on to open the menu; with the host's new
// tabs, a middle click is theirs, a folder row's opening in one.
func (c *Browser) rowPress(l *widget.List) func(int, widget.PointerEvent) bool {
	return func(row int, e widget.PointerEvent) bool {
		switch {
		case e.Button == evdev.BTNRight && c.o.ContextMenu != nil:
			if !slices.Contains(l.Selection(), row) {
				l.Select(row)
			}
		case e.Button == evdev.BTNMiddle && c.o.OnOpenInNewTab != nil:
			if c.active && row >= 0 && row < len(c.s.entries) && c.s.entries[row].IsDir {
				c.o.OnOpenInNewTab(c.s.entries[row])
			}
			return true
		}
		return false
	}
}

// selectionChanged tells the host the selection (OnSelection).
func (c *Browser) selectionChanged() {
	if c.o.OnSelection != nil {
		c.o.OnSelection(c.Selected())
	}
}

// contextMenuItems is the host's menu for the selection, none while
// the browser is inactive.
func (c *Browser) contextMenuItems() []widget.MenuItem {
	if !c.active {
		return nil
	}
	return c.o.ContextMenu(c.Selected())
}

// columnGap is the gap between the list's columns, header and rows
// alike: twice the theme's spacing, so a size flush right stays clear
// of the date flush left after it.
func columnGap() int { return 2 * widget.Current().Spacing }

// viewsInset is the list's and the grid's inset from the sidebar, the
// separators and the panel's edge: half the theme's padding.
func viewsInset() int { return widget.Current().Padding / 2 }

// headerPad is how far a column's header reaches past its title on either
// side: half the gap between the columns, so the headers meet.
func headerPad() int { return columnGap() / 2 }

// sortButton is col's header: its title, over the column's values, in a
// button headerPad wider on both sides, sorting by the column on a click.
func (c *Browser) sortButton(u *ui, col SortColumn) *widget.Button {
	l := c.Label("", "file-chooser-col-label", css.Caption, css.DimLabel)
	l.SetAlignment(cellAlignment(col))
	cell := widget.NewBox(widget.Row, 0, 0)
	cell.SetPadding(render.Insets{Left: headerPad(), Right: headerPad()})
	cell.AppendAligned(l, true, widget.AlignCenter)
	b := widget.NewButton(cell, 0, 0)
	b.AddClass("file-chooser-col", css.Ghost, css.Small)
	b.OnClick = func() { c.sortBy(col) }
	u.sortButtons[col], u.sortLabels[col] = b, l
	return b
}

// cellAlignment aligns a column's header and cells as Finder does: the
// sizes to the end, so their units line up, and the dates and the text
// to the start, which keeps a date clear of the kind beside it.
func cellAlignment(col SortColumn) render.Alignment {
	if col == SortSize {
		return render.AlignEnd
	}
	return render.AlignStart
}

// newGrid is the virtualized grid of cells over the entries, a gap
// apart and as many columns as the width fits.
func (c *Browser) newGrid() (*widget.KeyedRows[Entry, string], *widget.GridView) {
	gap := widget.Current().Spacing
	w, h := gridCell(c.look.icon)
	cells, g := widget.NewKeyedGrid(byPath, c.gridCell, w, h)
	g.AddClass("file-chooser-grid")
	g.DragContent = c.dragOut
	g.SetColumnSpacing(gap)
	g.SetRowSpacing(gap)
	g.SetMaxColumns(0)
	return cells, g
}

// columnGrip resizes column i (size, modified, kind) by dragging its
// left edge: left grows it, as far as the name column keeps its floor.
func (c *Browser) columnGrip(i int) widget.Widget {
	var base int
	g := newColumnGrip()
	g.AddClass("file-chooser-col-grip")
	g.onStart = func() { base = c.look.columns[i] }
	g.onDrag = func(dx int) {
		c.look.columns[i] = max(min(base-dx, maxColumnW, c.ui.colHeader.room(i)), minColumnW)
		c.ui.colHeader.setWidths(c.look.columns)
	}
	g.onEnd = func() { c.look.save(); c.layColumns() }
	return g
}

// byPath keys the entries of a view.
var byPath = widget.KeyedBy(func(e Entry) string { return e.Path })

// layColumns has the header and the rows there are lay their columns as
// the look has them.
func (c *Browser) layColumns() {
	c.ui.colHeader.setWidths(c.look.columns)
	c.ui.list.EachRow(func(w widget.Widget) {
		if r, ok := w.(*columnRow); ok {
			r.setWidths(c.look.columns)
		}
	})
}

// fileRow is the name (icon and label) with the size, modified and
// kind cells under their column headers, inset by the theme's padding:
// the header's pad adds the views' inset to it, so both start their
// columns at one x.
func (c *Browser) fileRow(e Entry) widget.Widget {
	th := widget.Current()
	var lead widget.Widget
	if r := c.renaming; r != nil && r.path == e.Path {
		lead = r.entry
	} else {
		name := c.Label(c.s.displayName(e))
		// A recursive match is a relative path: keep both ends in view.
		if c.s.searching() {
			name.SetEllipsize(widget.EllipsizeMiddle)
		} else {
			name.SetEllipsize(widget.EllipsizeEnd)
		}
		lead = name
	}
	var size string
	if !e.IsDir {
		size = preview.ByteSize(e.Size)
	}
	var labels [3]*widget.Label
	var cells [3]widget.Widget
	for i, text := range []string{size, FormatModified(e.Modified, c.d.Now()), c.s.cols.kind(e)} {
		labels[i] = c.Label(text, "file-chooser-cell", css.DimLabel)
		labels[i].SetEllipsize(widget.EllipsizeEnd)
		labels[i].SetAlignment(cellAlignment(intconv.Clamp[SortColumn](i + 1)))
		cells[i] = labels[i]
	}
	if e.IsDir {
		c.countItems(e, func(n int) { labels[0].SetText(itemsText(n)) })
	}
	shape := rowShape{pad: th.Padding, spacing: columnGap(), iconPx: rowIconPx, iconGap: th.Spacing}
	var row *columnRow
	icon := c.entryIcon(e, rowIconPx, func(w widget.Widget) { row.setIcon(w) })
	row = newColumnRow("file-chooser-row", shape, rowCells{icon: icon, lead: lead, cols: cells}, c.look.columns)
	c.markCut(row, e)
	return row
}

// gridCell is a large icon over a centred name of at most two lines,
// broken inside a word too long for the cell.
func (c *Browser) gridCell(e Entry) widget.Widget {
	th := widget.Current()
	px := c.look.icon
	cell := &gridItem{Box: widget.NewBox(widget.Column, th.Spacing/2, th.Padding/2), iconPx: px}
	cell.AddClass("file-chooser-grid-cell")
	c.markCut(cell, e)
	cell.Append(widgets.Center(c.entryIcon(e, px, func(w widget.Widget) {
		cell.RemoveAt(0)
		cell.InsertAt(0, widgets.Center(w), false)
	})), false)
	if r := c.renaming; r != nil && r.path == e.Path {
		cell.Append(r.entry, false)
		return cell
	}
	name := c.Label(c.s.displayName(e), "file-chooser-grid-name")
	name.SetAlignment(render.AlignCenter)
	name.SetWrap(true)
	name.SetMaxLines(2)
	name.SetEllipsize(widget.EllipsizeEnd)
	cell.name = name
	cell.Append(name, false)
	return cell
}

// entryIcon is the folder glyph, or a file's thumbnail (the cached
// one any app made, or a raster image decoded) once one is ready, its
// type's themed icon until then, or for good when there is none: one
// widget, which set replaces with the thumbnail when it lands later. A
// file on a network location is thumbnailed from a copy fetched into
// Copies, only when the cache holds no thumbnail of it, its type is one
// lys makes thumbnails of and it is at most remoteThumbMax bytes; else
// it shows its type's icon.
func (c *Browser) entryIcon(e Entry, px int, set func(widget.Widget)) widget.Widget {
	if e.IsDir {
		return widget.NewThemeIcon(symbolic.Folder, px)
	}
	mimeType := c.d.MIME.TypeByName(e.Name())
	if !vfs.IsRemote(e.Path) {
		return c.thumbs.Thumb(thumbset.Key{Path: e.Path, Px: px}, c.d.MIME.FileIcon(mimeType), set, func(ctx context.Context, th *thumbnail.Thumbnailer, px int) (thumbnail.Raster, error) {
			return th.Square(ctx, e.Path, mimeType, px)
		})
	}
	if c.d.Copies == nil || e.Size > remoteThumbMax || !c.thumbnailer.Makes(e.Path, mimeType) {
		return widget.NewThemeIcon(c.d.MIME.FileIcon(mimeType), px)
	}
	r := thumbnail.Remote{URI: vfs.URI(e.Path), Modified: e.Modified, Size: e.Size, Fetch: func(ctx context.Context) (string, error) {
		return c.fetchCopy(ctx, e)
	}}
	return c.thumbs.Thumb(thumbset.Key{Path: e.Path, Px: px}, c.d.MIME.FileIcon(mimeType), set, func(ctx context.Context, th *thumbnail.Thumbnailer, px int) (thumbnail.Raster, error) {
		return th.SquareRemote(ctx, r, mimeType, px)
	})
}

// remoteThumbMax is the largest file on a network location fetched to
// make its thumbnail.
const remoteThumbMax = 64 << 20

// fetchCopy is the local copy of the file e on a network location, as
// listed, from Copies; safe off the loop.
func (c *Browser) fetchCopy(ctx context.Context, e Entry) (string, error) {
	fsys, p, err := c.mounts.Resolve(e.Path)
	if err != nil {
		return "", err
	}
	return c.d.Copies.Fetch(ctx, localcopy.Remote{FS: fsys, Path: p}, e.Path, vfs.Info{Name: vfs.Base(e.Path), Size: e.Size, Modified: e.Modified})
}

// itemsText is a folder's item count as the Size column reads it.
func itemsText(n int) string {
	return shelllocale.T("preview-folder-items", i18n.Int("count", int64(n)), i18n.Str("shown", shelllocale.Desktop().Integer(int64(n))))
}

// itemCount is folder e's item count, false while it is not counted
// or cannot be.
func (c *Browser) itemCount(e Entry) (int, bool) {
	n, ok := c.items.found[itemKeyOf(e)]
	return n, ok && n >= 0
}

// countItems counts folder e off the loop, at most countWorkers at
// once and once per browse however often its row is rebuilt, and
// hands the count to show (nil for none) once there is one; a folder
// that cannot be read shows none. A folder on a network location is
// counted by listing it there.
func (c *Browser) countItems(e Entry, show func(int)) {
	set, key := c.items, itemKeyOf(e)
	if n, ok := set.found[key]; ok {
		if n >= 0 && show != nil {
			show(n)
		}
		return
	}
	_, pending := set.waiting[key]
	if show != nil {
		set.waiting[key] = append(set.waiting[key], show)
	} else if !pending {
		set.waiting[key] = nil
	}
	if pending || set.ctx.Err() != nil {
		return
	}
	c.counting++
	c.offLoop.Go(func() {
		n := -1
		select {
		case c.countSlots <- struct{}{}:
			var err error
			if n, err = countItemsOn(c.mounts, key.path); err != nil {
				n = -1
			}
			<-c.countSlots
		case <-set.ctx.Done():
		}
		c.d.Invoke(func() {
			c.counting--
			c.landItems(set, key, n)
		})
	})
}

// landItems fills the cells waiting for key's count, unless set's
// browse ended; sorted by Size, the rows sort again once the last
// count in flight landed.
func (c *Browser) landItems(set *itemSet, key itemKey, n int) {
	if set.ctx.Err() != nil {
		return
	}
	set.found[key] = n
	shows := set.waiting[key]
	delete(set.waiting, key)
	if n >= 0 {
		for _, show := range shows {
			show(n)
		}
	}
	if c.s.view.order.column == SortSize && len(set.waiting) == 0 && !c.s.searching() {
		c.s.resort()
		c.follow()
	}
}

// countFolders counts every folder listed, which sorting by Size
// needs, not only those whose rows were built.
func (c *Browser) countFolders() {
	if c.s.view.order.column != SortSize {
		return
	}
	for _, e := range c.s.entries {
		if e.IsDir {
			c.countItems(e, nil)
		}
	}
}

// Release ends the browse's thumbnail lookups and frees the
// thumbnails it found, which nothing draws any more once its host
// took its tree down: the renderer forgets their textures, and their
// pixels go once every List recorded until now has ended.
func (c *Browser) Release() {
	c.closePreviews()
	c.thumbs.Release()
}

const closeTimeout = 5 * time.Second

func (c *Browser) awaitOffLoop() {
	done := make(chan struct{})
	go func() {
		c.offLoop.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(closeTimeout):
		log.Printf("file browser: work off the loop outlived the chooser by %v", closeTimeout)
	}
}

// --- state changes --------------------------------------------------

func (c *Browser) activeView() *widget.List {
	if c.s.view.grid {
		return &c.ui.grid.List
	}
	return c.ui.list
}

// focusView is the active view's focus target, which takes typing.
func (c *Browser) focusView() widget.Widget {
	if c.s.view.grid {
		return c.ui.gridView
	}
	return c.ui.listView
}

// listingShown is what the entries of the view showing are of: another
// folder or layout starts at its top.
type listingShown struct {
	dir  string
	grid bool
	// matches has the names read as paths below dir, and the date is the one
	// modification times are told from: every row reads anew with either.
	matches   bool
	year, day int
	month     time.Month
}

// showEntries has the view showing hold the entries, and reports whether
// it held others: those that stay keep their rows, the scroll and the
// selection.
func (c *Browser) showEntries() bool {
	u := c.ui
	was := u.holds
	u.holds = listingShown{dir: c.s.dir, grid: c.s.view.grid, matches: c.s.searching()}
	u.holds.year, u.holds.month, u.holds.day = c.d.Now().Date()
	shows, hidden := u.listed, u.celled
	if u.holds.grid {
		shows, hidden = hidden, shows
	}
	if was.dir != u.holds.dir || was.grid != u.holds.grid {
		if len(hidden.All()) > 0 {
			hidden.Reset(nil)
		}
		shows.Reset(slices.Clone(c.s.entries))
		return true
	}
	differ, reread := !slices.Equal(c.s.entries, shows.All()), was != u.holds && len(c.s.entries) > 0
	if differ {
		shows.Become(slices.Clone(c.s.entries))
	}
	if reread {
		c.activeView().Refresh()
	}
	return differ || reread
}

// rowsChanged has the rows of the entries stale reports made again.
func (c *Browser) rowsChanged(stale func(Entry) bool) {
	shows := c.ui.listed
	if c.s.view.grid {
		shows = c.ui.celled
	}
	c.activeView().RowsChanged(func(i int) bool {
		e, ok := shows.At(i)
		return ok && stale(e)
	})
}

// relist shows the entries after what lists them changed: the
// breadcrumbs, the view from its selection or its top when it holds others,
// the empty label, the preview; an inline rename ends. It reports whether
// the view held others.
func (c *Browser) relist() bool {
	u := c.ui
	if c.renaming != nil {
		c.stopRenaming()
		defer c.Focus(c.focusView())
	}
	c.fillCrumbs()
	u.back.SetEnabled(len(c.s.back) > 0)
	u.forward.SetEnabled(len(c.s.forward) > 0)
	u.up.SetEnabled(c.s.canUp())
	grid := c.s.view.grid
	u.colHeader.SetVisible(!grid)
	u.list.SetVisible(!grid)
	u.grid.SetVisible(grid)
	changed := c.showEntries()
	if changed {
		view := c.activeView()
		if at := view.Selected(); at >= 0 {
			view.RevealRow(at)
		} else {
			view.SetAxisOffset(widget.Column, 0)
		}
		c.closeQuicklook()
	}
	c.entriesShown(changed)
	return changed
}

// follow shows a listing that changed where it stands: the scroll stays,
// and so do the entries selected, those still listed. An inline rename of
// a path no longer listed ends. It reports whether the view held others.
func (c *Browser) follow() bool {
	if r := c.renaming; r != nil && !slices.ContainsFunc(c.s.entries, func(e Entry) bool { return e.Path == r.path }) {
		c.renaming = nil
		defer c.Focus(c.focusView())
	}
	changed := c.showEntries()
	c.entriesShown(changed)
	return changed
}

// entriesShown says why there are no entries when there are none and,
// changed, shows and tells the selection of those there are.
func (c *Browser) entriesShown(changed bool) {
	empty := c.ui.empty
	switch {
	case c.s.loading || c.s.walking:
		empty.show("", shelllocale.T("file-chooser-loading"))
	case c.s.listErr != nil && !c.s.searching():
		empty.show(symbolic.Lock, shelllocale.T("file-chooser-unreadable"))
	case c.s.search != "":
		empty.show(symbolic.FolderSearch, shelllocale.T("file-chooser-no-results"))
	default:
		empty.show(symbolic.Folder, shelllocale.T("file-chooser-empty-folder"))
	}
	empty.SetVisible(len(c.s.entries) == 0)
	if changed {
		c.refreshPreview()
		c.selectionChanged()
	}
	c.countFolders()
}

// fillCrumbs lays the folder shown's breadcrumbs into the trail, unless
// they are there, each opening its folder on a click or from its context
// menu.
func (c *Browser) fillCrumbs() {
	if c.ui.crumbsOf == c.s.dir {
		return
	}
	c.ui.crumbsOf = c.s.dir
	var crumbs, seps []widget.Widget
	for i, cr := range Crumbs(c.s.dir, c.d.Home) {
		if i > 0 {
			seps = append(seps, c.Label("›", "file-chooser-crumb-sep", css.DimLabel))
		}
		b, l := c.TextButton(text.Ellipsize(cr.Label, crumbMaxChars), "file-chooser-crumb", css.Ghost, nil)
		b.AddClass(css.Small)
		l.SetEllipsize(widget.EllipsizeEnd)
		if cr.Current {
			b.AddClass("current")
		} else {
			l.AddClass(css.DimLabel)
		}
		path := cr.Path
		b.OnClick = func() { c.goTo(path) }
		open := widget.MenuItem{Label: shelllocale.T("file-chooser-button-open"), OnClick: b.OnClick, Disabled: cr.Current}
		crumbs = append(crumbs, widget.NewContextMenu(c.d.Font, b, open))
	}
	c.ui.crumbs.set(crumbs, seps)
}

func (c *Browser) goTo(dir string) {
	c.s.goTo(dir)
	c.afterNavigate()
}

func (c *Browser) goUp() {
	if c.s.up() {
		c.afterNavigate()
	}
}

func (c *Browser) goBack() {
	if c.s.goBack() {
		c.afterNavigate()
	}
}

func (c *Browser) goForward() {
	if c.s.goForward() {
		c.afterNavigate()
	}
}

// dragOverMain rings the folder row a file drag is over for a host
// that takes drops, and keeps it as where the drag drops; anywhere
// else the drag drops into the folder shown.
func (c *Browser) dragOverMain(p widget.Point) {
	c.dropInto = ""
	view := c.activeView()
	row := -1
	if c.o.OnDrop != nil && !c.s.loading && !VirtualLocation(c.s.dir) {
		if i := view.IndexAt(p); i >= 0 && i < len(c.s.entries) && c.s.entries[i].IsDir {
			row, c.dropInto = i, c.s.entries[i].Path
		}
	}
	view.SetDropRow(row)
}

// dragLeftMain takes the ring down once the drag left or dropped;
// where it drops stays until the next drag enters.
func (c *Browser) dragLeftMain() {
	c.ui.list.SetDropRow(-1)
	c.ui.grid.SetDropRow(-1)
}

// droppedOnMain hands files dropped on the browse to its host
// (OnDrop) with the folder they drop into, or opens the first.
func (c *Browser) droppedOnMain(paths []string, how widget.Dropped) {
	if c.o.OnDrop == nil {
		c.dropped(paths[0])
		return
	}
	into := c.dropInto
	if into == "" {
		into = c.s.dir
	}
	c.o.OnDrop(paths, into, how)
}

// dropped opens a dropped folder, or the folder of a dropped file with
// the file selected.
func (c *Browser) dropped(path string) {
	OffLoop(c, statPath(c.mounts, path), func(st pathStat) {
		c.selectNext = []string{path}
		c.s.dropped(path, st.err == nil && st.info.IsDir)
		c.afterNavigate()
		if !c.s.loading {
			c.applySelectNext()
		}
	})
}

// rowsAt are the rows of entries whose paths are among paths, in order.
func rowsAt(entries []Entry, paths iter.Seq[string]) []int {
	wanted := map[string]struct{}{}
	for p := range paths {
		wanted[p] = struct{}{}
	}
	var rows []int
	for i, e := range entries {
		if _, ok := wanted[e.Path]; ok {
			rows = append(rows, i)
		}
	}
	return rows
}

// applySelectNext selects the entry waiting to be, once listed.
func (c *Browser) applySelectNext() {
	if c.selectNext == nil {
		return
	}
	c.selectPaths(c.selectNext)
	c.selectNext = nil
	c.refreshPreview()
}

// selectPaths selects the entries at paths, those listed: the first of them
// alone where the view takes one.
func (c *Browser) selectPaths(paths []string) {
	rows := rowsAt(c.s.entries, slices.Values(paths))
	view := c.activeView()
	switch {
	case len(rows) == 0:
		view.Select(-1)
	case len(rows) > 1 && view.SelectionMode() == widget.SelectionMultiple:
		view.SelectRows(rows...)
	default:
		view.Select(rows[0])
	}
}

// typeAhead is the type-ahead of the file views: / or ~ typed with a
// view focused starts a path in the location entry, any other
// character a search for it.
func (c *Browser) typeAhead(r rune) {
	if !c.active {
		return
	}
	if r == '/' || r == '~' {
		c.showLocation(string(r))
		return
	}
	c.Focus(c.ui.search)
	c.ui.search.SetText(c.ui.search.Text() + string(r))
}

// showLocation swaps the crumbs for the location entry, seeded with
// text (GTK opens it on Ctrl+L, and on typing / or ~).
func (c *Browser) showLocation(text string) {
	u := c.ui
	c.pc = pathCompletion{}
	u.crumbs.SetVisible(false)
	u.location.SetVisible(true)
	u.location.SetText(text)
	c.Focus(u.location)
}

// HideLocation gives the location entry back to the crumbs and the
// focus back to the file view.
func (c *Browser) HideLocation() {
	c.ui.location.SetVisible(false)
	c.ui.crumbs.SetVisible(true)
	c.Focus(c.focusView())
}

// showNewFolder opens the row naming a folder to create.
func (c *Browser) showNewFolder() {
	u := c.ui
	u.newFolderName.SetText("")
	u.newFolder.SetVisible(true)
	c.Focus(u.newFolderName)
}

// createFolder creates the named folder in the one shown and opens
// it; a name that is taken or cannot be made warns.
func (c *Browser) createFolder() {
	name := strings.TrimSpace(c.ui.newFolderName.Text())
	if name == "" || VirtualLocation(c.s.dir) {
		return
	}
	if name == "." || name == ".." || strings.Contains(name, "/") {
		c.Warn(shelllocale.T("file-chooser-folder-name-invalid", i18n.Str("name", name)))
		return
	}
	path := vfs.Join(c.s.dir, name)
	mounts := c.mounts
	OffLoop(c, func() error {
		fsys, p, err := mounts.Resolve(path)
		if err != nil {
			return err
		}
		ctx, cancel := context.WithTimeout(context.Background(), vfs.CallTimeout)
		defer cancel()
		return fsys.Mkdir(ctx, p)
	}, func(err error) {
		if err != nil {
			c.failed(shelllocale.T("file-chooser-create-failed", i18n.Str("name", name)), err)
			return
		}
		c.ui.newFolder.SetVisible(false)
		c.ClearNotice()
		c.goTo(path)
	})
}

// afterNavigate empties the search box (the session already dropped
// the query), repaints the new folder and tells the host of it.
func (c *Browser) afterNavigate() {
	c.cancelWalk()
	c.ui.search.SetText("")
	c.relist()
	c.shownDir()
}

func (c *Browser) cancelWalk() {
	if c.stopWalk != nil {
		c.stopWalk()
		c.stopWalk = nil
	}
}

// setSearch filters the cached listing in memory, or, searching
// subfolders, starts a walk that streams its matches in, the rows shown
// that match staying meanwhile; a newer query cancels it.
func (c *Browser) setSearch(query string) {
	c.cancelWalk()
	c.s.setSearch(query)
	c.relist()
	if !c.s.searching() {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	c.stopWalk = cancel
	s, root, hidden, mounts := c.s, c.s.dir, c.s.hidden, c.mounts
	follow := func(took func() bool) {
		c.d.Invoke(func() {
			if ctx.Err() == nil && c.s == s && took() {
				c.follow()
			}
		})
	}
	c.offLoop.Go(func() {
		walkSearch(ctx, mounts, folderSearch{root: root, query: query, kinds: s.kinds, showHidden: hidden}, func(found []Entry) {
			ranked := rankMatches(found, root, query)
			follow(func() bool { return s.addFound(query, ranked) })
		})
		follow(func() bool { return s.endSearch(query) })
	})
}

// restartSearch re-runs the query: a walk depends on hidden files
// showing and the subfolder toggle.
func (c *Browser) restartSearch() { c.setSearch(c.s.search) }

// flipHidden shows hidden files, or stops: Ctrl+H, or the view menu's
// item.
func (c *Browser) flipHidden() {
	c.look.hidden = !c.look.hidden
	c.look.save()
	c.applyHidden()
}

// applyHidden lists the folder with hidden files as the look has them.
func (c *Browser) applyHidden() {
	c.s.hidden = c.look.hidden
	if c.s.searching() {
		c.restartSearch()
		return
	}
	c.s.refresh()
	c.relist()
}

func (c *Browser) toggleRecursive(on bool) {
	c.recursive = on
	c.s.recursive = on
	c.restartSearch()
}

func (c *Browser) toggleView() {
	c.s.view.grid = !c.s.view.grid
	c.saveView()
	c.ui.viewIcon.SetThemeName(viewIcon(c.s.view.grid))
	c.relist()
	c.Focus(c.focusView())
}

func (c *Browser) togglePreview(on bool) {
	if c.look.preview != on {
		c.look.preview = on
		c.look.save()
	}
	c.ui.preview.SetVisible(on)
	if !on {
		c.ui.pv.Close()
	}
	c.refreshPreview()
}

// sortBy sorts by col, ascending, or the other way when col sorts
// already: a click on its column's header.
func (c *Browser) sortBy(col SortColumn) {
	c.s.sortBy(col)
	c.sorted()
}

// setSort sorts in order.
func (c *Browser) setSort(order sortOrder) {
	c.s.setSort(order)
	c.sorted()
}

// sorted keeps the sort for the next browse and shows it.
func (c *Browser) sorted() {
	c.saveView()
	c.updateSortLabels()
	c.relist()
}

// saveView keeps the sort and layout in the look, for the next browse.
func (c *Browser) saveView() {
	c.look.view = c.s.view
	c.look.save()
}

// columnTitles are the messages titling the columns, in SortColumn
// order.
var columnTitles = [...]string{"file-chooser-column-name", "file-chooser-column-size", "file-chooser-column-modified", "file-chooser-column-kind"}

// updateSortLabels marks the sort column with its direction.
func (c *Browser) updateSortLabels() {
	for col, l := range c.ui.sortLabels {
		text := shelllocale.T(columnTitles[col])
		if SortColumn(col) == c.s.view.order.column {
			text += " " + c.s.view.order.direction.arrow()
		}
		l.SetText(text)
	}
}

// selected is the first selected entry of the active view.
func (c *Browser) selected() (Entry, bool) {
	sel := c.activeView().Selection()
	if len(sel) == 0 || sel[0] >= len(c.s.entries) {
		return Entry{}, false
	}
	return c.s.entries[sel[0]], true
}

// --- system defaults ------------------------------------------------

// GnomeCopiedFiles is the clipboard and drag format GNOME's file
// managers read: the operation on the first line, then one URI a line.
const GnomeCopiedFiles = "x-special/gnome-copied-files"

// dragOut is what dragging rows of the listing shown offers another
// app: their files as a uri list (and the GNOME file managers' form),
// with the actions the host lets them go with (DragActions). A
// listing still loading shows stale rows and offers nothing.
func (c *Browser) dragOut(rows []int) *widget.DragContent {
	if c.s == nil || c.s.loading {
		return nil
	}
	var paths []string
	for _, i := range rows {
		if i >= 0 && i < len(c.s.entries) {
			paths = append(paths, c.s.entries[i].Path)
		}
	}
	if len(paths) == 0 {
		return nil
	}
	actions := c.o.DragActions
	if actions == transfer.ActionNone {
		actions = transfer.ActionCopy
	}
	return &widget.DragContent{Content: FilesContent(paths, transfer.ActionCopy), Actions: actions}
}

// FilesContent offers locations as a uri list and GNOME's copied-files
// form, which says whether action moves them where they are pasted, cut,
// or copies them: a local path as its file:// URI, a network location as
// its own. An action that is neither one move nor one copy panics.
func FilesContent(paths []string, action transfer.Action) transfer.Content {
	op, ok := copiedFilesOps[action]
	if !ok {
		panic(fmt.Sprintf("filebrowser: files offered with the action %d, neither a copy nor a move", action))
	}
	uris := make([]string, len(paths))
	for i, p := range paths {
		uris[i] = vfs.URI(p)
	}
	copied := append([]string{op}, uris...)
	return transfer.Merge(transfer.URIs(uris...), transfer.Bytes(GnomeCopiedFiles, []byte(strings.Join(copied, "\n"))))
}

var copiedFilesOps = map[transfer.Action]string{transfer.ActionCopy: "copy", transfer.ActionMove: "cut"}

// droppedPaths are the locations in a text/uri-list payload.
func droppedPaths(data []byte) []string { return URILocations(transfer.ParseURIList(data)) }

// URILocations are the locations a uri list names: local paths for
// file:// URIs, network locations for the schemes vfs knows; any other
// URI is left out.
func URILocations(uris []string) []string {
	var locs []string
	for _, uri := range uris {
		if loc, ok := vfs.FromURI(uri); ok {
			locs = append(locs, loc)
		}
	}
	return locs
}

// typeAhead is a file view that hands characters typed into it to
// typed: the view keeps every other key.
type typeAhead struct {
	*widget.List
	typed func(rune)
}

// InsertRune implements widget.RuneHandler: / or ~ starts a typed
// path, any other character a search.
func (t *typeAhead) InsertRune(r rune) { t.typed(r) }

// HitTest answers the view itself as the wrapper, so a click focuses
// what takes the typing.
func (t *typeAhead) HitTest(p widget.Point) widget.Widget {
	w := t.List.HitTest(p)
	if w == widget.Widget(t.List) {
		return t
	}
	return w
}
