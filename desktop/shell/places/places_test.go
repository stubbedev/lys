package places

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/testhome"
	"github.com/stubbedev/lys/ui/widget"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestPlacesTellWhichIsChosenByHandAlone(t *testing.T) {
	var shown, dropped []string
	s := New(Config[string]{
		Font: treetest.Font(t), Scale: 1, Name: "Places",
		Show: func(k string) { shown = append(shown, k) }, Activate: func() {},
		Menu: func(widget.Widget) []widget.MenuItem { return nil },
		Takes: func(k string, mimes []string) string {
			if k == "work" {
				return mimes[0]
			}
			return ""
		},
		Drop: func(k, _ string, data []byte) { dropped = append(dropped, k+string(data)) },
	})
	rows := []Row[string]{
		{Key: "all", Icon: symbolic.User, Title: "All"},
		{Key: "work", Icon: symbolic.Tag, Title: "Work", Heading: "Groups", Count: "2", Said: "two people"},
		{Key: "home", Icon: symbolic.Tag, Title: "Home", Heading: "Groups"},
	}
	if !s.Become(rows) || s.Become(slices.Clone(rows)) {
		t.Error("only other rows are others")
	}
	if !s.Mark("home") || s.Mark("gone") || len(shown) != 0 {
		t.Errorf("marking shows %q", shown)
	}
	at, _ := s.Index("work")
	s.List.Select(at)
	if !slices.Equal(shown, []string{"work"}) {
		t.Errorf("shown are %q", shown)
	}
	if _, chosen := s.Chosen(); !chosen {
		t.Error("none is chosen")
	}
	headings := 0
	for _, text := range treetest.Labels(s.Root) {
		if text == "Groups" {
			headings++
		}
	}
	if headings != 1 {
		t.Errorf("%d headings over two rows of one", headings)
	}
	for i, d := range treetest.All[*placeDrop[string]](s.Root) {
		takes := d.DragEnter([]string{mediatype.Text}, widget.Point{}) != ""
		if takes != (rows[i].Key == "work") || takes != d.HasClass(dropping) {
			t.Errorf("%s takes a drop: %t", rows[i].Title, takes)
		}
		if takes {
			d.Drop(mediatype.Text, []byte("!"), widget.Point{})
		}
		if d.HasClass(dropping) {
			t.Errorf("%s is left marked", rows[i].Title)
		}
	}
	if !slices.Equal(dropped, []string{"work!"}) {
		t.Errorf("dropped are %q", dropped)
	}
}
