package viewer

import (
	"context"
	"log"
	"path/filepath"
	"time"

	"github.com/stubbedev/lys/desktop/dochelper"
	"github.com/stubbedev/lys/desktop/fileops"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/mime"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/preview"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/transfer"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
	"github.com/stubbedev/lys/viewer/internal/locale"
)

// Program is the viewer's executable, and its icon.
const Program = "lys-viewer"

const AppID = "dev.stubbe.lys.viewer"

const (
	iconPx        = 96
	nameChars     = 80
	toolbarIconPx = 16
	seekStep      = 5 * time.Second
	volumeStep    = 0.1
)

const (
	previousIcon = symbolic.ChevronLeft
	nextIcon     = symbolic.ChevronRight
	loopIcon     = symbolic.Repeat
)

type documentHost interface {
	Invoke(fn func())
	Spawn(fn func())
	Toast(text string, undo func())
	Copy(content transfer.Content) error
	OpenURI(uri string)
	Focus(w widget.Widget)
}

type Host interface {
	documentHost
	SetTitle(title string)
	SetFullscreen(on bool)
	OpenWith(anchor widget.Boundser, path string)
}

type Config struct {
	Font      render.Font
	MIME      *mime.Database
	Load      func(context.Context, preview.Request) preview.Content
	Documents func(doc dochelper.Opening) *dochelper.Client
	ReadText  func(ctx context.Context, path string) (dochelper.ImageText, error)
	Bin       fileops.Bin
	Host      Host
}

type trashed struct {
	path string
	at   int
	undo *fileops.Undo
}

type commands struct {
	previous, next, copy, trash *widget.Action
	openWith                    *widget.ParamAction[widget.Boundser]
	loop, fullscreen            *widget.StateAction[bool]
	zooms                       zoomActions
}

type Viewer struct {
	host        Host
	bin         fileops.Bin
	opens       opens
	view        *preview.View
	canvas      *widget.ContextMenu
	doc         *document
	cmd         commands
	root        *widget.Box
	bar         *widget.Box
	previous    *widget.Button
	next        *widget.Button
	loop        *widget.ToggleButton
	openWith    *widget.Button
	copy        *widget.Button
	trash       *widget.Button
	files       Collection
	listing     *listing
	trashed     []trashed
	trashing    map[string]bool
	keys        map[app.Accel]func() bool
	whileTyping map[app.Accel]bool
}

func New(cfg Config) *Viewer {
	v := &Viewer{host: cfg.Host, bin: cfg.Bin, opens: newOpens(cfg.MIME), trashing: map[string]bool{}}
	view, err := preview.New(preview.Config{
		Font: cfg.Font, Class: "viewer", IconPx: iconPx, NameChars: nameChars, Placeholder: locale.T().Get("viewer-empty"),
		Autoplay: true, MIME: cfg.MIME, Invoke: cfg.Host.Invoke, Spawn: cfg.Host.Spawn, Load: cfg.Load,
		Sizing: preview.Filled, OnRender: v.rendered, ReadText: cfg.ReadText,
	})
	if err != nil {
		panic(err)
	}
	v.view = view
	v.canvas = widget.NewContextMenuAt(cfg.Font, view.Root(), v.canvasItems)
	v.cmd = commands{
		previous:   widget.NewAction("previous", func() { v.step(-1) }),
		next:       widget.NewAction("next", func() { v.step(1) }),
		openWith:   widget.NewParamAction("open-with", v.openWithApps),
		copy:       widget.NewAction("copy", v.copyPicture),
		trash:      widget.NewAction("trash", v.trashCurrent),
		loop:       widget.NewStateAction("loop", false, v.looped),
		fullscreen: widget.NewStateAction("fullscreen", false, v.setFullscreen),
		zooms:      newZoomActions(v.zoom),
	}
	th := widget.Current()
	v.bar = widget.NewBox(widget.Row, th.Spacing, th.Padding)
	v.bar.AddClass(css.Toolbar)
	v.previous = boundButton(previousIcon, "viewer-previous", v.cmd.previous)
	v.next = boundButton(nextIcon, "viewer-next", v.cmd.next)
	v.loop = widget.NewToggleButton(widget.NewThemeIcon(loopIcon, toolbarIconPx), 0, 0)
	label(v.loop, "viewer-loop")
	v.loop.BindAction(widget.Toggle(v.cmd.loop))
	v.openWith = toolButton(symbolic.Open, "viewer-open-with", nil)
	v.openWith.BindAction(v.cmd.openWith.Target(v.openWith))
	v.copy = boundButton(symbolic.Copy, "viewer-copy", v.cmd.copy)
	v.trash = boundButton(symbolic.Delete, "viewer-trash", v.cmd.trash)
	v.bar.Append(v.previous, false)
	v.bar.Append(v.next, false)
	v.bar.Append(widget.NewSpacer(0, 0), true)
	v.bar.Append(v.loop, false)
	v.bar.Append(v.openWith, false)
	v.bar.Append(v.copy, false)
	v.bar.Append(v.trash, false)
	v.doc = newDocument(cfg.Font, cfg.Host, cfg.Documents, v.documentItems)
	v.root = widget.NewBox(widget.Column, 0, 0)
	v.root.Append(v.canvas, true)
	v.root.Append(v.doc.root, true)
	v.root.Append(v.bar, false)
	v.keys = v.bindings()
	v.sync()
	return v
}

func (v *Viewer) fileItems() []widget.MenuItem {
	return []widget.MenuItem{
		actionItem("viewer-previous", v.cmd.previous),
		actionItem("viewer-next", v.cmd.next),
		widget.MenuSeparator(),
		checkItem("viewer-fullscreen", v.cmd.fullscreen, fullscreenKey),
		widget.MenuSeparator(),
		keyedItem("viewer-trash", v.cmd.trash, trashKey),
	}
}

func (v *Viewer) openWithItem(at widget.Point) widget.MenuItem {
	return actionItem("viewer-open-with", v.cmd.openWith.Target(widget.AtPoint(at)))
}

func (v *Viewer) pictureItems(at widget.Point) []widget.MenuItem {
	items := []widget.MenuItem{
		keyedItem("viewer-copy", v.cmd.copy, copyKey),
		v.openWithItem(at),
		widget.MenuSeparator(),
	}
	items = append(items, v.cmd.zooms.items()...)
	items = append(items, widget.MenuSeparator(), checkItem("viewer-loop", v.cmd.loop, loopKey), widget.MenuSeparator())
	return append(items, v.fileItems()...)
}

func (v *Viewer) documentItems(at widget.Point) []widget.MenuItem {
	items := append(v.doc.items(), widget.MenuSeparator(), v.openWithItem(at), widget.MenuSeparator())
	return append(items, v.fileItems()...)
}

func (v *Viewer) sync() {
	path, ok := v.files.Current()
	v.cmd.previous.SetEnabled(ok && !v.files.First())
	v.cmd.next.SetEnabled(ok && !v.files.Last())
	v.cmd.openWith.SetEnabled(ok)
	v.cmd.trash.SetEnabled(ok)
	v.cmd.copy.SetEnabled(ok && path == v.view.Path() && v.view.Renderer() == preview.Image)
	v.cmd.loop.SetEnabled(v.view.Stream() != nil)
	v.cmd.zooms.setEnabled(v.picture() != nil)
}

func (v *Viewer) canvasItems(at widget.Point) []widget.MenuItem {
	if _, ok := v.files.Current(); !ok {
		return nil
	}
	return v.pictureItems(at)
}

func (v *Viewer) openMenu() bool {
	c := v.canvas
	if v.doc.root.Visible() {
		c = v.doc.canvas
	}
	c.OpenContextMenu(centre(c))
	return true
}

type labelled interface {
	AddClass(names ...string)
	SetTooltip(s string)
	SetAccessibleName(name string)
}

func label(w labelled, id string) {
	text := locale.T().Get(id)
	w.AddClass(css.Flat)
	w.SetTooltip(text)
	w.SetAccessibleName(text)
}

func toolButton(icon, id string, click func()) *widget.Button {
	b := widget.NewButton(widget.NewThemeIcon(icon, toolbarIconPx), 0, 0)
	label(b, id)
	b.OnClick = click
	return b
}

func boundButton(icon, id string, a widget.Activatable) *widget.Button {
	b := toolButton(icon, id, nil)
	b.BindAction(a)
	return b
}

func (v *Viewer) Root() *widget.Box { return v.root }

func (v *Viewer) View() *preview.View { return v.view }

func (v *Viewer) Files() Collection { return v.files }

func (v *Viewer) Open(c Collection) {
	v.files = c
	v.listing = nil
	v.trashed = nil
	v.show()
}

func (v *Viewer) OpenPaths(paths []string) error {
	c, l, err := opening(paths)
	v.Open(c)
	if l == nil {
		return err
	}
	v.listing = l
	o := v.opens
	v.host.Spawn(func() {
		listed, err := l.collect(o)
		v.host.Invoke(func() { v.listed(l, listed, err) })
	})
	return err
}

func (v *Viewer) listed(l *listing, c Collection, err error) {
	if l != v.listing {
		return
	}
	v.listing = nil
	if err != nil {
		log.Printf("viewer: %v", err)
		return
	}
	if path, _ := v.files.Current(); path != l.opened {
		return
	}
	v.files = c
	v.show()
}

func (v *Viewer) Close() {
	v.view.Close()
	v.doc.Close()
}

func (v *Viewer) show() {
	path, ok := v.files.Current()
	if path != v.view.Path() || !ok {
		v.loop.SetVisible(false)
	}
	reading := ok && v.opens.document(path)
	v.canvas.SetVisible(!reading)
	switch {
	case reading:
		v.view.Close()
		v.doc.Open(path)
		v.host.SetTitle(filepath.Base(path))
	case ok:
		v.doc.Close()
		v.view.Show(path)
		v.host.SetTitle(filepath.Base(path))
	default:
		v.doc.Close()
		v.view.Close()
		v.host.SetTitle(locale.T().Get("viewer-empty"))
	}
	v.sync()
}

func (v *Viewer) rendered(preview.Renderer) {
	stream := v.view.Stream()
	v.loop.SetVisible(stream != nil)
	if stream != nil {
		stream.SetLoop(v.cmd.loop.State())
	}
	v.sync()
}

func (v *Viewer) step(delta int) bool {
	next, ok := v.files.Step(delta)
	if ok {
		v.files = next
		v.show()
	}
	return true
}

func (v *Viewer) jump(at int) bool {
	if next, ok := v.files.Jump(at); ok {
		v.files = next
		v.show()
	}
	return true
}

func (v *Viewer) looped(on bool) {
	if s := v.view.Stream(); s != nil {
		s.SetLoop(on)
	}
}

func (v *Viewer) openWithApps(anchor widget.Boundser) {
	if path, ok := v.files.Current(); ok {
		v.host.OpenWith(anchor, path)
	}
}

func (v *Viewer) toggleFullscreen() bool {
	widget.Toggle(v.cmd.fullscreen).Activate()
	return true
}

func (v *Viewer) setFullscreen(on bool) {
	v.bar.SetVisible(!on)
	v.host.SetFullscreen(on)
}

func (v *Viewer) trashCurrent() {
	path, ok := v.files.Current()
	if !ok || v.trashing[path] {
		return
	}
	v.trashing[path] = true
	bin := v.bin
	v.host.Spawn(func() {
		undo, err := fileops.Start(fileops.Trash{Bin: bin, Paths: []string{path}}, quiet{}).Wait()
		v.host.Invoke(func() { v.trashDone(path, undo, err) })
	})
}

func (v *Viewer) trashDone(path string, undo *fileops.Undo, err error) {
	delete(v.trashing, path)
	name := i18n.Str("name", filepath.Base(path))
	if err != nil {
		log.Printf("viewer: %v", err)
		v.host.Toast(locale.T().Get("viewer-trash-failed", name), nil)
		return
	}
	files, at, ok := v.files.Without(path)
	if !ok {
		return
	}
	v.files = files
	v.trashed = append(v.trashed, trashed{path: path, at: at, undo: undo})
	v.show()
	v.host.Toast(locale.T().Get("viewer-trashed", name), func() { v.restore(path) })
}

func (v *Viewer) undoTrash() bool {
	if len(v.trashed) == 0 {
		return false
	}
	v.restore(v.trashed[len(v.trashed)-1].path)
	return true
}

func (v *Viewer) restore(path string) {
	last := len(v.trashed) - 1
	if last < 0 || v.trashed[last].path != path {
		return
	}
	t := v.trashed[last]
	v.trashed = v.trashed[:last]
	v.host.Spawn(func() {
		_, err := fileops.Start(t.undo, quiet{}).Wait()
		v.host.Invoke(func() { v.restored(t, err) })
	})
}

func (v *Viewer) restored(t trashed, err error) {
	if err != nil {
		log.Printf("viewer: %v", err)
		v.host.Toast(locale.T().Get("viewer-restore-failed", i18n.Str("name", filepath.Base(t.path))), nil)
		return
	}
	v.files = v.files.With(t.path, t.at)
	v.show()
}

func (v *Viewer) copyPicture() {
	path, ok := v.files.Current()
	if !ok || v.view.Renderer() != preview.Image {
		return
	}
	v.host.Spawn(func() {
		content, err := pictureContent(path)
		v.host.Invoke(func() {
			if err == nil {
				err = v.host.Copy(content)
			}
			if err != nil {
				log.Printf("viewer: copy %s: %v", path, err)
				v.host.Toast(locale.T().Get("viewer-copy-failed"), nil)
				return
			}
			v.host.Toast(locale.T().Get("viewer-copied"), nil)
		})
	})
}

type quiet struct{}

func (quiet) Progress(fileops.Progress) {}

func (quiet) Resolve(fileops.Conflict) fileops.Resolution {
	return fileops.Resolution{Action: fileops.Skip}
}
