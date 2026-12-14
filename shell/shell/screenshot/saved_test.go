package screenshot

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/service/notifications/notifymodel"
	"github.com/stubbedev/lys/lib/portaldialogs"

	"github.com/stubbedev/lys/shell/shell/regionoverlay"
)

func plain(n Notice) [3]string { return [3]string{n.Summary, n.Body, n.Icon} }

func regionHost(t *testing.T) (*Host, *[]Notice) {
	t.Helper()
	h, notified, _ := testHost(t, &fakeRegion{sel: regionoverlay.Selection{Output: "DP-1", Width: 5, Height: 5}, ok: true})
	return h, notified
}

func TestHostPresentsTheThumbnailAndNotifiesWithoutButtonsButOpensOnAClick(t *testing.T) {
	h, notified := regionHost(t)
	var shown []Saved
	h.Present = func(s Saved) { shown = append(shown, s) }
	var opened []string
	h.Open = func(path string) { opened = append(opened, path) }

	path, err := h.Capture(portaldialogs.Caller{}, config.ScreenshotRegion, "")
	if err != nil {
		t.Fatal(err)
	}

	if len(shown) != 1 || shown[0].Path != path || shown[0].Image == nil || shown[0].Image.Bounds().Dx() != 10 {
		t.Fatalf("presented %+v, want the saved 10x10 capture", shown)
	}
	if len(*notified) != 1 || len((*notified)[0].Actions) != 0 {
		t.Fatalf("with a thumbnail the notification carries buttons: %+v", *notified)
	}
	n := (*notified)[0]
	if n.Default != ActionOpen || n.Do[ActionOpen] == nil {
		t.Fatalf("with a thumbnail a click on the notification does %q, want %q", n.Default, ActionOpen)
	}
	n.Respond(n.Default)
	if !slices.Equal(opened, []string{path}) {
		t.Fatalf("a click on the notification opened %v, want the capture %s", opened, path)
	}
}

func TestHostWithoutThumbnailNotifiesWithButtons(t *testing.T) {
	h, notified := regionHost(t)
	cfg := h.Config()
	cfg.ThumbnailMs = 0
	h.Config = fixed(cfg)
	h.Present = func(Saved) { t.Fatal("a disabled thumbnail was presented") }
	retracted := 0
	h.Copy = func(image.Image) (func(), error) { return func() { retracted++ }, nil }
	var edited []Saved
	var folders []string
	h.Edit = func(s Saved) { edited = append(edited, s) }
	h.OpenFolder = func(dir string) { folders = append(folders, dir) }
	var opened []string
	h.Open = func(path string) { opened = append(opened, path) }

	path, err := h.Capture(portaldialogs.Caller{}, config.ScreenshotRegion, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(*notified) != 1 {
		t.Fatalf("notified %d times", len(*notified))
	}
	n := (*notified)[0]
	if !slices.Equal(n.Actions, []Action{ActionEdit, ActionOpenFolder, ActionDelete}) || n.Default != ActionOpen || n.Do[ActionOpen] == nil {
		t.Fatalf("buttons %v, default %q", n.Actions, n.Default)
	}
	n.Respond(n.Default)
	if !slices.Equal(opened, []string{path}) {
		t.Fatalf("a click on the notification opened %v, want the capture %s", opened, path)
	}

	n.Respond(ActionEdit)
	n.Respond(ActionOpenFolder)
	if len(edited) != 1 || edited[0].Path != path || edited[0].Image == nil {
		t.Fatalf("Edit got %+v", edited)
	}
	if !slices.Equal(folders, []string{filepath.Dir(path)}) {
		t.Fatalf("OpenFolder got %v", folders)
	}
	if _, err := os.Stat(path); err != nil || retracted != 0 {
		t.Fatalf("Edit or Open folder touched the capture: %v, %d retracts", err, retracted)
	}

	n.Respond(ActionDelete)
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("Delete left the file: %v", err)
	}
	if retracted != 1 {
		t.Fatalf("Delete retracted the clipboard copy %d times, want once", retracted)
	}
}

func TestDiscardOfAMissingFileFails(t *testing.T) {
	retracted := false
	s := Saved{Path: filepath.Join(t.TempDir(), "gone.png"), Retract: func() { retracted = true }}
	if err := s.Discard(); err == nil {
		t.Fatal("discarding a missing file succeeded")
	}
	if !retracted {
		t.Fatal("the clipboard copy was kept because the file was gone")
	}
}

type panicking struct {
	image.RGBA
	after int
}

func (p *panicking) At(x, y int) color.Color {
	if p.after--; p.after < 0 {
		panic("interrupted")
	}
	return p.RGBA.At(x, y)
}

func interrupted(t *testing.T, write func()) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Fatal("the write was not interrupted")
		}
	}()
	write()
}

func TestSaveNewNeverExposesAPartialImage(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "shot.png")
	name := shotName(t, "shot.png")
	img := &panicking{RGBA: *image.NewRGBA(image.Rect(0, 0, 64, 64)), after: 2000}

	interrupted(t, func() { _, _ = saveNew(img, dir, name) })

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("an interrupted save left %v", entries)
	}

	whole := image.NewRGBA(image.Rect(0, 0, 4, 4))
	got, err := saveNew(whole, dir, name)
	if err != nil || got != path {
		t.Fatalf("saveNew = %q, %v", got, err)
	}
	if info, err := os.Stat(got); err != nil || info.Mode().Perm() != 0o644 {
		t.Fatalf("saved %v, %v; want mode 0644", info, err)
	}
	second, err := saveNew(whole, dir, name)
	if err != nil || second != filepath.Join(dir, "shot-2.png") {
		t.Fatalf("a second save = %q, %v; want the numbered name", second, err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 2 {
		t.Fatalf("temporaries left behind: %v", entries)
	}
}

func shotName(t *testing.T, format string) config.ScreenshotName {
	t.Helper()
	f, err := config.ParseScreenshotFilename(format)
	if err != nil {
		t.Fatal(err)
	}
	return f.At(time.Date(2026, 9, 30, 12, 34, 56, 0, time.UTC))
}

func TestSaveNewNumbersACountedNamePastTheHighestSaved(t *testing.T) {
	dir := t.TempDir()
	for _, taken := range []string{"shot 4.png", "shot 2.png", "shot 9.jpg", "other 30.png"} {
		if err := os.WriteFile(filepath.Join(dir, taken), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	whole := image.NewRGBA(image.Rect(0, 0, 4, 4))
	name := shotName(t, "shot {counter}.png")
	for _, want := range []string{"shot 5.png", "shot 6.png"} {
		got, err := saveNew(whole, dir, name)
		if err != nil || got != filepath.Join(dir, want) {
			t.Fatalf("saveNew = %q, %v; want %s", got, err, want)
		}
	}
	got, err := saveNew(whole, filepath.Join(dir, "missing"), name)
	if err == nil || !strings.Contains(err.Error(), "cannot number a screenshot in") {
		t.Fatalf("a missing folder saved %q, %v; want the numbering error", got, err)
	}
}

func TestSaveNewNumbersACountedNameInItsSubfolder(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "2026"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "2026", "shot-3.png"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := saveNew(image.NewRGBA(image.Rect(0, 0, 4, 4)), dir, shotName(t, "%Y/shot-{counter}.png"))
	if err != nil || got != filepath.Join(dir, "2026", "shot-4.png") {
		t.Fatalf("saveNew = %q, %v; want 2026/shot-4.png", got, err)
	}
}

func TestWritePNGReplacesWholeOrNotAtAll(t *testing.T) {
	path := filepath.Join(t.TempDir(), "shot.png")
	before := image.NewRGBA(image.Rect(0, 0, 3, 3))
	if err := WritePNG(before, path); err != nil {
		t.Fatal(err)
	}
	old, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	interrupted(t, func() { _ = WritePNG(&panicking{RGBA: *image.NewRGBA(image.Rect(0, 0, 64, 64)), after: 2000}, path) })

	if now, _ := os.ReadFile(path); !bytes.Equal(now, old) {
		t.Fatal("an interrupted replace changed the file")
	}
	after := image.NewRGBA(image.Rect(0, 0, 7, 5))
	if err := WritePNG(after, path); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil || img.Bounds().Dx() != 7 {
		t.Fatalf("replaced file decodes to %v, %v", img, err)
	}
}

func TestANoticesDefaultGoesUnderTheBodysKeyAndComesBackAsItsAction(t *testing.T) {
	n := Notice{Default: ActionOpen, Actions: []Action{ActionEdit, ActionDelete}}
	buttons := noticeButtons(n)
	keys := make([]string, len(buttons))
	for i, b := range buttons {
		keys[i] = b.Key
	}
	if want := []string{notifymodel.DefaultActionID, string(ActionEdit), string(ActionDelete)}; !slices.Equal(keys, want) {
		t.Fatalf("posted keys %v, want %v", keys, want)
	}
	if got := noticeAction(n, notifymodel.DefaultActionID); got != ActionOpen {
		t.Errorf("a click on the body reported %q, want %q", got, ActionOpen)
	}
	if got := noticeAction(n, string(ActionEdit)); got != ActionEdit {
		t.Errorf("the Edit button reported %q", got)
	}
	plainNotice := Notice{Actions: []Action{ActionCopy}}
	for _, b := range noticeButtons(plainNotice) {
		if b.Key == notifymodel.DefaultActionID {
			t.Errorf("a notice without a default posted the body's key: %v", noticeButtons(plainNotice))
		}
	}
}

// A notice does the action it was answered with, and nothing for one it
// does not offer.
func TestANoticeDoesOnlyTheActionsItOffers(t *testing.T) {
	var done []Action
	n := Notice{Actions: []Action{ActionCopy}, Do: map[Action]func(){ActionCopy: func() { done = append(done, ActionCopy) }}}
	n.Respond(ActionDelete)
	if len(done) != 0 {
		t.Fatalf("an action the notice does not offer ran %v", done)
	}
	n.Respond(ActionCopy)
	if !slices.Equal(done, []Action{ActionCopy}) {
		t.Fatalf("the offered action ran %v", done)
	}
}
