package filebrowser

import (
	"context"
	"errors"
	"fmt"
	"image"
	"slices"

	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/shell/preview"
	"github.com/stubbedev/lys/desktop/vfs"
	"github.com/stubbedev/lys/desktop/vfs/localcopy"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/shell/shell/quicklook"
	"github.com/stubbedev/lys/ui/widget"
)

// The preview pane's boxes in logical pixels, whose width the pane
// gives.
const paneImageH, paneTextH = 180, 260

// previewBoxes are the boxes a preview pane w wide shows pictures and text
// in: a wider pane shows a picture larger, up to a square.
func previewBoxes(w int) (img, text image.Point) {
	w = max(w-4*widget.Current().Padding, 1)
	return image.Pt(w, max(paneImageH, w)), image.Pt(w, paneTextH)
}

// newQuicklook is Quick Look over the browser's views: a preview of the
// selection in a window of its own, a document's pages scrolling,
// closed by Space and Escape, stepped through the view by the arrows
// (quicklookArrow), or through a selection of several files and shown
// as their index sheet, playing a video at once, opening the file in
// its default app from its Open button.
func (c *Browser) newQuicklook() *quicklook.QuickLook {
	return quicklook.New(quicklook.Deps{
		Windows: c.d.QuickLook, Invoke: c.d.Invoke, Spawn: c.offLoop.Go, Font: c.d.Font, MIME: c.d.MIME,
		Scale: func() float64 { return 1 }, Pages: true, OpenFile: c.d.OpenFile, Mail: c.d.Mail, ReadText: c.d.ReadText,
		Thumbnails: c.thumbnailer, ForgetImage: c.d.ForgetImage,
		Load: func(ctx context.Context, req preview.Request) preview.Content { return c.previewLoader(ctx, req) },
	})
}

// quicklookOpen reports Quick Look open, from the key that asked until
// its window went.
func (c *Browser) quicklookOpen() bool { return c.ui.ql.Shown() }

// quicklookKey handles a plain key while Quick Look shows: its own
// keys, then the arrows stepping through the view. It reports whether
// it handled the key.
func (c *Browser) quicklookKey(r *widget.Router, sym xkb.Keysym) bool {
	return c.quicklookOpen() && (c.ui.ql.View().Key(sym) || c.quicklookArrow(r.Focused() == c.focusView(), sym))
}

func (c *Browser) toggleQuicklook() {
	if c.quicklookOpen() {
		c.closeQuicklook()
		return
	}
	c.ui.ql.OpenSelection(c.selectedItems(), 0, quicklook.Look{Arrow: func(sym xkb.Keysym) { c.quicklookArrow(false, sym) }})
}

// selectedItems are the selected entries as Quick Look's items.
func (c *Browser) selectedItems() []quicklook.Item {
	sel := c.Selected()
	items := make([]quicklook.Item, len(sel))
	for i, e := range sel {
		items[i] = quicklook.Item{Path: e.Path}
	}
	return items
}

// closeQuicklook takes Quick Look down and lets go of what it showed.
func (c *Browser) closeQuicklook() { c.ui.ql.Close() }

// refreshPreview shows the selected entry in the previews showing, or
// says nothing is selected.
func (c *Browser) refreshPreview() {
	if c.ui == nil || !c.quicklookOpen() && !c.ui.preview.Visible() {
		return
	}
	e, ok := c.selected()
	if !ok {
		c.closeQuicklook()
		c.ui.pv.Close()
		return
	}
	items := c.selectedItems()
	shown := c.ui.ql.View().Path()
	c.ui.ql.ShowSelection(items, max(0, slices.IndexFunc(items, func(it quicklook.Item) bool { return it.Path == shown })))
	if c.ui.preview.Visible() {
		c.ui.pv.Show(e.Path)
	}
}

// remotePreviewMax is the largest file on a network location the
// previews fetch to show.
const remotePreviewMax = 256 << 20

// errNoCopies is a preview of a file on a network location without a
// cache to fetch it into.
var errNoCopies = errors.New("no cache keeps copies of files on network locations")

// newPreviewPane is the preview pane beside the file views, w wide,
// saying so while nothing is selected.
func (c *Browser) newPreviewPane() *preview.View {
	img, text := previewBoxes(c.look.previewW)
	v, err := preview.New(c.previewConfig(preview.Config{
		Class: "file-chooser-preview", NameChars: 22, Placeholder: shelllocale.T("file-chooser-no-selection"),
		Image: img, Text: text,
	}))
	if err != nil {
		panic(err)
	}
	return v
}

// previewConfig is cfg with what every preview of the chooser shares.
func (c *Browser) previewConfig(cfg preview.Config) preview.Config {
	cfg.Font, cfg.MIME, cfg.IconPx = c.d.Font, c.d.MIME, previewIconPx
	cfg.Invoke, cfg.Spawn = c.d.Invoke, c.offLoop.Go
	cfg.Load = func(ctx context.Context, req preview.Request) preview.Content { return c.previewLoader(ctx, req) }
	return cfg
}

// fetchRemote makes the file or folder at the network location loc
// readable for a preview: a file fetched into Copies, at most
// remotePreviewMax bytes, and a folder listed there; safe off the loop.
func (c *Browser) fetchRemote(ctx context.Context, loc string) (preview.Fetched, error) {
	fsys, p, err := c.mounts.Resolve(loc)
	if err != nil {
		return preview.Fetched{}, err
	}
	listCtx, cancel := context.WithTimeout(ctx, vfs.CallTimeout)
	defer cancel()
	info, err := fsys.Stat(listCtx, p)
	if err != nil {
		return preview.Fetched{}, err
	}
	if !info.IsDir {
		switch {
		case c.d.Copies == nil:
			return preview.Fetched{}, fmt.Errorf("preview %s: %w", loc, errNoCopies)
		case info.Size > remotePreviewMax:
			return preview.Fetched{}, fmt.Errorf("preview %s of %d bytes: past %d", loc, info.Size, remotePreviewMax)
		}
		local, err := c.d.Copies.Fetch(ctx, localcopy.Remote{FS: fsys, Path: p}, loc, info)
		return preview.Fetched{Local: local}, err
	}
	infos, err := fsys.ReadDir(listCtx, p)
	if err != nil {
		return preview.Fetched{}, err
	}
	l := &preview.Listed{Items: len(infos), Modified: info.Modified}
	for _, i := range infos {
		if i.IsDir {
			l.Partial = true
			continue
		}
		l.Bytes += i.Size
	}
	return preview.Fetched{Listed: l}, nil
}

// loadPreview finds out what to show of a file through the chooser's
// thumbnailer and pictures; safe off the loop.
func (c *Browser) loadPreview(ctx context.Context, req preview.Request) preview.Content {
	return preview.Load(ctx, preview.Sources{MIME: c.d.MIME, Thumbnails: c.thumbnailer, Fonts: c.d.Fonts, Pictures: c.pictures, Documents: c.d.Documents, Remote: c.fetchRemote}, req)
}

// closePreviews closes both previews, which lets go of what they show.
func (c *Browser) closePreviews() {
	if c.ui == nil {
		return
	}
	c.closeQuicklook()
	c.ui.pv.Close()
}

// quicklookArrow steps Quick Look through the active view on an arrow
// key, as the view's own arrows move: a row of the grid for Up and Down
// and one item for Left and Right, one item of the list for every
// arrow. The view takes the arrows it navigates itself while it holds
// the keyboard (viewFocused), so only the rest move it here. It reports
// whether sym is an arrow.
func (c *Browser) quicklookArrow(viewFocused bool, sym xkb.Keysym) bool {
	var grid, list widget.KeyAction
	switch sym {
	case xkb.KeyUp:
		grid, list = widget.KeyUp, widget.KeyUp
	case xkb.KeyDown:
		grid, list = widget.KeyDown, widget.KeyDown
	case xkb.KeyLeft:
		grid, list = widget.KeyLeft, widget.KeyUp
	case xkb.KeyRight:
		grid, list = widget.KeyRight, widget.KeyDown
	default:
		return false
	}
	if viewFocused && (c.s.view.grid || grid == list) {
		return true
	}
	if !c.s.view.grid {
		grid = list
	}
	c.activeView().KeyAction(grid, 0)
	return true
}
