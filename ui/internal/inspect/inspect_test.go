package inspect

import (
	"strings"
	"testing"

	"golang.org/x/image/font/gofont/goregular"

	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/third_party/wayland/wlclient"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/ui/internal/wlsession"
	"github.com/stubbedev/lys/ui/widget"
)

// inspectTree builds the test tree: a column with a named button
// (wrapping a label), a plain label, and an entry, arranged at a
// fixed size, plus a router with hover on the button and focus on the
// entry.
func inspectTree(t *testing.T) (widget.Widget, *widget.Router, *widget.Button) {
	t.Helper()
	face, err := render.LoadFont(goregular.TTF)
	if err != nil {
		t.Fatal(err)
	}
	inner := widget.NewLabel(widget.TextFace{Font: face, Px: 13}, "save", render.RGB(255, 255, 255))
	button := widget.NewButton(inner, 10, 4)
	button.SetDebugName("toolbar:save")
	button.SetTooltip("saves the thing")
	hint := widget.NewLabel(widget.TextFace{Font: face, Px: 13}, "hint", render.RGB(255, 255, 255))
	entry := widget.NewEntry(widget.TextFace{Font: face, Px: 13}, render.RGB(255, 255, 255))
	entry.SetDebugName("search")
	column := widget.NewBox(widget.Column, 8, 4).
		Append(button, false).
		Append(hint, false).
		Append(entry, false)
	widget.SizeWithin(column, widget.Size{W: 300, H: 200})
	column.Arrange(render.Rect{X: 0, Y: 0, W: 300, H: 200})
	r := &widget.Router{Root: column}
	bs := button.Bounds()
	p := widget.Point{X: bs.X + bs.W/2, Y: bs.Y + bs.H/2}
	r.Move(p)
	r.Press(evdev.BTNLeft, p, 0, widget.NoInputTime)
	r.Release(evdev.BTNLeft, p, widget.NoInputTime)
	r.FocusNext() // first focusable: the button
	return column, r, button
}

func TestTheSwitchesReadTheirOwnVariable(t *testing.T) {
	for _, c := range []struct {
		value string
		want  bool
	}{
		{"1", true},
		{"true", true},
		{"YES", true},
		{" on ", true},
		{"", false},
		{"0", false},
		{"off", false},
		{"false", false},
		{"garbage", false},
	} {
		for _, sw := range []struct {
			name      string
			requested func(xdg.Env) bool
		}{{"LYS_UI_INSPECT", Requested}, {"LYS_UI_DOCTOR", DoctorRequested}} {
			env := func(name string) string {
				if name == sw.name {
					return c.value
				}
				return "1"
			}
			if got := sw.requested(env); got != c.want {
				t.Errorf("%s=%q: requested = %v, want %v", sw.name, c.value, got, c.want)
			}
		}
	}
}

func TestDumpBanner(t *testing.T) {
	root, r, _ := inspectTree(t)
	dump := Dump(root, r)
	if !strings.HasPrefix(dump, "lys-ui tree dump: ") {
		t.Errorf("dump missing banner:\n%s", dump)
	}
	if !strings.Contains(dump, widget.DumpTree(root, r)) {
		t.Errorf("dump does not carry the tree:\n%s", dump)
	}
}

// doctorInfo assembles the fake-session harness: real values a fake
// session would report, pinned into the doctor block below.
func doctorInfo() wlsession.InspectInfo {
	return wlsession.InspectInfo{
		Globals: map[string]uint32{
			wlclient.CompositorInterface: 4,
			wlclient.OutputInterface:     2,
			wlclient.SeatInterface:       7,
			wlclient.ShmInterface:        1,
			"wp_viewporter":              1,
			"zwlr_layer_shell_v1":        1,
		},
		Outputs: []*wlsession.Output{
			{
				Name: "DP-1", Scale: 2, ModeW: 2560, ModeH: 1440,
				LogicalX: 0, LogicalY: 0, LogicalW: 1280, LogicalH: 720,
			},
		},
		CursorTheme:     "Bibata-Modern-Ice",
		CursorSize:      24,
		FractionalScale: true,
	}
}

func TestDoctorLines(t *testing.T) {
	got := DoctorFrom(doctorInfo(), DoctorOptions{Sans: "DejaVu Sans", Mono: "JetBrains Mono"})

	for _, want := range []string{
		"lys-ui doctor\n",
		"go: ",
		"globals: wl_compositor v4, wl_output v2, wl_seat v7, wl_shm v1, wp_viewporter v1, zwlr_layer_shell_v1 v1",
		"outputs: DP-1 mode 2560x1440 scale 2 logical 0,0+1280x720",
		"cursor theme: Bibata-Modern-Ice 24px",
		"fonts: sans=\"DejaVu Sans\" mono=\"JetBrains Mono\"",
		"buffer: ARGB8888 premultiplied",
		"fractional scale: yes",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("doctor block missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "fallback=[") && !strings.Contains(got, "Noto") {
		t.Errorf("fallback families garbled:\n%s", got)
	}
}

func TestDoctorEmptySession(t *testing.T) {
	got := DoctorFrom(wlsession.InspectInfo{Globals: map[string]uint32{}}, DoctorOptions{Sans: "X", Mono: "Y"})
	for _, want := range []string{
		"globals: (none bound)\n",
		"outputs: (none)\n",
		"cursor theme: unavailable",
		"fractional scale: no",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("empty-session doctor missing %q:\n%s", want, got)
		}
	}
}

func TestDoctorNilSession(t *testing.T) {
	got := Doctor(nil, DoctorOptions{})
	if !strings.Contains(got, "globals: (no session)\n") {
		t.Errorf("nil-session doctor missing the no-session line:\n%s", got)
	}
}
