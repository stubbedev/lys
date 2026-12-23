package sessions

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestParseDesktop(t *testing.T) {
	s, ok := parseDesktop("[Desktop Entry]\nName=Sway\nComment=tiling wm\nExec=sway\nType=Application\n", "sway")
	if !ok || s.Name != "Sway" || !reflect.DeepEqual(s.Exec, []string{"sway"}) {
		t.Errorf("basic: %+v %v", s, ok)
	}
	s, _ = parseDesktop("[Desktop Entry]\nName=Plasma\nExec=startplasma-wayland --foo %U\n", "plasma")
	if !reflect.DeepEqual(s.Exec, []string{"startplasma-wayland", "--foo"}) {
		t.Errorf("field codes: %v", s.Exec)
	}
	for _, hidden := range []string{"Hidden=true", "NoDisplay=true"} {
		if _, ok := parseDesktop("[Desktop Entry]\nName=X\nExec=x\n"+hidden+"\n", "x"); ok {
			t.Errorf("%s kept", hidden)
		}
	}
	if _, ok := parseDesktop("[Desktop Entry]\nName=X\n", "x"); ok {
		t.Error("no Exec kept")
	}
	if _, ok := parseDesktop("[Desktop Entry]\nName=X\nExec=%u\n", "x"); ok {
		t.Error("an Exec of only field codes kept")
	}
	if s, _ := parseDesktop("[Desktop Entry]\nExec=hyprland\n", "hyprland"); s.Name != "hyprland" {
		t.Errorf("name default = %q", s.Name)
	}
	s, _ = parseDesktop("[Desktop Entry]\nName=Sway\nExec=sway\n[Desktop Action new]\nExec=sway -c other\n", "sway")
	if !reflect.DeepEqual(s.Exec, []string{"sway"}) {
		t.Errorf("action group leaked: %v", s.Exec)
	}
	x := applyKind(Session{ID: "plasma-x11", Name: "Plasma", Exec: []string{"startplasma-x11"}}, X11)
	if x.Kind != X11 || x.Name != "Plasma (X11)" || !reflect.DeepEqual(x.Exec, []string{"startx", "/usr/bin/env", "startplasma-x11"}) {
		t.Errorf("x11 kind: %+v", x)
	}
}

func TestDiscoverPrecedenceAndSort(t *testing.T) {
	hi, lo := t.TempDir(), t.TempDir()
	write := func(dir, name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(hi, "sway.desktop", "[Desktop Entry]\nName=Sway (local)\nExec=/usr/local/bin/sway\n")
	write(lo, "sway.desktop", "[Desktop Entry]\nName=Sway\nExec=sway\n")
	write(lo, "niri.desktop", "[Desktop Entry]\nName=niri\nExec=niri --session\n")
	write(lo, "README", "not a session")
	got := Discover([]string{hi, lo, "/nonexistent"}, Wayland)
	got = append(got, Discover([]string{lo}, X11)...)
	Sort(got)
	var ids []string
	for _, s := range got {
		ids = append(ids, s.ID+"="+s.Name)
	}
	want := []string{"niri=niri", "niri-x11=niri (X11)", "sway=Sway (local)", "sway-x11=Sway (X11)"}
	if !reflect.DeepEqual(ids, want) {
		t.Errorf("sessions = %v, want %v", ids, want)
	}
}
