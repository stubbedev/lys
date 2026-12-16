package client

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAStateFileRemembersTheSidebarAndViewAndNothingBeforeItWasWritten(t *testing.T) {
	f := StateIn(filepath.Join(t.TempDir(), "state", "lys-mail-client"))
	got, err := f.Recall()
	if err != nil || got != (Remembered{}) || got.Sidebar != SidebarHidden || got.View != Threaded {
		t.Fatalf("with no file the window remembers %+v, %v; want the sidebar hidden and the view threaded", got, err)
	}
	for _, s := range []Sidebar{SidebarShown, SidebarHidden, SidebarShown} {
		for _, v := range []View{Flat, Threaded, Flat} {
			if err := f.Keep(Remembered{Sidebar: s, View: v}); err != nil {
				t.Fatal(err)
			}
			got, err := f.Recall()
			if err != nil || got.Sidebar != s || got.View != v {
				t.Fatalf("kept the sidebar %v and view %v, recalled %+v, %v", s, v, got, err)
			}
		}
	}
	data, err := os.ReadFile(f.Path)
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"sidebar":"shown","view":"flat"}`; string(data) != want {
		t.Errorf("the file holds %s, want %s", data, want)
	}
	info, err := os.Stat(f.Path)
	if err != nil {
		t.Fatal(err)
	}
	if mode := info.Mode().Perm(); mode != stateFileMode {
		t.Errorf("the file is mode %v, want %v", mode, os.FileMode(stateFileMode))
	}
	entries, err := os.ReadDir(filepath.Dir(f.Path))
	if err != nil || len(entries) != 1 {
		t.Errorf("the state directory holds %v, %v; want the one file and no temporary", entries, err)
	}
}

func TestAStateFileRefusesWhatItCannotRead(t *testing.T) {
	for name, body := range map[string]string{
		"not JSON":        "sidebar: shown",
		"no such sidebar": `{"sidebar":"folded"}`,
		"no such view":    `{"view":"folded"}`,
	} {
		t.Run(name, func(t *testing.T) {
			f := StateIn(t.TempDir())
			if err := os.WriteFile(f.Path, []byte(body), stateFileMode); err != nil {
				t.Fatal(err)
			}
			if got, err := f.Recall(); err == nil || !strings.Contains(err.Error(), f.Path) {
				t.Errorf("recalled %+v, %v; want an error naming %s", got, err, f.Path)
			}
		})
	}
	if _, err := Sidebar(9).MarshalText(); err == nil {
		t.Error("a sidebar state with no name was written")
	}
	if _, err := View(9).MarshalText(); err == nil {
		t.Error("a view with no name was written")
	}
	f := StateFile{Path: filepath.Join(t.TempDir(), "file", stateName)}
	if err := os.WriteFile(filepath.Dir(f.Path), nil, stateFileMode); err != nil {
		t.Fatal(err)
	}
	if err := f.Keep(Remembered{Sidebar: SidebarShown}); err == nil || !strings.Contains(err.Error(), f.Path) {
		t.Errorf("kept under a file, %v; want an error naming %s", err, f.Path)
	}
}
