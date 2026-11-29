package launcher

import (
	"context"
	"slices"
	"sync/atomic"

	"github.com/stubbedev/lys/desktop/mime"
	"github.com/stubbedev/lys/desktop/shell/preview"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/ui/app"

	engine "github.com/stubbedev/lys/shell/service/launcher"
	"github.com/stubbedev/lys/shell/shell/quicklook"
)

// quickLookable reports a row Quick Look shows: a file, or a picture
// the row loads, as a copied image is.
func quickLookable(p engine.Preview) bool {
	return p.Path != "" || (p.Load != nil && !p.LoadsText)
}

// lookOpener is Quick Look's Open: the file opens in its default app,
// then the session ends, so that app takes the keyboard. Nil without
// an opener, when Quick Look offers no Open.
func lookOpener(open func(path string), end func()) func(string) {
	if open == nil {
		return nil
	}
	return func(path string) {
		open(path)
		end()
	}
}

// quickLookShows is what the card shows.
type quickLookShows uint8

const (
	quickLookClosed quickLookShows = iota
	quickLookFile
	quickLookPicture
)

// quickLook is the launcher's Quick Look: the selected row's file, or
// its picture held in memory, as the shared preview shows them, in
// Quick Look's window over the launcher. The keys stay with the panel,
// which steps its rows underneath it.
type quickLook struct {
	look    *quicklook.QuickLook
	sources atomic.Pointer[preview.Sources]
	shows   quickLookShows
	// key is the row shown, as its session names rows.
	key any
	// gone runs once Quick Look's window went, however it went; nil
	// tells nobody.
	gone func()
}

// newQuickLook is Quick Look on windows, its sizes scaled by scale,
// opening a file through open.
func newQuickLook(windows *quicklook.Windows, font render.Font, scale float64, invoke, spawn func(func()), open func(string)) *quickLook {
	q := &quickLook{}
	q.look = quicklook.New(quicklook.Deps{
		Windows: windows, Invoke: invoke, Spawn: spawn, Font: font, MIME: mime.System(), OpenFile: open,
		Scale: func() float64 { return scale },
		Load: func(ctx context.Context, req preview.Request) preview.Content {
			return preview.Load(ctx, *q.sources.Load(), req)
		},
	})
	return q
}

// shown reports Quick Look showing.
func (q *quickLook) shown() bool { return q.shows != quickLookClosed }

// show shows the row key names, whose preview is p, through sources: a
// file, or a picture it loads, each as the shared preview shows them. A
// row Quick Look does not show closes it, and show reports false.
func (q *quickLook) show(_ context.Context, key any, p engine.Preview, sources preview.Sources) bool {
	if !q.look.Offered() {
		return false
	}
	switch {
	case p.Path != "":
		q.open(key, quickLookFile, sources, quicklook.Item{Path: p.Path})
	case p.Load != nil && !p.LoadsText:
		if q.shows == quickLookPicture && q.key == key {
			return true
		}
		q.open(key, quickLookPicture, sources, quicklook.Item{Picture: &preview.Memory{Read: p.Load}})
	default:
		q.close()
		return false
	}
	return true
}

// open shows it, the row key names, as shows, through sources.
func (q *quickLook) open(key any, shows quickLookShows, sources preview.Sources, it quicklook.Item) {
	q.sources.Store(&sources)
	q.shows, q.key = shows, key
	q.look.Open(it, quicklook.Look{Closed: q.closed})
}

// closed forgets the row shown once Quick Look's window went, and says
// so.
func (q *quickLook) closed() {
	q.shows, q.key = quickLookClosed, nil
	if q.gone != nil {
		q.gone()
	}
}

// close takes Quick Look down and lets go of what it showed.
func (q *quickLook) close() { q.look.Close() }

// quickLookKey is what a key does while Quick Look shows.
type quickLookKey uint8

const (
	quickLookPass quickLookKey = iota
	quickLookClose
	quickLookPrevious
	quickLookNext
)

// quickLookKeyFor is what press does while Quick Look shows: Escape,
// Space and the keys that open it close it, the arrows step the rows
// underneath, and every other key is the session's as ever.
func quickLookKeyFor(press app.Accel, toggles []app.Accel) quickLookKey {
	if slices.Contains(toggles, press) {
		return quickLookClose
	}
	if press.Mods != 0 {
		return quickLookPass
	}
	switch press.Sym {
	case xkb.KeyEscape, xkb.KeySpace:
		return quickLookClose
	case xkb.KeyUp, xkb.KeyLeft:
		return quickLookPrevious
	case xkb.KeyDown, xkb.KeyRight:
		return quickLookNext
	}
	return quickLookPass
}

// quickLookStep is the rows a step key moves.
func quickLookStep(k quickLookKey) int {
	if k == quickLookPrevious {
		return -1
	}
	return 1
}

// spaceAccel is a plain Space, which opens Quick Look in the search
// panel while its field is empty.
var spaceAccel = app.Accel{Sym: xkb.KeySpace}

// accelsFor are the keys table binds to action.
func accelsFor(table []keyBinding, action keyAction) []app.Accel {
	var out []app.Accel
	for _, b := range table {
		if b.action == action {
			out = append(out, b.accel)
		}
	}
	return out
}
