package search

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/shell/service/launcher/modes"
)

// fakeLayouts is a compositor's keyboard layouts, counting its requests.
type fakeLayouts struct {
	mu       sync.Mutex
	layouts  modes.KeyboardLayouts
	err      error
	switched []int
	requests int
}

func (f *fakeLayouts) KeyboardLayouts(context.Context) (modes.KeyboardLayouts, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.requests++
	return modes.KeyboardLayouts{Names: slices.Clone(f.layouts.Names), Current: f.layouts.Current}, f.err
}

func (f *fakeLayouts) SwitchKeyboardLayout(_ context.Context, index int) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.requests++
	f.switched = append(f.switched, index)
	return nil
}

func layoutTitle(name string) string {
	return shelllocale.T("launcher-keyboard-layout", i18n.Str("layout", name))
}

func TestEachLayoutButTheActiveOneIsARow(t *testing.T) {
	f := &fakeLayouts{layouts: modes.KeyboardLayouts{Names: []string{"English (US)", "German", "Danish"}, Current: 1}}
	got := entryTitles(loaded(t, NewKeyboardLayouts(f)))
	if want := []string{layoutTitle("English (US)"), layoutTitle("Danish")}; !slices.Equal(got, want) {
		t.Errorf("rows %q, want %q", got, want)
	}
	f.layouts.Current = -1
	if got := loaded(t, NewKeyboardLayouts(f)); len(got) != 3 {
		t.Errorf("with no layout known active, rows %q, want all three", entryTitles(got))
	}
}

func TestOneLayoutOrNoneOrAFailureOffersNothing(t *testing.T) {
	for i, f := range []*fakeLayouts{
		{layouts: modes.KeyboardLayouts{Names: []string{"German"}, Current: 0}},
		{layouts: modes.KeyboardLayouts{Current: -1}},
		{err: errors.New("no compositor")},
	} {
		if got := loaded(t, NewKeyboardLayouts(f)); len(got) != 0 {
			t.Errorf("%d: rows %q", i, entryTitles(got))
		}
	}
	if got := loaded(t, NewKeyboardLayouts(nil)); len(got) != 0 {
		t.Errorf("no backend: rows %q", entryTitles(got))
	}
}

func TestALayoutSwitchesByItsIndexWhileItIsStillThere(t *testing.T) {
	f := &fakeLayouts{layouts: modes.KeyboardLayouts{Names: []string{"English (US)", "German", "Danish"}, Current: 0}}
	k := NewKeyboardLayouts(f)
	row := entryTitled(t, loaded(t, k), layoutTitle("Danish"))
	run := k.Actions(row)[0].Run
	if o := run(context.Background()); o != (Close{}) || !slices.Equal(f.switched, []int{2}) {
		t.Errorf("outcome %#v, switched %v", o, f.switched)
	}
	f.layouts.Names = []string{"English (US)", "Danish"}
	o, ok := run(context.Background()).(Failed)
	if !ok || !errors.Is(o.Err, errLayoutGone) || o.Summary != shelllocale.T("launcher-keyboard-layout-gone", i18n.Str("layout", "Danish")) || len(f.switched) != 1 {
		t.Errorf("a layout no longer there: %#v, switched %v", o, f.switched)
	}
}

func TestLayoutRowsAskTheCompositorOncePerPanel(t *testing.T) {
	f := &fakeLayouts{layouts: modes.KeyboardLayouts{Names: []string{"English (US)", "German"}, Current: 0}}
	e, s := controlRoot(t, Deps{Getenv: func(string) string { return "" }, Now: fixedNow, Compositor: modes.Compositor{Layouts: f}}, config.SearchKeyboardLayouts)
	for i, q := range []string{"ge", "ger", "germ", "xyz"} {
		e.SetQuery(q, uint64(i+1))
	}
	until(t, s)
	e.SetQuery("german", 9)
	until(t, s, "#"+SectionCommands.Title(), layoutTitle("German"))
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.requests != 1 {
		t.Errorf("asked the compositor %d times, want once for the panel", f.requests)
	}
}
