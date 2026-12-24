package bar

import (
	"context"
	"maps"
	"slices"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/service/network/secrets"
	"github.com/stubbedev/lys/lib/desktopnotify"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/shell/internal/apptest"
	"github.com/stubbedev/lys/shell/internal/keytest"
	"github.com/stubbedev/lys/ui/widget"
)

// fakePromptNotifier stands in for the notification daemon: it records
// each question and answers it with the key pressed, or not once the
// question is withdrawn.
type fakePromptNotifier struct {
	mu        sync.Mutex
	asked     []promptNotice
	withdrawn int
	press     chan string
}

type promptNotice struct {
	summary, body string
	actions       []desktopnotify.Action
}

func (f *fakePromptNotifier) AskWhile(ctx context.Context, q desktopnotify.Question) (desktopnotify.Answer, error) {
	summary, body, actions := q.Summary, q.Body, q.Actions
	f.mu.Lock()
	f.asked = append(f.asked, promptNotice{summary: summary, body: body, actions: actions})
	f.mu.Unlock()
	select {
	case key := <-f.press:
		return desktopnotify.Answer{Pressed: true, Key: key}, nil
	case <-ctx.Done():
		f.mu.Lock()
		f.withdrawn++
		f.mu.Unlock()
		return desktopnotify.Answer{}, nil
	}
}

func (f *fakePromptNotifier) state() ([]promptNotice, int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.asked), f.withdrawn
}

// promptRig is the prompts over the network dropdown's rig: a bar on a
// private sway, a focused window holding the keyboard, and, when the
// bar shows the network module, its button as the module's anchor.
type promptRig struct {
	*netKeys
	prompts            *netPrompts
	notes              *fakePromptNotifier
	locked, fullscreen atomic.Bool
}

func openPromptRig(t *testing.T, module bool) *promptRig {
	t.Helper()
	r := &promptRig{netKeys: openNetKeys(t), notes: &fakePromptNotifier{press: make(chan string, 1)}}
	life, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	r.prompts = &netPrompts{
		reg: r.reg, ctx: func() ModuleContext { return r.ctx },
		locked: r.locked.Load, fullscreen: r.fullscreen.Load,
		focused:  func() (string, bool) { return "", false },
		notifier: r.notes, invoke: r.a.Invoke, life: life, agent: r.agent,
	}
	if module {
		apptest.On(r.a, func() bool { r.reg.setAnchor(config.ModuleNetwork, netKeysOutput, r.anchor); return true })
	}
	t.Cleanup(func() { apptest.On(r.a, func() bool { r.prompts.takeDown(); return true }) })
	return r
}

// request puts a VPN's prompt up and has the prompts hear of it, as
// the agent's change feed does.
func (r *promptRig) request(uuid string) {
	r.agent.setRequest(&secrets.Request{UUID: uuid, Name: "Work VPN", Setting: "vpn", Fields: []secrets.Field{
		{Key: "password", Label: "Password", Secret: true},
		{Key: "otp", Label: "Code"},
	}})
	r.check()
}

// withdraw takes the prompt down, as NetworkManager withdrawing it does.
func (r *promptRig) withdraw() {
	r.agent.setRequest(nil)
	r.check()
}

func (r *promptRig) check() { apptest.On(r.a, func() bool { r.prompts.check(); return true }) }

func (r *promptRig) dropdownShown() bool {
	return apptest.On(r.a, func() bool { return r.reg.shown(config.DropdownNetwork) })
}

func (r *promptRig) submitted() []map[string]string {
	r.agent.mu.Lock()
	defer r.agent.mu.Unlock()
	return slices.Clone(r.agent.submitted)
}

// dropdownEntry is the first box of the prompt the dropdown shows, once
// its read has shown it.
func (r *promptRig) dropdownEntry(t *testing.T) *widget.Entry {
	t.Helper()
	apptest.Until(t, r.a, "the dropdown is built", func() bool { return r.view != nil })
	settleNetReads(t, r.view)
	return apptest.On(r.a, func() *widget.Entry {
		if len(r.view.secret.entries) == 0 {
			return nil
		}
		return r.view.secret.entries[0].entry
	})
}

// noNotice checks no notification asked.
func (r *promptRig) noNotice(t *testing.T) {
	t.Helper()
	if asked, _ := r.notes.state(); len(asked) != 0 {
		t.Errorf("the request raised %d notifications, want none", len(asked))
	}
}

// A request with the dropdown shut opens it at the network module, its
// prompt holding the keyboard: typed keys reach the prompt, Enter
// submits them, and the answered request takes the dropdown down and
// gives the keyboard back.
func TestANetworkRequestOpensTheDropdownAtTheModule(t *testing.T) {
	r := openPromptRig(t, true)
	r.request("vpn-1")
	if !r.dropdownShown() {
		t.Fatal("the request left the network dropdown shut")
	}
	entry := r.dropdownEntry(t)
	if entry == nil {
		t.Fatal("the dropdown shows no prompt")
	}
	r.awaitDropdownKeys(t, "the prompt takes the keyboard")
	r.typeHL(t, entry)
	r.kb.Tap(keytest.Return)
	if got := r.submitted(); len(got) != 1 || !maps.Equal(got[0], map[string]string{"password": "hl", "otp": ""}) {
		t.Errorf("Enter submitted %v, want the typed password", got)
	}
	r.check()
	apptest.Until(t, r.a, "the answered request takes its dropdown down", func() bool { return !r.reg.shown(config.DropdownNetwork) })
	r.awaitWindowKeys(t, "the answered prompt gives the keyboard back")
	r.noNotice(t)
}

// NetworkManager withdrawing the request closes the dropdown opened for
// it.
func TestAWithdrawnNetworkRequestClosesTheDropdownOpenedForIt(t *testing.T) {
	r := openPromptRig(t, true)
	r.request("vpn-2")
	r.dropdownEntry(t)
	r.awaitDropdownKeys(t, "the prompt takes the keyboard")
	r.withdraw()
	apptest.Until(t, r.a, "the withdrawn request takes its dropdown down", func() bool { return !r.reg.shown(config.DropdownNetwork) })
	r.awaitWindowKeys(t, "the withdrawn prompt gives the keyboard back")
	r.windowTakesAKey(t)
}

// A dropdown the user opened shows the request itself, and its
// withdrawal leaves it open: it is the user's to close. So is one the
// user opened again after closing the one opened for the request.
func TestAWithdrawnNetworkRequestLeavesTheUsersDropdownOpen(t *testing.T) {
	r := openPromptRig(t, true)
	r.open(t)
	pop := r.popover()
	r.request("vpn-3")
	if r.popover() != pop {
		t.Error("the request replaced the dropdown the user opened")
	}
	r.dropdownEntry(t)
	r.awaitDropdownKeys(t, "the prompt in the user's dropdown takes the keyboard")
	r.withdraw()
	settleNetReads(t, r.view)
	apptest.Dispatched(t, r.a)
	if pop.Closed() || !r.dropdownShown() {
		t.Error("the withdrawal closed the dropdown the user opened")
	}
	r.noNotice(t)

	apptest.On(r.a, func() bool { pop.Dismiss(); return true })
	apptest.Until(t, r.a, "the user's dropdown closes", func() bool { return pop.Closed() })
	r.request("vpn-3b")
	if !r.dropdownShown() {
		t.Fatal("the request left the network dropdown shut")
	}
	r.dropdownEntry(t)
	r.awaitDropdownKeys(t, "the prompt takes the keyboard")
	opened := r.popover()
	r.kb.Tap(keytest.Escape)
	apptest.Until(t, r.a, "Escape closes the dropdown opened for the request", func() bool { return opened.Closed() })
	r.open(t)
	reopened := r.popover()
	r.withdraw()
	settleNetReads(t, r.view)
	apptest.Dispatched(t, r.a)
	if reopened.Closed() || !r.dropdownShown() {
		t.Error("the withdrawal closed the dropdown the user opened again after closing the one opened for the request")
	}
}

// While the session is locked a request opens nothing and leaves the
// keyboard where it is; the unlock brings the request still standing.
func TestANetworkRequestWaitsForTheUnlock(t *testing.T) {
	r := openPromptRig(t, true)
	r.locked.Store(true)
	r.request("vpn-4")
	apptest.Dispatched(t, r.a)
	if r.dropdownShown() {
		t.Error("a request opened the dropdown over the locked session")
	}
	r.noNotice(t)
	r.windowTakesAKey(t)

	r.locked.Store(false)
	apptest.On(r.a, func() bool { r.prompts.unlocked(); return true })
	if !r.dropdownShown() {
		t.Fatal("the unlock left the request standing unseen")
	}
	r.dropdownEntry(t)
	r.awaitDropdownKeys(t, "the prompt takes the keyboard after the unlock")

	r.withdraw()
	r.locked.Store(true)
	r.request("vpn-5")
	r.withdraw()
	r.locked.Store(false)
	apptest.On(r.a, func() bool { r.prompts.unlocked(); return true })
	if r.dropdownShown() {
		t.Error("the unlock opened the dropdown for a request withdrawn while locked")
	}
}

// A fullscreen window holding the focus is not covered by the
// dropdown: the request asks through a notification instead.
func TestANetworkRequestOverAFullscreenWindowNotifies(t *testing.T) {
	r := openPromptRig(t, true)
	r.fullscreen.Store(true)
	r.request("vpn-6")
	waitNotices(t, r.notes, 1)
	if r.dropdownShown() {
		t.Error("the request opened the dropdown over the fullscreen window")
	}
	r.windowTakesAKey(t)
}

// With no bar showing the network module, the request raises a
// notification whose button opens the prompt standing alone, holding
// the keyboard; Enter submits, and the answered prompt closes and gives
// the keyboard back.
func TestANetworkRequestWithoutTheModuleNotifies(t *testing.T) {
	r := openPromptRig(t, false)
	r.request("vpn-7")
	asked := waitNotices(t, r.notes, 1)
	if n := asked[0]; len(n.actions) != 1 || n.actions[0].Key != netPromptAnswer || n.actions[0].Label == "" || n.body == "" || n.summary == "" {
		t.Errorf("the notification is %+v, want a summary, a body and the button that opens the prompt", n)
	}
	if r.dropdownShown() {
		t.Error("the request opened a dropdown without the module")
	}
	if apptest.On(r.a, func() bool { return r.prompts.surface != nil }) {
		t.Fatal("the prompt opened before the user asked for it")
	}
	r.windowTakesAKey(t)

	r.notes.press <- netPromptAnswer
	apptest.Until(t, r.a, "the notification's button opens the prompt", func() bool { return r.prompts.surface != nil })
	entry := apptest.On(r.a, func() *widget.Entry { return r.prompts.surface.form.entries[0].entry })
	r.awaitDropdownKeys(t, "the standalone prompt takes the keyboard")
	r.typeHL(t, entry)
	r.kb.Tap(keytest.Return)
	if got := r.submitted(); len(got) != 1 || !maps.Equal(got[0], map[string]string{"password": "hl", "otp": ""}) {
		t.Errorf("Enter submitted %v, want the typed password", got)
	}
	apptest.Until(t, r.a, "the answered prompt closes", func() bool { return r.prompts.surface == nil })
	r.awaitWindowKeys(t, "the answered prompt gives the keyboard back")
	r.check()
	if _, withdrawn := r.notes.state(); withdrawn != 0 {
		t.Errorf("the answered notification was withdrawn %d times", withdrawn)
	}
}

// The request withdrawn takes its notification and the standalone
// prompt down with it, and a button pressed for a request gone opens
// nothing.
func TestAWithdrawnNetworkRequestTakesItsNoticeDown(t *testing.T) {
	r := openPromptRig(t, false)
	r.request("vpn-8")
	waitNotices(t, r.notes, 1)
	r.withdraw()
	waittest.Until(t, func() bool { _, withdrawn := r.notes.state(); return withdrawn == 1 }, "the notification withdrawn")
	apptest.On(r.a, func() bool {
		r.prompts.answer(secretRequestKey(secrets.Request{UUID: "vpn-8", Setting: "vpn"}))
		return true
	})
	if apptest.On(r.a, func() bool { return r.prompts.surface != nil }) {
		t.Error("a button pressed for a withdrawn request opened the prompt")
	}

	r.request("vpn-9")
	waitNotices(t, r.notes, 2)
	r.notes.press <- netPromptAnswer
	apptest.Until(t, r.a, "the notification's button opens the prompt", func() bool { return r.prompts.surface != nil })
	r.awaitDropdownKeys(t, "the standalone prompt takes the keyboard")
	r.withdraw()
	apptest.Until(t, r.a, "the withdrawn request closes the prompt", func() bool { return r.prompts.surface == nil })
	r.awaitWindowKeys(t, "the withdrawn prompt gives the keyboard back")
	r.windowTakesAKey(t)
}

func waitNotices(t *testing.T, notes *fakePromptNotifier, n int) []promptNotice {
	t.Helper()
	var asked []promptNotice
	waittest.Until(t, func() bool { asked, _ = notes.state(); return len(asked) == n }, "the notifications asked")
	return asked
}
