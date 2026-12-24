package search

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
)

// fakeCaptureFiles records what was copied and trashed; trashing removes
// the file.
type fakeCaptureFiles struct {
	mu      sync.Mutex
	copied  []string
	trashed []string
	copyErr error
}

func (f *fakeCaptureFiles) Copy(_ context.Context, path string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.copyErr != nil {
		return f.copyErr
	}
	f.copied = append(f.copied, path)
	return nil
}

func (f *fakeCaptureFiles) Trash(_ context.Context, path string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.trashed = append(f.trashed, path)
	return os.Remove(path)
}

// captureFile writes name into dir, last modified at.
func captureFile(t *testing.T, dir, name string, at time.Time) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(name), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, at, at); err != nil {
		t.Fatal(err)
	}
	return path
}

// captureDirsFixture is a pictures directory holding two screenshots
// and a photo, and a videos directory holding a recording and a film.
func captureDirsFixture(t *testing.T) []CaptureDir {
	t.Helper()
	pictures, videos := t.TempDir(), t.TempDir()
	at := time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)
	captureFile(t, pictures, "Screenshot_1.png", at)
	captureFile(t, pictures, "Screenshot_2.png", at.Add(2*time.Hour))
	captureFile(t, pictures, "holiday.jpg", at.Add(3*time.Hour))
	captureFile(t, videos, "rec-1.mkv", at.Add(time.Hour))
	captureFile(t, videos, "film.mkv", at.Add(4*time.Hour))
	return []CaptureDir{
		{Path: pictures, Kind: CaptureScreenshot, Holds: func(name string) bool { return strings.HasSuffix(name, ".png") }},
		{Path: videos, Kind: CaptureRecording, Holds: func(name string) bool { return strings.HasPrefix(name, "rec-") }},
		{Path: filepath.Join(pictures, "not-made-yet"), Kind: CaptureScreenshot, Holds: func(string) bool { return true }},
	}
}

func captureRows(t *testing.T, c *Captures) []Entry {
	t.Helper()
	var rows []Entry
	c.Load(context.Background(), func(e []Entry) { rows = e })
	return rows
}

func TestRecentCapturesAreTheDirectoriesCapturesNewestFirst(t *testing.T) {
	c := NewCaptures(captureDirsFixture(t), &fakeCaptureFiles{}, Env{}, nil)
	rows := captureRows(t, c)
	var got []string
	for _, r := range rows {
		got = append(got, r.Title)
	}
	if want := []string{"Screenshot_2.png", "rec-1.mkv", "Screenshot_1.png"}; !slices.Equal(got, want) {
		t.Fatalf("captures %q, want %q: what the directories hold but no capture is left out", got, want)
	}
	shot := rows[0]
	if shot.Preview.Path != shot.Data.(capture).path || shot.Icon.Thumbnail() != shot.Preview.Path {
		t.Errorf("a capture's thumbnail and preview: icon %v, preview %+v", shot.Icon, shot.Preview)
	}
	if want := shelllocale.T("launcher-capture-subtitle", i18n.Str("kind", shelllocale.T("launcher-capture-recording")), i18n.Str("when", shelllocale.Desktop().DateTime(rows[1].Data.(capture).at))); rows[1].Subtitle != want {
		t.Errorf("subtitle %q, want %q", rows[1].Subtitle, want)
	}
}

func TestRecentCapturesAreBounded(t *testing.T) {
	dir := t.TempDir()
	at := time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)
	for i := range capturesMax + 5 {
		captureFile(t, dir, "shot-"+strings.Repeat("x", i)+".png", at.Add(time.Duration(i)*time.Minute))
	}
	rows := captureRows(t, NewCaptures([]CaptureDir{{Path: dir, Holds: func(string) bool { return true }}}, &fakeCaptureFiles{}, Env{}, nil))
	if len(rows) != capturesMax || rows[0].Title != "shot-"+strings.Repeat("x", capturesMax+4)+".png" {
		t.Errorf("%d rows, the first %q", len(rows), rows[0].Title)
	}
}

func TestACapturesActionsOpenCopyRevealSendAndDeleteAfterAsking(t *testing.T) {
	files := &fakeCaptureFiles{}
	ran := &spawned{}
	env := ran.env()
	var revealed []string
	env.ShowItem = func(_ context.Context, path string) error {
		revealed = append(revealed, path)
		return nil
	}
	var sent [][]string
	send := func(paths []string) Action {
		return Action{Title: shelllocale.T("launcher-action-send-by-mail"), Run: func(context.Context) Outcome {
			sent = append(sent, paths)
			return Close{}
		}}
	}
	c := NewCaptures(captureDirsFixture(t), files, env, send)
	row := captureRows(t, c)[0]
	path := row.Data.(capture).path
	actions := c.Actions(row)
	want := []string{shelllocale.T("launcher-action-open"), shelllocale.T("launcher-action-copy"), shelllocale.T("launcher-action-reveal"), shelllocale.T("launcher-action-send-by-mail"), shelllocale.T("launcher-action-delete-capture")}
	if got := actionTitles(actions); !slices.Equal(got, want) {
		t.Fatalf("actions %q, want %q", got, want)
	}
	for _, a := range actions[:4] {
		closes(t, a.Run(context.Background()))
	}
	if !slices.Equal(ran.opened, []string{path}) || !slices.Equal(files.copied, []string{path}) || !slices.Equal(revealed, []string{path}) || len(sent) != 1 || !slices.Equal(sent[0], []string{path}) {
		t.Errorf("opened %q, copied %q, revealed %q, sent %q", ran.opened, files.copied, revealed, sent)
	}
	del := actions[4]
	if del.Key != ActionKeyDelete {
		t.Errorf("Delete is not on Ctrl+Backspace")
	}
	push, ok := del.Run(context.Background()).(Push)
	if !ok || len(files.trashed) != 0 {
		t.Fatalf("Delete did not ask first: %#v, trashed %q", push, files.trashed)
	}
	var confirm []Entry
	push.Level.Providers[0].(Loader).Load(context.Background(), func(e []Entry) { confirm = e })
	closes(t, push.Level.Providers[0].Actions(confirm[0])[0].Run(context.Background()))
	if !slices.Equal(files.trashed, []string{path}) {
		t.Errorf("trashed %q", files.trashed)
	}
}

func TestACaptureGoneSinceItWasListedSaysSo(t *testing.T) {
	files := &fakeCaptureFiles{}
	ran := &spawned{}
	c := NewCaptures(captureDirsFixture(t), files, ran.env(), nil)
	row := captureRows(t, c)[0]
	path := row.Data.(capture).path
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	for _, a := range c.Actions(row)[:2] {
		o, ok := a.Run(context.Background()).(Failed)
		if !ok || o.Summary != shelllocale.T("launcher-path-gone", i18n.Str("path", path)) {
			t.Errorf("%s on a capture gone: %#v", a.Title, o)
		}
	}
	if len(ran.opened) != 0 || len(files.copied) != 0 {
		t.Errorf("a gone capture opened %q, copied %q", ran.opened, files.copied)
	}
}

func TestACopyThatFailsSaysWhy(t *testing.T) {
	files := &fakeCaptureFiles{copyErr: errors.New("no clipboard")}
	c := NewCaptures(captureDirsFixture(t), files, Env{}, nil)
	o, ok := c.Actions(captureRows(t, c)[0])[1].Run(context.Background()).(Failed)
	if !ok || !errors.Is(o.Err, files.copyErr) {
		t.Errorf("a failed copy: %#v", o)
	}
}

func TestTheCapturesSourceFollowsTheConfigAndItsDirectories(t *testing.T) {
	cfg := config.DefaultsLauncher().Search
	cfg.Providers = []config.LauncherSearchProvider{config.SearchCaptures}
	deps := Deps{Getenv: os.Getenv, Now: time.Now, Captures: CaptureDeps{Dirs: captureDirsFixture(t), Files: &fakeCaptureFiles{}}}
	if got := len(NewRoot(cfg, config.DefaultsPower(), deps, t.TempDir()).Providers); got != 1 {
		t.Errorf("providers %d with capture directories", got)
	}
	if got := len(NewRoot(cfg, config.DefaultsPower(), Deps{Getenv: os.Getenv, Now: time.Now}, t.TempDir()).Providers); got != 0 {
		t.Errorf("providers %d without them", got)
	}
}
