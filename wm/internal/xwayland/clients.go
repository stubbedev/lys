package xwayland

import (
	"maps"
	"slices"
	"time"

	"github.com/stubbedev/lys/wm/internal/xres"
	"github.com/stubbedev/lys/wm/third_party/xgb/xproto"
)

const IdleGrace = 10 * time.Second

type idSpace struct {
	base, mask uint32
}

func (s idSpace) owner(id xproto.Window) uint32 {
	return uint32(id) &^ s.mask
}

func (s idSpace) foreign(id xproto.Window) bool {
	owner := s.owner(id)
	return owner != 0 && owner != s.base
}

// foreign reports a window another X client owns, leaving out the window
// manager's own windows, including those retained from earlier lys-wm
// processes.
func (m *wm) foreign(id xproto.Window) bool {
	return m.ids.foreign(id) && !slices.Contains(m.retained, m.ids.owner(id))
}

type Client struct {
	Pid    int32
	Window bool
	Class  Class
	Title  string
}

func (m *wm) foreignClients(connected []xres.Client) []Client {
	named := map[uint32]*Client{}
	for _, id := range slices.Sorted(maps.Keys(m.windows)) {
		if !m.foreign(id) {
			continue
		}
		owner := m.ids.owner(id)
		c, ok := named[owner]
		if !ok {
			c = &Client{Window: true}
			named[owner] = c
		}
		w := m.windows[id]
		if c.Class == (Class{}) {
			c.Class = w.props.class
		}
		if c.Title == "" {
			c.Title = w.props.title
		}
		if c.Pid == 0 {
			c.Pid = w.Pid()
		}
	}
	var out []Client
	for _, x := range connected {
		if x.Base == 0 || x.Base == m.ids.base || slices.Contains(m.retained, x.Base) {
			continue
		}
		c := Client{Pid: x.Pid}
		if w, ok := named[x.Base]; ok {
			c = *w
			if x.Pid != 0 {
				c.Pid = x.Pid
			}
		}
		out = append(out, c)
	}
	return out
}
