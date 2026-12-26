package widget

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/testbuild"
)

func TestAddingInternedClassesAllocatesNothing(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	warm := NewSpacer(0, 0)
	warm.AddClass("row", "dim")
	fresh := make([]*Spacer, 64)
	for i := range fresh {
		fresh[i] = NewSpacer(0, 0)
	}
	i := 0
	allocs := testbuild.AllocsPerRun(len(fresh)-1, func() {
		fresh[i].AddClass("row")
		fresh[i].AddClass("dim")
		i++
	})
	if allocs != 0 {
		t.Errorf("adding two classes another widget already carries allocates %v times, want none", allocs)
	}
	if fresh[0].classes != warm.classes {
		t.Error("widgets carrying the same classes in the same order hold different lists")
	}
}

func TestClassListsKeepTheirOrderAcrossChanges(t *testing.T) {
	w := NewSpacer(0, 0)
	w.AddClass("a", "b", "", "a", "c")
	if got := w.Classes(); !slices.Equal(got, []string{"a", "b", "c"}) {
		t.Fatalf("classes %v, want a b c", got)
	}
	w.RemoveClass("b", "missing", "b")
	if got := w.Classes(); !slices.Equal(got, []string{"a", "c"}) {
		t.Fatalf("classes after removing b %v, want a c", got)
	}
	other := NewSpacer(0, 0)
	other.AddClass("a", "c")
	if w.classes != other.classes {
		t.Error("a list shrunk to a c and one grown to a c differ")
	}
	w.SetClasses("c", "d", "c")
	if got := w.Classes(); !slices.Equal(got, []string{"c", "d"}) {
		t.Fatalf("classes after SetClasses %v, want c d", got)
	}
	w.Classes()[0] = "mutated"
	if !w.HasClass("c") || w.HasClass("mutated") {
		t.Error("writing to Classes' result changed the widget's classes")
	}
	w.SetClasses()
	if w.classes != nil || len(w.Classes()) != 0 {
		t.Errorf("SetClasses() left %v", w.Classes())
	}
}

// Toggling a class off and on again, as a pulse does twice a second,
// allocates nothing once both lists exist: removing copied the list
// first (#779).
func TestTogglingAClassAllocatesNothing(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	w := NewSpacer(0, 0)
	w.AddClass("segment", "urgent", "occupied")
	toggle := func() {
		w.SetClass("urgent", false)
		w.SetClass("urgent", true)
	}
	toggle()
	if allocs := testbuild.AllocsPerRun(100, toggle); allocs != 0 {
		t.Errorf("toggling a class allocates %v times, want none", allocs)
	}
	if got := w.Classes(); !slices.Equal(got, []string{"segment", "occupied", "urgent"}) {
		t.Errorf("classes after the toggles %v, want segment occupied urgent", got)
	}
}
