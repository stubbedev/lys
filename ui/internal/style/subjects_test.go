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

func TestStructBelowIsTheSubjectsOfRulesReadingAPositionAbove(t *testing.T) {
	s := parseOne(t, `
		.row:first-child .title { color: #ff0000; }
		.row:not(:last-child) > .note { color: #ff0000; }
		.row + .row #close { color: #ff0000; }
		.row:nth-child(odd) { color: #ff0000; }
		.row ~ .row { color: #ff0000; }
		.pane:first-child label.hint { color: #ff0000; }
	`)
	below := &s.Sensitivity().StructBelow
	for _, c := range []struct {
		element, id string
		classes     []string
		want        bool
	}{
		{"label", "", []string{"title"}, true},
		{"label", "", []string{"note"}, true},
		{"button", "close", nil, true},
		{"label", "", []string{"hint"}, true},
		{"box", "", []string{"row"}, false},
		{"box", "", []string{"pane"}, false},
		{"label", "", nil, false},
	} {
		if got := below.Has(c.element, c.id, c.classes); got != c.want {
			t.Errorf("a moved sibling restyles %s#%s%v below it: %v, want %v", c.element, c.id, c.classes, got, c.want)
		}
	}
	if below.All {
		t.Error("a moved sibling restyles every node below it, though no rule reading a position above files under the universal bucket")
	}
	if !parseOne(t, `.row:first-child label { color: #ff0000; }`).Sensitivity().StructBelow.Elements["label"] {
		t.Error("an element subject below a position is not one")
	}
	if e := parseOne(t, `.row:first-child { color: #ff0000; } .a + .b { color: #ff0000; }`).Sensitivity().StructBelow; !e.Empty() {
		t.Errorf("rules reading positions on their subjects alone restyle below a moved sibling: %+v", e)
	}
}

func TestStateHoldersAreTheNodesASelectorReadsAStateOn(t *testing.T) {
	s := parseOne(t, `
		.row:hover > .name { color: #ff0000; }
		button:is(:focus) label { color: #ff0000; }
		.pane :not(.card:checked) > .note { color: #ff0000; }
		.field:enabled { color: #ff0000; }
		entry:read-write + .hint { color: #ff0000; }
		:active > .icon { color: #ff0000; }
		@scope (.card:selected) to (.edge:focus-within) { .x { color: #ff0000; } }
	`)
	holders := &s.Sensitivity().StateHolders
	for _, c := range []struct {
		element string
		classes []string
		state   State
		want    State
	}{
		{"box", []string{"row"}, Hover | Focus, Hover},
		{"label", []string{"name"}, Hover, 0},
		{"box", []string{"rows"}, Hover, 0},
		{"button", nil, Focus | Hover, Focus},
		{"label", nil, Focus, 0},
		{"box", []string{"card"}, Checked, Checked},
		{"box", []string{"pane"}, Checked, 0},
		{"box", []string{"field"}, Disabled, Disabled},
		{"entry", nil, ReadOnly | Disabled, ReadOnly},
		{"box", []string{"rows"}, Active | Hover, Active},
		{"box", []string{"card"}, Selected | Checked, Selected | Checked},
		{"box", []string{"edge"}, FocusWithin | Selected, FocusWithin},
		{"box", []string{"x"}, Selected | FocusWithin, 0},
	} {
		if got := holders.Of(c.state, c.element, "", c.classes); got != c.want {
			t.Errorf("states %b read on %s%v: %b, want %b", c.state, c.element, c.classes, got, c.want)
		}
	}
}
