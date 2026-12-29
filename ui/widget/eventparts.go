package widget

import (
	"fmt"
	"time"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/internal/style"
)

// eventParts are the style nodes the calendar views share.
type eventParts struct {
	title, heading, today, weekend, now, hours, lines stylePart
}

func (p *eventParts) init(owner Widget) {
	for class, part := range map[string]*stylePart{"title": &p.title, "heading": &p.heading, "today": &p.today, "weekend": &p.weekend, "now": &p.now, "hours": &p.hours, "lines": &p.lines} {
		part.AddClass(class)
	}
	setParents(owner, p.kids(nil)...)
}

func (p *eventParts) kids(buf []Widget) []Widget {
	return append(buf, &p.title, &p.heading, &p.today, &p.weekend, &p.now, &p.hours, &p.lines)
}

// textFace is tf as the part's font declarations change it.
func (p *stylePart) textFace(tf TextFace) TextFace {
	face, px := styledText(tf.Font, tf.Px, p.style(p))
	return TextFace{Font: face, Px: px}
}

func (p *stylePart) foreground(def render.Color) render.Color {
	return pickc(0, p.style(p), style.PropColor, def)
}

func (p *stylePart) background(def render.Color) render.Color {
	return pickc(0, p.style(p), style.PropBackgroundColor, def)
}

// line is what the lines between days and hours are drawn in.
func (p *eventParts) line() render.Color {
	return pickc(0, p.lines.style(&p.lines), style.PropBorderTopColor, Current().Border)
}

// paintDay paints a day's number in disc, which it fills for today.
func (p *eventParts) paintDay(cv *render.Canvas, today bool, disc render.Rect, number *render.ShapedText, ink render.Color) {
	if today {
		cv.RoundedRect(disc, disc.W/2, p.today.background(Current().Accent))
		ink = p.today.foreground(Current().OnAccent)
	}
	x := disc.X + int(float64((float64(disc.W)-number.Advance())/2)+0.5)
	number.Draw(cv, x, disc.Y+(disc.H-number.LineHeight())/2+int(number.Ascent()+0.5), ink)
}

// paintWeekend tints day's column at r where it is a day of the weekend.
func (p *eventParts) paintWeekend(cv *render.Canvas, day Date, r render.Rect) {
	if w := day.Weekday(); w != time.Saturday && w != time.Sunday {
		return
	}
	if tint := p.weekend.background(0); tint != 0 {
		cv.FillRect(r, tint)
	}
}

// eventCount says how many events a day has.
func eventCount(n int) string {
	if n == 0 {
		return Tr("No events")
	}
	return fmt.Sprintf(TrN("%d event", "%d events", n), n)
}
