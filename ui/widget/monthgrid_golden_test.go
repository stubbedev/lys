package widget

import "testing"

func TestGoldenMonthGrid(t *testing.T) {
	for _, shot := range eventScales("monthgrid") {
		withTheme(t, shot.th, func() {
			g := NewMonthGrid(diaryText(t), diarySource(t, monthDiary(t)), october(21))
			NewGolden(t, g, shot.name, goldenTheme(shot.th), goldenFrame(shot.th.Px(960), shot.th.Px(640)))
		})
	}
	for _, shot := range bothPalettes("monthgrid-drag") {
		withTheme(t, shot.th, func() {
			g := NewMonthGrid(diaryText(t), diarySource(t, monthDiary(t)), october(21))
			NewGolden(t, g, shot.name, goldenTheme(shot.th), goldenFrame(800, 700), goldenAfterArrange(func() {
				from := eventCenter(t, g, "sprint")
				g.PressAt(from)
				g.DragMove(Point{X: from.X + 260, Y: from.Y + 60})
				g.Arrange(g.Bounds())
			}))
		})
	}
}
