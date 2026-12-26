package settings

import (
	"fmt"
	"testing"

	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/ui/widget"
)

func mustPartAt[T any](w widget.Widget) T {
	p, ok := partAt[T](w)
	if !ok {
		panic(fmt.Sprintf("%T shows no %T", w, p))
	}
	return p
}

func partsIn[T any](root widget.Widget) []T {
	var out []T
	treetest.Walk(root, func(w widget.Widget) {
		if p, ok := behind(w).(T); ok {
			out = append(out, p)
		}
	})
	return out
}

func firstPart[T any](t *testing.T, root widget.Widget) T {
	t.Helper()
	all := partsIn[T](root)
	if len(all) == 0 {
		var zero T
		t.Fatalf("no %T in the tree", zero)
		return zero
	}
	return all[0]
}

func TestTheTreeShowsThePartAWidgetIsTheRootOf(t *testing.T) {
	k := testKit(t, "")
	insets := newInsetRow(k.label("inset"))
	if got, ok := partAt[*insetRow](insets.widget()); !ok || got != insets {
		t.Errorf("the root of an inset row shows %v, want the row", got)
	}
	if got, ok := partAt[*toggle](insets.widget()); ok {
		t.Errorf("the root of an inset row shows the toggle %v", got)
	}
	plain := k.label("plain")
	if got, ok := partAt[*widget.Label](plain); !ok || got != plain {
		t.Errorf("a label no part shows is %v, want itself", got)
	}
	ddc := newDDCSwitch(k, slotAt[bool](k.store, "dock.auto-hide"), func() i2cAccess { return i2cAccess{} })
	if got, ok := partAt[*ddcSwitch](ddc.widget()); !ok || got != ddc {
		t.Errorf("a switch built on a toggle shows %v, want the outer part", got)
	}
	if got, ok := partAt[*toggle](ddc.widget()); ok {
		t.Errorf("a switch built on a toggle shows the toggle %v inside it", got)
	}
}
