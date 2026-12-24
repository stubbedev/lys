package modes

import (
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/shell/service/launcher"
)

// labelled are each action's label, in order.
func labelled(actions []launcher.RowAction) []string {
	out := make([]string, len(actions))
	for i, a := range actions {
		out[i] = a.Label
	}
	return out
}

// verbOf is the verb of the action labelled key's message.
func verbOf(t *testing.T, actions []launcher.RowAction, key string) launcher.RowVerb {
	t.Helper()
	i := slices.IndexFunc(actions, func(a launcher.RowAction) bool { return a.Label == shelllocale.T(key) })
	if i < 0 {
		t.Fatalf("no %q among %q", shelllocale.T(key), labelled(actions))
	}
	return actions[i].Verb
}

func messages(keys ...string) []string {
	out := make([]string, len(keys))
	for i, k := range keys {
		out[i] = shelllocale.T(k)
	}
	return out
}

func TestClipboardRowsNameEveryActionTheirKeysRun(t *testing.T) {
	f, ids := newFakeClipboard(t, [2]string{mediatype.Text, "loose"}, [2]string{mediatype.Text, "pinned"})
	if err := f.Pin(ids[1]); err != nil {
		t.Fatal(err)
	}
	m := NewClipboard(f)
	m.Load(bg)
	loose := m.RowActions(1)
	if got, want := labelled(loose), messages("launcher-action-paste", "launcher-action-copy", "launcher-action-pin", "launcher-action-forget", "launcher-action-clear-unpinned"); !slices.Equal(got, want) {
		t.Errorf("an unpinned row offers %q, want %q", got, want)
	}
	if got := labelled(m.RowActions(0)); !slices.Contains(got, shelllocale.T("launcher-action-unpin")) || slices.Contains(got, shelllocale.T("launcher-action-pin")) {
		t.Errorf("a pinned row offers %q, want Unpin and no Pin", got)
	}
	copyKind, ok := verbOf(t, loose, "launcher-action-copy").(launcher.ActivateKind)
	if !ok {
		t.Fatal("Copy is not an accept")
	}
	if _, ok := m.Activate(bg, launcher.RowTarget(1), copyKind, "").(launcher.ActionClose); !ok || !slices.Equal(f.copied, ids[:1]) || len(f.pasted) != 0 {
		t.Errorf("Copy's accept copied %v and pasted %v, want the loose entry copied alone", f.copied, f.pasted)
	}
	forget := verbOf(t, loose, "launcher-action-forget").(launcher.ActivateKind)
	if r, ok := m.Activate(bg, launcher.RowTarget(1), forget, "").(launcher.ActionReload); !ok || len(r.State.Items) != 1 {
		t.Errorf("Forget's accept left %#v, want one entry", r)
	}
}

func TestClipboardRowsOfferNoPinWithoutPinsAndNothingPastTheEnd(t *testing.T) {
	f, _ := newFakeClipboard(t, [2]string{mediatype.Text, "one"})
	f.noPins = true
	m := NewClipboard(f)
	m.Load(bg)
	if got := labelled(m.RowActions(0)); slices.Contains(got, shelllocale.T("launcher-action-pin")) || len(got) != 4 {
		t.Errorf("a history without pins offers %q", got)
	}
	if got := m.RowActions(1); got != nil {
		t.Errorf("a row past the end offers %q", labelled(got))
	}
	none := NewClipboard(nil)
	none.Load(bg)
	if got := none.RowActions(0); got != nil {
		t.Errorf("a clipboard without a history offers %q", labelled(got))
	}
}

func TestWindowRowsOfferTheCommandAndCloseOnlyWhenConfigured(t *testing.T) {
	for _, tc := range []struct {
		name          string
		command       string
		closeOnDelete bool
		want          []string
	}{
		{"focus only", "", false, messages("launcher-action-switch-window")},
		{"command", "xprop -id {window}", false, messages("launcher-action-switch-window", "launcher-action-window-command")},
		{"close", "", true, messages("launcher-action-switch-window", "launcher-action-close-window")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := DefaultWindowConfig(testSpawner(t))
			cfg.WindowCommand, cfg.CloseOnDelete = tc.command, tc.closeOnDelete
			cfg.Backend = listedWindows{{ID: "1", Title: "one"}}
			w := NewWindow(cfg)
			w.Load(bg)
			if got := labelled(w.RowActions(0)); !slices.Equal(got, tc.want) {
				t.Errorf("offers %q, want %q", got, tc.want)
			}
			if got := w.RowActions(1); got != nil {
				t.Errorf("a row past the end offers %q", labelled(got))
			}
		})
	}
	bare := &Window{cfg: DefaultWindowConfig(testSpawner(t)), scope: everyWorkspace{}}
	if got := bare.RowActions(0); got != nil {
		t.Errorf("a window mode without a compositor offers %q", labelled(got))
	}
}

func TestHistoryRowsOfferForgetOnlyWithAHistory(t *testing.T) {
	h, err := launcher.OpenHistoryAt(":memory:", time.Now)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { h.Close() })
	for _, tc := range []struct {
		name    string
		history func(*launcher.History) launcher.RowActioner
		want    []string
	}{
		{"drun", func(h *launcher.History) launcher.RowActioner { return &Drun{history: h, entries: []drunEntry{{}}} }, messages("launcher-action-open")},
		{"run", func(h *launcher.History) launcher.RowActioner { return &Run{history: h, commands: []string{"ls"}} }, messages("launcher-action-run", "launcher-action-run-in-terminal")},
		{"ssh", func(h *launcher.History) launcher.RowActioner { return &SSH{history: h, hosts: []string{"box"}} }, messages("launcher-action-connect")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := labelled(tc.history(nil).RowActions(0)); !slices.Equal(got, tc.want) {
				t.Errorf("without a history offers %q, want %q", got, tc.want)
			}
			kept := tc.history(h).RowActions(0)
			if got, want := labelled(kept), append(slices.Clone(tc.want), shelllocale.T("launcher-action-forget")); !slices.Equal(got, want) {
				t.Errorf("with a history offers %q, want %q", got, want)
			}
			if _, deletes := verbOf(t, kept, "launcher-action-forget").(launcher.DeleteRow); !deletes {
				t.Error("Forget is not the row's delete")
			}
			if got := tc.history(h).RowActions(1); got != nil {
				t.Errorf("a row past the end offers %q", labelled(got))
			}
		})
	}
}

// actingChild is a staticChild naming one action per row: the row's
// own text.
type actingChild struct{ staticChild }

func (c *actingChild) RowActions(index uint32) []launcher.RowAction {
	return []launcher.RowAction{{Label: c.entries[index], Verb: launcher.ActivateDefault{}}}
}

func TestCombiRowsOfferTheirOwnersActions(t *testing.T) {
	c := NewCombi([]launcher.Mode{
		&staticChild{name: "window", entries: []string{"term"}},
		&actingChild{staticChild{name: "drun", entries: []string{"Firefox", "Files"}}},
	}, "{mode} {text}")
	c.Load(bg)
	if got := labelled(c.RowActions(2)); !slices.Equal(got, []string{"Files"}) {
		t.Errorf("row 2 offers %q, want its owner's row 1 action", got)
	}
	if got := c.RowActions(0); got != nil {
		t.Errorf("a row of a mode without actions offers %q", labelled(got))
	}
	if got := c.RowActions(3); got != nil {
		t.Errorf("a row past the end offers %q", labelled(got))
	}
}

func TestCalcOffersItsResultsActionsOnlyOnceThereIsOne(t *testing.T) {
	c := NewCalc()
	if got := c.RowActions(0); got != nil {
		t.Errorf("no result offers %q", labelled(got))
	}
	c.Query(bg, "1+2")
	if got, want := labelled(c.RowActions(0)), messages("launcher-action-copy-result", "launcher-action-continue"); !slices.Equal(got, want) {
		t.Errorf("a result offers %q, want %q", got, want)
	}
}

func TestKeysRowsOfferNothing(t *testing.T) {
	if _, ok := launcher.Mode(NewKeys(nil)).(launcher.RowActioner); ok {
		t.Error("the keys mode's rows are information, with nothing to do")
	}
}
