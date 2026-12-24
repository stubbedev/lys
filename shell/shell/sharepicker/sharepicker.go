// Package sharepicker is the screencast source picker the portal pops
// over dev.stubbe.lys.SharePicker1: a dialog with Windows, Outputs, Region
// and, where the compositor offers its cast target, Dynamic pages. A card
// or region confirms at once in single-select
// mode; in multi-select mode cards toggle into a pending set the Share
// button confirms. The keyboard drives all of it: the opened page's
// first card holds the focus, Ctrl+PageUp/PageDown switch pages, the
// arrows move to the nearest card that way, and Enter or Space chooses. The reply is the XDPH selection suffix -
// `[r]/window:<id>`, `/screen:<name>`, `/region:<out>@x,y,w,h`, `/dynamic`, several
// payloads joined by `;` - or empty on cancel.
package sharepicker

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"image"
	"log"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/layers"
	"github.com/stubbedev/lys/desktop/shell/reveal"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/lib/capture"
	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/portaldialogs"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/xcursor"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/shell/service/sharepickeripc"
	"github.com/stubbedev/lys/shell/service/sharepreview"
	"github.com/stubbedev/lys/shell/shell/dialogqueue"
	"github.com/stubbedev/lys/shell/shell/dialogsurface"
	"github.com/stubbedev/lys/shell/shell/keys"
	"github.com/stubbedev/lys/shell/shell/regionoverlay"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// spinnerPx sizes the cards' loading spinner.
const spinnerPx = 24

// choiceClass marks the widgets that choose a source, a page's keyboard
// stops: the window and output cards and the Select region button.
const choiceClass = "share-picker-choice"

// The names of the notebook's pages: those the config can open the picker
// on, and the one it cannot.
const (
	pageWindows = string(config.SharePickerWindows)
	pageOutputs = string(config.SharePickerOutputs)
	pageRegion  = string(config.SharePickerRegion)
	pageDynamic = "dynamic"
)

// Deps are the picker's collaborators.
type Deps struct {
	App *app.Application
	// Gate is the shell's one capture gate; Region the live region
	// overlay the Region page opens; Windows the click-to-pick overlay
	// PickWindow opens, nil for none.
	Gate    *regionoverlay.Gate
	Region  *regionoverlay.Overlay
	Windows *regionoverlay.WindowPick
	// Config is the live config: each request reads [share-picker],
	// the styling scale, and the animations afresh.
	Config func() *config.Config
	// Font shapes the labels; Sheet styles the surface.
	Font  render.Font
	Sheet *widget.Stylesheet
	// Describe names the app asking to share, asked off the loop;
	// nil for a request no portal app makes (the XDPH plugin).
	Describe func(appID string) (name, icon string)
}

var errNoWindowPick = errors.New("share picker: no click-to-pick overlay")

// Picker is the share picker component. Pick is its entry point; the
// rest runs on the lys-ui loop goroutine.
type Picker struct {
	app    *app.Application
	d      Deps
	gate   *regionoverlay.Gate
	region interface {
		Request(ctx context.Context, frames regionoverlay.Frames) (regionoverlay.Selection, bool, error)
	}
	// windowPick is the click-to-pick overlay PickWindow opens; nil
	// fails every PickWindow with errNoWindowPick.
	windowPick interface {
		Request(ctx context.Context, windows []sharepickeripc.Window, screen string) (regionoverlay.Picked, bool, error)
	}
	// picks ends the window pick open for each request handle.
	picksMu sync.Mutex
	picks   map[string]context.CancelFunc

	// cfg, anims, and scale are the request's config snapshot.
	cfg   config.SharePickerConfig
	anims config.AnimationsConfig
	scale float64

	reply     chan string
	queue     dialogqueue.Queue
	requester string
	// cancelSelect ends the region selection this request opened, nil
	// without one.
	cancelSelect context.CancelFunc
	allowToken   bool
	multiple     bool
	pending      []string
	surface      *widget.Card
	nb           *widget.Notebook
	pages        []string
	choices      map[string][]widget.Widget
	rev          *widget.Revealer
	layer        dialogsurface.Window
	// caller is the request showing's.
	caller     portaldialogs.Caller
	confirm    *widget.Button
	confirmLbl *widget.Label

	// invoke marshals onto the loop (Application.Invoke).
	invoke func(func())
	// windows and outputs stand in for the compositor queries in
	// tests.
	windows func() []sharepreview.Toplevel
	outputs func() []outputInfo
	// windowPreview stands in for the window capture in tests; nil
	// captures the window.
	windowPreview func(tl sharepreview.Toplevel, size int) (*image.RGBA, error)
	outputPreview func(name string, size int) (*image.RGBA, error)
	previews      context.Context
	endPreviews   context.CancelFunc
	// presented, when set, runs on the loop once the compositor
	// presented a mapped surface's first buffer: tests read what a
	// drawn picker holds.
	presented func()
}

// New builds the picker on d.
func New(d Deps) *Picker {
	p := &Picker{app: d.App, d: d, gate: d.Gate, region: d.Region, invoke: d.App.Invoke, picks: map[string]context.CancelFunc{}}
	if d.Windows != nil {
		p.windowPick = d.Windows
	}
	return p
}

// Pick shows the picker for one portal request and blocks until the
// user selects or cancels. The request's window list is the raw
// XDPH_WINDOW_SHARING_LIST; its sources are the pages shown; its token
// flag seeds the restore-token box; multiple enables multi-select. A
// request arriving while one is open waits its turn. Call it from any
// goroutine but the loop's.
func (p *Picker) Pick(c portaldialogs.Caller, r sharepickeripc.Request) string {
	ch := make(chan string, 1)
	toplevels := sharepreview.ParseList(r.WindowList)
	requester := p.describe(c)
	p.invoke(func() {
		p.queue.Enqueue(c.Handle, func() { p.show(pickRequest{c, requester, toplevels, r, ch}) }, func() { ch <- "" })
	})
	return <-ch
}

// PickWindow opens the click-to-pick overlay for one portal request and
// blocks until a click picks a window, replying /window:<id>, or Enter
// shares the request's screen, replying /screen:<name>. Escape or a
// dismissal replies "". An overlay that cannot open (none built, or
// another capture session holds the gate) is an error, so the request
// goes on to the picker. Call it from any goroutine but the loop's.
func (p *Picker) PickWindow(c portaldialogs.Caller, r sharepickeripc.WindowRequest) (string, error) {
	if p.windowPick == nil {
		return "", errNoWindowPick
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	p.picksMu.Lock()
	p.picks[c.Handle] = cancel
	p.picksMu.Unlock()
	defer func() {
		p.picksMu.Lock()
		delete(p.picks, c.Handle)
		p.picksMu.Unlock()
	}()
	picked, ok, err := p.windowPick.Request(ctx, r.Windows, r.Screen)
	switch {
	case err != nil:
		return "", fmt.Errorf("share picker: window pick for %s: %w", c.Handle, err)
	case !ok:
		return "", nil
	case picked.Window != "":
		return "/" + sharepickeripc.Target{Kind: sharepickeripc.TargetWindow, Name: picked.Window}.Payload(), nil
	}
	return "/" + sharepickeripc.Target{Kind: sharepickeripc.TargetOutput, Name: picked.Screen}.Payload(), nil
}

// Dismiss cancels the request at handle: the window pick or the picker
// showing for it, with the region overlay it opened, is taken down; a
// waiting one never shows. Another request's picker stays.
func (p *Picker) Dismiss(handle string) {
	p.picksMu.Lock()
	if cancel := p.picks[handle]; cancel != nil {
		cancel()
	}
	p.picksMu.Unlock()
	p.invoke(func() {
		if !p.queue.Dismiss(handle) {
			return
		}
		if p.cancelSelect != nil {
			p.cancelSelect()
			p.cancelSelect = nil
		}
		p.answer("")
	})
}

// pickRequest is one Pick waiting its turn: who asks, as the caller and
// the name shown for it, the windows it may share, the request, and
// where the answer goes.
type pickRequest struct {
	caller    portaldialogs.Caller
	requester string
	toplevels []sharepreview.Toplevel
	r         sharepickeripc.Request
	reply     chan string
}

// show re-reads the config and maps the surface for one request with
// its enter transition.
func (p *Picker) show(q pickRequest) {
	c, requester, ch, toplevels, r := q.caller, q.requester, q.reply, q.toplevels, q.r
	p.snapshot()
	p.reply, p.allowToken, p.multiple, p.pending = ch, r.AllowToken, r.Multiple, nil
	p.requester, p.caller = requester, c
	p.previews, p.endPreviews = context.WithCancel(context.Background())
	if r.Sources&sharepickeripc.SourceOutputs == 0 {
		p.open(toplevels, r.Sources, outputsRead{})
		return
	}
	life, size := p.previews, int(p.cfg.ResizeSize)
	go func() {
		read := p.readOutputs(life, size)
		p.invoke(func() {
			// Answered meanwhile (a dismissal): nothing maps for it.
			if p.reply == ch {
				p.open(toplevels, r.Sources, read)
			}
		})
	}()
}

// outputsMapLimit is how long the surface waits for output thumbnails: past
// it the picker shows and they land when they land, perhaps with it in them.
const outputsMapLimit = 500 * time.Millisecond

// outputsRead is what the outputs page needs from the compositor, read off
// the loop: the outputs, and each one's thumbnail on its way.
type outputsRead struct {
	infos  []outputInfo
	thumbs map[string]<-chan outputThumbResult
}

type outputThumbResult struct {
	img *image.RGBA
	err error
}

// readOutputs lists the outputs and captures them, waiting for the captures
// up to outputsMapLimit: they run before the picker maps so that it is not in
// its own thumbnails. Run it off the loop.
func (p *Picker) readOutputs(life context.Context, size int) outputsRead {
	list := p.outputs
	if list == nil {
		list = compositorOutputs
	}
	grab := p.outputPreview
	if grab == nil {
		grab = outputThumb
	}
	read := outputsRead{infos: list(), thumbs: map[string]<-chan outputThumbResult{}}
	var pending sync.WaitGroup
	for _, o := range read.infos {
		thumb := make(chan outputThumbResult, 1)
		read.thumbs[o.name] = thumb
		pending.Go(func() {
			img, err := regionoverlay.BackgroundCapture(life, p.gate, func() (*image.RGBA, error) { return grab(o.name, size) })
			thumb <- outputThumbResult{img, err}
		})
	}
	settled := make(chan struct{})
	go func() {
		pending.Wait()
		close(settled)
	}()
	limit := time.NewTimer(outputsMapLimit)
	defer limit.Stop()
	select {
	case <-settled:
	case <-limit.C:
	case <-life.Done():
	}
	return read
}

// compositorOutputs asks the compositor for its outputs.
func compositorOutputs() []outputInfo {
	c, err := capture.Connect()
	if err != nil {
		log.Printf("share picker: outputs: %v", err)
		return nil
	}
	defer func() { _ = c.Close() }()
	return outputInfos(c.Outputs())
}

// open builds and maps the surface.
func (p *Picker) open(toplevels []sharepreview.Toplevel, sources sharepickeripc.Sources, read outputsRead) {
	p.surface = p.build(toplevels, sources, read)
	if err := p.mapSurface(); err != nil {
		log.Printf("share picker: %v", err)
		p.answer("")
		return
	}
	p.focusPage(p.nb.SelectedTab())
}

// describe is the line naming the app a request comes from, "" without
// a describer.
func (p *Picker) describe(c portaldialogs.Caller) string {
	if p.d.Describe == nil {
		return ""
	}
	name, _ := p.d.Describe(c.AppID)
	return shelllocale.T("share-picker-requester", i18n.Str("app", cmp.Or(name, shelllocale.T("portal-unnamed-app"))))
}

// snapshot reads the request's config.
func (p *Picker) snapshot() {
	cfg := p.d.Config()
	p.cfg, p.anims, p.scale = cfg.SharePicker, cfg.Animations, float64(cfg.Styling.Scale)
}

// px resolves a share-picker size against its rem base at the styling
// scale, truncated toward zero.
func (p *Picker) px(s config.Size, baseRem float64) int {
	return int(s.ResolvePx(baseRem*styling.RemBase, p.scale))
}

// size is the card's configured size: its floor on either surface,
// and the size a window opens at.
func (p *Picker) size() widget.Size {
	return widget.Size{W: p.px(p.cfg.Width, config.SharePickerWidthBaseRem), H: p.px(p.cfg.Height, config.SharePickerHeightBaseRem)}
}

func (p *Picker) widgetSize() int {
	return p.px(p.cfg.WidgetSize, config.SharePickerWidgetBaseRem)
}

// title names the picker: its card's title and its window's.
func title() string { return shelllocale.T("share-picker-title") }

// mapSurface maps the picker for the request's window, or as an
// overlay.
func (p *Picker) mapSurface() error {
	layer, err := dialogsurface.Open(p.app, p.spec())
	if err != nil {
		return err
	}
	p.layer = layer
	return nil
}

// spec is the picker as a dialog: as an overlay unanchored (centered by
// the compositor) and sized by the card's size request; as a window
// opening at that size and growing from it.
func (p *Picker) spec() dialogsurface.Spec {
	size := p.size()
	return dialogsurface.Spec{
		Caller: p.caller, Title: title(),
		Root: p.root,
		Layer: app.LayerConfig{
			Layer:         app.LayerOverlay,
			ExclusiveZone: -1,
			Keyboard:      app.KeyboardExclusive,
			Namespace:     layers.SharePicker.Name(),
			OnKey:         keys.OnKey(p.app.KeySym, p.key),
			OnPresented:   p.presented,
		},
		Window: dialogsurface.WindowSize{Initial: size, Min: size},
		Failed: func() { p.answer("") },
	}
}

// key handles the picker's own keys after the widgets had theirs:
// Escape cancels whatever modifiers are held, Ctrl+PageUp/PageDown
// switch pages (the notebook does so itself while it holds the focus),
// and the arrows move between the page's cards. Enter and Space reach
// the focused card or button as a click.
func (p *Picker) key(r *widget.Router, sym xkb.Keysym, mods app.Mods) {
	switch {
	case sym == xkb.KeyEscape:
		p.answer("")
	case mods&app.ModCtrl != 0 && (sym == xkb.KeyPrior || sym == xkb.KeyNext):
		if r.Focused() == widget.Widget(p.nb) {
			return
		}
		step := 1
		if sym == xkb.KeyPrior {
			step = -1
		}
		p.cyclePage(step)
	case mods&(app.ModCtrl|app.ModAlt|app.ModShift) == 0:
		if dir, ok := arrowDirs[sym]; ok {
			p.moveFocus(r, dir)
		}
	}
}

// cyclePage selects the page step away from the open one, wrapping;
// the notebook's OnSelect then focuses its first card.
func (p *Picker) cyclePage(step int) {
	i := slices.Index(p.pages, p.nb.SelectedTab())
	p.nb.SelectTab(p.pages[(i+step+len(p.pages))%len(p.pages)])
}

// focusPage gives the keyboard focus to the first choice on the page,
// once the surface is up; a page without one (a placeholder) leaves
// the focus where it is.
func (p *Picker) focusPage(name string) {
	choices := p.choices[name]
	if p.layer == nil || len(choices) == 0 {
		return
	}
	if err := p.layer.SetFocus(choices[0]); err != nil {
		log.Printf("share picker: focus the %s page: %v", name, err)
	}
}

// moveFocus moves the focus from the focused choice to the nearest one
// in dir on the open page. Off a choice, or with none that way, the
// focus stays.
func (p *Picker) moveFocus(r *widget.Router, dir direction) {
	choices := p.choices[p.nb.SelectedTab()]
	from := slices.Index(choices, r.Focused())
	if from < 0 {
		return
	}
	rects := make([]render.Rect, len(choices))
	for i, c := range choices {
		rects[i] = bounds(c)
	}
	next := nearest(rects, rects[from], dir)
	if next < 0 {
		return
	}
	if err := r.SetFocus(choices[next]); err != nil {
		log.Printf("share picker: move the focus: %v", err)
	}
}

// root is the tree around the card on s, its entry playing.
func (p *Picker) root(s dialogsurface.Surface) widget.Widget {
	root, rev := dialogsurface.CardRoot(s, p.surface, "share-picker-window", p.d.Sheet)
	p.rev = rev
	reveal.Show(rev, p.anims, config.AnimSharePicker)
	return root
}

// hide unmaps the surface at once (the Region page steps aside while
// the overlay is up).
func (p *Picker) hide() {
	if p.layer != nil {
		p.layer.Close()
		p.layer = nil
	}
}

// dismiss plays the exit transition, then unmaps.
func (p *Picker) dismiss() {
	layer := p.layer
	if layer == nil || p.rev == nil {
		p.hide()
		return
	}
	p.layer = nil
	reveal.Hide(p.rev, p.anims, config.AnimSharePicker, layer.Close)
}

// answer replies to the open request (once), dismisses the surface,
// and shows the next request waiting.
func (p *Picker) answer(s string) {
	if p.reply == nil {
		p.dismiss()
		return
	}
	p.reply <- s
	p.reply = nil
	p.endPreviews()
	p.dismiss()
	p.queue.Done()
}

// prefix is the reply's flag segment: `r` asks the portal for a
// restore token.
func (p *Picker) prefix() string {
	if p.allowToken {
		return "r"
	}
	return ""
}

// selectPayload handles a card or region: in single-select mode it
// confirms at once; in multi-select mode it toggles the payload in the
// pending set.
func (p *Picker) selectPayload(payload string) {
	if !p.multiple {
		p.answer(p.prefix() + "/" + payload)
		return
	}
	if i := slices.Index(p.pending, payload); i >= 0 {
		p.pending = slices.Delete(p.pending, i, i+1)
	} else {
		p.pending = append(p.pending, payload)
	}
	if p.confirm != nil {
		p.confirm.SetEnabled(len(p.pending) > 0)
		p.confirmLbl.SetText(confirmLabel(len(p.pending)))
	}
}

// confirmPending answers the multi-select set, joined by the `;` the
// portal's multi-payload parser expects. An empty set does nothing.
func (p *Picker) confirmPending() {
	if len(p.pending) == 0 {
		return
	}
	p.answer(p.prefix() + "/" + strings.Join(p.pending, ";"))
}

// confirmLabel is the Share button's label for the pending count.
func confirmLabel(n int) string {
	return shelllocale.T("share-picker-share", i18n.Int("count", int64(n)))
}

// windowPayload names a window card's selection: the stable ext
// identifier when the entry has one (a consumer owning its capture can
// re-resolve it), else the XDPH id only XDPH resolves.
func windowPayload(tl sharepreview.Toplevel) string {
	id := tl.Identifier
	if id == "" {
		id = strconv.FormatUint(tl.ID, 10)
	}
	return sharepickeripc.Target{Kind: sharepickeripc.TargetWindow, Name: id}.Payload()
}

// regionPayload is a region selection's payload.
func regionPayload(sel regionoverlay.Selection) string {
	return sharepickeripc.Target{Kind: sharepickeripc.TargetRegion, Name: sel.Output, X: intconv.Clamp[int32](sel.X), Y: intconv.Clamp[int32](sel.Y), Width: intconv.Clamp[int32](sel.Width), Height: intconv.Clamp[int32](sel.Height)}.Payload()
}

// build assembles the card p.root puts on each surface (the view!):
//
//	card.share-picker-surface (the configured size request)
//	├ header: the title over the requester
//	└ content (vertical)
//	  ├ notebook.share-picker-notebook (the pages of the sources
//	  │   offered: Windows, Outputs, Region, Dynamic)
//	  ├ checkbutton.share-picker-restore-button > label
//	  └ button.share-picker-confirm-button (multi-select only)
//
// The configured default page opens when it is offered, else the first
// page offered.
func (p *Picker) build(toplevels []sharepreview.Toplevel, sources sharepickeripc.Sources, read outputsRead) *widget.Card {
	nb := widget.NewNotebook(p.d.Font)
	nb.AddClass("share-picker-notebook")
	nb.SetVExpand(true)
	p.nb, p.choices = nb, map[string][]widget.Widget{}
	var pages []string
	for _, page := range []struct {
		name, title string
		source      sharepickeripc.Sources
		build       func() widget.Widget
	}{
		{pageWindows, shelllocale.T("share-picker-windows-page"), sharepickeripc.SourceWindows, func() widget.Widget { return p.windowsPage(toplevels) }},
		{pageOutputs, shelllocale.T("share-picker-outputs-page"), sharepickeripc.SourceOutputs, func() widget.Widget { return p.outputsPage(read) }},
		{pageRegion, shelllocale.T("share-picker-region-page"), sharepickeripc.SourceRegions, p.regionPage},
		{pageDynamic, shelllocale.T("share-picker-dynamic-page"), sharepickeripc.SourceDynamic, p.dynamicPage},
	} {
		if sources&page.source != 0 {
			content := page.build()
			p.choices[page.name] = choicesIn(content)
			p.appendPage(nb, page.name, page.title, content)
			pages = append(pages, page.name)
		}
	}
	wanted := string(p.cfg.DefaultPage)
	if !slices.Contains(pages, wanted) {
		wanted = pages[0]
	}
	nb.SelectTab(wanted)
	nb.OnSelect = p.focusPage
	p.pages = pages
	content := widget.NewBox(widget.Column, 2*widget.Current().Spacing, 0)
	content.Append(nb, true)
	if !p.cfg.HideTokenRestore {
		check := widget.NewCheckButton(p.allowToken)
		check.AddClass("share-picker-restore-button")
		hint := p.label(shelllocale.T("share-picker-restore-token"))
		hint.AddClass(css.DimLabel)
		check.SetChild(hint)
		check.OnChanged = func(on bool) { p.allowToken = on }
		content.Append(check, false)
	}
	p.confirm, p.confirmLbl = nil, nil
	if p.multiple {
		p.confirmLbl = p.label(confirmLabel(0))
		p.confirmLbl.SetAlignment(render.AlignCenter)
		p.confirm = widget.NewButton(p.confirmLbl, 0, 0)
		p.confirm.AddClass(css.SuggestedAction, "share-picker-confirm-button")
		p.confirm.SetEnabled(false)
		p.confirm.OnClick = p.confirmPending
		content.Append(p.confirm, false)
	}
	card := widget.NewCard(p.d.Font, title())
	card.AddClass("share-picker-surface")
	card.SetDescription(p.requester)
	card.SetContent(content)
	size := p.size()
	card.SetSizeRequest(size.W, size.H)
	return card
}

// label is a line at the body size, scaled.
func (p *Picker) label(text string) *widget.Label {
	return widget.NewLabel(widget.TextFace{Font: p.d.Font, Px: widgets.TextPx(styling.Body, p.scale)}, text, 0)
}

// page is a notebook page: the content in a .share-picker-page scroll
// that scrolls vertically only, so its content takes the page's width.
func page(content widget.Widget) *widget.Scroll {
	sc := widget.NewScroll(content)
	sc.AddClass("share-picker-page")
	sc.FillX, sc.FillY = true, true
	sc.VerticalOnly = true
	return sc
}

// placeholder is an empty page's lys-ui empty state, centered in the
// page.
func (p *Picker) placeholder(icon, text string) widget.Widget {
	empty := widgets.EmptyState(widget.TextFace{Font: p.d.Font, Px: widgets.TextPx(styling.Body, p.scale)}, icon, text, "")
	empty.AddClass("share-picker-placeholder")
	empty.SetHExpand(true)
	empty.SetVExpand(true)
	return page(widgets.Center(empty))
}

// appendPage adds a page under its tab label: a centered
// .share-picker-tab-label filling the tab, the pointer over all of it.
func (p *Picker) appendPage(nb *widget.Notebook, name, title string, page widget.Widget) {
	l := p.label(title)
	l.AddClass("share-picker-tab-label")
	l.SetHExpand(true)
	l.SetAlignment(render.AlignCenter)
	l.SetCursorName(xcursor.ShapePointer)
	nb.AppendTab(name, page)
	nb.SetTabLabel(name, l)
}

// card is a source card: lys-ui's card at the theme's padding and half
// its spacing, loading until its preview lands.
func (p *Picker) card() *widget.Box {
	th := widget.Current()
	card := widget.NewBox(widget.Column, th.Spacing/2, th.Padding)
	card.AddClass(css.Card, "share-picker-card", "share-picker-card-loading")
	return card
}

// cardLabel is a card's one-line caption (max-width-chars 1: it takes
// the card's width and ellipsizes).
func (p *Picker) cardLabel(text string, classes ...string) *widget.Label {
	l := p.label(text)
	l.AddClass(classes...)
	l.SetEllipsize(widget.EllipsizeEnd)
	l.SetMaxWidthChars(1)
	return l
}

// windowsPage lays the window cards out in rows, as the homogeneous
// FlowBox does: every row holds cols cells of one width, a short last
// row padded with empty ones, so a card there sits in its column. The
// XDPH list feeds it; without one, the generic ext enumeration does.
// Cards run in reverse list order.
func (p *Picker) windowsPage(toplevels []sharepreview.Toplevel) widget.Widget {
	if len(toplevels) == 0 {
		enumerate := p.windows
		if enumerate == nil {
			enumerate = fallbackToplevels
		}
		toplevels = enumerate()
	}
	if len(toplevels) == 0 {
		return p.placeholder(symbolic.AppWindow, shelllocale.T("share-picker-windows-empty"))
	}
	spacing := p.px(p.cfg.WindowsSpacing, config.SharePickerWindowsSpacingBaseRem)
	cols := gridColumns(len(toplevels), int(p.cfg.WindowsMinPerRow), int(p.cfg.WindowsMaxPerRow))
	grid := widget.NewBox(widget.Column, spacing, 0)
	grid.SetElement("flowbox")
	var row *widget.Box
	n := len(toplevels)
	for i := range (n + cols - 1) / cols * cols {
		if i%cols == 0 {
			row = widget.NewBox(widget.Row, spacing, 0)
			row.SetHomogeneous(true)
			grid.Append(row, false)
		}
		if i >= n {
			row.Append(widget.NewBox(widget.Row, 0, 0), true)
			continue
		}
		row.Append(p.windowCard(toplevels[n-1-i]), true)
	}
	return page(grid)
}

// windowCard is lys-ui's card around the preview, at
// the configured height whatever the window's shape (a
// spinner over it until the capture lands), the title (the class when
// the title is blank), and the class as a caption, in a flat button
// that chooses the window by click or by key.
func (p *Picker) windowCard(tl sharepreview.Toplevel) widget.Widget {
	preview := widget.NewImage(nil)
	preview.AddClass("share-picker-image")
	preview.SetScale(widget.ImageFit)
	preview.SetSizeRequest(0, p.widgetSize())
	preview.SetMaximumSize(0, p.widgetSize())
	preview.SetVExpand(true)
	preview.SetVAlign(widget.AlignCenter)
	spinner := widget.NewSpinner(spinnerPx)
	spinner.SetSpinning(true)
	shot := widget.NewOverlay().Append(preview).Append(widgets.Center(spinner))
	card := p.card()
	card.Append(shot, false)
	card.Append(p.cardLabel(cardTitle(tl), "share-picker-image-label"), false)
	card.Append(p.cardLabel(tl.Class, "share-picker-image-class-label", css.Caption, css.DimLabel), false)
	button := widget.NewButton(card, 0, 0)
	button.AddClass(css.Flat, "share-picker-window-button", choiceClass)
	button.SetVAlign(widget.AlignStart)
	button.SetTooltip(tl.Title + "\n" + tl.Class)
	button.SetCursorName(xcursor.ShapePointer)
	payload := windowPayload(tl)
	button.OnClick = func() { p.selectPayload(payload) }
	grab := p.windowPreview
	if grab == nil {
		grab = sharepreview.WindowThumb
	}
	p.loadPreview(previewCard{preview, card, spinner}, func(size int) (*image.RGBA, error) { return grab(tl, size) })
	return button
}

// cardTitle is a window card's title line: the title, or the class
// when the title is blank.
func cardTitle(tl sharepreview.Toplevel) string {
	if strings.TrimSpace(tl.Title) == "" {
		return tl.Class
	}
	return tl.Title
}

// previewCard is a choice's card while its preview loads: the image the
// preview lands in, the card, and its spinner (nil for none).
type previewCard struct {
	image   *widget.Image
	card    *widget.Box
	spinner *widget.Spinner
}

// loadPreview captures a choice's preview into c: the capture runs off
// the loop and lands back on it; the spinner goes and the card drops its
// loading class either way. grab gets the request's resize size, read
// on the loop since the next request re-snapshots the config; the
// loop's invoke and the request's life are read here too, not from the
// capture goroutine. A preview the request outlived lands nowhere.
func (p *Picker) loadPreview(c previewCard, grab func(size int) (*image.RGBA, error)) {
	size, invoke, life := int(p.cfg.ResizeSize), p.invoke, p.previews
	preview, card, spinner := c.image, c.card, c.spinner
	go func() {
		img, err := grab(size)
		if life.Err() != nil {
			return
		}
		invoke(func() {
			if spinner != nil {
				spinner.SetVisible(false)
			}
			card.RemoveClass("share-picker-card-loading")
			if err != nil {
				log.Printf("share picker: preview: %v", err)
				return
			}
			preview.SetImage(img)
		})
	}()
}

// outputsPage maps the outputs as the compositor lays them out.
func (p *Picker) outputsPage(read outputsRead) widget.Widget {
	infos := read.infos
	if len(infos) == 0 {
		return p.placeholder(symbolic.Monitor, shelllocale.T("share-picker-outputs-empty"))
	}
	if p.cfg.OutputsRespectScaling {
		applyScaling(infos)
	}
	slots := make([]outputSlot, len(infos))
	for i, o := range infos {
		slots[i] = outputSlot{x: o.x, y: o.y, width: o.width, height: o.height}
	}
	m := &outputMap{
		area:    newMonitorArea(slots),
		slots:   slots,
		spacing: p.px(p.cfg.OutputsSpacing, config.SharePickerOutputsSpacingBaseRem),
	}
	for _, o := range infos {
		m.cards = append(m.cards, p.outputCard(o, read.thumbs[o.name]))
	}
	return page(m)
}

// outputCard is a button around the card with the
// output's frame filling it, and the connector name when configured.
func (p *Picker) outputCard(o outputInfo, thumb <-chan outputThumbResult) widget.Widget {
	preview := widget.NewImage(nil)
	preview.AddClass("share-picker-image")
	preview.SetScale(widget.ImageStretch)
	preview.SetVExpand(true)
	card := p.card()
	card.Append(preview, true)
	if p.cfg.OutputsShowLabel {
		card.Append(p.cardLabel(o.name, "share-picker-image-label"), false)
	}
	button := widget.NewButton(card, 0, 0)
	button.AddClass(css.Flat, "share-picker-output-button", choiceClass)
	button.SetCursorName(xcursor.ShapePointer)
	payload := sharepickeripc.Target{Kind: sharepickeripc.TargetOutput, Name: o.name}.Payload()
	button.OnClick = func() { p.selectPayload(payload) }
	p.loadPreview(previewCard{image: preview, card: card}, func(int) (*image.RGBA, error) {
		r := <-thumb
		return r.img, r.err
	})
	return button
}

// regionPage is the Select region button. The picker
// steps aside while the live overlay is up, then comes back to take the
// selection (or to stay open after a cancel, or when another capture
// refuses the overlay).
func (p *Picker) regionPage() widget.Widget {
	lbl := p.label(shelllocale.T("share-picker-region-select"))
	lbl.SetAlignment(render.AlignCenter)
	btn := widget.NewButton(lbl, 0, 0)
	btn.AddClass(css.SuggestedAction, "share-picker-region-button", choiceClass)
	btn.SetCursorName(xcursor.ShapePointer)
	btn.OnClick = func() {
		p.hide()
		reply := p.reply
		ctx, cancel := context.WithCancel(context.Background())
		p.cancelSelect = cancel
		go func() {
			defer cancel()
			sel, ok, err := p.region.Request(ctx, nil)
			p.invoke(func() {
				if p.reply != reply {
					return // the request was answered meanwhile
				}
				p.cancelSelect = nil
				if err != nil {
					log.Printf("share picker: region selection: %v", err)
				}
				if err := p.mapSurface(); err != nil {
					log.Printf("share picker: %v", err)
				}
				p.focusPage(pageRegion)
				if ok {
					p.selectPayload(regionPayload(sel))
				}
			})
		}()
	}
	box := widget.NewBox(widget.Column, 0, 0)
	box.AddClass("share-picker-page")
	box.Append(btn, false)
	return page(widgets.Center(box))
}
