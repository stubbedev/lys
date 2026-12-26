package app

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/ui/anim"
	"github.com/stubbedev/lys/ui/internal/wlsession"
	"github.com/stubbedev/lys/ui/widget"
)

// sheetStage is a window holding a focused button, whose adaptive dialogs
// show as bottom sheets.
type sheetStage struct {
	t      *testing.T
	a      *Application
	win    *hostWindow
	parent *Window
	root   *widget.Box
	button *widget.Button
	// heard is what the window's own key hook and the button heard.
	heard   []string
	clicked int
}

// keypadEnter is KEY_KPENTER of linux/input-event-codes.h.
const keypadEnter = 96

var sheetKeys = &fakeTranslator{syms: map[uint32]xkb.Keysym{
	evdev.KeyEnter: xkb.KeyReturn, keypadEnter: xkb.KeyKPEnter, evdev.KeyEsc: xkb.KeyEscape, evdev.KeyLeft: xkb.KeyLeft,
}}

func newSheetStage(t *testing.T, motion anim.Motion) *sheetStage {
	t.Helper()
	s := &sheetStage{t: t, a: NewTestApplication(t, wlsession.Unconnected())}
	s.a.anim.SetMotion(motion)
	s.button = widget.NewButton(widget.NewLabel(widget.TextFace{Font: testFace(t), Px: 14}, "Delete", 0), 4, 4)
	s.button.OnClick = func() { s.clicked++ }
	s.root = widget.NewBox(widget.Column, 0, 0)
	s.root.Append(s.button, false)
	s.parent = &Window{app: s.a}
	host := &fakeHost{w: 300, h: 300}
	s.win = &hostWindow{host: host, router: &widget.Router{Root: s.root}, win: s.parent, anim: s.a.anim, input: &surfaceInput{}}
	s.win.cfg.onKey = func(*widget.Router, uint32, wlsession.Mods) { s.heard = append(s.heard, "window") }
	s.a.windows = []*hostWindow{s.win}
	s.focus(s.button)
	return s
}

func (s *sheetStage) focus(w widget.Widget) {
	s.t.Helper()
	if err := s.win.router.SetFocus(w); err != nil {
		s.t.Fatal(err)
	}
}

// open shows cfg as a sheet and returns the responses it gives.
func (s *sheetStage) open(cfg AdaptiveDialogConfig) *[]string {
	s.t.Helper()
	responses := new([]string)
	then := cfg.OnResponse
	cfg.Presentation = PresentBottomSheet
	cfg.OnResponse = func(r string) {
		*responses = append(*responses, r)
		if then != nil {
			then(r)
		}
	}
	if err := s.a.AdaptiveDialog(s.parent, cfg); err != nil {
		s.t.Fatal(err)
	}
	s.t.Cleanup(widget.Host(s.win.router.Root, s.a.anim))
	return responses
}

func (s *sheetStage) press(code uint32) { s.a.deliverKey(sheetKeys, code, 0) }

func saveDialog() AdaptiveDialogConfig {
	return AdaptiveDialogConfig{
		Description: "Save it?", DefaultResponse: ResponseOK, CancelResponse: ResponseCancel,
		Buttons: []DialogButton{{Label: "Cancel", Response: ResponseCancel}, {Label: "Save", Response: ResponseOK}},
	}
}

// Enter answers a sheet as it answers a floating dialog: with its default
// response, once, unless it has none, a validator refuses it, or a focused
// button takes the key.
func TestEnterAnswersASheetWithItsDefaultResponse(t *testing.T) {
	for name, tc := range map[string]struct {
		change func(*AdaptiveDialogConfig)
		focus  string
		press  uint32
		want   []string
		open   bool
	}{
		"Enter":                {press: evdev.KeyEnter, want: []string{ResponseOK}},
		"Enter on the keypad":  {press: keypadEnter, want: []string{ResponseOK}},
		"Escape":               {press: evdev.KeyEsc, want: []string{ResponseCancel}},
		"another key":          {press: evdev.KeyLeft, open: true},
		"no default response":  {change: func(c *AdaptiveDialogConfig) { c.DefaultResponse = "" }, press: evdev.KeyEnter, open: true},
		"a response refused":   {change: func(c *AdaptiveDialogConfig) { c.ValidateResponse = func(string) bool { return false } }, press: evdev.KeyEnter, open: true},
		"the Cancel button on": {focus: "Cancel", press: evdev.KeyEnter, want: []string{ResponseCancel}},
	} {
		t.Run(name, func(t *testing.T) {
			s := newSheetStage(t, anim.MotionNone)
			cfg := saveDialog()
			if tc.change != nil {
				tc.change(&cfg)
			}
			responses := s.open(cfg)
			if tc.focus != "" {
				s.win.router.FocusNext()
				if got := widget.Describe(s.win.router.Focused()).Name; got != tc.focus {
					t.Fatalf("Tab in the sheet lands on %q, want %q", got, tc.focus)
				}
			}
			s.press(tc.press)
			if !slices.Equal(*responses, tc.want) {
				t.Errorf("the sheet answered %q, want %q", *responses, tc.want)
			}
			if open := s.win.router.Root != widget.Widget(s.root); open != tc.open {
				t.Errorf("the sheet is open: %v, want %v", open, tc.open)
			}
			if len(s.heard) > 0 || s.clicked > 0 {
				t.Errorf("the window under the sheet heard %v and its button was clicked %d times", s.heard, s.clicked)
			}
		})
	}
}

// A sheet hands the keys and the focus back to its window as it closes,
// and the key that opened it does not answer it.
func TestAClosedSheetHandsItsWindowTheKeysBack(t *testing.T) {
	s := newSheetStage(t, anim.MotionNone)
	var responses *[]string
	s.button.OnClick = func() { responses = s.open(saveDialog()) }
	s.press(evdev.KeyEnter)
	if responses == nil || len(*responses) != 0 || s.win.router.Focused() != nil {
		t.Fatalf("the press that opened the sheet gave it %v, with %T focused", responses, s.win.router.Focused())
	}
	s.press(evdev.KeyEnter)
	if len(*responses) != 1 || s.win.router.Focused() != widget.Widget(s.button) {
		t.Fatalf("answered %q, the window has %T focused, want its button", *responses, s.win.router.Focused())
	}
	s.heard = nil
	s.press(evdev.KeyLeft)
	if !slices.Equal(s.heard, []string{"window"}) {
		t.Errorf("the window heard %v after its sheet closed, want the key", s.heard)
	}
}

// A sheet takes the keys as it opens, before its first frame: its Focus
// widget has them, and one that cannot take focus opens no sheet.
func TestASheetFocusesTheWidgetItIsGiven(t *testing.T) {
	s := newSheetStage(t, anim.MotionFull)
	entry := widget.NewEntry(widget.TextFace{Font: testFace(t), Px: 14}, widget.Current().Text)
	cfg := saveDialog()
	cfg.Content, cfg.Focus = widget.NewBox(widget.Column, 0, 0).Append(entry, false), entry
	s.open(cfg)
	if s.win.router.Focused() != widget.Widget(entry) {
		t.Errorf("the sheet opened with %T focused, want its entry", s.win.router.Focused())
	}

	s = newSheetStage(t, anim.MotionFull)
	cfg = saveDialog()
	cfg.Presentation, cfg.Focus = PresentBottomSheet, widget.NewSpacer(1, 1)
	if err := s.a.AdaptiveDialog(s.parent, cfg); err == nil {
		t.Error("a sheet opened focused on a widget outside it")
	}
	if s.win.router.Root != widget.Widget(s.root) || s.win.router.Focused() != widget.Widget(s.button) {
		t.Errorf("the refused sheet left %T in the window with %T focused", s.win.router.Root, s.win.router.Focused())
	}
}

// Sheets opened over one another leave the window as they found it in
// whichever order they close, a toast that came after them standing.
func TestSheetsLeaveNothingBehindInAnyOrder(t *testing.T) {
	t.Run("the next dialog opened by a response", func(t *testing.T) {
		s := newSheetStage(t, anim.MotionNone)
		var next *[]string
		first := saveDialog()
		first.OnResponse = func(string) { next = s.open(saveDialog()) }
		s.open(first)
		s.press(evdev.KeyEnter)
		if next == nil || len(*next) != 0 {
			t.Fatalf("the press that answered the first sheet gave the next %v", next)
		}
		s.press(evdev.KeyEnter)
		if len(*next) != 1 {
			t.Errorf("the next sheet answered %q, want once", *next)
		}
		if s.win.router.Root != widget.Widget(s.root) || s.win.router.Focused() != widget.Widget(s.button) {
			t.Errorf("both sheets closed leave %T in the window with %T focused", s.win.router.Root, s.win.router.Focused())
		}
	})
	t.Run("a toast over the sheet", func(t *testing.T) {
		s := newSheetStage(t, anim.MotionNone)
		s.open(saveDialog())
		layer := &toastLayer{hw: s.win, root: s.win.router.Root, clock: s.a.anim}
		s.win.setRoot(layer)
		s.press(evdev.KeyEnter)
		if s.win.router.Root != widget.Widget(layer) || layer.root != widget.Widget(s.root) {
			t.Errorf("the closed sheet leaves %T holding %T, want the toasts over the window's tree", s.win.router.Root, layer.root)
		}
		layer.close()
		if s.win.router.Root != widget.Widget(s.root) {
			t.Errorf("the last toast leaves %T in the window", s.win.router.Root)
		}
	})
}

// A window rebuilt after a reconnect shows the sheet it had, which still
// answers there.
func TestASheetMovesToTheRebuiltWindow(t *testing.T) {
	s := newSheetStage(t, anim.MotionNone)
	responses := s.open(saveDialog())
	s.win.router.FocusNext()
	rebuilt := &hostWindow{host: s.win.host, router: &widget.Router{Root: s.root}, win: s.parent, anim: s.a.anim, input: &surfaceInput{}}
	if err := s.a.carryOver(s.win, rebuilt); err != nil {
		t.Fatal(err)
	}
	s.a.windows, s.win = []*hostWindow{rebuilt}, rebuilt
	if got := widget.Describe(rebuilt.router.Focused()).Name; got != "Cancel" {
		t.Errorf("the rebuilt window has %q focused, want the sheet's button", got)
	}
	s.press(evdev.KeyEnter)
	if !slices.Equal(*responses, []string{ResponseCancel}) || rebuilt.router.Root != widget.Widget(s.root) {
		t.Errorf("the sheet answered %q and leaves %T in the window", *responses, rebuilt.router.Root)
	}
}
