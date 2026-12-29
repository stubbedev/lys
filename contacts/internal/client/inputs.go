package client

import (
	"slices"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/contacts/internal/client/locale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// inputs is where the parts of a detail are typed: Enter is done with them, and
// Esc leaves them.
type inputs struct {
	*widget.Box
	kind *kind
	// was are the parts as they were, and now what each reads at the moment.
	was   []string
	now   map[int]func() string
	first widget.Widget

	done, leave func()
}

func (c *Client) inputs(k *kind, parts []string, done, leave func()) *inputs {
	cfg, t := c.cfg, locale.T()
	if parts == nil {
		parts = k.blank()
	}
	axis := widget.Column
	if k.beside {
		axis = widget.Row
	}
	in := &inputs{Box: widget.NewBox(axis, cfg.Space(tokens.SpaceXS), 0), kind: k, was: parts, now: map[int]func() string{}, done: done, leave: leave}
	named := 0
	for _, name := range k.parts {
		if name != "" {
			named++
		}
	}
	for i, name := range k.parts {
		if name == "" {
			continue
		}
		value := parts[i]
		var w widget.Widget
		switch {
		case k.choices[i] != nil:
			w = in.choice(c, i, t.Get(name), k.choices[i](cfg), value)
		case k.lines && named == 1:
			area := widget.NewTextArea(cfg.Face(styling.Body), 0)
			area.SetWrap(true)
			area.SetText(value)
			area.SetAccessibleName(t.Get(name))
			area.SetSizeRequest(0, cfg.Px(noteHeight))
			in.now[i], w = area.Text, area
		default:
			entry := widget.NewEntry(cfg.Face(styling.Body), 0)
			entry.SetText(value)
			entry.SetPlaceholder(t.Get(name))
			entry.SetAccessibleName(t.Get(name))
			in.now[i], w = entry.Text, entry
		}
		if in.first == nil || i == k.start {
			in.first = w
		}
		in.Append(w, k.beside)
	}
	return in
}

// choice is a part that is one of names, by its number from 1 on.
func (in *inputs) choice(c *Client, part int, title string, names []string, value string) widget.Widget {
	cfg := c.cfg
	text := widget.NewLabel(cfg.Face(styling.Body), title, 0)
	text.SetEllipsize(widget.EllipsizeEnd)
	line := widget.NewBox(widget.Row, cfg.Space(tokens.SpaceXS), 0)
	line.AppendAligned(text, true, widget.AlignCenter)
	line.AppendAligned(cfg.Icon(symbolic.ChevronDown), false, widget.AlignCenter)
	b := widget.NewButton(line, 0, 0)
	b.AddClass(css.Outline)
	choose := func(v string) {
		value = v
		name := title
		for i, n := range names {
			if number(i) == v {
				name = n
			}
		}
		text.SetText(name)
		b.SetAccessibleName(title + ", " + name)
	}
	choose(value)
	b.OnClick = func() {
		items := make([]widget.MenuItem, len(names))
		for i, n := range names {
			items[i] = widget.MenuItem{Label: n, Kind: widget.ItemRadio, Checked: number(i) == value, OnClick: func() { choose(number(i)) }}
		}
		c.menuAt(b, items)
	}
	in.now[part] = func() string { return value }
	return b
}

// parts are what they are now, those that are not shown as they were.
func (in *inputs) parts() []string {
	out := slices.Clone(in.was)
	for i, now := range in.now {
		out[i] = tidy(now(), in.kind.lines)
	}
	return out
}

// typed are the parts as they are to be kept, with none that follows from what
// was typed.
func (in *inputs) typed() []string {
	out := in.parts()
	if in.kind.follows != nil {
		in.kind.follows(out)
	}
	return out
}

// changed reports parts that are not what they were.
func (in *inputs) changed() bool {
	return !slices.Equal(in.parts(), in.was)
}

// InterceptKey implements widget.KeyInterceptor.
func (in *inputs) InterceptKey(focused widget.Widget, a widget.KeyAction, mods widget.Mods) bool {
	switch a {
	case widget.KeyDismiss:
		in.leave()
		return true
	case widget.KeyEnter:
		_, typing := focused.(*widget.Entry)
		if typing || mods&widget.ModCtrl != 0 {
			in.done()
			return true
		}
	}
	return false
}

// number is how a choice is kept, by its place in the names from 0 on.
func number(i int) string { return strconv.Itoa(i + 1) }

// tidy is what was typed without the space around it, and on one line unless it
// may be on several.
func tidy(text string, lines bool) string {
	if lines {
		return strings.TrimSpace(text)
	}
	return strings.Join(strings.Fields(text), " ")
}

func (c *Client) textButton(name string, do func(), classes ...string) *widget.Button {
	b := widget.NewButton(widget.NewLabel(c.cfg.Face(styling.Body), name, 0), 0, 0)
	b.AddClass(classes...)
	b.OnClick = do
	return b
}

func (c *Client) quietButton(name string, do func()) *widget.Button {
	return c.textButton(name, do, css.Ghost)
}
