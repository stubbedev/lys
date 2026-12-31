package client

import (
	"context"
	"image"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/iconpicker"
	"github.com/stubbedev/lys/desktop/shell/keymap"
	"github.com/stubbedev/lys/desktop/shell/listrows"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/lru"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/notes/internal/client/editing"
	"github.com/stubbedev/lys/notes/internal/client/locale"
	"github.com/stubbedev/lys/notes/notesapi"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/transfer"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

const (
	pageSize = 60
	// pageAhead is how near its end the list is when it reads on.
	pageAhead = 15
	// foundLimit is how many notes a search shows.
	foundLimit = 300
	// thumbsKept is how many bytes of pictures the list keeps.
	thumbsKept = 16 << 20

	excerptLines = 2
)

// listed is a note as the list shows it.
type listed struct {
	notesapi.Entry
	// foldered is that it says which folder it is in.
	foldered bool
}

// listing are entries as the list shows them for q.
func listing(q listrows.Query[Place], entries []notesapi.Entry) []listed {
	out := make([]listed, len(entries))
	for i, e := range entries {
		out[i] = listed{Entry: e, foldered: e.ID.Folder() != "" && (q.Words != "" || q.Place.Kind != PlaceFolder)}
	}
	return out
}

type thumbKey struct {
	path     string
	modified int64
}

type noteList struct {
	c      *Client
	root   *widget.Box
	list   *widget.List
	rows   *listrows.Rows[Place, listed, notesapi.ID]
	scroll *widget.Overlay
	empty  *widget.Box
	title  *widget.Label
	search *widget.SearchEntry
	// searchKeys is around search.
	searchKeys *searchField
	instead    *widgets.Instead
	side       *widget.Button
	add        *widget.Button

	// at is what was asked for last. The list shows the last answer until there
	// is one to it.
	at listrows.Query[Place]
	// gen counts the queries, so that an answer to one that was left is dropped.
	gen int
	// read is that the list shows an answer to at, done that it had the last
	// note, and unread why there was none.
	read, done bool
	unread     error
	// reading is that the notes are being read, and again that they changed
	// meanwhile.
	reading, again bool
	// says is what stands in the place of an empty list.
	says emptiness
	// left is where the note was that is being deleted, for the one after it to
	// be shown, and -1 for none.
	left int
	// telling is set while the list is told what is selected, rather than tells
	// it.
	telling bool
	// thumbs are the pictures in the list, nil for one that cannot be read, and
	// wanted those that are being.
	thumbs *lru.Cache[thumbKey, image.Image]
	wanted map[thumbKey]bool
}

func keysOf(rows []listed) []notesapi.ID {
	out := make([]notesapi.ID, len(rows))
	for i, e := range rows {
		out[i] = e.ID
	}
	return out
}

func newNoteList(c *Client) *noteList {
	cfg, t := c.cfg, locale.T()
	l := &noteList{c: c, left: -1, thumbs: lru.New[thumbKey, image.Image](thumbsKept), wanted: map[thumbKey]bool{}}
	l.rows, l.list = listrows.New[Place](keysOf, l.row)
	l.rows.ReadOn(pageAhead, func() { cfg.Host.Invoke(l.more) })
	l.list.SetVariedHeights(true)
	l.list.AddClass("notes-list")
	l.list.SetAccessibleName(t.Get("notes-list"))
	l.list.SetSelectionMode(widget.SelectionBrowse)
	l.list.OnSelect = func(int) {
		if e, ok := l.rows.Selected(); ok && !l.telling {
			c.page.open(e.ID)
		}
	}
	l.list.OnActivate = func(int) {
		if e, ok := l.rows.Selected(); ok {
			c.Open(e.ID)
		}
	}
	l.list.OnPointer = func(row int, e widget.PointerEvent) bool {
		if e.Button != evdev.BTNRight {
			return false
		}
		if row >= 0 && row != l.list.Selected() {
			l.list.Select(row)
		}
		return row < 0
	}
	l.list.DragContent = l.drag
	l.scroll = widgets.ScrolledList(l.list, widget.NewContextMenu(cfg.Font, l.list, keymap.IconItems(cfg.Metrics, t, c, l.list,
		[]action{pinAction, smallAction}, []action{moveAction}, []action{deleteAction})...))
	l.empty = widget.NewBox(widget.Column, 0, 0)

	l.side = c.iconButton(sidebarAction)
	l.title = widget.NewLabel(cfg.Face(styling.Title), "", 0)
	l.title.AddClass("pane-title")
	l.title.SetEllipsize(widget.EllipsizeEnd)
	bar := c.toolbar()
	bar.AppendAligned(l.side, false, widget.AlignCenter)
	bar.AppendAligned(l.title, true, widget.AlignCenter)
	l.add = c.iconButton(newAction)
	bar.AppendAligned(l.add, false, widget.AlignCenter)
	l.search = widget.NewSearchEntry(cfg.Face(styling.Body), t.Get("notes-search"))
	l.search.SetAccessibleName(t.Get("notes-search"))
	l.search.SetTooltip(searchAction.Tooltip(t))
	l.search.OnSearchChanged = l.find
	l.searchKeys = &searchField{Box: widget.NewBox(widget.Row, 0, 0).Append(l.search, true), l: l}
	pad := cfg.Space(tokens.SpaceSM)
	l.searchKeys.SetPadding(render.Insets{Top: pad, Right: pad, Bottom: cfg.Space(tokens.SpaceXS), Left: pad})
	l.instead = widgets.NewInstead(cfg.Metrics)
	l.root = widget.NewBox(widget.Column, 0, 0)
	l.root.AddClass("notes-list-pane")
	l.root.Append(bar, false)
	l.root.Append(l.searchKeys, false)
	l.root.Append(l.instead, false)
	l.root.Append(l.scroll, true)
	l.root.Append(l.empty, true)
	l.settle()
	return l
}

// searchField goes from the search to what it found by the keys that would.
type searchField struct {
	*widget.Box
	l *noteList
}

// InterceptKey implements widget.KeyInterceptor.
func (f *searchField) InterceptKey(_ widget.Widget, a widget.KeyAction, _ widget.Mods) bool {
	switch a {
	case widget.KeyDown, widget.KeyEnter:
		if !f.l.read || len(f.l.rows.All()) == 0 {
			return true
		}
		if _, any := f.l.rows.Selected(); !any {
			f.l.list.Select(0)
		}
		f.l.c.focus(f.l.list)
		return true
	}
	return false
}

// show lists the notes of p.
func (l *noteList) show(p Place) {
	l.search.SetText("")
	l.ask(listrows.Query[Place]{Place: p})
}

func (l *noteList) find(words string) {
	if words = strings.TrimSpace(words); words != l.at.Words {
		l.ask(listrows.Query[Place]{Place: l.at.Place, Words: words})
	}
}

func (l *noteList) ask(q listrows.Query[Place]) {
	l.at = q
	l.gen++
	l.read, l.done, l.reading, l.again, l.unread = false, false, false, false, nil
	title := q.Place.title()
	if q.Words != "" {
		title = locale.T().Get("notes-found")
	}
	l.title.SetText(title)
	l.refresh()
}

// refresh reads again as much as there is of the answer, a page at least.
func (l *noteList) refresh() {
	if l.reading {
		l.again = true
		return
	}
	covering := pageSize
	if l.read {
		covering = max(covering, len(l.rows.All()))
	}
	l.reading = true
	gen, q, service, now := l.gen, l.at, l.c.cfg.Service, l.c.cfg.now()
	ask(l.c, func(ctx context.Context) (notesapi.Found, error) {
		if q.Words != "" {
			return service.Find(ctx, q.Words, foundLimit)
		}
		var all []notesapi.Entry
		for after := (notesapi.Place{}); len(all) < covering; after = all[len(all)-1].Place() {
			want := min(covering-len(all), notesapi.MaxEntries)
			some, err := service.List(ctx, q.Place.view(now), after, uint32(want)) //nolint:gosec // from 1 to notesapi.MaxEntries
			if err != nil {
				return notesapi.Found{}, err
			}
			all = append(all, some...)
			if len(some) < want {
				break
			}
		}
		return notesapi.Found{Entries: all}, nil
	}, func(found notesapi.Found, err error) {
		if gen != l.gen {
			return
		}
		l.reading, l.unread = false, err
		if err != nil {
			l.c.cfg.Log.Printf("notes: %v", err)
			if !l.read {
				l.instead.Tell("")
				l.hold(nil)
			}
			l.settle()
			return
		}
		l.read, l.done = true, q.Words != "" || len(found.Entries) < covering
		l.instead.Tell(found.Instead)
		l.become(found.Entries)
		if l.again {
			l.again = false
			l.refresh()
		}
	})
}

// more reads on from the last note.
func (l *noteList) more() {
	rows := l.rows.All()
	if l.reading || l.done || !l.read || len(rows) == 0 {
		return
	}
	l.reading = true
	gen, view, after := l.gen, l.at.Place.view(l.c.cfg.now()), rows[len(rows)-1].Place()
	ask(l.c, func(ctx context.Context) ([]notesapi.Entry, error) {
		return l.c.cfg.Service.List(ctx, view, after, pageSize)
	}, func(entries []notesapi.Entry, err error) {
		if gen != l.gen {
			return
		}
		l.reading = false
		if err != nil {
			l.done = true
			l.c.failed(locale.T().Get("notes-read-failed"), err, func() { l.done = false; l.more() })
			return
		}
		l.done = len(entries) < pageSize
		if l.again {
			l.again = false
			l.refresh()
			return
		}
		all := make([]notesapi.Entry, 0, len(rows)+len(entries))
		for _, r := range rows {
			all = append(all, r.Entry)
		}
		l.become(append(all, entries...))
	})
}

// become shows entries, with the note that is open selected.
func (l *noteList) become(entries []notesapi.Entry) {
	l.hold(entries)
	l.settle()
	l.mark()
	l.c.page.Renamed()
}

// hold has the rows be entries, the answer to what was asked.
func (l *noteList) hold(entries []notesapi.Entry) {
	l.telling = true
	l.rows.Answer(l.at, listing(l.at, entries))
	l.telling = false
}

// mark selects the note that is open. Where none is, or it was deleted here,
// the one that is in its place is opened.
func (l *noteList) mark() {
	rows := l.rows.All()
	switch {
	case l.markOpen():
	case l.left >= 0:
		next := l.left
		l.left = -1
		if len(rows) == 0 {
			l.c.page.clear()
			return
		}
		l.list.Select(min(next, len(rows)-1))
	case l.c.page.vacant() && len(rows) > 0 && l.at.Words == "":
		l.list.Select(0)
	default:
		l.telling = true
		l.list.UnselectAll()
		l.telling = false
	}
}

// markOpen selects the note that is open, false for one that is not listed.
func (l *noteList) markOpen() bool {
	open := l.c.page.id()
	at := slices.IndexFunc(l.rows.All(), func(e listed) bool { return e.ID == open })
	if at < 0 {
		return false
	}
	l.telling = true
	if at != l.list.Selected() {
		l.list.Select(at)
	}
	l.telling = false
	return true
}

// entry is what the list has of a note, false for one it does not.
func (l *noteList) entry(id notesapi.ID) (notesapi.Entry, bool) {
	e, ok := l.rows.At(slices.IndexFunc(l.rows.All(), func(e listed) bool { return e.ID == id }))
	return e.Entry, ok
}

// leave has the note after id open once id is gone.
func (l *noteList) leave(id notesapi.ID) {
	l.left = slices.IndexFunc(l.rows.All(), func(e listed) bool { return e.ID == id })
}

// stay has the note open that was left, as it is still there.
func (l *noteList) stay() { l.left = -1 }

func (l *noteList) settle() {
	shows := len(l.rows.All()) > 0
	l.scroll.SetVisible(shows)
	l.empty.SetVisible(!shows)
	if shows {
		return
	}
	says := l.nothing()
	if says == l.says {
		return
	}
	l.says = says
	l.empty.Clear()
	if says == (emptiness{}) {
		return
	}
	state := widgets.EmptyState(l.c.cfg.Face(styling.Body), says.icon, says.title, says.detail)
	if next, offered := stepOf(says.next); offered {
		state.SetChild(widgets.WordedButton(l.c.cfg.Face(styling.Body), next.icon, locale.T().Get(says.next), func() { next.do(l.c) }))
	}
	l.empty.Append(state, true)
}

// step is what there is to do about an empty list.
type step struct {
	icon string
	do   func(*Client)
}

// stepOf is the step of a name, false for none.
func stepOf(name string) (step, bool) {
	switch name {
	case newName:
		return step{icon: symbolic.SquarePen, do: func(c *Client) { c.Write("") }}, true
	case readAgainName:
		return step{icon: symbolic.RefreshCw, do: (*Client).Changed}, true
	default:
		return step{}, false
	}
}

// emptiness is what an empty list says, and the name of the step to take about
// it, "" for none.
type emptiness struct{ icon, title, detail, next string }

func (l *noteList) nothing() emptiness {
	t, icon := locale.T(), placeLooks[l.at.Place.Kind].icon
	says := func(title, next string, args ...i18n.Arg) emptiness {
		return emptiness{icon: icon, title: t.Get(title), detail: t.Get(title+"-detail", args...), next: next}
	}
	switch {
	case l.unread != nil:
		return says("notes-read-failed", readAgainName)
	case !l.read:
		return emptiness{}
	case l.at.Words != "":
		return says("notes-nothing-found", "")
	}
	switch l.at.Place.Kind {
	case PlaceToday:
		return says("notes-none-today", newName)
	case PlacePinned:
		return says("notes-none-pinned", "", i18n.Str("key", pinKeys[0].Label()))
	case PlaceTag:
		return says("notes-none-tagged", "")
	case PlaceFolder:
		return says("notes-none-in-folder", newName)
	default:
		return says("notes-none", newName)
	}
}

func (l *noteList) drag(rows []int) *widget.DragContent {
	var ids []notesapi.ID
	var files []string
	for _, i := range rows {
		if e, ok := l.rows.At(i); ok {
			ids, files = append(ids, e.ID), append(files, transfer.FileURI(e.Path))
		}
	}
	if len(ids) == 0 {
		return nil
	}
	l.c.dragged = ids
	return &widget.DragContent{Content: transfer.URIs(files...), OnDone: func(transfer.Action) { l.c.dragged = nil }}
}

func (l *noteList) row(e listed) widget.Widget {
	cfg := l.c.cfg
	name := editing.Called(e.Title)
	when := shelllocale.Desktop().Recent(time.Unix(0, e.Modified).In(cfg.Zone), cfg.now())
	title := widget.NewLabel(cfg.Face(styling.Body), name, 0)
	title.SetEllipsize(widget.EllipsizeEnd)
	title.AddClass(css.Heading)
	top := widget.NewBox(widget.Row, cfg.Space(tokens.SpaceXS), 0)
	if icon := iconpicker.Show(cfg.Metrics, e.Icon, int(cfg.IconPx())); icon != nil {
		top.AppendAligned(icon, false, widget.AlignCenter)
	}
	top.AppendAligned(title, true, widget.AlignCenter)
	said := []string{name}
	if e.Pinned {
		pin := cfg.Icon(symbolic.Pin)
		pin.AddClass("notes-pin")
		top.AppendAligned(pin, false, widget.AlignCenter)
		said = append(said, locale.T().Get("notes-is-pinned"))
	}
	date := widget.NewLabel(cfg.Face(styling.Caption), when, 0)
	date.AddClass(css.Caption, css.DimLabel, css.Numeric)
	top.AppendAligned(date, false, widget.AlignCenter)
	said = append(said, when)
	excerpt := strings.Join(strings.Fields(e.Excerpt), " ")
	if excerpt == "" {
		excerpt = locale.T().Get("notes-no-more-text")
	}
	lines := widget.NewLabel(cfg.Face(styling.Caption), excerpt, 0)
	lines.SetWrap(true)
	lines.SetMaxLines(excerptLines)
	lines.SetEllipsize(widget.EllipsizeEnd)
	lines.AddClass(css.Caption, css.DimLabel)
	text := widget.NewBox(widget.Column, cfg.Space(tokens.Space2XS), 0)
	text.Append(lines, false)
	if e.foldered {
		in := e.ID.Folder()
		name := widget.NewLabel(cfg.Face(styling.Caption), in, 0)
		name.SetEllipsize(widget.EllipsizeEnd)
		name.AddClass(css.Caption)
		folder := widget.NewBox(widget.Row, cfg.Space(tokens.SpaceXS), 0)
		folder.AddClass("notes-in-folder")
		folder.AppendAligned(cfg.Icon(symbolic.Folder), false, widget.AlignCenter)
		folder.AppendAligned(name, true, widget.AlignCenter)
		text.Append(folder, false)
		said = append(said, in)
	}
	under := widget.NewBox(widget.Row, cfg.Space(tokens.SpaceSM), 0)
	under.Append(text, true)
	if picture := l.picture(e.Entry); picture != nil {
		under.AppendAligned(picture, false, widget.AlignStart)
	}
	row := widget.NewBox(widget.Column, cfg.Space(tokens.Space2XS), cfg.Space(tokens.SpaceSM))
	row.AddClass("notes-row")
	row.Append(top, false)
	row.Append(under, false)
	row.SetAccessibleName(strings.Join(said, ", "))
	return row
}

// picture is the first picture of a note, or its room while it is being read,
// nil for none.
func (l *noteList) picture(e notesapi.Entry) widget.Widget {
	img, reading := l.thumb(e)
	side := l.c.cfg.Px(thumbSide)
	switch {
	case reading:
		return widget.NewSpacer(side, side)
	case img == nil:
		return nil
	}
	picture := widget.NewImage(img)
	picture.SetScale(widget.ImageCover)
	widgets.Pin(picture, side, side)
	picture.AddClass("notes-thumb")
	return picture
}

// thumb is the first picture of a note, nil for none and while it is being read.
func (l *noteList) thumb(e notesapi.Entry) (img image.Image, reading bool) {
	file, beside := e.ID.Beside(e.Picture)
	if !beside {
		return nil, false
	}
	cfg := l.c.cfg
	key := thumbKey{path: filepath.Join(strings.TrimSuffix(e.Path, string(e.ID)), file), modified: e.Modified}
	if img, known := l.thumbs.Get(key); known {
		return img, false
	}
	if l.wanted[key] {
		return nil, true
	}
	l.wanted[key] = true
	ask(l.c, func(context.Context) (image.Image, error) {
		data, err := cfg.ReadFile(key.path)
		if err != nil {
			return nil, err
		}
		return render.DecodePreview(data, 2*cfg.Px(thumbSide))
	}, func(img image.Image, err error) {
		delete(l.wanted, key)
		if err != nil {
			cfg.Log.Printf("notes: the picture %s in the list: %v", key.path, err)
			l.thumbs.Put(key, nil, 1)
		} else {
			b := img.Bounds()
			l.thumbs.Put(key, img, 4*b.Dx()*b.Dy())
		}
		l.list.RowsChanged(func(i int) bool {
			at, ok := l.rows.At(i)
			return ok && at.ID == e.ID
		})
	})
	return nil, true
}

// anchor is the note that is selected, for a question about it.
func (l *noteList) anchor() widget.Boundser {
	if at, ok := l.list.ItemBounds(l.list.Selected()); ok && l.c.panes.ListShows() {
		return app.AnchorRect(at)
	}
	return l.c.page.anchor()
}
