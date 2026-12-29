package widget

import "testing"

func TestGoldenTimeGrid(t *testing.T) {
	size := func(th *Theme, w, h int) goldenOption { return goldenFrame(th.Px(w), th.Px(h)) }
	for _, shot := range eventScales("timegrid-week") {
		withTheme(t, shot.th, func() {
			NewGolden(t, newDiaryGrid(t, weekDiary(t), weekDays), shot.name, goldenTheme(shot.th), size(shot.th, 1000, 640))
		})
	}
	for _, shot := range bothPalettes("timegrid-day-zones") {
		withTheme(t, shot.th, func() {
			g := newDiaryGrid(t, weekDiary(t), 1)
			g.SetSecondZone(zoneOf(t, "Asia/Kolkata"))
			g.SetLaneOpen(true)
			g.SetHourHeight(84)
			g.Select("review")
			NewGolden(t, g, shot.name, goldenTheme(shot.th), size(shot.th, 520, 560), goldenFocus(g))
		})
	}
	for _, shot := range bothPalettes("timegrid-swipe") {
		withTheme(t, shot.th, func() {
			g := newDiaryGrid(t, monthDiary(t), weekDays)
			NewGolden(t, g, shot.name, goldenTheme(shot.th), size(shot.th, 1000, 420), goldenAfterArrange(func() {
				g.ScrollPixels(380, 0)
				g.Arrange(g.Bounds())
			}))
		})
	}
	for _, shot := range bothPalettes("timegrid-drag") {
		withTheme(t, shot.th, func() {
			g := newDiaryGrid(t, weekDiary(t), 3)
			NewGolden(t, g, shot.name, goldenTheme(shot.th), size(shot.th, 640, 520), goldenAfterArrange(func() {
				b, _ := g.EventBounds("gym")
				from := Point{X: b.X + b.W/2, Y: b.Y + b.H/2}
				g.PressAt(from)
				g.DragMove(Point{X: from.X - 150, Y: from.Y + 70})
				g.Arrange(g.Bounds())
			}))
		})
	}
}

func withTheme(t *testing.T, th *Theme, run func()) {
	t.Helper()
	prev := Current()
	SetTheme(th)
	defer SetTheme(prev)
	run()
}
