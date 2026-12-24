package onerender

import "math"

// InputOptions is the input model of a page: how the host's input becomes
// events and scrolling.
type InputOptions struct {
	// DoubleClickInterval is the longest time in ms between two presses that
	// make a double click (default 500).
	DoubleClickInterval float64
	// DoubleClickDistance is the farthest the second press may be from the
	// first, on each axis, in px (default 5).
	DoubleClickDistance float64
	// LineScrollPixels is the distance of one line for line wheels and the
	// arrow keys (default 40).
	LineScrollPixels float64
	// PageScrollFraction is the share of a scroller's height that a page
	// wheel, PageUp, PageDown and Space scroll (default 0.875).
	PageScrollFraction float64
	// WrapTabNavigation makes Tab at the last focusable element move focus to
	// the first, and Shift+Tab at the first to the last, instead of leaving
	// the page (default false).
	WrapTabNavigation bool
}

// DefaultInputOptions returns the options a page starts with.
func DefaultInputOptions() InputOptions {
	return InputOptions{DoubleClickInterval: 500, DoubleClickDistance: 5, LineScrollPixels: 40, PageScrollFraction: 0.875}
}

// SetInputOptions replaces the input model. A zero or negative number takes
// its default.
func (p *Page) SetInputOptions(o InputOptions) {
	d := DefaultInputOptions()
	if o.DoubleClickInterval <= 0 {
		o.DoubleClickInterval = d.DoubleClickInterval
	}
	if o.DoubleClickDistance <= 0 {
		o.DoubleClickDistance = d.DoubleClickDistance
	}
	if o.LineScrollPixels <= 0 {
		o.LineScrollPixels = d.LineScrollPixels
	}
	if o.PageScrollFraction <= 0 {
		o.PageScrollFraction = d.PageScrollFraction
	}
	in := p.in()
	in.dblInterval, in.dblDist = o.DoubleClickInterval, o.DoubleClickDistance
	in.opts = o
}

// DevicePixelRatio returns the page's device pixels per CSS px.
func (p *Page) DevicePixelRatio() float64 { return p.opts.DevicePixelRatio }

// Resize changes the viewport and the device pixel ratio together and
// restyles the document for the new media features (width, height,
// resolution). A size or ratio that is not positive or is NaN keeps its value;
// one outside the documented range is brought to the nearest value in it
// (see [CheckViewport]).
func (p *Page) Resize(w, h, dpr float64) {
	if w <= 0 || math.IsNaN(w) {
		w = p.opts.Width
	}
	if h <= 0 || math.IsNaN(h) {
		h = p.opts.Height
	}
	if dpr <= 0 || math.IsNaN(dpr) {
		dpr = p.opts.DevicePixelRatio
	}
	w, h, dpr = clampViewport(w, p.opts.Width), clampViewport(h, p.opts.Height), clampDPR(dpr)
	if w == p.opts.Width && h == p.opts.Height && dpr == p.opts.DevicePixelRatio {
		return
	}
	defer func() { p.queueScroll(p.tree.root) }()
	if dpr == p.opts.DevicePixelRatio {
		p.SetViewport(w, h)
		return
	}
	p.opts.Width, p.opts.Height, p.opts.DevicePixelRatio = w, h, dpr
	if p.fonts != nil {
		p.fonts.dpr = dpr
	}
	if p.doc != nil && p.doc.DocumentElement().Valid() {
		// Every typed style is snapped to device pixels, and every font's
		// metrics are.
		_ = p.loadDocument(p.doc, p.userOpts()...)
		return
	}
	if p.rootBox != nil {
		p.rootBox.markDirty()
	}
	p.tree.dirty = true
}

// queueScroll notes that an element's scroll offsets may have changed; the
// scroll event follows at the next [Page.Frame].
func (p *Page) queueScroll(id NodeID) {
	for _, q := range p.scrollQueue {
		if q == id {
			return
		}
	}
	p.scrollQueue = append(p.scrollQueue, id)
}

// Frame runs what a browser does when it updates the rendering: scroll
// events are dispatched for every scroller whose offsets changed since the
// last frame (DOM-wise at the element, not bubbling; at the document for the
// viewport, bubbling). A host calls it once per frame.
func (p *Page) Frame() {
	p.Layout()
	for len(p.scrollQueue) > 0 {
		q := p.scrollQueue
		p.scrollQueue = nil
		for _, id := range q {
			if !p.tree.valid(id) {
				continue
			}
			x, y := p.ScrollOffset(id)
			if p.scrollSeen == nil {
				p.scrollSeen = map[NodeID][2]float64{}
			}
			if last, ok := p.scrollSeen[id]; ok && last == [2]float64{x, y} {
				continue
			}
			if _, ok := p.scrollSeen[id]; !ok && x == 0 && y == 0 {
				continue
			}
			p.scrollSeen[id] = [2]float64{x, y}
			if id == p.tree.root {
				p.dispatchTrusted(NodeDocument, "scroll", true, false, nil)
			} else {
				p.dispatchTrusted(id, "scroll", false, false, nil)
			}
		}
	}
}
