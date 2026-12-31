package widget

import (
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/render"
)

// TestCalendarMarksAndDetail pins marks as dates (they survive a view
// change and stay with their month) and the per-day detail tooltip
// following the hovered day.
func TestCalendarMarksAndDetail(t *testing.T) {
	face := chromeFace(t)
	day := func(d int) Date { return Date{2026, time.September, d} }
	c := NewCalendar(TextFace{Font: face, Px: 13}, Date{}, day(14))
	c.MarkDay(day(3))
	c.MarkDay(day(20))
	c.UnmarkDay(day(20))
	if !c.DayMarked(day(3)) || c.DayMarked(day(20)) || c.DayMarked(day(3).AddMonths(1)) {
		t.Error("marks are not per date")
	}
	c.Detail = func(d Date) string {
		if d.Day == 14 {
			return "Release"
		}
		return ""
	}
	c.SetTooltip("calendar")
	SizeWithin(c, Size{W: 400, H: 400})
	c.Arrange(render.Rect{W: 400, H: 400})
	marked := a11yMarks(t)
	c.HoverMove(center(t, c, day(14)))
	if got := c.TooltipText(); got != "Release" || !marked() {
		t.Errorf("tooltip over the 14th = %q, want its detail, marked for assistive technology", got)
	}
	c.HoverMove(center(t, c, day(14)))
	if marked() {
		t.Error("a move within the day marked a change")
	}
	c.HoverMove(center(t, c, day(15)))
	if got := c.TooltipText(); got != "calendar" || !marked() {
		t.Errorf("tooltip over a day without detail = %q, want the calendar's own, marked", got)
	}
	c.ClearMarks()
	if c.DayMarked(day(3)) {
		t.Error("ClearMarks kept a mark")
	}
}

// SetMarks repaints for other days and not for the same, however they come.
func TestTheSameMarksAgainRepaintNothing(t *testing.T) {
	day := func(d int) Date { return Date{2026, time.September, d} }
	c := NewCalendar(TextFace{Font: chromeFace(t), Px: 13}, Date{}, day(14))
	SizeWithin(c, Size{W: 400, H: 400})
	c.Arrange(render.Rect{W: 400, H: 400})
	CollectDamage(c)
	for _, step := range []struct {
		name     string
		days     []Date
		repaints bool
	}{
		{"none", nil, false},
		{"two", []Date{day(3), day(20)}, true},
		{"the same in another order, one twice", []Date{day(20), day(3), day(3)}, false},
		{"one of them", []Date{day(3)}, true},
		{"none again", nil, true},
	} {
		c.SetMarks(step.days...)
		if _, damaged := CollectDamage(c); damaged != step.repaints {
			t.Errorf("%s: repaints %v, want %v", step.name, damaged, step.repaints)
		}
		for d := 1; d <= 30; d++ {
			if got, want := c.DayMarked(day(d)), slices.Contains(step.days, day(d)); got != want {
				t.Errorf("%s: day %d is marked: %v, want %v", step.name, d, got, want)
			}
		}
	}
}

// TestGoldenCalendarMarks pins the mark dots, on a plain day and on
// the selected one.
func TestGoldenCalendarMarks(t *testing.T) {
	face := goldenFace(t)
	th := DarkTheme()
	day := func(d int) Date { return Date{2026, time.September, d} }
	cal := NewCalendar(TextFace{Font: face, Px: 13}, day(3), day(14))
	for _, d := range []int{8, 14, 22} {
		cal.MarkDay(day(d))
	}
	NewGolden(t, cal, "calendar-marks", goldenTheme(th))
}

func TestCalendarOnMonthFollowsTheView(t *testing.T) {
	day := func(m time.Month, d int) Date { return Date{2026, m, d} }
	c := NewCalendar(TextFace{Font: chromeFace(t), Px: 13}, Date{}, day(time.September, 14))
	var months []Date
	c.OnMonth = func(first Date) { months = append(months, first) }

	c.nav[1].OnClick()
	c.nav[0].OnClick()
	c.ShowMonth(day(time.September, 30))
	c.Select(day(time.September, 2))
	c.Select(day(time.December, 24))
	c.KeyAction(KeyNextPage, 0)
	want := []Date{day(time.October, 1), day(time.September, 1), day(time.December, 1), {2027, time.January, 1}}
	if len(months) != len(want) {
		t.Fatalf("OnMonth fired with %v, want %v", months, want)
	}
	for i := range want {
		if months[i] != want[i] {
			t.Errorf("OnMonth %d = %v, want %v", i, months[i], want[i])
		}
	}
}
