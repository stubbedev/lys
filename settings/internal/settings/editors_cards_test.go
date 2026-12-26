package settings

import (
	"errors"
	"reflect"
	"testing"

	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
)

func TestARefusedCardWriteIsHeldAsADraftWithTheReason(t *testing.T) {
	k := testKit(t, "")
	var stored any = []any{}
	item := map[string]any{"above": int64(5)}
	refused := errors.New("the target refuses it")
	s := partPlace{read: func() (any, error) { return stored, nil }, write: func(any) error { return refused }, drop: func() error { return nil }, say: func(error) {}}
	c := newCardList(k, slotOf[[]map[string]any](s), thresholdCards)
	c.local = append(c.local, item)
	c.commit()
	if !failedWith(c.draft, locale.T().Get("settings-list-draft"), refused.Error()) || !c.drafting {
		t.Fatalf("a refused write shows draft %v %q over %q", c.draft.root.Visible(), c.draft.Text(), c.draft.detail.Text())
	}
	accepted := memoryPlace(&stored, nil)
	c = newCardList(k, slotOf[[]map[string]any](accepted), thresholdCards)
	c.local = append(c.local, item)
	c.commit()
	if c.draft.root.Visible() || c.drafting || !reflect.DeepEqual(stored, []any{item}) {
		t.Errorf("an accepted write shows draft %v and stored %v", c.draft.root.Visible(), stored)
	}
}

// Every card list wears the card form's classes unless its spec names
// its own: a list of its own cards, each card's header, body, rows and
// labels marked alike.
func TestACardListWearsTheCardFormClassesUnlessItNamesItsOwn(t *testing.T) {
	k := testKit(t, "")
	item := map[string]any{"above": int64(5)}
	var stored any = []any{item}
	s := memoryPlace(&stored, nil)
	plain := thresholdCards
	plain.classed = nil
	for name, tc := range map[string]struct {
		spec cardSpec
		want cardClasses
	}{
		"the card form's": {plain, cardFormClasses},
		"its own":         {thresholdCards, thresholdClasses},
	} {
		c := newCardList(k, slotOf[[]map[string]any](s), tc.spec)
		layOutCards(c)
		for class, n := range map[string]int{tc.want.editor: 1, tc.want.list: 1, tc.want.card: 1, tc.want.header: 1, tc.want.body: 1, tc.want.row: len(tc.spec.fields), tc.want.label: len(tc.spec.fields)} {
			if got := len(treetest.WithClass(c.widget(), class)); got != n {
				t.Errorf("%s classes: %d widgets wear %q, want %d", name, got, class, n)
			}
		}
	}
	if cardFormClasses.row == thresholdClasses.row || cardFormClasses.card != thresholdClasses.card {
		t.Error("the threshold cards should differ from the card form in their rows alone")
	}
}

// A card list stands as places until a layout reaches them, so a long
// list builds the cards its view shows first (#577): nothing of a card
// is built before a layout, every card of a layout that reaches it, and
// a card added later waits for the layout after its rebuild.
func TestACardListBuildsEachCardWhenALayoutReachesIt(t *testing.T) {
	k := testKit(t, "")
	stored := any([]any{map[string]any{"above": int64(10)}, map[string]any{"above": int64(20)}})
	s := partPlace{read: func() (any, error) { return stored, nil }, write: func(any) error { return nil }, drop: func() error { return nil }, say: func(error) {}}
	c := newCardList(k, slotOf[[]map[string]any](s), thresholdCards)
	for i, cd := range c.cards {
		if cd.root != nil || !cd.place.Waiting() {
			t.Fatalf("card %d is built before a layout reached the list", i)
		}
	}
	if n := len(treetest.All[*widget.Entry](c.widget())); n != 0 {
		t.Errorf("the list holds %d card widgets before a layout reached it, want none", n)
	}
	layOutCards(c)
	for i, cd := range c.cards {
		if cd.root == nil || cd.place.Waiting() || len(cd.controls) == 0 {
			t.Errorf("card %d is not built after the layout reached it", i)
		}
	}
	c.local = append(c.local, c.spec.blank())
	c.rebuild()
	if last := c.cards[len(c.cards)-1]; last.root != nil || !last.place.Waiting() {
		t.Error("a card added waits on the layout's reach, and the rebuild built it")
	}
}

// A clock calendar's folder field, a field of its own width, stood packed
// at the header's start with some 390px empty before the trash, while
// the card's Color sits in the control column. An identity that does not
// fill sits at the header's end as a field below sits at its row's; one
// that fills, as an account's id, still takes the header's width.
func TestACardsIdentitySitsWhereItsFieldsWould(t *testing.T) {
	k := testKit(t, "modules:\n  clock:\n    calendars:\n      - path: /tmp/calendar\n  mail:\n    accounts:\n      - id: work\n")
	for _, tc := range []struct{ page, path string }{
		{"clock", "modules.clock.calendars"},
		{"mail", "modules.mail.accounts"},
	} {
		c := cardListFor(t, k, k.store, pageRow(t, tc.page, tc.path))
		themed(k, c.widget())
		if len(c.cards) != 1 {
			t.Fatalf("%s: %d cards", tc.path, len(c.cards))
		}
		end := 0
		treetest.Walk(c.cards[0].identity.widget(), func(w widget.Widget) {
			r, ok := w.(interface{ Role() widget.Role })
			if ok && (r.Role() == widget.RoleEntry || r.Role() == widget.RoleButton) {
				b := w.(widget.Boundser).Bounds()
				end = max(end, b.X+b.W)
			}
		})
		trash := treetest.Button(t, c.cards[0].root, locale.T().Get("settings-list-remove")).Bounds()
		if gap := trash.X - end; gap > choiceCardGap {
			t.Errorf("%s: the identity ends %dpx before the trash", tc.path, gap)
		}
	}
}
