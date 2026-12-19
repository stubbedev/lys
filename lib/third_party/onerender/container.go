package onerender

import (
	"github.com/stubbedev/lys/lib/third_party/onehtml"
)

// maxContainerPasses bounds the layout, measure, restyle, layout loop of
// container queries (CSS Containment 3 section 3: a query that changes its
// own container's size is cut off rather than looped on).
const maxContainerPasses = 8

// containerSnapshot is the content-box size of every query container as the
// last layout left it, keyed by document node index.
type containerSnapshot map[int][2]float64

// settleContainers measures the query containers after a layout pass and
// gives their sizes to the cascade. It reports whether elements below a
// container whose size changed took a new style, so the page has to be laid
// out again. Only containers that changed size restyle anything.
func (p *Page) settleContainers() bool {
	if !p.cqSeen || p.doc == nil || p.styles == nil || p.root == nil || !p.laidOut {
		return false
	}
	snap := containerSnapshot{}
	frs := p.fragIndex()
	for id, list := range frs {
		if id >= len(p.tree.nodes) {
			break
		}
		for _, fr := range list {
			if fr.text || fr.f.Kind != FragBox || fr.f.Box == nil || fr.f.Box.Style == nil || fr.f.Box.Style.Contain&containQuery == 0 {
				continue
			}
			if dom := int(p.nodeDOM[id]); dom > 0 || id == 0 {
				// A query reads the container's computed size, not its zoomed one.
				z := fr.f.Box.Style.effZoom()
				snap[dom] = [2]float64{fr.f.contW / z, fr.f.contH / z}
			}
			break
		}
	}
	sizer := onehtml.ContainerSizes(func(n onehtml.Node) (float64, float64, bool) {
		v, ok := snap[n.Index()]
		return v[0], v[1], ok
	})
	ns, changed := p.styles.WithContainerSizes(sizer)
	if ns == nil {
		return false
	}
	p.styles, p.cqSnap = ns, sizer
	if len(changed) == 0 {
		return false
	}
	p.finals = nil
	extra := make(map[int]bool, len(changed))
	for _, n := range changed {
		extra[n.Index()] = true
	}
	p.restyleChanged(false, extra)
	return p.tree.dirty
}
