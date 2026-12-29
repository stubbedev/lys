package client

import (
	"github.com/stubbedev/lys/calendar/internal/client/locale"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// status is the one line under the views that says what is not as it should
// be: gone while all is.
type status struct {
	c    *Client
	root *widget.Box
	text *widget.Label
	// verb is what the button does about it.
	verb   *widget.Label
	button *widget.Button
	do     func()
}

// notice is what the line says, and the message of what can be done about it,
// "" for nothing.
type notice struct {
	text, verb string
	do         func()
}

func newStatus(c *Client) *status {
	cfg := c.cfg
	s := &status{c: c}
	s.text = widget.NewLabel(cfg.Face(styling.Caption), "", 0)
	s.text.AddClass(css.Caption, css.DimLabel)
	s.text.SetEllipsize(widget.EllipsizeEnd)
	s.verb = widget.NewLabel(cfg.Face(styling.Caption), "", 0)
	s.button = widget.NewButton(s.verb, 0, 0)
	s.button.AddClass(css.Link, css.Small)
	s.button.OnClick = func() { s.do() }
	s.root = widget.NewBox(widget.Row, cfg.Space(tokens.SpaceSM), 0)
	s.root.SetPadding(render.Insets{Left: cfg.Space(tokens.SpaceMD), Right: cfg.Space(tokens.SpaceMD), Top: cfg.Space(tokens.SpaceXS), Bottom: cfg.Space(tokens.SpaceXS)})
	s.root.AddClass("calendar-status")
	s.root.AppendAligned(s.text, false, widget.AlignCenter)
	s.root.AppendAligned(s.button, false, widget.AlignCenter)
	s.root.SetVisible(false)
	return s
}

func (s *status) refresh() {
	n := s.says()
	s.text.SetText(n.text)
	s.do = n.do
	s.button.SetVisible(n.verb != "")
	if n.verb != "" {
		s.verb.SetText(locale.T().Get(n.verb))
	}
	s.root.SetVisible(n.text != "")
}

func (s *status) readAgain() {
	s.c.book.failed = nil
	s.c.reread()
	s.refresh()
}

func (s *status) says() notice {
	c, t := s.c, locale.T()
	if !c.opened {
		return notice{}
	}
	if c.book.failed != nil {
		return notice{t.Get("calendar-read-failed"), "calendar-try-again", s.readAgain}
	}
	if n := len(c.problems.all); n > 0 {
		return notice{t.Get("calendar-problems", i18n.Int("count", int64(n))), "calendar-problems-show", c.problems.open}
	}
	waiting, offline := c.side.waiting()
	switch {
	case offline && waiting > 0:
		return notice{text: t.Get("calendar-offline-waiting", i18n.Int("count", int64(waiting)))}
	case offline:
		return notice{text: t.Get("calendar-offline")}
	}
	return notice{}
}
