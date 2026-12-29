package vdir_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/itemsync"
	"github.com/stubbedev/lys/lib/itemsync/itemsynctest"
	"github.com/stubbedev/lys/lib/itemsync/vdir"
	"github.com/stubbedev/lys/lib/mediatype"
)

func content(data string) itemsync.Content { return itemsync.Content{Type: mediatype.Text, Data: data} }

func folder(dir string) vdir.Folder {
	return vdir.New(dir, vdir.Files{Type: mediatype.Text, Extensions: []string{".ics", ".calendar"}})
}

func put(t *testing.T, path, data string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestAFolderIsReadAndWritten(t *testing.T) {
	dir := t.TempDir()
	put(t, filepath.Join(dir, "one.ics"), "1")
	put(t, filepath.Join(dir, "TWO.CALENDAR"), "2")
	put(t, filepath.Join(dir, "notes.txt"), "no")
	if err := os.Mkdir(filepath.Join(dir, "dir.ics"), 0o700); err != nil {
		t.Fatal(err)
	}
	e, store := itemsynctest.NewEngine(t, folder(dir))
	itemsynctest.Sync(t, e)
	if got, _ := itemsynctest.Shown(t, store); !slices.Equal(got, []string{"1", "2"}) {
		t.Fatalf("read %v", got)
	}

	put(t, filepath.Join(dir, "one.ics"), "one")
	if err := os.Remove(filepath.Join(dir, "TWO.CALENDAR")); err != nil {
		t.Fatal(err)
	}
	id, err := e.Create(t.Context(), content("3"))
	if err != nil {
		t.Fatal(err)
	}
	itemsynctest.Sync(t, e)
	if got, waiting := itemsynctest.Shown(t, store); !slices.Equal(got, []string{"3", "one"}) || waiting != 0 {
		t.Fatalf("after changes on both sides: %v, and %d wait", got, waiting)
	}
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 4 {
		t.Fatalf("the folder has %v, %v", files, err)
	}

	records, err := itemsynctest.Records(t.Context(), store)
	if err != nil {
		t.Fatal(err)
	}
	made := filepath.Join(dir, string(records[id].Ref))
	if err := os.Chmod(made, 0o640); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Edit(t.Context(), id, content("3"), content("three")); err != nil {
		t.Fatal(err)
	}
	itemsynctest.Sync(t, e)
	data, err := os.ReadFile(made)
	info, statErr := os.Stat(made)
	if err != nil || statErr != nil || string(data) != "three" || info.Mode().Perm() != 0o640 {
		t.Errorf("the file holds %q with %v, %v", data, info.Mode(), err)
	}
	if err := e.Delete(t.Context(), id, content("three")); err != nil {
		t.Fatal(err)
	}
	itemsynctest.Sync(t, e)
	if _, err := os.Stat(made); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("once deleted: %v", err)
	}
}

func TestAFolderDoesNotOverwriteWhatItDoesNotKnow(t *testing.T) {
	dir := t.TempDir()
	put(t, filepath.Join(dir, "a.ics"), "theirs")
	f := folder(dir)
	ctx := t.Context()
	stale := itemsync.Stamp{Ref: "a.ics", ETag: "old"}
	gone := itemsync.Stamp{Ref: "b.ics", ETag: "old"}
	for name, tt := range map[string]struct {
		do   func() error
		want error
	}{
		"making one there is":     {func() error { _, err := f.Create(ctx, "a", content("mine")); return err }, itemsync.ErrConflict},
		"replacing a newer one":   {func() error { _, err := f.Replace(ctx, stale, content("mine")); return err }, itemsync.ErrConflict},
		"deleting a newer one":    {func() error { return f.Delete(ctx, stale) }, itemsync.ErrConflict},
		"replacing one not there": {func() error { _, err := f.Replace(ctx, gone, content("mine")); return err }, itemsync.ErrGone},
		"deleting one not there":  {func() error { return f.Delete(ctx, gone) }, itemsync.ErrGone},
	} {
		if err := tt.do(); !errors.Is(err, tt.want) {
			t.Errorf("%s: %v, want %v", name, err, tt.want)
		}
	}
	if _, err := f.Fetch(ctx, []itemsync.Ref{"../a.ics"}); err == nil {
		t.Error("a file outside the folder was read")
	}
	if data, err := os.ReadFile(filepath.Join(dir, "a.ics")); string(data) != "theirs" {
		t.Errorf("the file holds %q, %v", data, err)
	}
	if _, err := folder(filepath.Join(dir, "none")).Changes(ctx, ""); err == nil {
		t.Error("a folder that is not there was read as an empty one")
	}
}

func TestAFolderSaysWhatItIsCalled(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "work")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	says := func() [2]string {
		name, color, err := folder(dir).Said()
		if err != nil {
			t.Fatal(err)
		}
		return [2]string{name, color}
	}
	if got := says(); got != [2]string{"work", ""} {
		t.Errorf("without a word: %q", got)
	}
	put(t, filepath.Join(dir, "displayname"), "Team\n")
	put(t, filepath.Join(dir, "color"), "#ff0000\n")
	if got := says(); got != [2]string{"Team", "#ff0000"} {
		t.Errorf("it says %q", got)
	}
}

func TestAFolderTellsOfItsChanges(t *testing.T) {
	dir := t.TempDir()
	ctx, stop := context.WithCancel(t.Context())
	changed, done := make(chan struct{}, 100), make(chan error, 1)
	go func() { done <- folder(dir).Watch(ctx, func() { changed <- struct{}{} }) }()
	<-changed
	for i := 0; ; i++ {
		put(t, filepath.Join(dir, "a.ics"), strings.Repeat("x", i))
		select {
		case <-changed:
		case err := <-done:
			t.Fatal(err)
		case <-time.After(10 * time.Millisecond):
			continue
		}
		break
	}
	stop()
	if err := <-done; err != nil {
		t.Error(err)
	}
}
