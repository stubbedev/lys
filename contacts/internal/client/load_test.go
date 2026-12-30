package client

import (
	"fmt"
	"testing"

	"github.com/stubbedev/lys/contacts/contactstest"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/desktop/shell/windowtest"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/ui/widget"
)

const manyPeople = 400

func TestTheLoadOfAWindowWithManyPeople(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	treetest.BundledIcons(t)
	hs := newHarness(t, func(s *served) {
		cards := make([]string, manyPeople)
		for i := range cards {
			cards[i] = lines(fmt.Sprintf("UID:u%d", i), fmt.Sprintf("FN:%c Person %d", 'A'+i%26, i), fmt.Sprintf("N:Person %d;%c;;;", i, 'A'+i%26), fmt.Sprintf("EMAIL:p%d@example.org", i), fmt.Sprintf("TEL;TYPE=CELL:+351 912 %06d", i), "ORG:Harbour Office", "NOTE:Met in Porto")
		}
		s.holds(contactstest.Name, cards...)
		contactstest.Sent(t, s.store, s.book(contactstest.Name))
	}, setup{})
	m := hs.Meter(hs.c.Root(), windowWidth, windowHeight)
	m.HoldOpening(t, windowWidth, windowHeight, func() (widget.Widget, func()) {
		c := New(hs.c.cfg)
		c.Start()
		return c.Root(), c.Close
	}, windowtest.Load{Allocs: 14000, Bytes: 6500000, Painted: 880000, Asked: 7})
	c := hs.c
	m.Hold(t,
		windowtest.Step{
			Name: "scrolling the list", Do: func(int) { c.list.list.ScrollBy(0, 1) },
			Within: windowtest.Load{Allocs: 300, Bytes: 30000, Painted: 190000},
		},
		windowtest.Step{
			Name: "the next person", Do: func(i int) { c.list.list.Select(i + 3) },
			Within: windowtest.Load{Allocs: 1500, Bytes: 230000, Painted: 670000, Asked: 5},
		},
		windowtest.Step{
			Name: "typing in the search", Do: func(i int) { c.list.search.OnSearchChanged(windowtest.Typed("person", i)) },
			Within: windowtest.Load{Allocs: 2200, Bytes: 190000, Painted: 210000, Asked: 1},
		},
		windowtest.Step{
			Name: "another place", Do: func(i int) { c.show(Place{Kind: []PlaceKind{PlaceKind(0), PlaceDays}[i%2]}) },
			Within: windowtest.Load{Allocs: 12000, Bytes: 1260000, Painted: 870000, Asked: 6},
		},
		windowtest.Step{
			Name: "a change elsewhere", Do: func(int) { c.Changed() },
			Within: windowtest.Load{Allocs: 10000, Bytes: 700000, Painted: 210000, Asked: 2},
		},
	)
	var first *kind
	hs.Do(func() { c.show(Place{}) })
	hs.Do(func() { c.list.list.Select(9) })
	hs.Do(func() { first = c.page.card().fields[0].kind })
	field := hs.types(first, "x").in.first.(*widget.Entry)
	m.Hold(t, windowtest.Step{
		Name: "typing in a card", Do: func(int) { field.Insert("a") },
		Within: windowtest.Load{Allocs: 200, Bytes: 10000, Painted: 13000},
	})
}
