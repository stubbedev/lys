package wallpaper

import (
	"errors"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/config/configtest"
	"github.com/stubbedev/lys/desktop/mime"
	"github.com/stubbedev/lys/desktop/service/wallpaper/wallpapermode"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/shell/service/wallpaper"
)

func testPicker(t *testing.T, cfg *config.Config, monitors ...string) (*Picker, *wallpaper.Service, *[]config.Write) {
	t.Helper()
	p, svc, changes, _ := testPickerSaving(t, cfg, nil, monitors...)
	return p, svc, changes
}

func testPickerSaving(t *testing.T, cfg *config.Config, saveErr error, monitors ...string) (p *Picker, svc *wallpaper.Service, changes *[]config.Write, outcomes *[]error) {
	t.Helper()
	svc = newSvc(monitors...)
	changes, outcomes = &[]config.Write{}, &[]error{}
	s := &Shell{svc: svc}
	p = s.NewPicker(func() *config.Config { return cfg }, func(asked []config.Change, done func(error)) {
		*changes = append(*changes, configtest.Written(cfg, asked)...)
		done(saveErr)
	}, mime.Load(xdg.OS.DataSearchPath()))
	return p, svc, changes, outcomes
}

func (p *Picker) commitRecording(path, monitor string, outcomes *[]error) error {
	return p.Commit(path, monitor, func(err error) { *outcomes = append(*outcomes, err) })
}

func TestPickerEscapeAfterAPreviewLeavesWallpaperAndConfig(t *testing.T) {
	dir := files(t, "a.png", "b.png")
	cfg := config.Defaults()
	p, svc, changes := testPicker(t, cfg, "DP-1", "DP-2")
	if err := svc.Set("", filepath.Join(dir, "a.png")); err != nil {
		t.Fatal(err)
	}
	before := svc.Shown()
	if err := p.Preview(filepath.Join(dir, "b.png"), "DP-1"); err != nil {
		t.Fatal(err)
	}
	if got := p.Shown("DP-1"); got != filepath.Join(dir, "b.png") {
		t.Errorf("DP-1 previews %s, want b", got)
	}
	if got := p.Shown("DP-2"); got != filepath.Join(dir, "a.png") {
		t.Errorf("DP-2 shows %s during DP-1's preview, want a", got)
	}
	p.EndPreview()
	if after := svc.Shown(); !reflect.DeepEqual(after, before) {
		t.Errorf("after the preview %v, want %v", after, before)
	}
	if len(*changes) != 0 {
		t.Errorf("a preview changed the config: %v", *changes)
	}
	if err := p.Preview(filepath.Join(dir, "missing.png"), "DP-1"); err == nil {
		t.Error("previewing a missing image succeeded")
	}
}

func TestPickerCommitWritesOnlyTheFocusedMonitorsEntry(t *testing.T) {
	dir := files(t, "a.png", "b.png")
	cfg := config.Defaults()
	cfg.Wallpaper.Monitors = []config.MonitorWallpaperConfig{
		{Name: "DP-2", FitMode: wallpapermode.FitFit, Wallpaper: "/keep/dp2.png"},
		{Name: "DP-1", FitMode: wallpapermode.FitCenter, Wallpaper: "/old/dp1.png"},
	}
	p, svc, changes := testPicker(t, cfg, "DP-1", "DP-2")
	b := filepath.Join(dir, "b.png")
	if err := p.Preview(b, "DP-1"); err != nil {
		t.Fatal(err)
	}
	if err := p.Commit(b, "DP-1", func(error) {}); err != nil {
		t.Fatal(err)
	}
	p.EndPreview()
	if got := p.Shown("DP-1"); got != b {
		t.Errorf("DP-1 shows %s after the commit, want b", got)
	}
	want := []config.Write{{Path: "wallpaper.monitors", Value: []any{
		map[string]any{"name": "DP-2", "fit-mode": "fit", "wallpaper": "/keep/dp2.png"},
		map[string]any{"name": "DP-1", "fit-mode": "center", "wallpaper": b},
	}}}
	if !reflect.DeepEqual(*changes, want) {
		t.Errorf("config changes %#v, want %#v", *changes, want)
	}
	if _, ok := svc.Wallpaper("DP-2"); ok {
		t.Error("committing DP-1 set DP-2's wallpaper")
	}
}

func TestPickerCommitAddsAnEntryForAnUnlistedMonitor(t *testing.T) {
	cfg := config.Defaults()
	got := configtest.Written(cfg, []config.Change{commitChange("/w/x.png", "eDP-1")})
	want := []config.Write{{Path: "wallpaper.monitors", Value: []any{
		map[string]any{"name": "eDP-1", "fit-mode": string(cfg.Wallpaper.FitMode), "wallpaper": "/w/x.png"},
	}}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("the commit writes %#v, want %#v", got, want)
	}
}

func TestPickerCommitEveryMonitorSetsTheGlobalImageInOneChange(t *testing.T) {
	dir := files(t, "a.png")
	cfg := config.Defaults()
	cfg.Wallpaper.Monitors = []config.MonitorWallpaperConfig{{Name: "DP-1", FitMode: wallpapermode.FitFit, Wallpaper: "/old.png"}}
	p, svc, changes := testPicker(t, cfg, "DP-1", "DP-2")
	a := filepath.Join(dir, "a.png")
	if err := p.Commit(a, "", func(error) {}); err != nil {
		t.Fatal(err)
	}
	want := []config.Write{{Path: "wallpaper", Value: map[string]any{
		"wallpaper": a,
		"monitors":  []any{map[string]any{"name": "DP-1", "fit-mode": "fit", "wallpaper": ""}},
	}}}
	if !reflect.DeepEqual(*changes, want) {
		t.Errorf("config changes %#v, want %#v", *changes, want)
	}
	for _, m := range []string{"DP-1", "DP-2"} {
		if got, _ := svc.Wallpaper(m); got != a {
			t.Errorf("%s shows %s, want a", m, got)
		}
	}
}

func TestPickerImagesComeFromTheConfiguredFolders(t *testing.T) {
	one, two := files(t, "b.png", "notes.txt"), files(t, "a.jpg")
	cfg := config.Defaults()
	cfg.Wallpaper.PickerDirectories = []string{one, two, filepath.Join(one, "missing")}
	p, _, _ := testPicker(t, cfg)
	got, err := p.Images()
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{filepath.Join(one, "b.png"), filepath.Join(two, "a.jpg")}; !slices.Equal(slices.Sorted(slices.Values(got)), slices.Sorted(slices.Values(want))) {
		t.Errorf("images %v, want %v", got, want)
	}
	cfg.Wallpaper.PickerDirectories = nil
	cfg.Wallpaper.CyclingDirectory = two
	p.pictures = func() (string, error) { return filepath.Dir(one), nil }
	if pictures, err := p.pictures(); err != nil || !slices.Equal(cfg.Wallpaper.PickerDirs(pictures), []string{two, filepath.Join(filepath.Dir(one), "Wallpapers")}) {
		t.Errorf("default folders %v, %v", cfg.Wallpaper.PickerDirs(pictures), err)
	}
}

func TestPickerImagesReportAPicturesFolderItCannotFind(t *testing.T) {
	dir := files(t, "a.png")
	cfg := config.Defaults()
	cfg.Wallpaper.PickerDirectories = []string{dir}
	p, _, _ := testPicker(t, cfg)
	unreadable := errors.New("xdg: user dir XDG_PICTURES_DIR: value Pictures is not quoted")
	p.pictures = func() (string, error) { return "", unreadable }
	got, err := p.Images()
	if !errors.Is(err, unreadable) {
		t.Errorf("images error %v, want the pictures folder's", err)
	}
	if want := []string{filepath.Join(dir, "a.png")}; !slices.Equal(got, want) {
		t.Errorf("images %v, want the configured folder's %v", got, want)
	}
}

func TestPickerCommitHandsOnTheSavesOutcome(t *testing.T) {
	dir := files(t, "a.png")
	a := filepath.Join(dir, "a.png")
	refused := errors.New("config: save: read-only file system")
	p, svc, changes, outcomes := testPickerSaving(t, config.Defaults(), refused, "DP-1")
	if err := p.commitRecording(a, "DP-1", outcomes); err != nil {
		t.Fatal(err)
	}
	if len(*changes) != 1 || len(*outcomes) != 1 || !errors.Is((*outcomes)[0], refused) {
		t.Errorf("a refused save: changes %v, outcomes %v; want the refusal heard once", *changes, *outcomes)
	}
	if got, _ := svc.Wallpaper("DP-1"); got != a {
		t.Errorf("DP-1 shows %q after an unsaved commit, want a still shown", got)
	}

	p, _, _, outcomes = testPickerSaving(t, config.Defaults(), nil, "DP-1")
	if err := p.commitRecording(a, "DP-1", outcomes); err != nil {
		t.Fatal(err)
	}
	if len(*outcomes) != 1 || (*outcomes)[0] != nil {
		t.Errorf("a save that worked heard %v, want one nil", *outcomes)
	}
}

func TestPickerCommitOfAnImageThatCannotBeSetSavesNothing(t *testing.T) {
	p, _, changes, outcomes := testPickerSaving(t, config.Defaults(), nil, "DP-1")
	if err := p.commitRecording(filepath.Join(t.TempDir(), "missing.png"), "DP-1", outcomes); err == nil {
		t.Fatal("committing a missing image succeeded")
	}
	if len(*changes) != 0 || len(*outcomes) != 0 {
		t.Errorf("a wallpaper that was not set wrote %v and heard %v", *changes, *outcomes)
	}
}
