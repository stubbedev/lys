package search

import (
	"testing"

	"github.com/stubbedev/lys/shell/service/launcher"
)

// What a row reads decides whether rows arriving late are shown.
func TestRowsAreTheSameWhereTheyReadTheSame(t *testing.T) {
	rows := func(change func(r *Row)) []Row {
		r := Row{Entry: &Entry{ID: "a", Title: "A"}}
		change(&r)
		return []Row{{Header: "Apps"}, r}
	}
	was := rows(func(*Row) {})
	for _, c := range []struct {
		name   string
		change func(r *Row)
		same   bool
	}{
		{"nothing", func(*Row) {}, true},
		{"keywords, which do not show", func(r *Row) { r.Entry.Keywords = "k" }, true},
		{"the title", func(r *Row) { r.Entry.Title = "B" }, false},
		{"the alert", func(r *Row) { r.Entry.Alert = "full" }, false},
		{"the icon", func(r *Row) { r.Entry.Icon = launcher.IconName("other") }, false},
		{"the tint", func(r *Row) { r.Entry.Tint = 1 }, false},
		{"the quick key", func(r *Row) { r.quick = "q" }, false},
	} {
		if got := SameRows(was, rows(c.change)); got != c.same {
			t.Errorf("with %s changed the rows are the same: %t", c.name, got)
		}
	}
	if SameRows(was, was[:1]) {
		t.Error("fewer rows are the same")
	}
}
