package style

import "testing"

func TestAncestorStateSubjectsAreTheRulesSubjects(t *testing.T) {
	s := parseOne(t, `
		.win:focus .title { color: #ff0000; }
		.win:focus #close, .win:focus-within label { color: #ff0000; }
		.win:hover > * { color: #ff0000; }
		.row:focus { color: #ff0000; }
		.pane:is(.win:focus *) .note { color: #ff0000; }
	`)
	bit := func(st State) *Subjects {
		for b := range stateBits {
			if st == 1<<b {
				return &s.Sensitivity().AncestorStateSubjects[b]
			}
		}
		t.Fatalf("state %v is no single bit", st)
		return nil
	}
	focus := bit(Focus)
	for _, c := range []struct {
		element, id string
		classes     []string
		want        bool
	}{
		{"label", "", []string{"title"}, true},
		{"button", "close", nil, true},
		{"label", "", []string{"note"}, true},
		{"label", "", []string{"row"}, false},
		{"label", "", nil, false},
		{"box", "", []string{"pane"}, false},
	} {
		if got := focus.Has(c.element, c.id, c.classes); got != c.want {
			t.Errorf(":focus on an ancestor restyles %s#%s%v: %v, want %v", c.element, c.id, c.classes, got, c.want)
		}
	}
	if focus.All {
		t.Error(":focus on an ancestor restyles every node, though no rule reading it there files under the universal bucket")
	}
	if within := bit(FocusWithin); !within.Has("label", "", nil) || within.Has("box", "", nil) {
		t.Error(":focus-within on an ancestor restyles other than the labels")
	}
	if !bit(Hover).All {
		t.Error(":hover on an ancestor with a universal subject does not restyle every node")
	}
	if bit(Checked).Has("label", "", []string{"title"}) {
		t.Error("a state no rule reads on an ancestor restyles a subject")
	}
}
