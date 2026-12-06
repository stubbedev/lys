package vulkan

import (
	"fmt"
	"slices"

	lgpu "github.com/stubbedev/lys/lib/gpu"

	"github.com/stubbedev/lys/wm/internal/render"
)

const maxSpareStagings = 2

type staging struct {
	r *Renderer
	m *lgpu.HostMemory
	h *lgpu.HostBuffer
	n int
}

func (s *staging) Bytes() []byte {
	return s.m.Bytes()[:s.n]
}

func (s *staging) Release() error {
	r := s.r
	if r.closed || len(r.spare) >= maxSpareStagings {
		return s.close()
	}
	r.spare = append(r.spare, s)
	return nil
}

func (s *staging) close() error {
	delete(s.r.stagings, s)
	if s.h != nil {
		s.h.Close()
		s.h = nil
	}
	return s.m.Close()
}

func (s *staging) imported() (*lgpu.HostBuffer, error) {
	if s.h != nil {
		return s.h, nil
	}
	h, err := s.r.d.ImportHostMemory(s.m)
	if err != nil {
		return nil, s.r.note(fmt.Errorf("vulkan: import a %d-byte staging: %w", len(s.m.Bytes()), err))
	}
	s.h = h
	return h, nil
}

func (s *staging) idle() (bool, error) {
	if s.h == nil {
		return true, nil
	}
	idle, err := s.h.Idle()
	if err != nil {
		return false, s.r.note(err)
	}
	return idle, nil
}

func (r *Renderer) Stage(n int) (render.Staging, error) {
	if n <= 0 {
		return nil, fmt.Errorf("vulkan: a staging of %d bytes", n)
	}
	for i, s := range r.spare {
		if len(s.m.Bytes()) < n {
			continue
		}
		idle, err := s.idle()
		if err != nil {
			return nil, err
		}
		if !idle && r.lost == nil {
			continue
		}
		r.spare = slices.Delete(r.spare, i, i+1)
		s.n = n
		return s, nil
	}
	m, err := lgpu.NewHostMemory(n)
	if err != nil {
		return nil, fmt.Errorf("vulkan: a %d-byte staging: %w", n, err)
	}
	s := &staging{r: r, m: m, n: n}
	r.stagings[s] = struct{}{}
	return s, nil
}
