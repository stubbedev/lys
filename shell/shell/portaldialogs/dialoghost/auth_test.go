package dialoghost

import (
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/portaldialogs"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

const authHandle = "/r/auth"

var authCaller = portaldialogs.Caller{Handle: authHandle, AppID: "polkit"}

// authStep is a prompt for root, with the user as a second identity.
func authStep(notes ...portaldialogs.AuthNote) portaldialogs.AuthRequest {
	return portaldialogs.AuthRequest{
		Message:    "Authentication is needed to run /usr/bin/true",
		Icon:       symbolic.ShieldCheck,
		Details:    []portaldialogs.AuthDetail{{Label: "Program", Value: "/usr/bin/true"}},
		Identities: []portaldialogs.AuthIdentity{{UID: 0, Name: "root"}, {UID: 1000, Name: "ada"}},
		Selected:   0,
		Notes:      notes,
		Prompt:     "Password:",
	}
}

// authenticate calls Authenticate on a goroutine; the reply arrives on
// the returned channel.
func (hs *harness) authenticate(r portaldialogs.AuthRequest) chan portaldialogs.AuthReply {
	ch := make(chan portaldialogs.AuthReply, 1)
	go func() { ch <- hs.h.Authenticate(authCaller, r) }()
	return ch
}

func reply(t *testing.T, ch chan portaldialogs.AuthReply) portaldialogs.AuthReply {
	t.Helper()
	return waittest.For(t, ch, "Authenticate to reply")
}

func pendingReply(t *testing.T, ch chan portaldialogs.AuthReply) {
	t.Helper()
	select {
	case r := <-ch:
		t.Fatalf("replied %T before the user acted", r)
	case <-time.After(quietWindow):
	}
}

func signal(t *testing.T, hs *harness) signalled {
	t.Helper()
	return waittest.For(t, hs.signals, "a signal")
}

func authEntry(t *testing.T, c app.LayerConfig) *widget.Entry {
	t.Helper()
	entries := treetest.All[*widget.Entry](c.Root)
	if len(entries) != 1 {
		t.Fatalf("%d entries, want the prompt's", len(entries))
	}
	return entries[0]
}

func (hs *harness) windowsOpen() (opened, closed int) {
	hs.mu.Lock()
	defer hs.mu.Unlock()
	for _, w := range hs.windows {
		if w.closed {
			closed++
		}
	}
	return len(hs.windows), closed
}

// An answer goes to the waiting call and clears the entry, which takes
// nothing more until the next step; the next step updates the same
// window, with its notes, instead of closing and reopening it.
func TestAuthenticateAnswersAndKeepsTheWindowAcrossSteps(t *testing.T) {
	hs := newHarness(t, nil)
	first := hs.authenticate(authStep())
	c := hs.open(t)
	if c.Keyboard != app.KeyboardExclusive {
		t.Errorf("keyboard = %v, want exclusive", c.Keyboard)
	}
	entry := authEntry(t, c)
	var focused widget.Widget
	hs.do(func() {
		hs.mu.Lock()
		focused = hs.windows[0].focused
		hs.mu.Unlock()
	})
	if focused != entry {
		t.Error("the prompt's entry is not focused")
	}
	if l := treetest.Labels(c.Root); !slices.Contains(l, "Authentication is needed to run /usr/bin/true") || !slices.Contains(l, shelllocale.T("portal-auth-detail", i18n.Str("label", "Program"), i18n.Str("value", "/usr/bin/true"))) {
		t.Errorf("labels = %q", l)
	}
	if entry.Echo() != widget.EchoPassword || !entry.Visible() {
		t.Error("the prompt is not a visible masked entry")
	}
	hs.do(func() {
		entry.SetText("secret")
		entry.OnActivate(entry.Text())
	})
	got := reply(t, first)
	if a, ok := got.(portaldialogs.AuthAnswer); !ok || a.Response.Reveal() != "secret" {
		t.Fatalf("reply = %#v, want the answer", got)
	}
	var text string
	var readOnly bool
	hs.do(func() { text, readOnly = entry.Text(), entry.ReadOnly() })
	if text != "" || !readOnly {
		t.Errorf("after the answer the entry holds %q, read-only %v; want it cleared and held", text, readOnly)
	}
	hs.do(func() {
		entry.SetText("again")
		entry.OnActivate(entry.Text())
	})

	second := hs.authenticate(authStep(portaldialogs.AuthNote{Error: true, Text: "Sorry, try again."}))
	pendingReply(t, second)
	select {
	case <-hs.opened:
		t.Fatal("the next step opened another window")
	case <-time.After(quietWindow):
	}
	if opened, closed := hs.windowsOpen(); opened != 1 || closed != 0 {
		t.Fatalf("windows opened %d, closed %d; want the one kept", opened, closed)
	}
	var labels []string
	hs.do(func() { labels = treetest.Labels(c.Root) })
	if !slices.Contains(labels, "Sorry, try again.") {
		t.Errorf("the step's note is missing: %q", labels)
	}
	hs.do(func() {
		entry.SetText("right")
		treetest.Button(t, c.Root, shelllocale.T("portal-auth-submit")).OnClick()
	})
	if a, ok := reply(t, second).(portaldialogs.AuthAnswer); !ok || a.Response.Reveal() != "right" {
		t.Errorf("second reply = %#v", a)
	}
}

// ShowAuthentication shows the notes with no entry, and what the user
// does then goes out as signals: a cancel, and a switch of identity.
func TestShowAuthenticationShowsNotesAndSignalsActions(t *testing.T) {
	hs := newHarness(t, nil)
	hs.h.ShowAuthentication(authCaller, authStep(portaldialogs.AuthNote{Text: "Place your finger on the reader"}))
	c := hs.open(t)
	if l := treetest.Labels(c.Root); !slices.Contains(l, "Place your finger on the reader") {
		t.Errorf("labels = %q", l)
	}
	if entry := authEntry(t, c); entry.Visible() {
		t.Error("a step without a prompt shows the entry")
	}
	hs.do(func() { c.OnKey(nil, treetest.Code(xkb.KeyEscape), 0) })
	if s := signal(t, hs); s.handle != authHandle || s.action != (portaldialogs.AuthCancel{}) {
		t.Errorf("Escape signalled %+v", s)
	}
	drop := treetest.First[*widget.Dropdown](t, c.Root)
	hs.do(func() { drop.SetSelected(1) })
	if s := signal(t, hs); s.handle != authHandle || s.action != (portaldialogs.AuthSwitch{UID: 1000}) {
		t.Errorf("picking ada signalled %+v", s)
	}
	if opened, closed := hs.windowsOpen(); opened != 1 || closed != 0 {
		t.Errorf("windows opened %d, closed %d; the dialog stays until Dismiss", opened, closed)
	}
}

// Picking another identity answers the waiting call with its uid;
// picking the selected one does nothing.
func TestAuthenticateSwitchesIdentity(t *testing.T) {
	hs := newHarness(t, nil)
	r := authStep()
	r.Selected = 1000
	ch := hs.authenticate(r)
	c := hs.open(t)
	drop := treetest.First[*widget.Dropdown](t, c.Root)
	if drop.Selected() != 1 {
		t.Errorf("the dropdown shows identity %d, want the selected ada", drop.Selected())
	}
	hs.do(func() { drop.SetSelected(1) })
	pendingReply(t, ch)
	hs.do(func() { drop.SetSelected(0) })
	if got := reply(t, ch); got != (portaldialogs.AuthSwitch{UID: 0}) {
		t.Errorf("reply = %#v, want the switch to root", got)
	}
	select {
	case s := <-hs.signals:
		t.Errorf("a switch answering a waiting call also signalled %+v", s)
	default:
	}
}

// Cancel answers the waiting call false; Dismiss unmaps the window, and
// a call still waiting then is cancelled.
func TestAuthenticateCancelAndDismiss(t *testing.T) {
	hs := newHarness(t, nil)
	ch := hs.authenticate(authStep())
	c := hs.open(t)
	hs.do(func() { treetest.Button(t, c.Root, shelllocale.T("portal-cancel")).OnClick() })
	if got := reply(t, ch); got != (portaldialogs.AuthCancel{}) {
		t.Errorf("Cancel replied %#v", got)
	}
	if opened, closed := hs.windowsOpen(); opened != 1 || closed != 0 {
		t.Errorf("windows opened %d, closed %d; a cancel waits for Dismiss", opened, closed)
	}

	waiting := hs.authenticate(authStep())
	pendingReply(t, waiting)
	hs.h.Dismiss(authHandle)
	if got := reply(t, waiting); got != (portaldialogs.AuthCancel{}) {
		t.Errorf("Dismiss replied %#v to the waiting call", got)
	}
	if _, closed := hs.windowsOpen(); closed != 1 {
		t.Error("Dismiss left the window mapped")
	}

	again := hs.authenticate(authStep())
	hs.open(t)
	hs.h.Dismiss(authHandle)
	if got := reply(t, again); got != (portaldialogs.AuthCancel{}) {
		t.Errorf("a new conversation after Dismiss replied %#v", got)
	}
}

// An authentication arriving while another dialog shows waits its
// turn; dismissed while waiting, it is cancelled and never shows.
func TestAuthenticateWaitsItsTurn(t *testing.T) {
	hs := newHarness(t, nil)
	other := make(chan bool, 1)
	go func() { other <- hs.h.ConfirmWallpaper(portaldialogs.Caller{Handle: "/r/w"}, "file:///a.png") }()
	hs.open(t)
	ch := hs.authenticate(authStep())
	pendingReply(t, ch)
	hs.h.Dismiss(authHandle)
	if got := reply(t, ch); got != (portaldialogs.AuthCancel{}) {
		t.Errorf("a dismissed waiting authentication replied %#v", got)
	}
	hs.h.Dismiss("/r/w")
	<-other
	select {
	case <-hs.opened:
		t.Error("the dismissed authentication showed")
	case <-time.After(quietWindow):
	}
}

// A step that says the same details and notes keeps their lines.
func TestAStepKeepsTheLinesThatStay(t *testing.T) {
	hs := newHarness(t, nil)
	note := portaldialogs.AuthNote{Text: "Wrong password", Error: true}
	ch := hs.authenticate(authStep(note))
	c := hs.open(t)
	lines := func() []widget.Widget {
		return append(treetest.WithClass(c.Root, "portal-dialog-auth-detail"), treetest.WithClass(c.Root, "portal-dialog-error")...)
	}
	hs.do(func() {
		a := hs.h.auths[authHandle]
		was := lines()
		if len(was) != 2 {
			t.Fatalf("%d lines, want the detail and the note", len(was))
		}
		a.step(authStep(note), a.reply)
		if !slices.Equal(lines(), was) {
			t.Error("the same step made its lines again")
		}
		a.step(authStep(), a.reply)
		if now := lines(); len(now) != 1 || now[0] != was[0] {
			t.Errorf("a step without the note shows %d lines", len(now))
		}
		treetest.Button(t, c.Root, shelllocale.T("portal-cancel")).OnClick()
	})
	reply(t, ch)
}
