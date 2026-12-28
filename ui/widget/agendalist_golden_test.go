package widget

import "testing"

func TestGoldenAgendaList(t *testing.T) {
	for _, shot := range eventScales("agendalist") {
		withTheme(t, shot.th, func() {
			a := NewAgendaList(diaryText(t), diarySource(t, monthDiary(t)), october(1), 60)
			NewGolden(t, a, shot.name, goldenTheme(shot.th), goldenFrame(shot.th.Px(520), shot.th.Px(620)), goldenAfterArrange(func() { a.Select("dentist") }))
		})
	}
	for _, shot := range bothPalettes("agendalist-pushed") {
		withTheme(t, shot.th, func() {
			a := NewAgendaList(diaryText(t), diarySource(t, weekDiary(t)), october(1), 60)
			NewGolden(t, a, shot.name, goldenTheme(shot.th), goldenFrame(420, 420), goldenAfterArrange(func() {
				a.ShowDay(october(22))
				a.Arrange(a.Bounds())
				a.list.place(a.headFrom(october(23)), 20)
			}))
		})
	}
}
