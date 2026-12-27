package vc1

import (
	"runtime"
	"sync"
	"sync/atomic"
)

// step is a pass over a picture that works on each part of it, a row of
// macroblocks or some columns, on its own.
type step func(p *picture, m *predictor, part int)

// worker runs steps on a goroutine of its own.
type worker struct {
	predictor predictor
	// run is the worker's part of the current step, made once so starting
	// it allocates nothing.
	run func()
}

// crew rebuilds pictures row by row on several goroutines.
type crew struct {
	workers []*worker
	wg      sync.WaitGroup
	next    atomic.Int64
	pic     *picture
	step    step
	parts   int
}

// rebuild makes a read picture's samples.
func (c *crew) rebuild(p *picture) {
	c.pic = p
	c.each((*picture).rebuildRow, p.mbh)
	if p.h.overlap != overlapNone {
		if p.h.coding != codedFrameInterlaced {
			c.each((*picture).smoothRow, p.mbh)
		}
		c.each((*picture).putRow, p.mbh)
	}
	switch {
	case !p.seq.loopFilter:
	case p.h.coding == codedFrameInterlaced:
		c.each((*picture).deblockInterlacedDown, (p.mbw+columnsPerStep-1)/columnsPerStep)
		c.each((*picture).deblockInterlacedAcross, p.mbh)
	default:
		c.each((*picture).deblockDown, p.mbh)
		if p.filtersWithin() {
			c.each((*picture).deblockWithin, p.mbh)
		}
		c.each((*picture).deblockAcross, p.mbh)
	}
}

// each runs a step on the parts from 0 to parts and returns once all are
// done.
func (c *crew) each(s step, parts int) {
	n := min(runtime.GOMAXPROCS(0), parts)
	for len(c.workers) < n {
		w := &worker{}
		w.run = func() {
			defer c.wg.Done()
			for {
				part := int(c.next.Add(1)) - 1
				if part >= c.parts {
					return
				}
				c.step(c.pic, &w.predictor, part)
			}
		}
		c.workers = append(c.workers, w)
	}
	c.step, c.parts = s, parts
	c.next.Store(0)
	c.wg.Add(n)
	for _, w := range c.workers[1:n] {
		go w.run()
	}
	c.workers[0].run()
	c.wg.Wait()
}
