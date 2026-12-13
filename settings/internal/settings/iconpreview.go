package settings

import (
	"errors"
	"fmt"
	"slices"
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
// once it is painted again. The tour starts from the icon's initial
// state, its first step to the state after it. Under reduced motion it
// never steps and a preview that stepped returns to the initial state.
// A plain icon is never moved.
type iconPreview struct {
	*widget.Icon
	next anim.Timer
	// at is the index of the state the preview last stepped to, -1
	// while it rests in the icon's initial state.
	at int
}

func newIconPreview(name string, size int) *iconPreview {
	p := &iconPreview{Icon: widget.NewThemeIcon(name, size), at: -1}
	p.next.Bind(p, p.step)
	return p
}

// Paint draws the icon, then arms its next step, or under reduced
// motion returns it to its initial state.
func (p *iconPreview) Paint(cv *render.Canvas) {
	p.Icon.Paint(cv)
	if !anim.MotionOf(p).Travels() {
		p.rest()
		return
	}
	p.arm()
}

// SetThemeName swaps the icon, its tour starting over with the new one.
func (p *iconPreview) SetThemeName(name string) {
	if name == p.Name() {
		return
	}
	p.next.Stop()
	p.at = -1
	p.Icon.SetThemeName(name)
}

func (p *iconPreview) rest() {
	p.next.Stop()
	if p.at < 0 {
		return
	}
	p.at = -1
	p.SetIconState(p.InitialIconState())
}

func (p *iconPreview) arm() {
	if p.next.Pending() || len(p.IconStates()) < 2 {
		return
	}
	p.next.Restart(iconStatePeriod)
}

func (p *iconPreview) step() {
	if !anim.MotionOf(p).Travels() {
		p.rest()
		return
	}
	states := p.IconStates()
	if len(states) < 2 {
		return
	}
	from := p.at
	if from < 0 {
		from = slices.Index(states, p.InitialIconState())
	}
	p.at = (from + 1) % len(states)
	p.SetIconState(states[p.at])
}

// iconHasStates reports whether the icon theme cache resolves name to
// a stateful GTK symbolic icon, which a module drives through its states
// on its own; a name the theme does not resolve has none.
func iconHasStates(cache *icons.Cache, name string) (bool, error) {
	if name == "" {
		return false, nil
	}
	ic, err := cache.Icon(name, iconPreviewPx, 120)
	if errors.Is(err, icons.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("settings: load icon %q: %w", name, err)
	}
	return ic.Stateful() != nil, nil
}
