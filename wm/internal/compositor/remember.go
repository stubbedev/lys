package compositor

import (
	"image"
	"regexp"

	"github.com/stubbedev/lys/lib/wmipc"

	"github.com/stubbedev/lys/wm/internal/wm"
)

var builtinRules = []wm.Rule{{
	Match:       appIDIs(wmipc.QuickLookAppID),
	Mode:        wm.RuleFloat,
	Remember:    new(true),
	AboveLayers: new(true),
}, {
	Match:    appIDIs(wmipc.NoteAppID),
	Mode:     wm.RuleFloat,
	Pin:      new(true),
	Remember: new(true),
}}

func appIDIs(id string) wm.Match {
	return wm.Match{AppID: regexp.MustCompile("^" + regexp.QuoteMeta(id) + "$")}
}

type remembered struct {
	output string
	rect   image.Rectangle
}

func on(b *bool) bool {
	return b != nil && *b
}

func (c *Compositor) aboveLayers(w *window) bool {
	return w.layer == wm.LayerFloating && !w.scratch && on(c.decision(w).AboveLayers)
}

func (c *Compositor) remember(w *window) {
	if !on(c.decision(w).Remember) || w.output == nil {
		return
	}
	rect, floats := c.wm.FloatingRect(w.id)
	if !floats {
		return
	}
	if c.remembered == nil {
		c.remembered = map[string]remembered{}
	}
	c.remembered[w.top.AppID()] = remembered{output: w.output.Backend().Name(), rect: rect.Sub(w.output.Position())}
}

func (c *Compositor) recalled(t toplevel, d wm.Decision) (string, image.Rectangle, bool) {
	r, ok := c.remembered[t.AppID()]
	if !ok || !on(d.Remember) {
		return "", image.Rectangle{}, false
	}
	o := c.outputByName(r.output)
	if o == nil {
		return "", image.Rectangle{}, false
	}
	return r.output, clampInto(r.rect.Add(o.Position()), c.usable[o].Add(o.Position())), true
}
