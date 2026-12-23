package compositor

import (
	"fmt"
	"image"
	"strings"

	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/wm/internal/output"
	"github.com/stubbedev/lys/wm/internal/render"
)

const (
	noticeLineHeight = 24
	noticeTextPx     = 14
	noticeMaxLines   = 6
)

var noticeColors = TabColors{
	Background: render.Straight{R: 0xb0, G: 0x20, B: 0x20, A: 0xff},
	Text:       render.Straight{R: 0xff, G: 0xff, B: 0xff, A: 0xff},
}

type ConfigProblems struct {
	Rejected bool
	Messages []string
}

type UpgradeFailure struct {
	Binary string
	Reason string
}

func (c *Compositor) ShowConfigProblems(p ConfigProblems) {
	c.configProblems, c.noticeDismissed = p, false
	c.stateChanged()
	if err := c.scheduleAll(); err != nil {
		c.report(fmt.Errorf("compositor: show the config problems: %w", err))
	}
}

func (c *Compositor) ShowUpgradeFailure(f UpgradeFailure) {
	if f == (UpgradeFailure{}) && c.upgradeFailure == f {
		return
	}
	c.upgradeFailure, c.noticeDismissed = f, false
	if err := c.scheduleAll(); err != nil {
		c.report(fmt.Errorf("compositor: show the failed upgrade: %w", err))
	}
}

func (c *Compositor) dismissConfigNotice() {
	c.noticeDismissed = true
	if err := c.scheduleAll(); err != nil {
		c.report(fmt.Errorf("compositor: hide the config problems: %w", err))
	}
}

func (f UpgradeFailure) noticeLines() []string {
	if f == (UpgradeFailure{}) {
		return nil
	}
	return []string{"lys-wm upgrade: this session still runs its old lys-wm, not " + f.Binary + "; log out and in to run it", strings.ReplaceAll(f.Reason, "\n", "; ")}
}

func (p ConfigProblems) noticeLines(room int) []string {
	if len(p.Messages) == 0 {
		return nil
	}
	head := "lys-wm config: left out of what is running"
	if p.Rejected {
		head = "lys-wm config: rejected, the previous config is still running"
	}
	lines := append([]string{head}, p.Messages...)
	if len(lines) > room {
		more := len(lines) - room + 1
		lines = append(lines[:room-1:room-1], fmt.Sprintf("and %d more: lys-wmctl %s", more, wmipc.KindConfigProblems))
	}
	return lines
}

func (c *Compositor) noticeLines() []string {
	upgrade := c.upgradeFailure.noticeLines()
	return append(upgrade, c.configProblems.noticeLines(noticeMaxLines-len(upgrade))...)
}

func (c *Compositor) drawConfigNotice(pass *frame, o *output.Output) error {
	if c.noticeDismissed {
		return nil
	}
	s := o.Scale()
	width := o.PixelSize().X
	height, px := s.ToDevice(noticeLineHeight), s.ToDevice(noticeTextPx)
	for i, line := range c.noticeLines() {
		tex := c.label(o, labelKey{text: line, size: image.Pt(width, height), px: px, colors: noticeColors}, labelSlot{notice: i + 1})
		if tex == nil {
			pass.FillRect(image.Rect(0, i*height, width, (i+1)*height), noticeColors.Background.Premultiply())
			continue
		}
		size := tex.Size()
		pass.ops = append(pass.ops, drawOp{tex: tex, src: render.FRect{W: float64(size.X), H: float64(size.Y)}.Source(), dst: image.Rect(0, i*height, width, (i+1)*height), alpha: 1})
	}
	return nil
}
