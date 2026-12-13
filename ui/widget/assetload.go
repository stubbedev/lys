package widget

import (
	"slices"
	"sync"
	"time"

	"github.com/stubbedev/lys/lib/assetfile"
	"github.com/stubbedev/lys/lib/icons"
	"github.com/stubbedev/lys/lib/render"

	"github.com/stubbedev/lys/ui/internal/style"
)

const maxAssetQueue = 1024

type assetJob struct {
	key     any
	load    func()
	release func()
	waiters []assetWaiter
}

func (j *assetJob) unhold() {
	if j.release != nil {
		j.release()
	}
}

type assetWaiter struct {
	loop *eventLoop
	done func()
}

const maxAssetWorkers = 8

var assets = newAssetQueue()

type assetEffects struct {
	read   func(path string, limit int64) ([]byte, error)
	stat   func(path string) (styleFile, error)
	parse  func(css string) (*style.Sheet, []string)
	decode func(data []byte, name string, size int, frac uint32, weight render.StrokeWeight) (*render.Icon, error)
}

func realEffects() assetEffects {
	return assetEffects{read: assetfile.Read, stat: statStyleFile, parse: style.ParseCollecting, decode: icons.DecodeIcon}
}

func effectsOf(l *eventLoop) assetEffects {
	if l == nil {
		return realEffects()
	}
	return l.fx
}

type assetQueue struct {
	mu      sync.Mutex
	idle    sync.Cond
	queue   []*assetJob
	jobs    map[any]*assetJob
	running int
}

func newAssetQueue() *assetQueue {
	q := &assetQueue{jobs: map[any]*assetJob{}}
	q.idle.L = &q.mu
	return q
}

func loadAsset(key any, l *eventLoop, load, done func()) {
	queueAsset(key, l, load, done, nil)
}

func loadHeldAsset(key any, l *eventLoop, load, done func()) {
	queueAsset(key, l, load, done, render.Hold)
}

func queueAsset(key any, l *eventLoop, load, done func(), hold func() (release func())) {
	if l == nil {
		if hold != nil {
			defer hold()()
		}
		load()
		done()
		return
	}
	if dropped := assets.add(key, load, hold, assetWaiter{loop: l, done: done}); dropped != nil {
		dropped.unhold()
		answer(dropped)
	}
}

func (q *assetQueue) add(key any, load func(), hold func() (release func()), w assetWaiter) (dropped *assetJob) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if j, ok := q.jobs[key]; ok {
		j.waiters = append(j.waiters, w)
		return nil
	}
	if len(q.queue) >= maxAssetQueue {
		oldest := q.queue[0]
		q.queue = slices.Delete(q.queue, 0, 1)
		delete(q.jobs, oldest.key)
		dropped = oldest
	}
	j := &assetJob{key: key, load: load, waiters: []assetWaiter{w}}
	if hold != nil {
		j.release = hold()
	}
	q.jobs[key] = j
	q.queue = append(q.queue, j)
	if q.running < maxAssetWorkers {
		q.running++
		go q.run()
	}
	return dropped
}

func (q *assetQueue) run() {
	q.mu.Lock()
	defer q.mu.Unlock()
	for len(q.queue) > 0 {
		j := q.queue[0]
		q.queue = slices.Delete(q.queue, 0, 1)
		q.mu.Unlock()
		j.load()
		j.unhold()
		q.mu.Lock()
		delete(q.jobs, j.key)
		q.idle.Broadcast()
		q.mu.Unlock()
		answer(j)
		q.mu.Lock()
	}
	q.running--
	if q.running == 0 {
		q.idle.Broadcast()
	}
}

func answer(j *assetJob) {
	for i, w := range j.waiters {
		if slices.ContainsFunc(j.waiters[:i], func(o assetWaiter) bool { return o.loop == w.loop }) {
			continue
		}
		mine := j.waiters[i:]
		w.loop.invoke(func() {
			for _, o := range mine {
				if o.loop == w.loop {
					o.done()
				}
			}
		})
	}
}

// end drops l's loads that have not started and waits for those that
// have: a loop that ended leaves nothing it asked for still reading or
// writing (an icon index keeping its listings in the cache directory).
func (q *assetQueue) end(l *eventLoop) {
	q.mu.Lock()
	var dropped []*assetJob
	q.queue = slices.DeleteFunc(q.queue, func(j *assetJob) bool {
		j.waiters = slices.DeleteFunc(j.waiters, func(w assetWaiter) bool { return w.loop == l })
		if len(j.waiters) > 0 {
			return false
		}
		delete(q.jobs, j.key)
		dropped = append(dropped, j)
		return true
	})
	for q.awaitedBy(l) {
		q.idle.Wait()
	}
	q.mu.Unlock()
	for _, j := range dropped {
		j.unhold()
	}
}

// awaitedBy reports whether a load l waits on is still running.
func (q *assetQueue) awaitedBy(l *eventLoop) bool {
	for _, j := range q.jobs {
		if slices.ContainsFunc(j.waiters, func(w assetWaiter) bool { return w.loop == l }) {
			return true
		}
	}
	return false
}

func (q *assetQueue) wait() {
	q.mu.Lock()
	defer q.mu.Unlock()
	for q.running > 0 {
		q.idle.Wait()
	}
}

// WaitAssetLoads blocks until every icon, stylesheet image and font load
// asked for so far has finished and queued its answer on the loop, whose
// next pass then applies it. It is what a test that needs a settled frame
// waits on; a UI loop must never call it.
func WaitAssetLoads() { assets.wait() }

func owe(root *node) (settle func()) {
	root.setOwedAssets(root.owedAssets() + 1)
	return func() { root.setOwedAssets(root.owedAssets() - 1) }
}

// TreeAssetsOwed reports how many icons and images widgets in root's
// tree have asked for whose answers have yet to land on the loop. A
// hidden widget owes its assets too, a reveal's child included: they are
// asked for where it lays out.
func TreeAssetsOwed(root Widget) int {
	owed := 0
	oweBelow(root, &owed)
	return owed
}

// oweBelow adds the owed assets of w's subtree to sum.
func oweBelow(w Widget, sum *int) {
	if w == nil {
		return
	}
	if n := nodeOf(w); n != nil {
		*sum += n.owedAssets()
	}
	if r, ok := w.(*Revealer); ok {
		oweBelow(r.child, sum)
		return
	}
	if c, ok := w.(childser); ok {
		for _, k := range c.Children() {
			oweBelow(k, sum)
		}
	}
}

// AssetStall is how long an asset hold waits after the last of the owed
// assets landed, and AssetLimit the longest it waits in all, however
// steadily they land: an asset that never lands costs a surface or a
// subtree only that much.
const (
	AssetStall = 250 * time.Millisecond
	AssetLimit = time.Second
)

// AssetHold is a surface's or a subtree's wait for the assets it owes:
// when the first usable pass came, how many assets it owed at the last
// pass, and when the wait ends unless another lands.
type AssetHold struct {
	since, until time.Time
	owed         int
}

// Holding reports whether owing owed assets holds now, and records the
// pass: the wait begins at the first pass, every landing gives it another
// AssetStall, and no landing carries it past AssetLimit after it began.
func (h *AssetHold) Holding(now time.Time, owed int) bool {
	switch {
	case h.since.IsZero():
		h.since, h.until = now, now.Add(AssetStall)
	case owed < h.owed:
		h.until = now.Add(AssetStall)
	}
	if limit := h.since.Add(AssetLimit); h.until.After(limit) {
		h.until = limit
	}
	h.owed = owed
	return owed > 0 && now.Before(h.until)
}

// Deadline is when a held wait ends, false while it holds nothing.
func (h *AssetHold) Deadline(owed int) (time.Time, bool) {
	if h.since.IsZero() || owed == 0 {
		return time.Time{}, false
	}
	return h.until, true
}
