package compositor

import (
	"errors"
	"slices"

	"github.com/stubbedev/lys/wm/internal/backend"
	"github.com/stubbedev/lys/wm/internal/output"
	"github.com/stubbedev/lys/wm/internal/surface"
	"github.com/stubbedev/lys/wm/internal/wire"
)

type entered struct {
	s       *surface.Surface
	outputs []*output.Output
	held    heldForMain
}

type heldForMain struct {
	main, shownOn *output.Output
	shown         backend.Presentation
	kind          surface.PresentationKind
}

type enteredSurfaces struct {
	list []*entered
	of   map[*surface.Surface]*entered
}

func (es *enteredSurfaces) lookup(s *surface.Surface) *entered {
	return es.of[s]
}

func (es *enteredSurfaces) get(s *surface.Surface) *entered {
	if e := es.of[s]; e != nil {
		return e
	}
	if es.of == nil {
		es.of = map[*surface.Surface]*entered{}
	}
	e := &entered{s: s}
	es.of[s] = e
	es.list = append(es.list, e)
	return e
}

func (es *enteredSurfaces) forget(s *surface.Surface) {
	if _, ok := es.of[s]; !ok {
		return
	}
	delete(es.of, s)
	es.list = slices.DeleteFunc(es.list, func(e *entered) bool { return e.s == s })
}

func (c *Compositor) mainOf(e *entered) *output.Output {
	if e == nil {
		return nil
	}
	for _, x := range e.outputs {
		if c.drawing(x) {
			return x
		}
	}
	return nil
}

func (c *Compositor) presentsOn(s *surface.Surface, o *output.Output) bool {
	main := c.mainOf(c.entered.lookup(s))
	return main == nil || main == o
}

func (c *Compositor) presentSurface(s *surface.Surface, o *output.Output, p backend.Presentation, kind surface.PresentationKind) error {
	c.outputResources = o.AppendResources(c.outputResources[:0], s.Client())
	return s.Presented(c.outputResources, surface.Presentation{At: p.Time, Refresh: outputRefresh(o.Backend(), p), Variable: p.Variable, Seq: p.Seq, Kind: kind})
}

func (c *Compositor) presentedOn(o *output.Output, s *surface.Surface, p backend.Presentation, kind surface.PresentationKind) (held bool, err error) {
	e := c.entered.lookup(s)
	main := c.mainOf(e)
	if main == nil || main == o {
		if e != nil {
			e.held = heldForMain{}
		}
		return false, c.presentSurface(s, o, p, kind)
	}
	if !s.FeedbackLatched() || c.sceneOf(o).culled[s] {
		return false, nil
	}
	if e.held.main == nil {
		e.held = heldForMain{main: main, shownOn: o, shown: p, kind: kind}
	}
	return true, nil
}

func (c *Compositor) answerHeld() error {
	var errs []error
	for _, e := range c.entered.list {
		h := e.held
		if h.main == nil || h.main == c.mainOf(e) {
			continue
		}
		e.held = heldForMain{}
		errs = append(errs, c.presentSurface(e.s, h.shownOn, h.shown, h.kind), e.s.FrameDone(wire.Millis(h.shown.Time)))
	}
	return errors.Join(errs...)
}
