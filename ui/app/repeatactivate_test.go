package app

import (
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/xkb"
	"golang.org/x/image/font/gofont/goregular"

	"github.com/stubbedev/lys/ui/internal/wlsession"
	"github.com/stubbedev/lys/ui/widget"
)

// Held-key repeat of the greeter's Enter bug, at the app's key path: a
// press that moves the focus itself - an activation handing the
// keyboard to the field it opened - does not carry its repeat into
// that field, so holding Enter on a login form's username activates it
// once and submits no empty password (#830). Tab moves the focus by
// the app's own binding, so holding Tab still walks the fields.
func TestHeldKeyRepeat(t *testing.T) {
	face, err := render.LoadFont(goregular.TTF)
	if err != nil {
		t.Fatal(err)
	}
	const enter, tab = 28, 23

	// newRig is an application holding one window of n focusable
	// fields, its repeater on a clock the test drives.
	newRig := func(t *testing.T, n int) (*Application, *widget.Router, []*widget.Entry) {
		t.Helper()
		box := widget.NewBox(widget.Column, 0, 0)
		var fields []*widget.Entry
		for range n {
			e := widget.NewEntry(widget.TextFace{Font: face, Px: 13}, render.RGB(255, 255, 255))
			e.Arrange(render.Rect{X: 0, Y: 60 * len(fields), W: 200, H: 30})
			fields = append(fields, e)
			box.Append(e, false)
		}
		router := &widget.Router{Root: box}
		a := NewTestApplication(t, wlsession.Unconnected())
		a.rep.repeats = everyKeyRepeats
		a.rep.sync = answeredAtOnce
		clock := time.Unix(1000, 0)
		a.rep.now = func() time.Time { return clock }
		a.windows = []*hostWindow{{router: router, input: &surfaceInput{}}}
		return a, router, fields
	}

	// press holds code down and routes the press itself, as the
	// session's OnKey does; the repeats follow from the repeater.
	press := func(a *Application, tr *fakeTranslator, code uint32) {
		a.rep.press(code, 0)
		a.deliverKey(tr, code, 0)
	}

	// repeats is how many repeat presses the held key delivered.
	repeats := func(t *testing.T, a *Application, tr *fakeTranslator, n int) int {
		t.Helper()
		delivered := 0
		for range n {
			makeDue(a.rep)
			code, mods, ok := tickRepeat(t, a.rep)
			if !ok {
				continue
			}
			delivered++
			a.deliverKey(tr, code, mods)
		}
		return delivered
	}

	t.Run("an activation's repeat does not carry into the field it focused", func(t *testing.T) {
		a, router, fields := newRig(t, 2)
		username, password := fields[0], fields[1]
		activations, submits := 0, 0
		username.OnActivate = func(string) {
			activations++
			router.SetFocus(password)
		}
		password.OnActivate = func(string) { submits++ }
		router.SetFocus(username)
		tr := &fakeTranslator{syms: map[uint32]xkb.Keysym{enter: xkb.KeyReturn}}

		press(a, tr, enter)
		if activations != 1 {
			t.Fatalf("the press activated the username %d times, want 1", activations)
		}
		if router.Focused() != widget.Widget(password) {
			t.Fatalf("focus after the activation is %T, want the password field", router.Focused())
		}
		const held = 10
		if got := repeats(t, a, tr, held); got != 0 {
			t.Errorf("holding Enter delivered %d repeats into the field its press focused, want 0", got)
		}
		if submits != 0 {
			t.Errorf("holding Enter submitted the password field %d times, want 0", submits)
		}
		if _, ok := a.rep.nextDeadline(); ok {
			t.Error("the stopped key still schedules a repeat")
		}

		// A fresh press is a new hold, and submits: the rule blocks the
		// carry-over of one hold, never the key.
		press(a, tr, enter)
		if submits != 1 {
			t.Errorf("a fresh Enter in the password field submitted %d times, want 1", submits)
		}
	})

	t.Run("a held Tab still steps the focus on every repeat", func(t *testing.T) {
		a, router, fields := newRig(t, 3)
		router.SetFocus(fields[0])
		tr := &fakeTranslator{syms: map[uint32]xkb.Keysym{tab: xkb.KeyTab}}

		press(a, tr, tab)
		if router.Focused() != widget.Widget(fields[1]) {
			t.Fatalf("Tab focused %T, want the second field", router.Focused())
		}
		const held = 3
		if got := repeats(t, a, tr, held); got != held {
			t.Fatalf("holding Tab delivered %d repeats, want all %d", got, held)
		}
		if router.Focused() != widget.Widget(fields[1]) {
			t.Errorf("three Tab repeats walked from the second field to %T, want wrapping back to it", router.Focused())
		}
	})
}
