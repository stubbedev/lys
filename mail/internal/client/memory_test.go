package client

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/shell/remember"
	"github.com/stubbedev/lys/mail/mailapi"
)

func TestAStateFileRemembersTheWindowAndSaysNothingIsRememberedBeforeItWasWritten(t *testing.T) {
	f := remember.In[Remembered](filepath.Join(t.TempDir(), "state", mailapi.ClientProgram))
	got, err := f.Recall()
	if !errors.Is(err, fs.ErrNotExist) || !reflect.DeepEqual(got, Remembered{}) {
		t.Fatalf("with no file the window remembers %+v, %v; want nothing and an error saying the file does not exist", got, err)
	}
	for _, r := range []Remembered{
		{Sidebar: SidebarShown, View: Flat},
		{View: Threaded, Filter: listFilter{Read: readFilter(mailapi.ReadSeen), Flagged: true, Attachments: true, Period: older}},
		{Opened: place{Account: "work", Folder: "Lists"}, Folded: []string{"home", "work"}, Panes: Panes{WideSidebar: 300, WideList: 420, StackedSidebar: 260, StackedList: 380, NarrowList: 200}},
		{Sidebar: SidebarShown, View: Flat, Filter: listFilter{Read: readFilter(mailapi.ReadUnread), Period: today}, Opened: place{Account: "home", Folder: "INBOX"}, Folded: []string{"work"}, Panes: Panes{WideList: 500}},
	} {
		if err := f.Keep(r); err != nil {
			t.Fatal(err)
		}
		got, err := f.Recall()
		if err != nil || !reflect.DeepEqual(got, r) {
			t.Fatalf("kept %+v, recalled %+v, %v", r, got, err)
		}
	}
	data, err := os.ReadFile(f.Path)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"sidebar":"shown","view":"flat","filter":{"read":"unread","flagged":false,"attachments":false,"period":"today"},` +
		`"opened":{"account":"home","folder":"INBOX"},"folded":["work"],"panes":{"wide_list":500}}`
	if string(data) != want {
		t.Errorf("the file holds %s, want %s", data, want)
	}
	info, err := os.Stat(f.Path)
	if err != nil {
		t.Fatal(err)
	}
	if mode := info.Mode().Perm(); mode != remember.FileMode {
		t.Errorf("the file is mode %v, want %v", mode, os.FileMode(remember.FileMode))
	}
	entries, err := os.ReadDir(filepath.Dir(f.Path))
	if err != nil || len(entries) != 1 {
		t.Errorf("the state directory holds %v, %v; want the one file and no temporary", entries, err)
	}
}

func TestAStateFileRefusesWhatItCannotRead(t *testing.T) {
	for name, body := range map[string]string{
		"not JSON":                  "sidebar: shown",
		"no such sidebar":           `{"sidebar":"folded"}`,
		"no such view":              `{"view":"folded"}`,
		"no such read state":        `{"filter":{"read":"skimmed"}}`,
		"no such period":            `{"filter":{"period":"tomorrow"}}`,
		"an account without folder": `{"opened":{"account":"work"}}`,
		"a folder without account":  `{"opened":{"folder":"INBOX"}}`,
		"a size below zero":         `{"panes":{"wide_list":-4}}`,
		"an unnamed folded account": `{"folded":["work",""]}`,
	} {
		t.Run(name, func(t *testing.T) {
			f := remember.In[Remembered](t.TempDir())
			if err := os.WriteFile(f.Path, []byte(body), remember.FileMode); err != nil {
				t.Fatal(err)
			}
			if got, err := f.Recall(); err == nil || !strings.Contains(err.Error(), f.Path) || !reflect.DeepEqual(got, Remembered{}) {
				t.Errorf("recalled %+v, %v; want nothing and an error naming %s", got, err, f.Path)
			}
		})
	}
	for what, write := range map[string]func() error{
		"sidebar":    func() error { _, err := Sidebar(9).MarshalText(); return err },
		"view":       func() error { _, err := View(9).MarshalText(); return err },
		"read state": func() error { _, err := readFilter(9).MarshalText(); return err },
		"period":     func() error { _, err := period(9).MarshalText(); return err },
	} {
		if write() == nil {
			t.Errorf("a %s with no name was written", what)
		}
	}
	f := remember.File[Remembered]{Path: filepath.Join(t.TempDir(), "file", remember.FileName)}
	if err := os.WriteFile(filepath.Dir(f.Path), nil, remember.FileMode); err != nil {
		t.Fatal(err)
	}
	if err := f.Keep(Remembered{Sidebar: SidebarShown}); err == nil || !strings.Contains(err.Error(), f.Path) {
		t.Errorf("kept under a file, %v; want an error naming %s", err, f.Path)
	}
}
