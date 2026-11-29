package settings

import (
	"errors"
	"fmt"
	"time"

	"github.com/stubbedev/lys/lib/icons"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/anim"
	"github.com/stubbedev/lys/ui/widget"
)

// iconStatePeriod is how long an icon preview holds each state of a
// stateful icon before it steps to the next.
const iconStatePeriod = 1200 * time.Millisecond

// iconPreview is a theme icon that, showing a stateful GTK symbolic
// icon, steps through the icon's states in order, one every
// iconStatePeriod, so a picker shows what the icon does. A step is only
// armed by a paint and at most one is pending, so a preview that is off
// screen, hidden or dropped stops after the step in flight and resumes
// once it is painted again. Under reduced motion it never steps: the
// icon shows its initial state. A plain icon is never moved.
type iconPreview struct {
	*widget.Icon
	pending anim.Cancel
	// at is the index of the state the preview last stepped to, -1
	// before its first step.
	at int
}

func newIconPreview(name string, size int) *iconPreview {
	return &iconPreview{Icon: widget.NewThemeIcon(name, size), at: -1}
}

// Paint draws the icon, then arms its next step.
func (p *iconPreview) Paint(cv *render.Canvas) {
	p.Icon.Paint(cv)
	p.arm()
}

// SetThemeName swaps the icon, its tour starting over with the new one.
func (p *iconPreview) SetThemeName(name string) {
	if name == p.Name() {
		return
	}
	if p.pending != nil {
		p.pending()
		p.pending = nil
	}
	p.at = -1
	p.Icon.SetThemeName(name)
}

func (p *iconPreview) arm() {
	if p.pending != nil || anim.Instant() || len(p.IconStates()) < 2 {
		return
	}
	p.pending = anim.Play(p, anim.Delay(iconStatePeriod), anim.Animate(0, func(float64) { p.step() }))
}

func (p *iconPreview) step() {
	p.pending = nil
	states := p.IconStates()
	if anim.Instant() || len(states) < 2 {
		return
	}
	p.at = (p.at + 1) % len(states)
	p.SetIconState(states[p.at])
}

// iconHasStates reports whether the icon theme resolves name to a
// stateful GTK symbolic icon, which a module drives through its states
// on its own; a name the theme does not resolve has none.
func iconHasStates(name string) (bool, error) {
	if name == "" {
		return false, nil
	}
	ic, err := icons.Default().Icon(name, iconPreviewPx, 120)
	if errors.Is(err, icons.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("settings: load icon %q: %w", name, err)
	}
	return ic.Stateful() != nil, nil
}
