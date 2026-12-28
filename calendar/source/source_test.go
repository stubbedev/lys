package source_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/calendar/source"
	"github.com/stubbedev/lys/lib/backoff"
	"github.com/stubbedev/lys/lib/dav"
	"github.com/stubbedev/lys/lib/itemsync"
	"github.com/stubbedev/lys/lib/itemsync/itemsynctest"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/urischeme"
)

func content(data string) itemsync.Content {
	return itemsync.Content{Type: mediatype.Calendar, Data: data}
}

func engine(t *testing.T, remote itemsync.Remote) (*itemsync.Engine, *itemsynctest.Store) {
	t.Helper()
	store := itemsynctest.NewStore()
	e, err := itemsync.New(itemsync.Config{
		Remote: remote, Store: store, Rules: itemsynctest.Rules{}, Events: itemsynctest.Quiet{}, NewID: itemsynctest.Counter("id"),
		Now:   func() time.Time { return time.Unix(0, 0) },
		Retry: backoff.Exponential{Initial: time.Second, Max: time.Second},
	})
	if err != nil {
		t.Fatal(err)
	}
	return e, store
}

// shown are the contents of a store's items, in order, and how many of them
// wait to be sent.
func shown(t *testing.T, store *itemsynctest.Store) (contents []string, waiting int) {
	t.Helper()
	records, err := itemsynctest.Records(t.Context(), store)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range records {
		if r.Edit != nil {
			waiting++
		}
		if c := r.Shown(); c != nil {
			contents = append(contents, c.Data)
		}
	}
	slices.Sort(contents)
	return contents, waiting
}

func sync(t *testing.T, e *itemsync.Engine) {
	t.Helper()
	if err := e.Sync(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func TestALocalCalendarKeepsWhatItIsGiven(t *testing.T) {
	e, store := engine(t, source.Local{})
	id, err := e.Create(t.Context(), content("a"))
	if err != nil {
		t.Fatal(err)
	}
	sync(t, e)
	if _, err := e.Edit(t.Context(), id, content("a"), content("b")); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		sync(t, e)
		if got, waiting := shown(t, store); !slices.Equal(got, []string{"b"}) || waiting != 0 {
			t.Errorf("it keeps %v, and %d wait", got, waiting)
		}
	}
	if err := e.Delete(t.Context(), id, content("b")); err != nil {
		t.Fatal(err)
	}
	sync(t, e)
	if got, waiting := shown(t, store); len(got) != 0 || waiting != 0 {
		t.Errorf("once deleted it keeps %v, and %d wait", got, waiting)
	}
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
	put(t, filepath.Join(dir, "TWO.ICS"), "2")
	put(t, filepath.Join(dir, "notes.txt"), "no")
	if err := os.Mkdir(filepath.Join(dir, "dir.ics"), 0o700); err != nil {
		t.Fatal(err)
	}
	e, store := engine(t, source.NewFolder(dir))
	sync(t, e)
	if got, _ := shown(t, store); !slices.Equal(got, []string{"1", "2"}) {
		t.Fatalf("read %v", got)
	}

	put(t, filepath.Join(dir, "one.ics"), "one")
	if err := os.Remove(filepath.Join(dir, "TWO.ICS")); err != nil {
		t.Fatal(err)
	}
	id, err := e.Create(t.Context(), content("3"))
	if err != nil {
		t.Fatal(err)
	}
	sync(t, e)
	if got, waiting := shown(t, store); !slices.Equal(got, []string{"3", "one"}) || waiting != 0 {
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
	sync(t, e)
	data, err := os.ReadFile(made)
	info, statErr := os.Stat(made)
	if err != nil || statErr != nil || string(data) != "three" || info.Mode().Perm() != 0o640 {
		t.Errorf("the file holds %q with %v, %v", data, info.Mode(), err)
	}
	if err := e.Delete(t.Context(), id, content("three")); err != nil {
		t.Fatal(err)
	}
	sync(t, e)
	if _, err := os.Stat(made); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("once deleted: %v", err)
	}
}

func TestAFolderDoesNotOverwriteWhatItDoesNotKnow(t *testing.T) {
	dir := t.TempDir()
	put(t, filepath.Join(dir, "a.ics"), "theirs")
	f := source.NewFolder(dir)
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
	if _, err := source.NewFolder(filepath.Join(dir, "none")).Changes(ctx, ""); err == nil {
		t.Error("a folder that is not there was read as an empty one")
	}
}

func TestAFolderSaysWhatItIsCalled(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "work")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	says := func() [2]string {
		name, color, err := source.NewFolder(dir).Said()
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
	go func() { done <- source.NewFolder(dir).Watch(ctx, func() { changed <- struct{}{} }) }()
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

const twoEvents = "BEGIN:VCALENDAR\r\nVERSION:2.0\r\n" +
	"BEGIN:VEVENT\r\nUID:1\r\nDTSTART:20260601T100000Z\r\nEND:VEVENT\r\nBEGIN:VEVENT\r\nUID:2\r\nDTSTART:20260602T100000Z\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"

func TestASubscriptionIsReadOnceItChanged(t *testing.T) {
	file, version, sent := twoEvents, `"1"`, 0
	status := http.StatusOK
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if user, password, _ := r.BasicAuth(); user != "ann" || password != "secret" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if status != http.StatusOK {
			w.Header().Set("Retry-After", "90")
			w.WriteHeader(status)
			return
		}
		if r.Header.Get("If-None-Match") == version {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		sent++
		w.Header().Set("ETag", version)
		_, _ = w.Write([]byte(file))
	}))
	defer server.Close()
	u, err := source.ParseAddress("webcal://ann:secret@" + strings.TrimPrefix(server.URL, urischeme.HTTPS) + "/c.ics")
	if err != nil {
		t.Fatal(err)
	}
	web, err := source.NewWeb(u, server.Client())
	if err != nil {
		t.Fatal(err)
	}
	e, store := engine(t, web)
	sync(t, e)
	sync(t, e)
	if got, _ := shown(t, store); len(got) != 2 || sent != 1 {
		t.Errorf("%d entries, the file sent %d times", len(got), sent)
	}
	version, file = `"2"`, strings.Replace(twoEvents, "UID:2", "UID:3", 1)
	sync(t, e)
	if got, _ := shown(t, store); len(got) != 2 || !strings.Contains(got[1], "UID:3") {
		t.Errorf("once it changed: %q", got)
	}

	status = http.StatusServiceUnavailable
	err = e.Sync(t.Context())
	if wait, ok := errors.AsType[itemsync.RetryAfter](err); !ok || wait.RetryAfter() != 90*time.Second {
		t.Errorf("of a server that is busy: %v", err)
	}
	status, version, file = http.StatusOK, `"3"`, "<html>"
	if err := e.Sync(t.Context()); err == nil {
		t.Error("a page was read as a calendar")
	}
	if got, _ := shown(t, store); len(got) != 2 {
		t.Errorf("after failures %d entries are left", len(got))
	}
	if _, err := web.Create(t.Context(), "x", content("x")); !errors.Is(err, itemsync.ErrRefused) {
		t.Errorf("adding to it: %v", err)
	}

	wrong := *u
	wrong.User = nil
	stranger, err := source.NewWeb(&wrong, server.Client())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := stranger.Changes(t.Context(), ""); !errors.Is(err, dav.ErrUnauthorized) {
		t.Errorf("without the password: %v", err)
	}
}

func TestAnAddressIsOnTheWeb(t *testing.T) {
	for typed, want := range map[string]string{
		"webcal://example.com/a.ics": "https://example.com/a.ics", " https://example.com/a?b=c ": "https://example.com/a?b=c", "http://example.com/": "http://example.com/",
		"WEBCAL://example.com/a": "https://example.com/a", "file:///etc/passwd": "", "example.com": "", urischeme.HTTPS: "", "": "",
	} {
		u, err := source.ParseAddress(typed)
		if got := ""; err == nil {
			got = u.String()
			if got != want {
				t.Errorf("%q is %s, want %q", typed, got, want)
			}
		} else if want != "" {
			t.Errorf("%q: %v", typed, err)
		}
	}
}
