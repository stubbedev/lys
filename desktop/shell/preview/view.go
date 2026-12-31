package preview

import (
	"context"
	"errors"
	"fmt"
	"image"
	"log"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/stubbedev/lys/desktop/dochelper"
	"github.com/stubbedev/lys/desktop/htmlview/htmlwidget"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/mime"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/lib/exif"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/ui/anim"
	"github.com/stubbedev/lys/ui/app"
	uidoc "github.com/stubbedev/lys/ui/document"
	"github.com/stubbedev/lys/ui/media"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// folderIcon is a folder's glyph, and openIcon the bare frame's Open
// button's, openIconPx its size.
const (
	folderIcon = symbolic.Folder
	openIconPx = 16
)

// holding is how long what a view shows stays while the next file
// loads, before the next file's icon shows in its place, and crossfade
// how long what shows takes to dissolve into what loaded.
const (
	holding   = 250 * time.Millisecond
	crossfade = 150 * time.Millisecond
)

// Config is how a View shows files and what its host does for it.
type Config struct {
	// Font paints the name, the detail line, the text and the controls.
	Font render.Font
	// Class styles the view's card.
	Class string
	// Image is the box pictures, videos, thumbnails and a document's
	// pages fit into, and Text the box text fills, in pixels, of a Boxed
	// view; thumbnails are made at twice Image, for HiDPI. A view of
	// another Sizing takes its boxes elsewhere and leaves them zero.
	Image, Text image.Point
	// IconPx is the size of a file's icon.
	IconPx int
	// NameChars is the most characters the name's line is wide.
	NameChars int
	// Placeholder is the name line while nothing is shown.
	Placeholder string
	// Autoplay plays a video as soon as it shows.
	Autoplay bool
	// MIME names the icon a file shows while it loads.
	MIME *mime.Database
	// Invoke runs fn on the UI loop; Spawn runs fn off it.
	Invoke, Spawn func(fn func())
	// Load finds out what to show of a file, off the loop: Load over the
	// host's Sources.
	Load func(context.Context, Request) Content
	// OnClose closes the preview, for Space and Escape; nil leaves them
	// to the host.
	OnClose func()
	// Open opens a file in its default app, from the Open button; nil
	// shows no button.
	Open func(path string)
	// Controls show in a Titled view's title strip, before the Open
	// button; a view of another Frame takes none.
	Controls []widget.Widget
	// OpenURI opens a link out of a document's pages in its default
	// handler; nil leaves such links inert, so only the links within a
	// document lead anywhere.
	OpenURI func(uri string)
	// ReadText reads the text in the picture file at path, each
	// character where it lies, off the loop: the host's confined helper
	// (dochelper.OCRClient's Read). The text of a picture shown is read
	// once the pointer presses on it, Select All asks for it or the find
	// bar opens over it, never as it opens; then it selects, copies and
	// finds as a document's pages do. nil offers no picture's text.
	ReadText func(ctx context.Context, path string) (dochelper.ImageText, error)
	// Pages shows a document whole, its pages scrolled one under
	// another in the Image box, through the host's Sources.Documents; a
	// document otherwise shows its thumbnail.
	Pages bool
	// Scale is the desktop scale a message file is laid out at, so its
	// text reads at the desktop's size; nil lays none out, so a message
	// file shows its thumbnail.
	Scale func() float64
	// Frame is what the view shows around what it shows.
	Frame Frame
	// Sizing is where the view's boxes come from.
	Sizing Sizing
	// OnRender runs on the loop with what the view shows a file as,
	// once its load lands and again when its video fails as it plays;
	// nil tells nobody.
	OnRender func(Renderer)
}

// Frame is what a view shows around a file: Stacked shows its name, a
// detail line and the Open button under it; Titled shows it alone, as
// macOS's Quick Look does, under a slim title strip of the name and the
// Open button, an icon; Unframed shows it alone, with neither, for a
// host that says what it is itself.
type Frame uint8

// The frames.
const (
	Stacked Frame = iota
	Titled
	Unframed
)

// Sizing is where a view's boxes come from: Boxed fits what it shows
// into Config's Image and Text, centred; Fitted shows it over all the
// view's space, in boxes the host sets with Fit, for a host that sizes
// its window from what shows (Quick Look); Filled shows it over all the
// view's space, its boxes the space it is given each time it is laid
// out, as a window-sized viewer or a pane does.
type Sizing uint8

// The sizings.
const (
	Boxed Sizing = iota
	Fitted
	Filled
)

func (s Sizing) fromTop() bool { return s == Filled }

// fills reports a sizing that shows pictures, videos and text over all
// the view's space.
func (s Sizing) fills() bool { return s != Boxed }

// boxes are the boxes a view fits what it shows into: image for
// pictures, videos, thumbnails and pages, text for text.
type boxes struct{ image, text image.Point }

// empty reports boxes nothing could show in.
func (b boxes) empty() bool { return b.image.X <= 0 || b.image.Y <= 0 }

// check refuses a configuration that leaves a view no way to get its
// boxes, or gives a view boxes it takes from elsewhere.
func (cfg Config) check() error {
	given := cfg.Image != (image.Point{}) || cfg.Text != (image.Point{})
	switch {
	case cfg.Sizing == Boxed && (boxes{cfg.Image, cfg.Text}).empty():
		return fmt.Errorf("preview: a boxed view %q with an image box of %v shows nothing", cfg.Class, cfg.Image)
	case cfg.Sizing != Boxed && given:
		return fmt.Errorf("preview: view %q takes its boxes from %s, not the image box %v and text box %v it was given", cfg.Class, cfg.Sizing.source(), cfg.Image, cfg.Text)
	case cfg.Frame != Titled && len(cfg.Controls) > 0:
		return fmt.Errorf("preview: view %q has no title strip to show its %d controls in", cfg.Class, len(cfg.Controls))
	}
	return nil
}

// source says where a view of sizing s takes its boxes from.
func (s Sizing) source() string {
	switch s {
	case Fitted:
		return "Fit"
	case Filled:
		return "the space it is given"
	}
	return "its configuration"
}

// View shows one file at a time, as its renderer says: its picture, its
// video, its text, its folder's count or its thumbnail over its name
// and a detail line (under a title strip, bare), else its icon, or a
// message saying why it cannot be shown. It loads off the loop, at most
// one load per loop pass however often the file shown changes. What
// shows stays while the next file loads, for up to holding, then gives
// way to the next file's icon, and dissolves into what loaded over
// crossfade; everything the last file held (its pixels, its video's
// decoding) goes once the next lands or its icon shows, or the view
// closes. Its widgets are built once.
type View struct {
	cfg     Config
	root    *widget.Box
	title   *widget.Box
	visual  *widget.Box
	fade    *widget.Crossfade
	name    *widget.Label
	info    *widget.Label
	message *widget.Label
	open    *widget.Button
	code    *widgets.CodeView
	// markdown shows Markdown, a document the view lays out a row of at
	// a time, and table a table's or an archive's rows, a list that lays
	// out the rows near the view; pages shows a document's pages and a
	// font's specimen, as the helper draws them.
	markdown *uidoc.View
	table    *widget.ColumnView[[]string]
	picture  *widget.ImageView
	live     *liveText
	video    *widget.Video
	pages    *pages
	// mail shows a message; nil for a view at no scale, which shows a
	// message file's thumbnail.
	mail *messageView
	// pageIndicator says which page of a picture of several pages shows,
	// under it.
	pageIndicator *widget.Label

	// boxes are what shows fits into, and allotted the space a filled
	// view's content was last given.
	boxes    boxes
	allotted *allotted

	path     string
	memory   *Memory
	renderer Renderer
	// shown is what the view shows, of the file at shownPath, and held
	// runs out while it stays as the next file loads.
	shown     Content
	shownPath string
	held      anim.Timer
	cancel    context.CancelFunc
	queued    bool
	stream    *media.Stream
	unsub     func()
	// attached are the attachments shown one from another, the last the
	// one showing, each over what it came from.
	attached []attachment

	// page is the page (from zero) of the picture shown that shows or
	// loads, and picturePages how many pages its file holds, 0 for
	// anything but a picture of several.
	page, picturePages int
	// rotation is how the 3D model shown turns.
	rotation modelRotation
}

// attachment is a file a document carries that the view shows: the
// path of what it came from, and the file and the private directory it
// was written to for its showing, gone once it is left.
type attachment struct {
	from, dir, file string
}

// New builds a view showing nothing, refusing a configuration that
// leaves it no boxes to show in (Config.check).
func New(cfg Config) (*View, error) {
	if err := cfg.check(); err != nil {
		return nil, err
	}
	th := widget.Current()
	small := smallPx()
	v := &View{cfg: cfg, markdown: newMarkdown(widget.TextFace{Font: cfg.Font, Px: widgets.TextPx(styling.Body, 1)}, "preview-markdown"), boxes: boxes{cfg.Image, cfg.Text}}
	v.visual = widget.NewBox(widget.Column, th.Spacing, 0)
	v.visual.AddClass("preview-visual")
	v.fade = widget.NewCrossfade(v.visual)
	v.name = widget.NewLabel(widget.TextFace{Font: cfg.Font, Px: widgets.TextPx(styling.Body, 1)}, cfg.Placeholder, 0)
	v.name.AddClass("preview-name")
	v.message = widget.NewLabel(widget.TextFace{Font: cfg.Font, Px: small}, "", 0)
	v.message.AddClass("preview-message", css.Caption)
	v.message.SetAlignment(render.AlignCenter)
	v.message.SetWrap(true)
	v.message.SetMaxWidthChars(cfg.NameChars)
	v.code = widgets.NewCodeView(cfg.Font, small)
	v.picture = widget.NewImageView(nil, exif.TopLeft)
	v.picture.AddClass("preview-picture")
	v.live = newLiveText(cfg.Font, v.picture, cfg.Invoke, cfg.Spawn)
	v.video = widget.NewVideo(widget.TextFace{Font: cfg.Font, Px: small}, nil)
	v.video.SetAutoplay(cfg.Autoplay)
	v.pages = newPages(cfg.Font, cfg.Invoke, cfg.Spawn, cfg.OpenURI)
	v.pages.scroll.FillY = cfg.Sizing.fromTop()
	v.pageIndicator = newPageIndicator(cfg.Font)
	if cfg.Scale != nil {
		v.mail = newMessageView(cfg.Font, cfg.Scale, cfg.OpenURI, cfg.Invoke)
	}
	switch cfg.Frame {
	case Stacked:
		v.stack(small)
	case Titled:
		v.frameTitled()
	case Unframed:
		v.frameUnframed()
	}
	v.root.AddClass(cfg.Class)
	widget.LinkBelow(v.root)
	v.held.Bind(v.root, v.showLoading)
	return v, nil
}

// content is what the view lays what it shows out in: the crossfade,
// filling the space a filling view gives it, which a Filled view takes
// its boxes from, else centred.
func (v *View) content() widget.Widget {
	switch v.cfg.Sizing {
	case Filled:
		v.allotted = newAllotted(v.fade, v.allot)
		return v.allotted
	case Fitted:
		return v.fade
	}
	return widgets.Center(v.fade)
}

// newMarkdown is the view Markdown shows in: its text in text, bold and italics in the family's own faces, and its code
// colored as the code view colors code, its widgets of class. Its links
// are inert.
func newMarkdown(text widget.TextFace, class string) *uidoc.View {
	md := uidoc.New(text, class)
	md.SetVariants(app.FontVariantsOf(text.Font))
	scheme := widgets.NewCodeScheme()
	md.SetCodeScheme(scheme.Widget(), scheme.Read)
	md.SetCodeClass(widgets.CodeLineClass)
	return md
}

// smallPx is the size of the detail line, the message, code and a
// table's cells.
func smallPx() float64 { return widgets.TextPx(styling.Caption, 1) }

// stack lays the view out as a column: what it shows, the name, the
// detail line and the Open button under it.
func (v *View) stack(small float64) {
	th := widget.Current()
	v.root = widget.NewBox(widget.Column, th.Spacing, 2*th.Padding)
	v.name.SetAlignment(render.AlignCenter)
	v.name.SetWrap(true)
	v.name.SetMaxWidthChars(v.cfg.NameChars)
	v.info = widget.NewLabel(widget.TextFace{Font: v.cfg.Font, Px: small}, "", 0)
	v.info.AddClass("preview-info", css.Caption, css.DimLabel)
	v.info.SetAlignment(render.AlignCenter)
	v.info.SetWrap(true)
	v.root.Append(v.content(), v.cfg.Sizing.fills())
	v.root.Append(v.name, false)
	v.root.Append(v.info, false)
	if v.cfg.Open == nil {
		return
	}
	label := widget.NewLabel(widget.TextFace{Font: v.cfg.Font, Px: widgets.TextPx(styling.Body, 1)}, shelllocale.T("preview-open"), 0)
	label.SetAlignment(render.AlignCenter)
	v.open = v.openButton(label)
	v.open.AddClass(css.SuggestedAction)
	v.root.Append(widgets.Center(v.open), false)
}

// frameTitled lays the view out under a title strip of the name, the
// host's controls and the Open icon.
func (v *View) frameTitled() {
	th := widget.Current()
	v.root = widget.NewBox(widget.Column, 0, 0)
	strip := widget.NewBox(widget.Row, th.Spacing, th.Padding)
	strip.AddClass("preview-title")
	v.name.SetEllipsize(widget.EllipsizeMiddle)
	v.name.SetMaxWidthChars(v.cfg.NameChars)
	strip.Append(v.name, true)
	for _, c := range v.cfg.Controls {
		strip.Append(c, false)
	}
	if v.cfg.Open != nil {
		v.open = v.openButton(widget.NewThemeIcon(symbolic.Open, openIconPx))
		v.open.AddClass(css.Flat)
		v.open.SetTooltip(shelllocale.T("preview-open"))
		v.open.SetAccessibleName(shelllocale.T("preview-open"))
		strip.Append(v.open, false)
	}
	v.visual.SetPadding(render.Insets{Right: th.Padding, Bottom: th.Padding, Left: th.Padding})
	v.title = strip
	v.root.Append(strip, false)
	v.root.Append(v.content(), true)
}

// frameUnframed lays the view out as what it shows alone.
func (v *View) frameUnframed() {
	v.root = widget.NewBox(widget.Column, 0, 0)
	v.root.Append(v.content(), true)
}

// openButton is the Open button showing face, hidden until a file
// shows.
func (v *View) openButton(face widget.Widget) *widget.Button {
	b := widget.NewButton(face, 0, 0)
	b.AddClass("preview-open")
	b.OnClick = func() {
		if v.path != "" {
			v.cfg.Open(v.path)
		}
	}
	b.SetVisible(false)
	return b
}

// setDetail shows text as the detail line, which only a stacked view
// has.
func (v *View) setDetail(text string) {
	if v.info != nil {
		v.info.SetText(text)
	}
}

// Root is the view's widget.
func (v *View) Root() *widget.Box { return v.root }

// Name is the name line: what shows, or the placeholder.
func (v *View) Name() string { return v.name.Text() }

// Drags reports a press on over, in a titled view, landing on its title
// strip or the name in it, which drag a window that shows the view; a
// press on the Open button does not.
func (v *View) Drags(over widget.Widget) bool {
	return v.title != nil && (over == widget.Widget(v.title) || over == widget.Widget(v.name))
}

// Framed is the size a titled or unframed view takes showing content
// of size content: the title strip over it, the padding and the border
// around.
func (v *View) Framed(content image.Point) image.Point {
	pad, border := v.visual.Padding(), widget.CascadeBorder(v.root)
	w := content.X + pad.Left + pad.Right + border.Left + border.Right
	strip := 0
	if v.title != nil {
		strip = v.title.Measure(widget.Column, w).Nat
	}
	return image.Pt(w, content.Y+pad.Top+pad.Bottom+border.Top+border.Bottom+strip)
}

// Shape is what the view shows and how large: Loading while it loads.
func (v *View) Shape() Shape {
	return Shape{Renderer: v.renderer, Size: presentationOf(v.renderer).size(v)}
}

// Path is the file shown or loading, "" for none and for a picture
// held in memory.
func (v *View) Path() string { return v.path }

// Renderer is what the view shows: Empty, Loading while the file
// loads, then what it shows the file as.
func (v *View) Renderer() Renderer { return v.renderer }

// Picture is the zoomable view a picture and a thumbnail show in, for
// a host's zoom and pan keys; it shows nothing under another renderer.
func (v *View) Picture() *widget.ImageView { return v.picture }

// Pages is how many pages the document shown has, 0 while no
// document's pages show.
func (v *View) Pages() int { return v.pages.Pages() }

// Opened is the document whose pages show, as the view opened it;
// zero while no document's pages show.
func (v *View) Opened() dochelper.Opening {
	if !v.paged() {
		return dochelper.Opening{}
	}
	return dochelper.Opening{Path: v.shownPath}
}

// PageDrawn reports whether page (from zero) of the document shown
// shows drawn: pages draw as they scroll near and let go far away.
func (v *View) PageDrawn(page int) bool { return v.pages.Drawn(page) }

// Stream is the video playing, for a host's playback keys; nil while
// no video plays.
func (v *View) Stream() *media.Stream { return v.stream }

// Show shows the file at path: its name at once, its contents once a
// load the loop starts on its next pass lands. What shows meanwhile is
// what showed, held, or the icon its name suggests. The file already
// shown or loading stays as it is.
func (v *View) Show(path string) {
	if v.memory == nil && path == v.path && v.renderer != Empty {
		return
	}
	v.leaveAttachments()
	v.load(path, nil, filepath.Base(path))
}

// ShowPicture shows the picture m holds as Show shows a picture file:
// its name, its line hidden for none, at once, the picture once a load
// the loop starts on its next pass lands. It has no file to open. Each
// call loads m afresh.
func (v *View) ShowPicture(m Memory) {
	v.leaveAttachments()
	v.load("", &m, m.Name)
}

// load starts showing the file at path or the picture m holds, by name,
// from its first page unless it is what shows: what shows stays while
// it loads, held, and the icon its name suggests shows when nothing
// does.
func (v *View) load(path string, m *Memory, name string) {
	v.cancelLoad()
	if path != v.path || m != v.memory {
		v.page, v.picturePages = 0, 0
	}
	hold := v.held.Pending() || v.renderer != Empty && v.renderer != Loading
	v.path, v.memory, v.renderer = path, m, Loading
	v.name.SetText(name)
	v.name.SetVisible(name != "")
	switch {
	case !hold:
		v.showLoading()
	case !v.held.Pending():
		v.held.Restart(holding)
		v.fade.Keep()
	}
	if v.open != nil {
		v.open.SetVisible(m == nil && len(v.attached) == 0)
	}
	if v.queued {
		return
	}
	v.queued = true
	v.cfg.Invoke(v.start)
}

// shownName is the name of what the view shows: the file's, or the
// picture's held in memory.
func (v *View) shownName() string {
	if v.memory != nil {
		return v.memory.Name
	}
	return filepath.Base(v.path)
}

// guessedType is the type of what the view shows before its load says:
// the file's by its name, any picture for one held in memory.
func (v *View) guessedType() string {
	if v.memory != nil {
		return mediatype.AnyImage
	}
	return v.cfg.MIME.TypeByName(filepath.Base(v.path))
}

// request is what loading what the view shows asks for.
func (v *View) request() Request {
	r := Request{Path: v.path, Memory: v.memory, Fit: image.Pt(2*v.boxes.image.X, 2*v.boxes.image.Y), Pages: v.cfg.Pages, Page: v.page}
	if v.mail != nil && v.boxes.text.X > 0 {
		theme := widget.Current()
		r.Message = MessageLayout{Look: htmlwidget.LookOf(theme, theme.Bg, v.cfg.Scale()), At: v.mail.doc.Viewport(v.boxes.text.X)}
	}
	return r
}

// showLoading shows the icon of the file loading in place of what
// showed, which goes.
func (v *View) showLoading() {
	v.held.Stop()
	v.release()
	v.setDetail("")
	v.showIcon(v.cfg.MIME.FileIcon(v.guessedType()))
	v.fade.Keep()
}

// Close shows nothing: the load running gives up, what the file held
// goes, its video's decoding with it, and the next file shown fades
// from nothing shown before.
func (v *View) Close() {
	v.leaveAttachments()
	v.held.Stop()
	v.cancelLoad()
	v.release()
	v.fade.Reset()
	v.path, v.memory, v.renderer = "", nil, Empty
	v.page, v.picturePages = 0, 0
	v.name.SetText(v.cfg.Placeholder)
	v.name.SetVisible(true)
	v.setDetail("")
	v.visual.Clear()
	if v.open != nil {
		v.open.SetVisible(false)
	}
}

// Key handles a key pressed without modifiers while the view shows a
// file: Escape ends a search in a document's pages, while one shows,
// and every other key types into its field, while it holds the
// keyboard; Escape goes back from an attachment a document carries to
// the document, while one shows; Space and Escape close the view when
// the host handles that, and Page Up and Page Down page the text,
// Markdown, document or specimen shown, or turn the pages of a picture
// of several; the arrows turn a 3D model shown. It reports whether it
// handled the key.
func (v *View) Key(sym xkb.Keysym) bool {
	if v.renderer == Empty {
		return false
	}
	if f := v.finder(); sym == xkb.KeyEscape && f != nil && f.end() {
		return true
	}
	if v.Typing() {
		return true
	}
	if sym == xkb.KeyEscape && len(v.attached) > 0 {
		v.back()
		return true
	}
	switch sym {
	case xkb.KeySpace, xkb.KeyEscape:
		if v.cfg.OnClose == nil {
			return false
		}
		v.cfg.OnClose()
	case xkb.KeyPageUp:
		return v.Page(-1)
	case xkb.KeyPageDown:
		return v.Page(1)
	case xkb.KeyLeft:
		return v.turnModel(arrowDegrees, 0)
	case xkb.KeyRight:
		return v.turnModel(-arrowDegrees, 0)
	case xkb.KeyUp:
		return v.turnModel(0, arrowDegrees)
	case xkb.KeyDown:
		return v.turnModel(0, -arrowDegrees)
	default:
		return false
	}
	return true
}

// Find shows the find bar over a document's pages, or over a picture
// whose text it asks for, and is its field, for the host to give the
// keyboard; nil while neither shows.
func (v *View) Find() widget.Widget {
	f := v.finder()
	if f == nil {
		return nil
	}
	v.live.request()
	if e := f.open(); e != nil {
		return e
	}
	return nil
}

// FindNext shows the match after the one shown for a positive dir,
// before it for a negative one, round the document, and reports
// whether there was a search to step through.
func (v *View) FindNext(dir int) bool {
	f := v.finder()
	return f != nil && f.next(dir)
}

// finder is the search over what shows: a document's pages, or a
// picture's text; nil for anything else.
func (v *View) finder() *finder {
	switch {
	case v.paged():
		return v.pages.find
	case v.live.offered():
		return v.live.find
	}
	return nil
}

// paged reports pages showing: a document's, or a font's specimen.
func (v *View) paged() bool { return presentationOf(v.renderer).paged }

// Typing reports the find bar showing with its field holding the
// keyboard.
func (v *View) Typing() bool {
	f := v.finder()
	return f != nil && f.typing > 0 && f.bar.Visible()
}

// Page scrolls what shows a page down for a positive delta, up for a
// negative one, and reports whether it moved: false for nothing that
// scrolls, a zero delta, and at the end it heads for. A document's
// pages and a font's specimen scroll a screen at a time, a Markdown
// file pages through its rows, a text file pages the code view it
// shows in, and a picture of several pages, a TIFF's or an MPO's, shows
// its next or previous page.
func (v *View) Page(delta int) bool {
	p := presentationOf(v.renderer)
	switch {
	case p.paged:
		return v.pages.page(delta)
	case v.picturePages > 1:
		return v.turnPage(delta)
	case p.page == nil:
		return false
	}
	return p.page(v, delta)
}

// turnPage loads the page delta pages on from the one of the picture
// shown, and reports whether there was one: not for a zero delta, nor
// before its first page or past its last. What shows stays while it
// loads, as when the next file loads.
func (v *View) turnPage(delta int) bool {
	to := min(max(v.page+delta, 0), v.picturePages-1)
	if to == v.page {
		return false
	}
	v.page = to
	v.load(v.path, v.memory, v.name.Text())
	return true
}

// start loads the file the view last asked for, off the loop, unless
// it closed, one is loading, or it has no boxes yet to load it for (a
// view gets its boxes from Fit or from the space it is given, and loads
// then).
func (v *View) start() {
	v.queued = false
	if v.renderer != Loading || v.cancel != nil || v.boxes.empty() {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	v.cancel = cancel
	req := v.request()
	load, invoke := v.cfg.Load, v.cfg.Invoke
	v.cfg.Spawn(func() {
		c := load(ctx, req)
		invoke(func() { v.land(ctx, req, c) })
	})
}

// land shows a load that ended once the frame it dissolves from is
// kept, unless the view moved on, when what it loaded goes.
func (v *View) land(ctx context.Context, req Request, c Content) {
	if !v.awaits(ctx, req) {
		v.discard(c, req.Path)
		return
	}
	v.fade.WhenKept(func() {
		if !v.awaits(ctx, req) {
			v.discard(c, req.Path)
			return
		}
		v.cancel()
		v.cancel = nil
		v.apply(c)
	})
}

// awaits reports the view still waiting for the load ctx runs of req.
func (v *View) awaits(ctx context.Context, req Request) bool {
	return ctx.Err() == nil && v.request() == req && v.renderer == Loading
}

// apply shows c, the loaded content of the file shown, in place of
// what showed, held or its icon, which dissolves into it.
func (v *View) apply(c Content) {
	v.held.Stop()
	v.release()
	v.fade.Fade(crossfade)
	name := v.shownName()
	v.renderer, v.shown, v.shownPath = c.renderer, c, v.path
	v.picturePages = c.pages
	if c.pagesErr != nil {
		log.Print(c.pagesErr)
	}
	if !presentationOf(c.renderer).land(v, c, name) {
		return
	}
	if c.docErr != nil {
		log.Print(c.docErr)
		v.message.SetText(failureMessagesOf(RendererFor(v.cfg.MIME, c.info.Type)).say(c.docErr))
		v.visual.Append(v.message, false)
	}
	v.setDetail(detail(name, c))
	v.rendered()
}

// showDocument shows d in the document view v, filling the Text box from
// its top.
func (v *View) showDocument(v2 *uidoc.View, d *uidoc.Document) {
	v2.SetDocument(d)
	v2.SetNaturalWidth(v.boxes.text.X)
	v.fit(v2.Widget(), v.boxes.text)
}

// rendered tells the host what the view now shows the file as.
func (v *View) rendered() {
	if v.cfg.OnRender != nil {
		v.cfg.OnRender(v.renderer)
	}
}

// playVideo shows c's video, which the stream now owns, logging why it
// plays without sound where its sound does not decode. A video that
// fails as it plays is Unsupported, a file of sound alone Unplayable.
func (v *View) playVideo(c Content, name string) {
	info := c.video.Info()
	failure := Unsupported
	if info.SoundAlone {
		failure = Unplayable
	}
	if info.SoundError != nil {
		log.Printf("preview: %s plays without sound: %v", v.path, info.SoundError)
	}
	v.stream = media.NewStream(v.video, c.video, name)
	v.shown.video = nil
	v.video.SetStream(v.stream)
	v.fitVideo()
	v.setDetail(detail(name, c))
	stream := v.stream
	v.unsub = stream.Subscribe(func() {
		if err := stream.Err(); err != nil && v.stream == stream && v.renderer == Video {
			v.stopVideo()
			v.renderer = Failed
			v.fail(failure, err)
			v.rendered()
		}
	})
}

// fail says why the file cannot be shown, under its icon.
func (v *View) fail(f Failure, err error) {
	log.Printf("preview: %s: %v", v.path, err)
	v.renderer = Failed
	v.message.SetText(message(f))
	v.showContent(widget.NewThemeIcon(v.iconOf(v.shown.info), v.cfg.IconPx), v.message)
}

// cutNote is what a view says after the last line or block of a text or
// Markdown file it shows only the head of (more), "" for one it shows
// whole.
func cutNote(more bool) string {
	if !more {
		return ""
	}
	return shelllocale.T("preview-text-more", i18n.Str("size", ByteSize(TextBytes)))
}

// message is what a view says of a file that fails so.
func message(f Failure) string {
	switch f {
	case Unreadable:
		return shelllocale.T("preview-failed-unreadable")
	case Undecodable:
		return shelllocale.T("preview-failed-undecodable")
	case TooLarge:
		return shelllocale.T("preview-failed-too-large")
	case Unsupported:
		return shelllocale.T("preview-failed-unsupported")
	case Unplayable:
		return shelllocale.T("preview-failed-unplayable")
	case ModelTooLarge:
		return shelllocale.T("preview-failed-model-too-large")
	}
	panic(fmt.Sprintf("preview: failure %d has no message", f))
}

// failureMessages are what a view says of a file whose pages do not
// show: the message for each error the helper fails with, and the one
// for any other.
type failureMessages struct {
	by []struct {
		err error
		id  string
	}
	failed string
}

// documentMessages are said of a document, fontMessages of a font.
var (
	documentMessages = failureMessages{by: []struct {
		err error
		id  string
	}{
		{dochelper.ErrDamaged, "preview-document-damaged"},
		{dochelper.ErrEncrypted, "preview-document-encrypted"},
		{dochelper.ErrTooLarge, "preview-document-too-large"},
		{dochelper.ErrTimeout, "preview-document-timeout"},
		{dochelper.ErrUnsupported, "preview-document-unsupported"},
	}, failed: "preview-document-failed"}
	fontMessages = failureMessages{by: []struct {
		err error
		id  string
	}{
		{dochelper.ErrDamaged, "preview-font-damaged"},
		{dochelper.ErrTooLarge, "preview-font-too-large"},
		{dochelper.ErrTimeout, "preview-font-timeout"},
		{dochelper.ErrUnsupported, "preview-font-unsupported"},
	}, failed: "preview-font-failed"}
)

// failureMessagesOf is what a view says of what r shows when its pages,
// or a font's specimen, do not show.
func failureMessagesOf(r Renderer) failureMessages {
	if r == Font {
		return fontMessages
	}
	return documentMessages
}

// say is the message for err.
func (said failureMessages) say(err error) string {
	for _, m := range said.by {
		if errors.Is(err, m.err) {
			return shelllocale.T(m.id)
		}
	}
	return shelllocale.T(said.failed)
}

func (v *View) iconOf(info Info) string {
	if info.Dir {
		return folderIcon
	}
	if info.Type == "" {
		return v.cfg.MIME.FileIcon(v.guessedType())
	}
	return v.cfg.MIME.FileIcon(info.Type)
}

func (v *View) showIcon(name string) {
	v.showContent(widget.NewThemeIcon(name, v.cfg.IconPx))
}

func (v *View) showContent(w widget.Widget, notes ...widget.Widget) {
	v.fillAs(widget.AlignCenter)
	v.hold(widgets.Center(w), false, notes)
}

// hold has the view show w over notes, which stay where they are when they
// show already; expand has w take the space there is.
func (v *View) hold(w widget.Widget, expand bool, notes []widget.Widget) {
	if held := v.visual.Children(); len(held) == 1+len(notes) && held[0] == w && slices.Equal(held[1:], notes) {
		return
	}
	v.visual.Clear()
	v.visual.Append(w, expand)
	for _, note := range notes {
		v.visual.Append(note, false)
	}
}

// Fit sets the boxes pictures, videos and thumbnails fit into and text
// fills (Config's Image and Text), fitting what shows into them again;
// a load under way starts over, so a thumbnail is made for the new box.
// A Filled view takes its boxes from its space alone, and panics.
func (v *View) Fit(img, text image.Point) {
	if v.cfg.Sizing == Filled {
		panic(fmt.Sprintf("preview: Fit on view %q, which takes its boxes from %s", v.cfg.Class, Filled.source()))
	}
	v.refit(boxes{img, text})
}

// allot takes a Filled view's boxes from the space its content was
// given, less the padding around what shows.
func (v *View) allot(size image.Point) {
	pad := v.visual.Padding()
	inner := image.Pt(max(0, size.X-pad.Left-pad.Right), max(0, size.Y-pad.Top-pad.Bottom))
	v.refit(boxes{inner, inner})
}

// refit fits what shows into b, unless it fits into b already, and
// starts the load waiting for boxes.
func (v *View) refit(b boxes) {
	if b == v.boxes {
		return
	}
	v.boxes = b
	presentationOf(v.renderer).refit(v)
}

// pagesSize is the size a document's pages show in: as wide as they
// are, as tall as the Image box.
func (v *View) pagesSize() image.Point { return image.Pt(v.pages.outer, v.boxes.image.Y) }

// fitPicture fits the picture shown into the Image box.
func (v *View) fitPicture() {
	size := v.shown.picture.img.Bounds().Size()
	if r := v.shown.picture.refine; r != nil {
		size = r.stored
	}
	w, h := v.shown.picture.orient.Size(size.X, size.Y)
	shows := widget.Widget(v.picture)
	switch {
	case v.shown.model != nil:
		shows = v.rotation.slot
	case v.live.offered():
		shows = v.live.root
	}
	v.fit(shows, render.FitSize(image.Rect(0, 0, w, h), v.boxes.image.X, v.boxes.image.Y), v.pageNotes()...)
}

// pageNotes say under a picture of several pages which of them shows,
// and under a picture shown why the pages past those counted do not.
func (v *View) pageNotes() []widget.Widget {
	var notes []widget.Widget
	if v.picturePages > 1 {
		v.pageIndicator.SetText(pageOf(shelllocale.Desktop().Integer(int64(v.page+1)), v.picturePages))
		notes = append(notes, v.pageIndicator)
	}
	if v.shown.pagesErr != nil && v.renderer == Image {
		v.message.SetText(shelllocale.T("preview-pages-damaged"))
		notes = append(notes, v.message)
	}
	return notes
}

// fitVideo fits the video playing into the Image box, the tags of a
// sound file under it.
func (v *View) fitVideo() {
	w, h := v.stream.DisplaySize()
	var notes []widget.Widget
	if tags := tagLines(v.stream.Tags()); tags != "" {
		v.message.SetText(tags)
		notes = append(notes, v.message)
	}
	v.fit(v.video, render.FitSize(image.Rect(0, 0, w, h), v.boxes.image.X, v.boxes.image.Y), notes...)
}

// fit shows w, a picture, video or text, over notes: size big, or over the
// whole view when it fills.
func (v *View) fit(w widget.Widget, size image.Point, notes ...widget.Widget) {
	if !v.cfg.Sizing.fills() {
		v.showContent(widgets.Pin(w, size.X, size.Y), notes...)
		return
	}
	v.fillAs(widget.AlignFill)
	v.hold(w, true, notes)
}

// fillAs sets how what a filling view shows sits in it: a picture,
// video or text over all of it, an icon and a message in its middle.
func (v *View) fillAs(a widget.Align) {
	if v.cfg.Sizing.fills() {
		v.visual.SetVAlign(a)
	}
}

// refine decodes the picture a stand-in stands for, off the loop, and
// swaps it in while the stand-in still shows; a picture that fails to
// decode leaves the stand-in, and one the view let go of meanwhile goes.
func (v *View) refine(r *refinement) {
	invoke := v.cfg.Invoke
	v.cfg.Spawn(func() {
		full, err := r.decode()
		if err != nil {
			log.Printf("preview: decoding the picture its stand-in shows: %v", err)
			return
		}
		if !r.land(full) {
			return
		}
		invoke(func() {
			if v.shown.picture.refine == r {
				v.picture.Refine(full.Image)
			}
		})
	})
}

// cancelLoad gives up the load running.
func (v *View) cancelLoad() {
	if v.cancel != nil {
		v.cancel()
		v.cancel = nil
	}
}

// release lets go of what was shown.
func (v *View) release() {
	v.stopVideo()
	v.stopRotation()
	if v.shown.picture.img != nil {
		v.picture.SetImage(nil, exif.TopLeft)
	}
	v.pages.clear()
	v.live.clear()
	v.markdown.SetDocument(nil)
	if v.mail != nil {
		v.mail.clear()
	}
	v.table = nil
	v.discard(v.shown, v.shownPath)
	v.shown, v.shownPath = Content{}, ""
}

// stopVideo closes the video showing, which stops its decoding.
func (v *View) stopVideo() {
	if v.stream == nil {
		return
	}
	v.unsub()
	v.unsub = nil
	v.video.SetStream(nil)
	v.stream.Close()
	v.stream = nil
}

// discard lets go of what c, loaded of the file at path, holds: an
// unshown video and a document's helper at once (the helper off the
// loop, as a page it draws may hold it), pixels once no frame recorded
// until now draws them.
func (v *View) discard(c Content, path string) {
	if client := c.document.client; client != nil {
		v.cfg.Spawn(func() {
			if err := client.Close(); err != nil {
				log.Printf("preview: closing %s: %v", path, err)
			}
		})
	}
	if c.video != nil {
		if err := c.video.Close(); err != nil {
			log.Printf("preview: closing an unshown video: %v", err)
		}
	}
	for _, free := range []func(){c.picture.free, c.markdown.free} {
		if free != nil {
			render.Retire(free)
		}
	}
}

// openAttachment shows the file named name that what shows carries, as
// read hands it over off the loop, in place of what shows, which Escape
// goes back to: written to a private directory of its own and shown as
// that file is. One that cannot be handed over or written is logged and
// said through say, over what shows, which stays; nothing is shown when
// the view moved on meanwhile.
func (v *View) openAttachment(name string, read func() ([]byte, error), say func(string)) {
	from := v.path
	v.cfg.Spawn(func() {
		a, err := writeAttachment(name, read)
		v.cfg.Invoke(func() {
			moved := v.path != from || v.renderer == Empty
			if err != nil {
				if !moved {
					attachmentFailed(name, from, err, say)
				}
				return
			}
			if moved {
				v.cfg.Spawn(func() { removeAttachment(a) })
				return
			}
			a.from = from
			v.attached = append(v.attached, a)
			v.load(a.file, nil, name)
		})
	})
}

// attachmentFailed logs why the attachment named name of the file at
// from did not open, and says so through say.
func attachmentFailed(name, from string, err error, say func(string)) {
	log.Printf("preview: opening the attachment %s of %s: %v", name, from, err)
	say(shelllocale.T("preview-attachment-failed", i18n.Str("name", name)))
}

// writeAttachment writes the attachment read hands over as name in a
// private directory of its own.
func writeAttachment(name string, read func() ([]byte, error)) (attachment, error) {
	data, err := read()
	if err != nil {
		return attachment{}, err
	}
	dir, err := os.MkdirTemp("", "lys-attachment-")
	if err != nil {
		return attachment{}, fmt.Errorf("making its directory: %w", err)
	}
	a := attachment{dir: dir, file: filepath.Join(dir, name)}
	if err := os.WriteFile(a.file, data, 0o600); err != nil {
		removeAttachment(a)
		return attachment{}, fmt.Errorf("writing it: %w", err)
	}
	return a, nil
}

// removeAttachment removes the directory an attachment was written to,
// logging what cannot be removed.
func removeAttachment(a attachment) {
	if err := os.RemoveAll(a.dir); err != nil {
		log.Printf("preview: removing the attachment at %s: %v", a.dir, err)
	}
}

// back leaves the attachment showing for what it came from, removing
// its file.
func (v *View) back() {
	a := v.attached[len(v.attached)-1]
	v.attached = v.attached[:len(v.attached)-1]
	v.load(a.from, nil, filepath.Base(a.from))
	v.cfg.Spawn(func() { removeAttachment(a) })
}

// leaveAttachments forgets the attachments shown, removing their files,
// as the view moves on to something else.
func (v *View) leaveAttachments() {
	if len(v.attached) == 0 {
		return
	}
	left := v.attached
	v.attached = nil
	v.cfg.Spawn(func() {
		for _, a := range left {
			removeAttachment(a)
		}
	})
}
