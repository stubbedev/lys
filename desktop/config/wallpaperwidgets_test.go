package config

import (
	"slices"
	"testing"
)

func TestTheNoteOnTheWallpaperIsOffUntilOneIsChosen(t *testing.T) {
	for _, c := range []struct {
		show  []WallpaperWidget
		note  string
		shown []WallpaperWidget
		id    string
	}{
		{nil, "Cabin.md", nil, ""},
		{[]WallpaperWidget{WallpaperNote}, "", nil, ""},
		{[]WallpaperWidget{WallpaperAgenda, WallpaperNote}, "", []WallpaperWidget{WallpaperAgenda}, ""},
		{[]WallpaperWidget{WallpaperNote, WallpaperTodos}, "Cabin.md", []WallpaperWidget{WallpaperNote, WallpaperTodos}, "Cabin.md"},
	} {
		w := WallpaperWidgetsConfig{Show: c.show, Note: c.note, Monitors: []string{"*"}}
		if got := w.Shown(); !slices.Equal(got, c.shown) {
			t.Errorf("%q with the note %q shows %q, want %q", c.show, c.note, got, c.shown)
		}
		if got := w.NoteShown(); got != c.id {
			t.Errorf("%q with the note %q has the note %q, want %q", c.show, c.note, got, c.id)
		}
		if got, want := w.ShowsOn("DP-1"), len(c.shown) > 0; got != want {
			t.Errorf("%q with the note %q shows on a monitor: %v, want %v", c.show, c.note, got, want)
		}
	}
}
