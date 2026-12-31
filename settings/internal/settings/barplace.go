package settings

import (
	"slices"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

const barLayoutPath = "bar.layout"

func layoutsHold(layouts []config.BarLayout, m config.BarModule) bool {
	holds := func(items []config.BarItem) bool {
		return slices.ContainsFunc(items, func(it config.BarItem) bool {
			return it.Module == m || it.Group != nil && slices.ContainsFunc(it.Group.Modules, func(g config.BarItem) bool { return g.Module == m })
		})
	}
	return slices.ContainsFunc(layouts, func(l config.BarLayout) bool { return holds(l.Left) || holds(l.Center) || holds(l.Right) })
}

func withModuleAdded(layouts []config.BarLayout, m config.BarModule) []config.BarLayout {
	out := slices.Clone(layouts)
	for i := range out {
		out[i].Left, out[i].Center, out[i].Right = cloneItems(out[i].Left), cloneItems(out[i].Center), cloneItems(out[i].Right)
	}
	at := slices.IndexFunc(out, func(l config.BarLayout) bool { return l.Monitor == "*" })
	if at < 0 && len(out) > 0 {
		at = 0
	}
	if at < 0 {
		return append(out, config.BarLayout{Monitor: "*", Show: true, Right: []config.BarItem{{Module: m}}})
	}
	out[at].Right = append(out[at].Right, config.BarItem{Module: m})
	return out
}

// placementRow says whether a module is in the bar, with Add to Bar
// while it is not and, once it is, the way to the Bar page that arranges
// and removes it.
type placementRow struct {
	onBox
	k       *kit
	module  barModuleOf
	status  *widget.Label
	add     *widget.Button
	arrange *widget.Button
	problem *inlineState
}

func newPlacementRow(k *kit, module barModuleOf) *placementRow {
	p := &placementRow{k: k, module: module}
	p.root = rootBox{gapBox(widget.Column), owned{p}}
	p.root.AddClass("settings-bar-placement")
	p.status = k.label("", "settings-bar-placement-status", css.CaptionHeading, css.DimLabel)
	p.add = k.listAddButton("settings-bar-placement-add", p.place)
	p.problem = k.inlineState()
	line := gapBox(widget.Row)
	line.AppendAligned(p.status, true, widget.AlignCenter)
	line.AppendAligned(p.add, false, widget.AlignCenter)
	if arrange, ok := k.pageButton(locale.T().Get("settings-bar-placement-arrange"), barPageID); ok {
		p.arrange = arrange
		line.AppendAligned(p.arrange, false, widget.AlignCenter)
	}
	p.root.Append(line, false)
	p.root.Append(p.problem.widget(), false)
	p.refresh()
	return p
}

func (p *placementRow) place() {
	m, ok := p.module()
	if !ok {
		return
	}
	err := p.k.store.update(barLayoutPath, func() any {
		return config.Encode(withModuleAdded(p.k.store.config(barLayoutPath).Bar.Layout, m))
	})
	p.problem.Result(locale.T().Get("settings-bar-placement-failed"), err)
	if err == nil {
		p.refresh()
	}
}

func (p *placementRow) refresh() {
	m, ok := p.module()
	p.root.SetVisible(ok)
	if !ok {
		return
	}
	in := layoutsHold(p.k.store.config(barLayoutPath).Bar.Layout, m)
	key := "settings-bar-placement-absent"
	if in {
		key = "settings-bar-placement-present"
	}
	p.status.SetText(locale.T().Get(key))
	p.add.SetVisible(!in)
	if p.arrange != nil {
		p.arrange.SetVisible(in)
	}
}

// barItemHead is what a bar item opens with: whether its module is in
// the bar, with Add to Bar, over its preview, and a note above both set
// apart as a section is. A page's head follows the config, and a custom
// module card's follows its card.
type barItemHead struct {
	onBox
	placement *placementRow
	preview   previewWidget
}

func newBarItemHead(k *kit, module barModuleOf, preview previewWidget) *barItemHead {
	h := &barItemHead{placement: newPlacementRow(k, module), preview: preview}
	h.root = rootBox{sectionStack(), owned{h}}
	h.root.AddClass("settings-bar-item-head")
	shown := gapBox(widget.Column)
	shown.Append(h.placement.widget(), false)
	shown.Append(preview.widget(), false)
	h.root.Append(shown, false)
	return h
}

// onPage ends the placement line on the page's control edge, where the
// controls of the cards under it end: a page's head stands outside any
// card, a custom module card's in a row that ends there already.
func (h *barItemHead) onPage() *barItemHead {
	h.placement.root.SetPadding(pageLeadInsets())
	return h
}

// noted puts note above the head.
func (h *barItemHead) noted(note widget.Widget) *barItemHead {
	h.root.InsertAt(0, note, false)
	return h
}

func (h *barItemHead) configChanged() {
	h.placement.refresh()
	h.preview.configChanged()
}

func (h *barItemHead) refresh() { h.configChanged() }
