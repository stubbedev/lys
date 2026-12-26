package settings

import (
	"context"
	"errors"
	"log"
	"path/filepath"
	"slices"
	"strings"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/mime"
	"github.com/stubbedev/lys/desktop/thumbnail"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/shell/service/wallpaper"
	"github.com/stubbedev/lys/ui/widget"
)

const (
	wallpaperTileW = 144
	wallpaperTileH = 90
)

var wallpaperGridRow rowOpt = func(r *rowSpec) {
	r.editor = func(k *kit, s valuePlace, _ config.FieldMeta) control { return newWallpaperGrid(k, slotOf[string](s)) }
}

func cachedThumb(thumbs *thumbnail.Thumbnailer, db *mime.Database) func(path string) wallpaperThumb {
	return func(path string) wallpaperThumb {
		img, err := thumbs.Image(context.Background(), path, db.TypeByName(path), thumbnail.LargePx)
		if err != nil {
			return wallpaperThumb{err: err}
		}
		return wallpaperThumb{img: img}
	}
}

type pictureListing struct {
	images []string
	err    error
}

// wallpaperGrid is the wallpaper's path in the card's control column, as
// every path row has it, over the pictures of the picker directories as
// a grid of tiles under the row's text.
type wallpaperGrid struct {
	onBox
	k        *kit
	slot     slot[string]
	path     *fileEditor
	under    *widget.Box
	grid     *widget.FlowBox
	note     *widget.Label
	problem  *inlineState
	thumbs   *thumbCache
	tiles    []*wallpaperTile
	pictures string
	unfound  error
	dirs     []string
	listed   bool
	closed   bool
}

func newWallpaperGrid(k *kit, s slot[string]) *wallpaperGrid {
	pictures, unfound := wallpaper.PicturesDir(xdg.OS)
	g := &wallpaperGrid{k: k, slot: s, pictures: pictures, unfound: unfound}
	g.root = rootBox{widget.NewBox(widget.Row, 0, 0), owned{g}}
	g.root.AddClass("wallpaper-grid")
	g.thumbs = newThumbCache(k, cachedThumb(thumbnail.New(thumbnail.Defaults(xdg.OS, k.mime)), k.mime), g.paintThumbs)
	g.path = newFileEditor(k, s)
	g.grid = widget.NewWrapBox(choiceCardGap, choiceCardGap, widget.JustifyStart)
	g.grid.SetAccessibleName(locale.T().Get("settings-wallpaper-grid"))
	g.note = k.note("")
	g.problem = k.inlineState()
	g.root.Append(g.path.widget(), false)
	g.under = gapBox(widget.Column)
	g.under.Append(g.grid, false)
	g.under.Append(g.note, false)
	g.under.Append(g.problem.widget(), false)
	g.refresh()
	return g
}

func (g *wallpaperGrid) fit() widget.ItemControlFit { return g.path.fit() }

func (g *wallpaperGrid) below() widget.Widget { return g.under }

func (*wallpaperGrid) quietHidden() {}

func (g *wallpaperGrid) close() {
	g.closed = true
	g.thumbs.close()
}

func (g *wallpaperGrid) current() string { return g.slot.shown() }

func (g *wallpaperGrid) refresh() {
	g.path.refresh()
	for _, tile := range g.tiles {
		tile.Invalidate()
	}
	dirs := g.k.store.svc.Config().Wallpaper.PickerDirs(g.pictures)
	if g.listed && slices.Equal(dirs, g.dirs) {
		return
	}
	g.dirs, g.listed = dirs, true
	async(g.k, func() pictureListing {
		images, err := wallpaper.PickerImages(dirs)
		return pictureListing{images: images, err: err}
	}, func(l pictureListing) {
		if g.closed || !slices.Equal(dirs, g.dirs) {
			return
		}
		g.show(l)
	})
}

func (g *wallpaperGrid) show(l pictureListing) {
	t := locale.T()
	g.grid.Clear()
	g.tiles = g.tiles[:0]
	for _, path := range l.images {
		tile := &wallpaperTile{g: g, path: path}
		tile.tile = newTile(tile, func() { g.choose(path) })
		g.tiles = append(g.tiles, tile)
		g.grid.Append(tile)
	}
	g.paintThumbs()
	g.grid.SetVisible(len(l.images) > 0)
	switch {
	case len(g.dirs) == 0:
		g.note.SetText(t.Get("settings-wallpaper-grid-no-folders"))
	case len(l.images) == 0:
		g.note.SetText(t.Get("settings-wallpaper-grid-empty", i18n.Str("folders", strings.Join(g.dirs, ", "))))
	}
	g.note.SetVisible(len(l.images) == 0)
	err := errors.Join(g.unfound, l.err)
	if err != nil {
		log.Printf("settings: %v", err)
	}
	g.problem.Result(t.Get("settings-wallpaper-grid-failed"), err)
}

func (g *wallpaperGrid) paintThumbs() {
	for _, tile := range g.tiles {
		tile.thumb = g.thumbs.get(tile.path)
		tile.SetAccessibleName(thumbName(filepath.Base(tile.path), tile.thumb))
		tile.Invalidate()
	}
}

func (g *wallpaperGrid) choose(path string) {
	g.slot.commit(g, path)
	g.refresh()
}

type wallpaperTile struct {
	tile
	g     *wallpaperGrid
	path  string
	thumb wallpaperThumb
}

func (w *wallpaperTile) Measure(axis widget.Axis, _ int) widget.Sizes {
	if axis == widget.Row {
		return widget.FixedSizes(wallpaperTileW)
	}
	return widget.FixedSizes(wallpaperTileH)
}

func (w *wallpaperTile) Paint(cv *render.Canvas) {
	th := widget.Current()
	b := w.Bounds()
	paintThumb(w.g.k, cv, b, w.thumb)
	corners := render.UniformCorners(tileRadius)
	switch {
	case w.path == w.g.current():
		cv.RoundedBorder(b, corners, render.UniformInsets(monitorRing), th.Accent)
	case widget.FocusVisible(w):
		cv.RoundedBorder(b, corners, render.UniformInsets(focusRing), th.Text)
	}
}
