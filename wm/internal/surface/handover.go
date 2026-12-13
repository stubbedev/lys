package surface

import (
	"errors"
	"fmt"
	"image"

	"golang.org/x/sys/unix"

	sw "github.com/stubbedev/lys/wm/internal/protocol/server/wayland"
	"github.com/stubbedev/lys/wm/internal/region"
	"github.com/stubbedev/lys/wm/internal/render"
	"github.com/stubbedev/lys/wm/internal/server"
	"github.com/stubbedev/lys/wm/internal/wire"
)

type HandoverRole interface {
	HandoverPrelude(s *server.Stream, res *sw.WlSurface) (commit bool, err error)
}

func (m *Manager) surfacesOf(c *server.Client) ([]*Surface, error) {
	var out []*Surface
	for _, r := range c.Objects() {
		res, ok := r.(*sw.WlSurface)
		if !ok {
			continue
		}
		s, err := From(res)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, nil
}

func request(st *server.Stream, id wire.ObjectID, name string, write func(*wire.Encoder)) error {
	e, err := st.Request(id, sw.WlSurfaceInterface, name)
	if err != nil {
		return err
	}
	if write != nil {
		write(e)
	}
	return e.End()
}

func (m *Manager) emit(c *server.Client, st *server.Stream) error {
	surfaces, err := m.surfacesOf(c)
	if err != nil {
		return err
	}
	done := map[*Surface]bool{}
	var visit func(s *Surface) error
	visit = func(s *Surface) error {
		if done[s] {
			return nil
		}
		done[s] = true
		for _, child := range s.pendingOrder {
			if child != s {
				if err := visit(child); err != nil {
					return err
				}
			}
		}
		return s.emitCurrent(st)
	}
	for _, s := range surfaces {
		if s.sub == nil || s.sub.parent == nil {
			if err := visit(s); err != nil {
				return err
			}
		}
	}
	for _, s := range surfaces {
		if err := visit(s); err != nil {
			return err
		}
	}
	for _, s := range surfaces {
		if err := s.emitUncommitted(st); err != nil {
			return err
		}
	}
	return nil
}

func (s *Surface) emitPlacement(st *server.Stream) error {
	for i, child := range s.pendingOrder {
		if child == s {
			continue
		}
		neighbour, op := s.pendingOrder[max(i-1, 0)], "place_above"
		if i == 0 {
			neighbour, op = s.pendingOrder[1], "place_below"
		}
		e, err := st.Request(child.sub.resource.Base().ID(), sw.WlSubsurfaceInterface, op)
		if err != nil {
			return err
		}
		e.Object(neighbour.resource.Base().ID())
		if err := e.End(); err != nil {
			return err
		}
	}
	return nil
}

func (s *Surface) emitCurrent(st *server.Stream) error {
	id := s.resource.Base().ID()
	if role, ok := s.role.(HandoverRole); ok {
		commit, err := role.HandoverPrelude(st, s.resource)
		if err != nil || !commit {
			return err
		}
	}
	if err := s.emitPlacement(st); err != nil {
		return err
	}
	if b := s.current.buffer; b != nil {
		r, err := s.rebuildShown(b)
		if err != nil {
			return fmt.Errorf("wl_surface@%d: %w", id, err)
		}
		buffer, err := s.bufferID(st, r)
		if err != nil {
			return fmt.Errorf("wl_surface@%d: %w", id, err)
		}
		if err := request(st, id, "attach", func(e *wire.Encoder) { e.Object(buffer); e.Int(0); e.Int(0) }); err != nil {
			return err
		}
		size := s.Size()
		if err := request(st, id, "damage", func(e *wire.Encoder) {
			e.Int(0)
			e.Int(0)
			e.Int(int32(size.X)) //nolint:gosec // a surface's size came from int32 arguments
			e.Int(int32(size.Y)) //nolint:gosec // a surface's size came from int32 arguments
		}); err != nil {
			return err
		}
	}
	if err := s.emitState(st, &s.current); err != nil {
		return err
	}
	for _, h := range s.hooks {
		if h.Handover != nil {
			if err := h.Handover(st); err != nil {
				return err
			}
		}
	}
	return request(st, id, "commit", nil)
}

func (s *Surface) emitState(st *server.Stream, state *state) error {
	id := s.resource.Base().ID()
	if state.scale > 1 || state.set&fieldScale != 0 {
		if err := request(st, id, "set_buffer_scale", func(e *wire.Encoder) { e.Int(state.scale) }); err != nil {
			return err
		}
	}
	if state.transform != render.Normal || state.set&fieldTransform != 0 {
		if err := request(st, id, "set_buffer_transform", func(e *wire.Encoder) { e.Uint(uint32(state.transform)) }); err != nil {
			return err
		}
	}
	if !state.opaque.Empty() || state.set&fieldOpaque != 0 {
		if err := emitRegion(st, id, "set_opaque_region", state.opaque); err != nil {
			return err
		}
	}
	if v, ok := state.input.get(); ok {
		if err := emitRegion(st, id, "set_input_region", v); err != nil {
			return err
		}
	} else if state.set&fieldInput != 0 {
		if err := request(st, id, "set_input_region", func(e *wire.Encoder) { e.Object(0) }); err != nil {
			return err
		}
	}
	return nil
}

func emitRegion(st *server.Stream, surface wire.ObjectID, op string, r region.Region) error {
	compositor, err := st.Global(sw.WlCompositorInterface)
	if err != nil {
		return err
	}
	tmp := st.Temp()
	e, err := st.Request(compositor, sw.WlCompositorInterface, "create_region")
	if err != nil {
		return err
	}
	e.Object(tmp)
	if err := e.End(); err != nil {
		return err
	}
	for _, b := range r.Rects() {
		e, err := st.Request(tmp, sw.WlRegionInterface, "add")
		if err != nil {
			return err
		}
		e.Int(int32(b.Min.X)) //nolint:gosec // a region's rectangles came from int32 arguments
		e.Int(int32(b.Min.Y)) //nolint:gosec // a region's rectangles came from int32 arguments
		e.Int(int32(b.Dx()))  //nolint:gosec // a region's rectangles came from int32 arguments
		e.Int(int32(b.Dy()))  //nolint:gosec // a region's rectangles came from int32 arguments
		if err := e.End(); err != nil {
			return err
		}
	}
	if err := request(st, surface, op, func(e *wire.Encoder) { e.Object(tmp) }); err != nil {
		return err
	}
	e, err = st.Request(tmp, sw.WlRegionInterface, "destroy")
	if err != nil {
		return err
	}
	return e.End()
}

type keptBuffer interface {
	Buffer
	ResourceID() (wire.ObjectID, bool)
	Held() bool
	Rebuild(st *server.Stream) (wire.ObjectID, error)
}

type ShownPixels interface {
	ShownPixels(s *Surface) (pix []byte, stride int, err error)
}

type rebuilt struct {
	buffer keptBuffer
	screen ShownPixels
}

func keptOf(b Buffer) (keptBuffer, bool, error) {
	k, ok := b.(keptBuffer)
	if !ok {
		return nil, false, fmt.Errorf("a %T buffer cannot be rebuilt", b)
	}
	_, alive := k.ResourceID()
	return k, alive || k.Held(), nil
}

func (s *Surface) rebuildShown(b Buffer) (rebuilt, error) {
	k, intact, err := keptOf(b)
	if err != nil || intact {
		return rebuilt{buffer: k}, err
	}
	screen, ok := s.manager.listener.(ShownPixels)
	if !ok {
		return rebuilt{}, errors.New("the client destroyed the buffer on screen, and only the renderer holds its pixels")
	}
	return rebuilt{buffer: k, screen: screen}, nil
}

func rebuildQueued(b Buffer) (rebuilt, error) {
	k, intact, err := keptOf(b)
	if err != nil {
		return rebuilt{}, err
	}
	if !intact {
		return rebuilt{}, errors.New("the client destroyed a buffer it had not shown yet, and its memory is no longer the buffer's")
	}
	return rebuilt{buffer: k}, nil
}

func (s *Surface) bufferID(st *server.Stream, r rebuilt) (wire.ObjectID, error) {
	if id, alive := r.buffer.ResourceID(); alive {
		return id, nil
	}
	if r.screen == nil {
		return r.buffer.Rebuild(st)
	}
	pix, stride, err := r.screen.ShownPixels(s)
	if err != nil {
		return 0, fmt.Errorf("read the pixels of the buffer its client destroyed: %w", err)
	}
	return emitPixels(st, r.buffer.Size(), pix, stride)
}

func emitPixels(st *server.Stream, size image.Point, pix []byte, stride int) (_ wire.ObjectID, err error) {
	fd, err := server.HandoverFile(0, pix)
	if err != nil {
		return 0, fmt.Errorf("the pixels of a destroyed buffer: %w", err)
	}
	defer func() { err = errors.Join(err, unix.Close(fd)) }()
	shm, err := st.Global(sw.WlShmInterface)
	if err != nil {
		return 0, err
	}
	pool, id := st.Temp(), st.Temp()
	e, err := st.Request(shm, sw.WlShmInterface, "create_pool")
	if err != nil {
		return 0, err
	}
	e.Object(pool)
	e.FD(fd)
	e.Int(int32(len(pix))) //nolint:gosec // a buffer's bytes fit the int32 its client gave
	if err := e.End(); err != nil {
		return 0, err
	}
	e, err = st.Request(pool, sw.WlShmPoolInterface, "create_buffer")
	if err != nil {
		return 0, err
	}
	e.Object(id)
	e.Int(0)
	e.Int(int32(size.X)) //nolint:gosec // a buffer's size came from int32 arguments
	e.Int(int32(size.Y)) //nolint:gosec // a buffer's size came from int32 arguments
	e.Int(int32(stride)) //nolint:gosec // a row of a buffer fits an int32
	e.Uint(uint32(sw.WlShmFormatArgb8888))
	return id, e.End()
}

func (s *Surface) emitUncommitted(st *server.Stream) error {
	id := s.resource.Base().ID()
	if s.cache != nil {
		if err := s.emitPending(st, id, &s.cache.state); err != nil {
			return err
		}
		if err := request(st, id, "commit", nil); err != nil {
			return err
		}
	}
	return s.emitPending(st, id, &s.pending)
}

func (s *Surface) emitPending(st *server.Stream, id wire.ObjectID, state *state) error {
	if state.set&fieldBuffer != 0 {
		var buffer wire.ObjectID
		if state.buffer != nil {
			r, err := rebuildQueued(state.buffer)
			if err == nil {
				buffer, err = s.bufferID(st, r)
			}
			if err != nil {
				return fmt.Errorf("wl_surface@%d: %w", id, err)
			}
		}
		if err := request(st, id, "attach", func(e *wire.Encoder) { e.Object(buffer); e.Int(0); e.Int(0) }); err != nil {
			return err
		}
	}
	if state.set&fieldOffset != 0 {
		if err := request(st, id, "offset", func(e *wire.Encoder) { e.Int(int32(state.offset.X)); e.Int(int32(state.offset.Y)) }); err != nil { //nolint:gosec // an offset came from int32 arguments
			return err
		}
	}
	for _, d := range [...]struct {
		op    string
		rects *region.Set
	}{{"damage", &state.damage}, {"damage_buffer", &state.bufferDamage}} {
		op := d.op
		for _, r := range d.rects.Rects() {
			if err := request(st, id, op, func(e *wire.Encoder) {
				e.Int(int32(r.Min.X)) //nolint:gosec // damage came from int32 arguments
				e.Int(int32(r.Min.Y)) //nolint:gosec // damage came from int32 arguments
				e.Int(int32(r.Dx()))  //nolint:gosec // damage came from int32 arguments
				e.Int(int32(r.Dy()))  //nolint:gosec // damage came from int32 arguments
			}); err != nil {
				return err
			}
		}
	}
	return s.emitState(st, state)
}

func (m *Manager) keepable(c *server.Client) string {
	surfaces, err := m.surfacesOf(c)
	if err != nil {
		return err.Error()
	}
	for _, s := range surfaces {
		if s.current.buffer == nil {
			continue
		}
		if _, err := s.rebuildShown(s.current.buffer); err != nil {
			return fmt.Sprintf("wl_surface@%d: %v", s.resource.Base().ID(), err)
		}
	}
	return ""
}

func (m *Manager) Busy() string {
	for _, c := range m.display.Clients() {
		surfaces, err := m.surfacesOf(c)
		if err != nil {
			return err.Error()
		}
		for _, s := range surfaces {
			if len(s.queue) > 0 {
				return fmt.Sprintf("wl_surface@%d of pid %d has a commit waiting", s.resource.Base().ID(), c.Creds().PID)
			}
		}
	}
	return ""
}

func (b *Backing) ResourceID() (wire.ObjectID, bool) {
	return b.resource.Base().ID(), !b.orphaned
}
