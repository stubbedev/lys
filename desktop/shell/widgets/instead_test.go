package widgets

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/ui/widget"
)

func TestTheLineOfAnotherSearchIsShownAndHeardOnlyWhileThereIsOne(t *testing.T) {
	line := NewInstead(Metrics{Font: treetest.Font(t), Scale: 1})
	widget.SetAnnouncementsHeard(true)
	defer widget.SetAnnouncementsHeard(false)
	widget.TakeAnnouncements(nil)
	for _, tc := range []struct {
		words string
		heard bool
	}{{"", false}, {"recipe", true}, {"recipe", false}, {"bread", true}, {"", false}} {
		line.Tell(tc.words)
		if line.Visible() != (tc.words != "") {
			t.Errorf("for %q it is shown: %v", tc.words, line.Visible())
		}
		var want, heard []string
		if tc.heard {
			want = []string{shelllocale.InsteadOf(tc.words)}
		}
		for _, a := range widget.TakeAnnouncements(nil) {
			heard = append(heard, a.Text)
		}
		if !slices.Equal(heard, want) {
			t.Errorf("for %q a screen reader says %q, want %q", tc.words, heard, want)
		}
		if got := treetest.Labels(line); tc.words != "" && !slices.Equal(got, []string{shelllocale.InsteadOf(tc.words)}) {
			t.Errorf("for %q it says %q", tc.words, got)
		}
	}
}
