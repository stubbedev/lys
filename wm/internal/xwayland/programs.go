package xwayland

import (
	"maps"
	"slices"
	"strconv"
	"time"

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

type Program struct {
	Class Class
	Pid   int32
	Title string
}

func (c Program) String() string {
	name := c.Class.Class
	if name == "" {
		name = c.Class.Instance
	}
	if name == "" && c.Title != "" {
		name = strconv.Quote(c.Title)
	}
	if name == "" {
		name = "an unnamed X11 program"
	}
	if c.Pid > 0 {
		name += " (pid " + strconv.Itoa(int(c.Pid)) + ")"
	}
	return name
}

func (m *wm) hasPrograms() bool {
	for id := range m.windows {
		if m.ids.foreign(id) {
			return true
		}
	}
	return false
}

func (m *wm) programs() []Program {
	var owners []uint32
	byOwner := map[uint32]*Program{}
	for _, id := range slices.Sorted(maps.Keys(m.windows)) {
		if !m.ids.foreign(id) {
			continue
		}
		owner := m.ids.owner(id)
		c, ok := byOwner[owner]
		if !ok {
			c = &Program{}
			byOwner[owner] = c
			owners = append(owners, owner)
		}
		w := m.windows[id]
		if c.Class == (Class{}) {
			c.Class = w.props.class
		}
		if c.Pid == 0 {
			c.Pid = w.Pid()
		}
		if c.Title == "" {
			c.Title = w.props.title
		}
	}
	out := make([]Program, len(owners))
	for i, o := range owners {
		out[i] = *byOwner[o]
	}
	return out
}
