package launcher

import (
	"image"
	"log"
	"path/filepath"
	"slices"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/launchermatch"
	"github.com/stubbedev/lys/desktop/pango"
	"github.com/stubbedev/lys/desktop/shell/launcherview"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/shell/service/launcheripc"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

// WallpaperMode is the mode name that opens the wallpaper picker rather
// than a list.
const WallpaperMode = "wallpaper"

// Wallpapers is what the picker shows and sets wallpapers through.
type Wallpapers interface {
	// Images lists the pictures the picker offers.
	Images() ([]string, error)
	// Shown is the image monitor shows now, "" for none.
	Shown(monitor string) string
	// Preview shows path on monitor ("" every monitor) without setting it.
	Preview(path, monitor string) error
	// EndPreview shows the set images again.
	EndPreview()
	// Commit sets path on monitor ("" every monitor) and saves it to the
	// config. Once it is set, saved hears on the UI loop the error that
	// kept it from the config, or nil once it is saved; a wallpaper that
	// cannot be set is the error returned, and saved never hears.
	Commit(path, monitor string, saved func(error)) error
	// LoadThumbnail is path's thumbnail, made off the loop.
	LoadThumbnail(path string) (image.Image, error)
}

// The picker's measures, in logical pixels at scale 1.
const (
	pickerColumns    = 4
	pickerLines      = 3
	pickerCellWidth  = 200
	pickerCellHeight = 156
	pickerThumbH     = 120
	pickerCached     = 64
)

// wallpaperSettle is how long a selection rests before the monitor
// previews it: arrowing through the grid changes no wallpaper.
const wallpaperSettle = 150 * time.Millisecond

func wantsPicker(o launcheripc.SessionOptions) bool {
	return !o.Dmenu && o.ErrorMessage == nil && o.Mode != nil && *o.Mode == WallpaperMode
}

// pickerImage is one picture the picker offers.
type pickerImage struct {
	path, name string
	hay        []rune
}

// picker is one wallpaper picker session on the UI loop.
type picker struct {
	s      *Surface
	sess   *launcheripc.Session
	walls  Wallpapers
	win    Window
	frame  *panelFrame
	chrome *launcherview.Chrome
	grid   *widget.GridView
	images []pickerImage
	// shown are the indexes of the images in the grid.
	shown   *widget.KeyedRows[int, int]
	query   *launchermatch.FuzzyQuery
	monitor string
	// current is what the monitor showed when the picker opened.
	current    string
	previewing string
	thumbs     *thumbQueue
	cache      *thumbCache
	thumbPx    int
	cellPx     [2]int
	stopSettle func()
	stopScale  func()
	saving     bool
	closing    bool
}

// openPicker starts a wallpaper picker session on the monitor it sets
// wallpapers for: launcher.monitor, else the focused one.
func (s *Surface) openPicker(sess *launcheripc.Session) {
	if s.d.Wallpapers == nil {
		log.Print("launcher: the wallpaper picker needs the wallpaper service, which is not running")
		sess.Reply(launcheripc.Cancelled())
		return
	}
	cfg := s.d.Config()
	monitor := cfg.Launcher.Monitor
	if monitor == "" && s.d.FocusedOutput != nil {
		monitor, _ = s.d.FocusedOutput()
	}
	p := &picker{s: s, sess: sess, walls: s.d.Wallpapers, monitor: monitor, query: launchermatch.NewFuzzyQuery(""), cache: newThumbCache(pickerCached)}
	p.current = p.walls.Shown(monitor)
	paths, err := p.walls.Images()
	if err != nil {
		log.Printf("launcher: %v", err)
	}
	p.images = make([]pickerImage, len(paths))
	for i, path := range paths {
		name := filepath.Base(path)
		p.images[i] = pickerImage{path: path, name: name, hay: launchermatch.Haystack(name)}
	}
	p.build(cfg)
	p.thumbs = newThumbQueue(pickerColumns*(pickerLines+1), p.walls.LoadThumbnail, s.spawn, s.d.Invoke)
	s.picker = p
	win, err := s.d.Open(p.frame.layer(s.outputFor(monitor), cfg.Styling.Translucent(), panelInput{keys: p.keyCaptured, outside: p.dismiss, closed: func() {
		if s.picker == p {
			p.win = nil
			p.dismiss()
		}
	}}))
	if err != nil {
		log.Printf("launcher: cannot map the surface: %v", err)
		p.dismiss()
		return
	}
	p.win = win
	p.stopScale = win.OnScaleChanged(func(render.DeviceScale) { p.grid.Refresh() })
	if err := win.SetFocus(p.chrome.Entry); err != nil {
		log.Printf("launcher: cannot focus the entry: %v", err)
		p.dismiss()
		return
	}
	if sess.Options.Filter != nil {
		p.chrome.Entry.SetText(*sess.Options.Filter)
	}
	p.filter(p.chrome.Entry.Text())
	p.frame.motion.open(cfg.Animations)
}

// build makes the picker's widgets: the field, the grid and the footer.
func (p *picker) build(cfg *config.Config) {
	px := launcherview.ScaledPx(cfg)
	p.thumbPx = px(pickerThumbH)
	p.cellPx = [2]int{px(pickerCellWidth), px(pickerCellHeight)}
	p.chrome = launcherview.NewChrome(p.s.d.Font, p.s.d.Variants, cfg, p.filter)
	p.chrome.Entry.SetPlaceholder(shelllocale.T("launcher-wallpaper-placeholder"))
	p.chrome.SetChip(shelllocale.T("launcher-wallpaper-title"))
	p.shown, p.grid = widget.NewKeyedGrid(itself, p.cell, p.cellPx[0], p.cellPx[1])
	p.grid.SetMinColumns(pickerColumns)
	p.grid.SetMaxColumns(pickerColumns)
	p.grid.SetMaxHeight(pickerLines * p.cellPx[1])
	p.grid.AddClass("launcher-wallpaper-grid")
	p.grid.OnSelect = p.selected
	p.grid.OnActivate = func(int) { p.commit(p.monitor) }
	p.chrome.ShowHints(
		launcherview.FooterHint{Key: "Enter", Does: shelllocale.T("launcher-wallpaper-set-on", i18n.Str("monitor", p.monitorName()))},
		launcherview.FooterHint{Key: "Ctrl+Enter", Does: shelllocale.T("launcher-wallpaper-set-all")},
		launcherview.CloseHint())
	p.chrome.Footer.SetVisible(true)
	content := widget.NewBox(widget.Column, 0, 0)
	content.Append(p.chrome.Input, false)
	content.Append(p.chrome.Message, false)
	content.Append(p.grid, true)
	content.Append(p.chrome.Footer, false)
	width := pickerColumns*p.cellPx[0] + px(2*launcherview.RowEdgeGap)
	height := px(launcherview.InputRowHeight) + pickerLines*p.cellPx[1] + px(launcherview.FooterHeight)
	p.frame = newPanelFrame(p.s.d.Sheet, content, widget.Size{W: width, H: height}, func() Window { return p.win })
	p.frame.target = func(out render.Rect) (int, int) { return launcherview.WidthIn(out, width), height }
	p.frame.place = func(out render.Rect, w, h int) render.Rect {
		return launcherview.Place(out, w, h, launcherview.Placement{Location: config.LauncherCenter})
	}
}

func (p *picker) monitorName() string {
	if p.monitor == "" {
		return shelllocale.T("launcher-wallpaper-every-display")
	}
	return p.monitor
}

// filter narrows the grid to the images whose names match text.
func (p *picker) filter(text string) {
	if p.closing {
		return
	}
	p.query.Set(text)
	found := foundBy(p.query, len(p.images), func(i int) []rune { return p.images[i].hay })
	same := slices.Equal(found, p.shown.All())
	p.shown.Become(found)
	switch {
	case len(p.images) == 0:
		p.chrome.SetMessage(shelllocale.T("launcher-wallpaper-none"))
	case len(found) == 0:
		p.chrome.SetMessage(shelllocale.T("launcher-wallpaper-no-match"))
	default:
		p.chrome.SetMessage("")
	}
	if same || len(found) == 0 {
		return
	}
	at := max(0, p.indexOf(p.current))
	p.grid.Select(at)
	p.grid.Reveal(at)
}

// itself keys the indexes a grid shows by themselves.
func itself(shown []int) []int { return shown }

// foundBy are the indexes of n things query finds by their haystacks, all
// of them for an empty one.
func foundBy(query *launchermatch.FuzzyQuery, n int, hay func(i int) []rune) []int {
	found := make([]int, 0, n)
	for i := range n {
		if _, ok := query.Score(hay(i)); ok || query.Empty() {
			found = append(found, i)
		}
	}
	return found
}

// indexOf is the grid position showing path, -1 when it is filtered out.
func (p *picker) indexOf(path string) int {
	for pos, i := range p.shown.All() {
		if p.images[i].path == path {
			return pos
		}
	}
	return -1
}

// path is the image at grid position pos.
func (p *picker) path(pos int) (string, bool) {
	i, ok := p.shown.At(pos)
	if !ok {
		return "", false
	}
	return p.images[i].path, true
}

// selected previews the selection once it rests.
func (p *picker) selected(pos int) {
	if p.stopSettle != nil {
		p.stopSettle()
		p.stopSettle = nil
	}
	path, ok := p.path(pos)
	if !ok || p.closing {
		return
	}
	p.stopSettle = p.s.d.After(wallpaperSettle, func() {
		p.stopSettle = nil
		p.preview(path)
	})
}

// preview shows path on the monitor, unless it already shows it.
func (p *picker) preview(path string) {
	if p.closing || path == p.previewing || (p.previewing == "" && path == p.current) {
		return
	}
	if err := p.walls.Preview(path, p.monitor); err != nil {
		log.Printf("launcher: previewing %s: %v", path, err)
		return
	}
	p.previewing = path
}

// commit sets the selected image on monitor ("" every monitor) and ends
// the session once it is saved.
func (p *picker) commit(monitor string) {
	path, ok := p.path(p.grid.Selected())
	if !ok || p.saving {
		return
	}
	p.saving = true
	if err := p.walls.Commit(path, monitor, func(err error) { p.saved(path, err) }); err != nil {
		p.saving = false
		p.fail(shelllocale.T("launcher-failed", i18n.Str("what", shelllocale.T("launcher-wallpaper-title"))), err)
	}
}

// fail says summary, what failed in the launcher's words, on the
// message line, which has no room for a detail: err goes to the log.
func (p *picker) fail(summary string, err error) {
	log.Printf("launcher: %s: %v", summary, err)
	p.chrome.SetMessage(pango.Escape(summary))
}

func (p *picker) saved(path string, err error) {
	p.saving = false
	if p.closing {
		if err != nil {
			log.Printf("launcher: %v", err)
		}
		return
	}
	if err != nil {
		p.fail(shelllocale.T("launcher-wallpaper-not-saved"), err)
		return
	}
	p.accept(path)
}

// keyCaptured is the picker's keyboard: the grid's motion and the
// accepts here, everything else to the field.
func (p *picker) keyCaptured(press app.Accel) bool {
	if p.closing {
		return false
	}
	return pickerKeyCaptured(press, p.grid, pickerCommits{commit: func() { p.commit(p.monitor) }, commitAll: func() { p.commit("") }, cancel: p.dismiss})
}

// pickerCommits are what a picker view's own keys do.
type pickerCommits struct {
	commit, commitAll, cancel func()
}

// pickerKeyCaptured runs press's picker action: a grid motion moves
// grid, the rest do one of commits. It reports false for a key that is
// not a picker key, which goes to the field.
func pickerKeyCaptured(press app.Accel, grid *widget.GridView, commits pickerCommits) bool {
	action, ok := pickerKeys[press]
	if !ok {
		return false
	}
	switch action {
	case pickerCommit:
		commits.commit()
	case pickerCommitAll:
		commits.commitAll()
	case pickerCancel:
		commits.cancel()
	default:
		grid.KeyAction(widget.KeyAction(action), 0)
	}
	return true
}

// pickerAction is a picker key: a grid motion (its widget.KeyAction) or
// one of the picker's own.
type pickerAction uint8

const (
	pickerCommit pickerAction = iota + 64
	pickerCommitAll
	pickerCancel
)

var pickerKeys = func() map[app.Accel]pickerAction {
	table := map[string]pickerAction{
		"Up": pickerAction(widget.KeyUp), "Down": pickerAction(widget.KeyDown),
		"Left": pickerAction(widget.KeyLeft), "Right": pickerAction(widget.KeyRight),
		"Page_Up": pickerAction(widget.KeyPriorPage), "Page_Down": pickerAction(widget.KeyNextPage),
		"Return": pickerCommit, "KP_Enter": pickerCommit,
		"Control+Return": pickerCommitAll, "Control+KP_Enter": pickerCommitAll,
		"Escape": pickerCancel,
	}
	out := make(map[app.Accel]pickerAction, len(table))
	for spec, a := range table {
		accel, err := app.ParseAccel(spec)
		if err != nil {
			panic("launcher: bad picker key " + spec + ": " + err.Error())
		}
		out[accel] = a
	}
	return out
}()

// close ends the picker's preview and tears it down, once: false when
// it is ending already.
func (p *picker) close() bool {
	if p.closing {
		return false
	}
	p.closing = true
	if p.stopSettle != nil {
		p.stopSettle()
		p.stopSettle = nil
	}
	p.walls.EndPreview()
	p.teardown()
	return true
}

// dismiss ends the session cancelled: the set images are back.
func (p *picker) dismiss() {
	if p.close() {
		p.sess.Reply(launcheripc.Cancelled())
	}
}

// accept ends the session on path, the image committed.
func (p *picker) accept(path string) {
	if p.close() {
		p.sess.Reply(chosenFrame(path))
	}
}

// release ends the session for a client that went away.
func (p *picker) release() {
	if p.close() {
		p.sess.Release()
	}
}

func (p *picker) session() *launcheripc.Session { return p.sess }

func (*picker) wants(o launcheripc.SessionOptions) bool { return wantsPicker(o) }

func (p *picker) teardown() {
	if p.s.picker == p {
		p.s.picker = nil
	}
	if p.thumbs != nil {
		p.thumbs.close()
	}
	if p.stopScale != nil {
		p.stopScale()
		p.stopScale = nil
	}
	if p.win == nil {
		return
	}
	win := p.win
	p.frame.motion.close(p.s.d.Config().Animations, win.Close)
}

// cell is image i's cell in the grid, its thumbnail over its name.
func (p *picker) cell(i int) widget.Widget {
	im := p.images[i]
	cell := widget.NewBox(widget.Column, 4, 0)
	cell.AddClass("launcher-wallpaper-cell")
	pic := widget.NewImage(nil)
	pic.SetScale(widget.ImageFit)
	pic.SetSizeRequest(0, p.thumbPx)
	pic.AddClass("launcher-wallpaper-thumbnail")
	label := widget.NewLabel(widget.TextFace{Font: p.s.d.Font, Px: launcherview.SmallPx()}, im.name, 0)
	label.SetEllipsize(widget.EllipsizeMiddle)
	label.AddClass("launcher-wallpaper-name")
	cell.Append(pic, true)
	cell.Append(label, false)
	if img, ok := p.cache.get(im.path); ok {
		pic.SetImage(img)
		return cell
	}
	p.thumbs.request(im.path, func(img image.Image) {
		if p.closing {
			return
		}
		p.cache.put(im.path, img)
		pic.SetImage(img)
	})
	return cell
}
