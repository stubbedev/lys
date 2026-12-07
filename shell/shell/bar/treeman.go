package bar

import (
	"log"
	"strconv"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/jinja"
	"github.com/stubbedev/lys/desktop/shell/barview"
	"github.com/stubbedev/lys/ui/widget"

	"github.com/stubbedev/lys/shell/service/treeman"
)

// treemanLabel renders format by plain replacements of
// the exact "{{ name }}" spellings, not a template.
func treemanLabel(format string, status *treeman.Status) string {
	return jinja.ReplaceVars(format, treemanVars(status))
}

func treemanVars(status *treeman.Status) map[string]string {
	return map[string]string{
		"total": treemanCount(status.Total), "stable": treemanCount(status.Stable), "up": treemanCount(status.Up),
		"down": treemanCount(status.Down), "failed": treemanCount(status.Failed),
	}
}

func treemanCount(v uint32) string { return strconv.FormatUint(uint64(v), 10) }

// treemanButton is the watcher's update: the label ("--" without a
// status), the worst bucket's state, which picks the icon and the
// severity class on the module root, and whether hide-if-empty
// collapses it.
type treemanButton struct {
	label   string
	state   config.IconState
	visible bool
}

// severity is the class the state puts on the module root: its name,
// none at rest.
func (v treemanButton) severity() string {
	if v.state == config.TreemanReady {
		return ""
	}
	return string(v.state)
}

func treemanDisplay(cfg config.TreemanConfig, status *treeman.Status) treemanButton {
	v := treemanButton{label: "--", state: config.TreemanReady, visible: !cfg.HideIfEmpty}
	if status == nil {
		return v
	}
	v.label = treemanLabel(cfg.Format, status)
	v.visible = !cfg.HideIfEmpty || status.Total > 0
	switch status.WorstBucket() {
	case treeman.BucketFailed:
		v.state = config.TreemanFailed
	case treeman.BucketDown:
		v.state = config.TreemanTearingDown
	case treeman.BucketUp:
		v.state = config.TreemanPreparing
	}
	return v
}

// treeman is the module: the worktree health aggregate.
type treemanModule struct {
	ctx  ModuleContext
	src  treeman.Source
	btn  *barButton
	icon *widget.Icon
	// chrome is the module root the severity class and visibility go
	// on; view is what was last shown, applied when the chrome arrives.
	chrome moduleChrome
	view   treemanButton
}

func newTreeman(ctx ModuleContext) (Module, error) {
	m := &treemanModule{ctx: ctx, src: ctx.Treeman}
	m.icon = barview.Icon(ctx.Config.Treeman.Icon())
	m.btn = newBarButton(ctx, m.icon, "")
	m.refresh()
	if ctx.App == nil {
		// Headless construction renders the resting state; no loop to
		// follow events on.
		return m, nil
	}
	go func() {
		ticks, stop, err := ctx.Treeman.Subscribe(ctx.Life())
		if err != nil {
			log.Printf("treeman: subscribe: %v", err)
			return
		}
		follow(ctx, ticks, stop, func(struct{}) { m.refresh() })
		m.ctx.Invoke(m.refresh)
	}()
	return m, nil
}

// refresh shows the service's latest status.
func (m *treemanModule) refresh() {
	cfg := m.ctx.Config.Treeman
	v := treemanDisplay(cfg, m.src.Status())
	text := v.label
	m.btn.SetLabel(text)
	if m.icon != nil {
		barview.ShowIcon(m.icon, cfg.StateIcon(v.state))
	}
	m.show(v)
}

// show moves the severity class and visibility on the module root.
func (m *treemanModule) show(v treemanButton) {
	prev := m.view.severity()
	m.view = v
	if m.chrome == nil {
		return
	}
	m.chrome.SetVisible(v.visible)
	if prev == v.severity() {
		return
	}
	if prev != "" {
		m.chrome.RemoveClass(prev)
	}
	if v.severity() != "" {
		m.chrome.AddClass(v.severity())
	}
}

func (m *treemanModule) setChrome(c moduleChrome) {
	m.chrome = c
	v := m.view
	m.view.state = config.TreemanReady
	m.show(v)
}

func (m *treemanModule) Root() widget.Widget { return m.btn }
