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
	c     *Client
	root  *widget.Box
	text  *widget.Label
	again *widget.Button
}

func newStatus(c *Client) *status {
	cfg := c.cfg
	s := &status{c: c}
	s.text = widget.NewLabel(cfg.Face(styling.Caption), "", 0)
	s.text.AddClass(css.Caption, css.DimLabel)
	s.text.SetEllipsize(widget.EllipsizeEnd)
	s.again = widget.NewButton(widget.NewLabel(cfg.Face(styling.Caption), locale.T().Get("calendar-try-again"), 0), 0, 0)
	s.again.AddClass(css.Link, css.Small)
	s.again.OnClick = func() {
		c.book.failed = nil
		c.reread()
		s.refresh()
	}
	s.root = widget.NewBox(widget.Row, cfg.Space(tokens.SpaceSM), 0)
	s.root.SetPadding(render.Insets{Left: cfg.Space(tokens.SpaceMD), Right: cfg.Space(tokens.SpaceMD), Top: cfg.Space(tokens.SpaceXS), Bottom: cfg.Space(tokens.SpaceXS)})
	s.root.AddClass("calendar-status")
	s.root.AppendAligned(s.text, false, widget.AlignCenter)
	s.root.AppendAligned(s.again, false, widget.AlignCenter)
	s.root.SetVisible(false)
	return s
}

func (s *status) refresh() {
	text, again := s.says()
	s.text.SetText(text)
	s.again.SetVisible(again)
	s.root.SetVisible(text != "")
}

func (s *status) says() (text string, again bool) {
	c, t := s.c, locale.T()
	if !c.opened {
		return "", false
	}
	if c.book.failed != nil {
		return t.Get("calendar-read-failed"), true
	}
	waiting, offline := c.side.waiting()
	switch {
	case offline && waiting > 0:
		return t.Get("calendar-offline-waiting", i18n.Int("count", int64(waiting))), false
	case offline:
		return t.Get("calendar-offline"), false
	}
	return "", false
}
