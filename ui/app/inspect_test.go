package app

import (
	"strings"
	"testing"

	"golang.org/x/image/font/gofont/goregular"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/ui/internal/wlsession"
	"github.com/stubbedev/lys/ui/widget"
)

// chordTree builds a small arranged tree for the chord tests.
func chordTree(t *testing.T) (widget.Widget, *widget.Entry) {
	t.Helper()
	face, err := render.LoadFont(goregular.TTF)
	if err != nil {
		t.Fatal(err)
	}
	entry := widget.NewEntry(widget.TextFace{Font: face, Px: 13}, render.RGB(255, 255, 255))
	box := widget.NewBox(widget.Column, 0, 0).Append(entry, false)
	widget.SizeWithin(box, widget.Size{W: 200, H: 100})
	box.Arrange(render.Rect{X: 0, Y: 0, W: 200, H: 100})
	return box, entry
}

func TestInspectKey(t *testing.T) {
	tests := []struct {
		name string
		sym  xkb.Keysym
		mods wlsession.Mods
		want inspectAction
		ok   bool
	}{
		{"ctrl+shift+i toggles", 'i', wlsession.ModCtrl | wlsession.ModShift, inspectToggle, true},
		{"ctrl+shift+I toggles", 'I', wlsession.ModCtrl | wlsession.ModShift, inspectToggle, true},
		{"ctrl+shift+d dumps", 'd', wlsession.ModCtrl | wlsession.ModShift, inspectDump, true},
		{"ctrl+shift+c picks", 'c', wlsession.ModCtrl | wlsession.ModShift, inspectPick, true},
		{"ctrl+c is not a chord", 'c', wlsession.ModCtrl, 0, false},
		{"plain i is not a chord", 'i', 0, 0, false},
		{"ctrl+i is not a chord", 'i', wlsession.ModCtrl, 0, false},
		{"shift+i is not a chord", 'i', wlsession.ModShift, 0, false},
		{"alt never chords", 'i', wlsession.ModCtrl | wlsession.ModShift | wlsession.ModAlt, 0, false},
		{"ctrl+shift+p is not a chord", 'p', wlsession.ModCtrl | wlsession.ModShift, 0, false},
	}
	for _, c := range tests {
		got, ok := inspectKey(c.sym, c.mods)
		if ok != c.ok || got != c.want {
			t.Errorf("%s: inspectKey = (%v, %v), want (%v, %v)", c.name, got, ok, c.want, c.ok)
		}
	}
}

// TestNewApplicationPrintsDoctorOnEnv builds an application on a
// zero-value session whose environment asks for the doctor and pins
// the required lines of what it prints.
func TestNewApplicationPrintsDoctorOnEnv(t *testing.T) {
	var out strings.Builder
	app := NewTestApplication(t, wlsession.Unconnected(), withEnv(mapEnv(map[string]string{"LYS_UI_DOCTOR": "1"})), withStdout(&out))
	got := out.String()
	for _, want := range []string{
		"lys-ui doctor\n",
		"globals: (none bound)\n",
		"outputs: (none)\n",
		"cursor theme: unavailable",
		"fonts: sans=",
		"buffer: ARGB8888 premultiplied",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("startup doctor missing %q:\n%s", want, got)
		}
	}
	if app == nil {
		t.Fatal("no application built")
	}
}
