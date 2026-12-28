package filebrowser

import (
	"github.com/stubbedev/lys/shell/internal/thumbset"
)

// defaultThumbBudget is the most bytes of thumbnails a browse keeps of
// the folder it shows: well over a screen of them at any scale.
const defaultThumbBudget = 64 << 20

const thumbClass = "file-chooser-thumb"

// newThumbs is the thumbnails of the folder dir, holding at most
// thumbBudget bytes, made by the browser's thumbnailer for the rows of
// the active view in view.
func (c *Browser) newThumbs(dir string) *thumbset.Set {
	c.thumbsDir = dir
	return thumbset.New(thumbset.Deps{
		Thumbnailer: c.thumbnailer, Invoke: c.d.Invoke, Work: &c.thumbWork, ForgetImage: c.d.ForgetImage, Class: thumbClass,
		Spawn:    func(fn func()) { c.spawnThumb(fn) },
		Shown:    c.shownThumbs,
		DevicePx: c.thumbPx,
	}, c.thumbBudget)
}

// showThumbsOf makes dir the folder whose thumbnails the browse keeps,
// freeing those of the folder before.
func (c *Browser) showThumbsOf(dir string) {
	if c.thumbsDir == dir {
		return
	}
	c.thumbs.Release()
	c.thumbs = c.newThumbs(dir)
}

// shownThumbs are the thumbnail keys of the active view's rows in
// view, top to bottom; nil while it shows none.
func (c *Browser) shownThumbs() []thumbset.Key {
	px := rowIconPx
	if c.s.view.grid {
		px = c.look.icon
	}
	return thumbset.InView(c.activeView(), func(i int) (thumbset.Key, bool) {
		if i < 0 || i >= len(c.s.entries) {
			return thumbset.Key{}, false
		}
		return thumbset.Key{Path: c.s.entries[i].Path, Px: px}, true
	})
}

func (c *Browser) thumbPx(px int) int { return thumbset.DevicePx(c.activeView(), px) }
