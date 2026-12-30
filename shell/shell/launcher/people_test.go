package launcher

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/contacts/contactstest"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/shell/service/launcher/search"
	"github.com/stubbedev/lys/ui/anim"
	"github.com/stubbedev/lys/ui/widget"
)

// foundPeople is a book the launcher searches.
type foundPeople struct{ *contactstest.Book }

func (b foundPeople) Search(ctx context.Context, words string, limit uint32) ([]contactsapi.Summary, error) {
	found, err := b.Recipients(ctx, words, limit)
	out := make([]contactsapi.Summary, 0, len(found))
	for _, r := range found {
		if r.ID != "" {
			out = append(out, contactsapi.Summary{ID: r.ID, Name: r.Name})
		}
	}
	return out, err
}

// cardSurface opens popovers for the panel, and shows the last.
type cardSurface struct {
	shown widget.Widget
	opts  widget.PopoverOptions
}

func (*cardSurface) OpenMenu(widget.Boundser, widget.TextFace, []widget.MenuItem, widget.MenuOptions) {
}

func (*cardSurface) Focus(widget.Widget) error { return nil }

func (s *cardSurface) OpenPopover(_ widget.Boundser, content widget.Widget, opts widget.PopoverOptions) func() {
	s.shown, s.opts = content, opts
	return func() { s.shown = nil }
}

// peopleHarness is a panel that finds the people of a book, with their cards
// where cards is set.
type peopleHarness struct {
	*panelHarness
	p       *panel
	surface *cardSurface
	did     []string
	now     time.Time
}

func newPeopleHarness(t *testing.T, cards bool) *peopleHarness {
	t.Helper()
	treetest.BundledIcons(t)
	h := &peopleHarness{panelHarness: newPanelHarness(t), surface: &cardSurface{}, now: time.Unix(0, 0)}
	book := foundPeople{contactstest.NewBook(contactsapi.Mailbox{Name: "Grace Hopper", Address: "grace@navy.example"})}
	h.cfg.Launcher.Search.Providers = []config.LauncherSearchProvider{config.SearchContacts}
	deps := h.s.d.Search
	h.s.d.Search = func() search.Deps {
		d := deps()
		d.Contacts = &search.People{Book: book, After: func(ctx context.Context, _ time.Duration) bool { return ctx.Err() == nil }}
		return d
	}
	if cards {
		h.s.d.People = func() *People {
			return &People{
				Book:  book,
				Open:  func(id contactsapi.CardID) { h.did = append(h.did, "open "+string(id)) },
				New:   func(who contactsapi.Mailbox) { h.did = append(h.did, "new "+who.Address) },
				Write: func(who contactsapi.Mailbox) { h.did = append(h.did, "write "+who.Address) },
			}
		}
	}
	h.clock = anim.NewClock(func() time.Time { return h.now })
	h.p, _ = h.openPanel()
	widget.SetSurfaceHost(h.p.v.root, h.surface)
	h.typed(h.p, "grace")
	h.waitTitles(h.p, "Grace Hopper")
	widget.ArrangeOwn(h.p.v.root, render.Rect{W: 1600, H: 1000})
	return h
}

func (h *peopleHarness) pass(d time.Duration) {
	h.loop.pump()
	h.now = h.now.Add(d)
	h.clock.Tick(h.now)
	h.loop.pump()
}

var graceSays = []string{"Grace Hopper", "grace@navy.example", "Write", "Open in Contacts"}

func (h *peopleHarness) says() []string {
	if h.surface.shown == nil {
		return nil
	}
	return treetest.Labels(h.surface.shown)
}

func TestTheQuickLookKeyOpensTheCardOfAPerson(t *testing.T) {
	for press, did := range map[string]string{"Open in Contacts": "open grace@navy.example", "Write": "write grace@navy.example"} {
		h := newPeopleHarness(t, true)
		if !h.key("Shift+space") {
			t.Fatal("Shift+Space was not taken")
		}
		h.until("the card", func() bool { return h.surface.shown != nil })
		if got := h.says(); !slices.Equal(got, graceSays) {
			t.Errorf("the card says %q, want %q", got, graceSays)
		}
		if h.surface.opts.NoGrab || h.surface.opts.Focus == nil || h.p.v.ql.shown() {
			t.Errorf("the card opened with %+v, Quick Look %v, want the keyboard in the card alone", h.surface.opts, h.p.v.ql.shown())
		}
		treetest.Button(t, h.surface.shown, press).OnClick()
		h.until("the panel gone", func() bool { return h.s.panel == nil && h.surface.shown == nil })
		h.until("what "+press+" does", func() bool {
			for _, timer := range h.timers {
				if timer.d == typeSettle && !timer.stopped {
					timer.stopped = true
					timer.fn()
				}
			}
			return slices.Equal(h.did, []string{did})
		})
	}
}

func TestAPointerThatRestsOnAPersonOpensTheirCard(t *testing.T) {
	h := newPeopleHarness(t, true)
	router := h.panelHarness.harness.windows[0].router
	row := h.p.v.list.bound[h.p.sel]
	at := row.Bounds()
	router.Move(widget.Point{X: at.X + 4, Y: at.Y + 4})
	const step = 100 * time.Millisecond
	came := h.now
	h.until("the card", func() bool {
		h.pass(step)
		return h.surface.shown != nil
	})
	if rested := h.now.Sub(came); rested <= step {
		t.Errorf("the card opened %v after the pointer came, want it to rest first", rested)
	}
	if got := h.says(); !slices.Equal(got, graceSays) || !h.surface.opts.NoGrab {
		t.Errorf("the card says %q with %+v, want %q and the keyboard left to the field", got, h.surface.opts, graceSays)
	}
	h.typed(h.p, "grac")
	if h.surface.shown != nil {
		t.Error("the card outlives the rows it was over")
	}
}

func TestLateRowsCloseTheCardOfWhomTheyMove(t *testing.T) {
	h := newPeopleHarness(t, true)
	h.key("Shift+space")
	h.until("the card", func() bool { return h.surface.shown != nil })
	found := slices.Clone(h.p.frame.Rows)
	late := h.p.frame
	late.Late, late.Rows = true, slices.Clone(found)
	h.p.results(late)
	if h.surface.shown == nil {
		t.Error("late rows that leave the person where they were closed the card")
	}
	late.Rows = append([]search.Row{{Entry: &search.Entry{ID: "app", Title: "Grace"}}}, found...)
	h.p.results(late)
	if h.surface.shown != nil {
		t.Error("the card stays over a row that is of another")
	}
}

func TestWithoutContactsAPersonHasNoCard(t *testing.T) {
	h := newPeopleHarness(t, false)
	if h.key("Shift+space"); h.surface.shown != nil || h.p.v.ql.shown() {
		t.Error("something opened for a person nobody can show")
	}
	row := h.p.v.list.bound[h.p.sel]
	h.p.rowRested(row, true)
	h.pass(time.Second)
	if h.surface.shown != nil {
		t.Error("a card opened without contacts")
	}
}
