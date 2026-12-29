package app

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"golang.org/x/image/font/gofont/goregular"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/internal/wlsession"
	"github.com/stubbedev/lys/ui/widget"
)

// A held key's repeats are drawn as they land, in every kind of input: each
// deletes one character and the pass that delivered it commits a frame.
func TestAHeldDeleteDrawsEveryRepeat(t *testing.T) {
	font, err := render.LoadFont(goregular.TTF)
	if err != nil {
		t.Fatal(err)
	}
	face, ink := widget.TextFace{Font: font, Px: 13}, render.RGB(255, 255, 255)
	text := strings.Repeat("held ", 8)
	inputs := map[string]func() (widget.Widget, func() string){
		"entry": func() (widget.Widget, func() string) {
			e := widget.NewEntry(face, ink)
			e.SetText(text)
			return e, e.Text
		},
		"text area": func() (widget.Widget, func() string) {
			a := widget.NewTextArea(face, ink)
			a.SetText(text)
			return a, a.Text
		},
		"rich editor": func() (widget.Widget, func() string) {
			e := widget.NewBlockEditor(face, ink)
			e.SetText(text)
			return e, e.Text
		},
	}
	keys := map[string]struct{ to, del widget.KeyAction }{
		"backspace": {to: widget.KeyEnd, del: widget.KeyBackspace},
		"delete":    {to: widget.KeyHome, del: widget.KeyDelete},
	}
	for input, build := range inputs {
		for key, action := range keys {
			t.Run(input+" "+key, func(t *testing.T) {
				now := time.Unix(1000, 0)
				clock := func() time.Time { return now }
				field, read := build()
				h := newPaintHarness(field, 320, 60)
				h.pinClock(clock)
				h.frame()
				h.wnd.router.SetFocus(field)
				h.wnd.router.KeyAction(action.to, 0)
				h.frame()
				h.wnd.dirty, h.wnd.framePending = false, false

				a := NewTestApplication(t, wlsession.Unconnected(), pinnedClock(clock))
				a.step = func() error { return nil }
				a.arm = func(time.Time) {}
				a.windows = []*hostWindow{h.wnd}
				h.wnd.anim = a.anim
				a.rep = newKeyRepeater(clock, advertisedRepeat(25, 400), everyKeyRepeats, answeredAtOnce)
				a.OnKey(func(r *widget.Router, _ uint32, _ wlsession.Mods) { r.KeyAction(action.del, 0) })
				a.rep.press(1, 0)

				now = now.Add(400 * time.Millisecond)
				for i := range 6 {
					left, frames := utf8.RuneCountInString(read()), h.surf.commits
					if err := a.tick(a.step, now); err != nil {
						t.Fatal(err)
					}
					if got := utf8.RuneCountInString(read()); got != left-1 {
						t.Fatalf("repeat %d left %d of %d characters, want one fewer", i, got, left)
					}
					if got := h.surf.commits - frames; got != 1 {
						t.Errorf("repeat %d drew %d frames, want 1", i, got)
					}
					h.wnd.framePending = false
					for _, b := range h.bufs {
						if b.Busy() {
							b.Release()
						}
					}
					now = now.Add(40 * time.Millisecond)
				}
			})
		}
	}
}
