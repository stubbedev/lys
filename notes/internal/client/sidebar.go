package client

import (
	"path"
	"strings"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/keymap"
	"github.com/stubbedev/lys/desktop/shell/places"
	"github.com/stubbedev/lys/notes/internal/client/locale"
	"github.com/stubbedev/lys/ui/widget"
)

// placeLooks are the message and the icon of the places by their kinds; those
// with a Name go by that.
var placeLooks = [...]struct{ message, icon string }{
	PlaceAll:    {"notes-all", symbolic.FileText},
	PlaceToday:  {"notes-today", symbolic.CalendarClock},
	PlacePinned: {"notes-pinned-list", symbolic.Pin},
	PlaceFolder: {"notes-folders", symbolic.Folder},
	PlaceTag:    {"notes-tags", symbolic.Tag},
}

// title is what the place is called: a folder by its own name.
func (p Place) title() string {
	switch p.Kind {
	case PlaceFolder:
		return path.Base(p.Name)
	case PlaceTag:
		return "#" + p.Name
	default:
		return locale.T().Get(placeLooks[p.Kind].message)
	}
}

// sidebar has the folders and the tags.
type sidebar struct {
	*places.Places[Place]
	c *Client
}

func newSidebar(c *Client) *sidebar {
	s := &sidebar{c: c}
	s.Places = places.New(places.Config[Place]{
		Metrics: c.cfg.Metrics, Name: locale.T().Get("notes-places"),
		Show: func(p Place) {
			if p != c.place() {
				c.show(p)
			}
		},
		Activate: func() { c.panes.CloseSidebar() },
		Menu: func(at widget.Widget) []widget.MenuItem {
			return keymap.IconItems(c.cfg.Metrics, locale.T(), c, at, []action{newFolderAction}, []action{renameFolderAction, deleteFolderAction})
		},
		Takes: func(p Place, mimes []string) string {
			if c.dragged == nil || len(mimes) == 0 || p.Kind != PlaceFolder && p.Kind != PlaceAll {
				return ""
			}
			return mimes[0]
		},
		Drop: func(p Place, _ string, _ []byte) { c.move(c.dragged, p.Name) },
	})
	s.refresh()
	return s
}

func (s *sidebar) row(p Place, notes int64) places.Row[Place] {
	r := places.Row[Place]{Key: p, Icon: placeLooks[p.Kind].icon, Title: p.title()}
	if p.Kind >= PlaceFolder {
		r.Heading = locale.T().Get(placeLooks[p.Kind].message)
	}
	if p.Kind == PlaceFolder {
		r.Depth = strings.Count(p.Name, "/")
	}
	if notes > 0 {
		r.Count, r.Said = shelllocale.Desktop().Integer(notes), locale.T().Get("notes-count", i18n.Int("count", notes))
	}
	return r
}

// refresh shows the folders and the tags there are now. The window goes to all
// notes from a place that is gone.
func (s *sidebar) refresh() {
	rows := []places.Row[Place]{s.row(Place{}, 0), s.row(Place{Kind: PlaceToday}, 0), s.row(Place{Kind: PlacePinned}, 0)}
	for _, f := range s.c.folders {
		rows = append(rows, s.row(Place{Kind: PlaceFolder, Name: f.Path}, f.Notes))
	}
	for _, t := range s.c.tags {
		rows = append(rows, s.row(Place{Kind: PlaceTag, Name: t.Name}, t.Notes))
	}
	if s.Become(rows) && !s.Mark(s.c.place()) && s.c.folders != nil {
		s.c.show(Place{})
	}
}

// listedFolder is the folder that is listed, false for another place.
func (c *Client) listedFolder() (string, bool) {
	p := c.place()
	return p.Name, p.Kind == PlaceFolder
}

// anchor is the place that is listed, for a question about it.
func (s *sidebar) anchor() widget.Boundser {
	if at, ok := s.Chosen(); ok && s.c.panes.SidebarShows() {
		return at
	}
	return s.c.list.anchor()
}
