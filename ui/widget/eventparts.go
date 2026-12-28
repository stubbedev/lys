package widget

import (
	"fmt"
	"time"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/internal/style"
)

// eventParts are the style nodes the calendar views share.
type eventParts struct {
	title, heading, today, weekend, now, hours stylePart
}

func (p *eventParts) init(owner Widget) {
	for class, part := range map[string]*stylePart{"title": &p.title, "heading": &p.heading, "today": &p.today, "weekend": &p.weekend, "now": &p.now, "hours": &p.hours} {
		part.AddClass(class)
	}
	setParents(owner, p.kids(nil)...)
}

func (p *eventParts) kids(buf []Widget) []Widget {
	return append(buf, &p.title, &p.heading, &p.today, &p.weekend, &p.now, &p.hours)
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

// paintDay paints a day's number in disc, which it fills for today.
func (p *eventParts) paintDay(cv *render.Canvas, today bool, disc render.Rect, number *render.ShapedText, ink render.Color) {
	if today {
		cv.RoundedRect(disc, disc.W/2, p.today.background(Current().Accent))
		ink = p.today.foreground(Current().OnAccent)
	}
	x := disc.X + int(float64((float64(disc.W)-number.Advance())/2)+0.5)
	number.Draw(cv, x, disc.Y+(disc.H-number.LineHeight())/2+int(number.Ascent()+0.5), ink)
}

// leftOut is how many events a day has no room for, and how it says so.
type leftOut struct {
	n    int
	text string
}

func leftOuts(counts []int) []leftOut {
	outs := make([]leftOut, len(counts))
	for i, n := range counts {
		if n > 0 {
			outs[i] = leftOut{n, fmt.Sprintf(TrN("%d more", "%d more", n), n)}
		}
	}
	return outs
}

func (o leftOut) paint(cv *render.Canvas, face TextFace, box render.Rect) {
	if o.n == 0 {
		return
	}
	box.X += atScale(eventPadX)
	box.W -= atScale(eventPadX)
	text := render.EllipsizeText(face.Font, o.text, EllipsizeEnd, float64(box.W), face.Px)
	face.Font.DrawAligned(cv, text, box, face.Px, Current().TextMuted, render.AlignStart)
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
