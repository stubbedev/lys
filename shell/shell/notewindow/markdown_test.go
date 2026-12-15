package notewindow

import "testing"

func applied(text string, e edit) string {
	rs := []rune(text)
	return string(rs[:e.from]) + e.insert + string(rs[e.to:])
}

type shortcutCase struct {
	text             string
	start, end       int
	want             string
	selStart, selEnd int
}

func checkShortcut(t *testing.T, name string, run shortcut, cases []shortcutCase) {
	t.Helper()
	for _, c := range cases {
		e, ok := run([]rune(c.text), c.start, c.end)
		if !ok {
			t.Errorf("%s on %q [%d,%d) did nothing", name, c.text, c.start, c.end)
			continue
		}
		if got := applied(c.text, e); got != c.want || e.selStart != c.selStart || e.selEnd != c.selEnd {
			t.Errorf("%s on %q [%d,%d) gave %q selecting [%d,%d), want %q selecting [%d,%d)", name, c.text, c.start, c.end, got, e.selStart, e.selEnd, c.want, c.selStart, c.selEnd)
		}
	}
}

func TestBoldWrapsTheSelectionAndUnwrapsIt(t *testing.T) {
	checkShortcut(t, "bold", wrapIn(markBold), []shortcutCase{
		{"buy milk", 4, 8, "buy **milk**", 6, 10},
		{"buy **milk**", 6, 10, "buy milk", 4, 8},
		{"buy ", 4, 4, "buy ****", 6, 6},
		{"ünï", 0, 3, "**ünï**", 2, 5},
	})
}

func TestTheOtherMarksWrapAlike(t *testing.T) {
	checkShortcut(t, "italic", wrapIn(markItalic), []shortcutCase{{"a word", 2, 6, "a _word_", 3, 7}, {"a _word_", 3, 7, "a word", 2, 6}})
	checkShortcut(t, "strike", wrapIn(markStrike), []shortcutCase{{"done", 0, 4, "~~done~~", 2, 6}})
	checkShortcut(t, "code", wrapIn(markCode), []shortcutCase{{"run ls", 4, 6, "run `ls`", 5, 7}})
}

func TestAMarkOnOnlyOneSideIsNotTakenOff(t *testing.T) {
	checkShortcut(t, "bold", wrapIn(markBold), []shortcutCase{{"**milk", 2, 6, "****milk**", 4, 8}})
}

func TestLinkPutsTheCaretWhereTheTargetOrTextGoes(t *testing.T) {
	checkShortcut(t, "link", link, []shortcutCase{
		{"see docs", 4, 8, "see [docs]()", 11, 11},
		{"see ", 4, 4, "see []()", 5, 5},
	})
}

func TestEnterInAListItemStartsTheNextOne(t *testing.T) {
	checkShortcut(t, "enter", continueList, []shortcutCase{
		{"- milk", 6, 6, "- milk\n- ", 9, 9},
		{"  * eggs\nrest", 8, 8, "  * eggs\n  * \nrest", 13, 13},
		{"9. nine", 7, 7, "9. nine\n10. ", 12, 12},
		{"1) one", 6, 6, "1) one\n2) ", 10, 10},
		{"- [x] done", 10, 10, "- [x] done\n- [ ] ", 17, 17},
		{"- milk", 3, 3, "- m\n- ilk", 6, 6},
	})
}

func TestEnterOnAnEmptyItemEndsTheList(t *testing.T) {
	checkShortcut(t, "enter", continueList, []shortcutCase{
		{"- milk\n- ", 9, 9, "- milk\n", 7, 7},
		{"1. one\n2. [ ] \nafter", 14, 14, "1. one\n\nafter", 7, 7},
	})
}

func TestEnterOutsideAListItemIsTheTextAreasOwn(t *testing.T) {
	for _, c := range []struct {
		text       string
		start, end int
	}{
		{"plain line", 10, 10},
		{"-not a list", 11, 11},
		{"- milk", 1, 1},
		{"- milk", 2, 6},
		{"#. heading", 10, 10},
	} {
		if e, ok := continueList([]rune(c.text), c.start, c.end); ok {
			t.Errorf("Enter on %q [%d,%d) took the key: %+v", c.text, c.start, c.end, e)
		}
	}
}
