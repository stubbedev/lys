package dialoghost

import (
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/lib/portaldialogs"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/shell/internal/apptest"
	"github.com/stubbedev/lys/shell/internal/keytest"
	"github.com/stubbedev/lys/shell/shell/dialogsurface"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

// A consent answers a real keyboard on a real compositor by the symbols
// its keymap gives the keys: Return, on the code a physical keyboard's
// Escape has, declines on the declining button the consent maps with;
// once armed, Tab moves to the granting button, whose Return grants;
// and Escape, on a physical Return's code, declines.
func TestHeadlessConsentAnswersTheKeyboard(t *testing.T) {
	for _, c := range []struct {
		name string
		arm  bool
		keys []uint32
		want bool
	}{
		{"return", false, []uint32{keytest.Return}, false},
		{"armed tab return", true, []uint32{keytest.Tab, keytest.Return}, true},
		{"escape", false, []uint32{keytest.Escape}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			a := apptest.Run(t)
			clock := &fakeClock{now: time.Unix(1_000_000, 0)}
			h := headlessDialogs(t, a, clock)
			const handle = "/r/headless"
			t.Cleanup(func() { h.Dismiss(handle) })
			answers := make(chan bool, 1)
			go func() {
				ok, _ := h.Access(portaldialogs.Caller{Handle: handle}, portaldialogs.AccessRequest{Title: "Allow?", GrantLabel: "Allow", DenyLabel: "Deny"})
				answers <- ok
			}()
			kb := keytest.Dial(t, a)
			keytest.AwaitFocus(t, a)
			if c.arm {
				clock.advance(consentArming)
			}
			for _, key := range c.keys {
				kb.Tap(key)
			}
			if ok := apptest.Answer(t, "the dialog's answer", answers); ok != c.want {
				t.Errorf("answered %v, want %v", ok, c.want)
			}
		})
	}
}

// fakeClock is the loop clock a test moves by hand.
type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

// headlessDialogs is the portal dialogs on a's compositor, with
// animations off, on clock, each dialog's spec passed through adjust
// before it opens.
func headlessDialogs(t *testing.T, a *app.Application, clock *fakeClock, adjust ...func(*dialogsurface.Spec)) *Dialogs {
	t.Helper()
	cfg := config.Defaults()
	cfg.Animations.Enabled = false
	return New(Deps{
		Config: func() *config.Config { return cfg },
		Now:    clock.Now,
		Open: func(s dialogsurface.Spec) (Window, error) {
			for _, f := range adjust {
				f(&s)
			}
			return dialogsurface.Open(a, s)
		},
		Invoke:   a.Invoke,
		Icons:    widgets.NewFileIcons(a.Invoke),
		KeySym:   a.KeySym,
		Font:     treetest.Font(t),
		Describe: func(string) (string, string) { return "App", "" },
	})
}

// The shortcuts editor records a combination from a real keyboard on a
// real compositor: Return on the focused recorder starts recording,
// Ctrl+Alt+L is taken whole by the recorder rather than the dialog, and
// Save answers it.
func TestHeadlessShortcutsEditorRecordsAKeyboardChord(t *testing.T) {
	a := apptest.Run(t)
	opened := make(chan widget.Widget, 1)
	h := headlessDialogs(t, a, &fakeClock{now: time.Unix(1_000_000, 0)}, func(s *dialogsurface.Spec) {
		build := s.Root
		s.Root = func(surface dialogsurface.Surface) widget.Widget {
			root := build(surface)
			opened <- root
			return root
		}
	})
	const handle = "/r/headless-keys"
	t.Cleanup(func() { h.Dismiss(handle) })
	type answer struct {
		ok       bool
		triggers []portaldialogs.ShortcutTrigger
	}
	answers := make(chan answer, 1)
	go func() {
		ok, triggers := h.BindShortcuts(portaldialogs.Caller{Handle: handle}, portaldialogs.ShortcutsRequest{
			Title: "Global shortcuts", Rows: []portaldialogs.ShortcutRow{{ID: "shot", Description: "Take a screenshot", Trigger: "Ctrl+Alt+P"}},
		})
		answers <- answer{ok, triggers}
	}()
	root := apptest.Answer(t, "the editor opening", opened)
	kb := keytest.Dial(t, a)
	keytest.AwaitFocus(t, a)
	var rec *widget.ShortcutRecorder
	apptest.Until(t, a, "the recorder", func() bool {
		recs := treetest.All[*widget.ShortcutRecorder](root)
		if len(recs) == 1 {
			rec = recs[0]
		}
		return rec != nil
	})
	kb.Tap(keytest.Return)
	apptest.Until(t, a, "recording after Return", rec.Recording)
	if err := kb.Modifiers(uint32(xkb.ModControl|xkb.ModMod1), 0, 0, 0); err != nil {
		t.Fatal(err)
	}
	kb.Tap(keytest.L)
	if err := kb.Modifiers(0, 0, 0, 0); err != nil {
		t.Fatal(err)
	}
	apptest.Until(t, a, "the chord recorded", func() bool { return !rec.Recording() && rec.Accel() == "Ctrl+Alt+L" })
	apptest.Never(t, "the dialog answering on the chord", answers)
	a.Invoke(func() { treetest.Button(t, root, shelllocale.T("portal-shortcuts-save")).OnClick() })
	got := apptest.Answer(t, "the editor after Save", answers)
	if want := []portaldialogs.ShortcutTrigger{{ID: "shot", Trigger: "Ctrl+Alt+L"}}; !got.ok || !slices.Equal(got.triggers, want) {
		t.Errorf("saved %+v, want %+v", got, want)
	}
}
