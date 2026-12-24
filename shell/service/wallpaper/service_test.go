package wallpaper

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"math/rand/v2"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/fsd"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/desktop/service/wallpaper/extract"
	"github.com/stubbedev/lys/desktop/service/wallpaper/wallpapermode"
	"github.com/stubbedev/lys/desktop/styling/material"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/fdtest"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/shell/service/wallpaperipc"
)

func seeded() *rand.Rand { return rand.New(rand.NewPCG(1, 2)) }

// imageDir makes a directory holding the named files (empty content).
func imageDir(t *testing.T, names ...string) string {
	t.Helper()
	dir := t.TempDir()
	for _, n := range names {
		if err := os.WriteFile(filepath.Join(dir, n), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func newTestService(outputs ...string) *Service {
	s := New(Options{Extractor: extract.Config{Tool: extract.None}, Rand: seeded()})
	for _, m := range outputs {
		s.AddOutput(m)
	}
	return s
}

func wallpaperOf(t *testing.T, s *Service, output string) string {
	t.Helper()
	return s.Shown()[output].Wallpaper
}

func TestOutputWraps(t *testing.T) {
	st := Output{CycleIndex: 4}
	st.advance(5)
	if st.CycleIndex != 0 {
		t.Errorf("advance past the end = %d", st.CycleIndex)
	}
	st.previous(5)
	if st.CycleIndex != 4 {
		t.Errorf("previous before the start = %d", st.CycleIndex)
	}
	st.advance(0)
	st.previous(0)
	if st.CycleIndex != 4 {
		t.Errorf("an empty pool moved the index to %d", st.CycleIndex)
	}
}

func TestScanPicksSupportedExtensionsOnly(t *testing.T) {
	dir := imageDir(t, "b.PNG", "a.jpg", "notes.txt", ".png", "c.webp", "noext", "d.heic", "e.tif", "f.ff", "g.svg", "h.avif", "i.xcf")
	c, err := newCycling(dir, wallpapermode.CyclingSequential, time.Minute, seeded())
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		filepath.Join(dir, "a.jpg"), filepath.Join(dir, "b.PNG"), filepath.Join(dir, "c.webp"),
		filepath.Join(dir, "d.heic"), filepath.Join(dir, "e.tif"), filepath.Join(dir, "f.ff"),
		filepath.Join(dir, "h.avif"),
	}
	if !slices.Equal(c.Images, want) {
		t.Errorf("images = %v, want %v", c.Images, want)
	}
	if img, _ := c.ImageAt(len(want) + 1); img != want[1] {
		t.Errorf("ImageAt wraps to %q", img)
	}
}

func TestNewCyclingErrors(t *testing.T) {
	var notFound *DirectoryNotFoundError
	if _, err := newCycling("/nonexistent/lys-shell", wallpapermode.CyclingSequential, time.Minute, seeded()); !errors.As(err, &notFound) ||
		err.Error() != "directory not found: /nonexistent/lys-shell" {
		t.Errorf("missing dir err = %v", err)
	}
	dir := imageDir(t, "readme.md")
	var none *NoImagesFoundError
	if _, err := newCycling(dir, wallpapermode.CyclingSequential, time.Minute, seeded()); !errors.As(err, &none) {
		t.Errorf("imageless dir err = %v", err)
	}
}

func TestSetWallpaperTargetsOneOrAll(t *testing.T) {
	dir := imageDir(t, "a.png", "b.png")
	s := newTestService("DP-1", "DP-2")
	if err := s.Set("", filepath.Join(dir, "a.png")); err != nil {
		t.Fatal(err)
	}
	if wallpaperOf(t, s, "DP-1") != filepath.Join(dir, "a.png") || wallpaperOf(t, s, "DP-2") != filepath.Join(dir, "a.png") {
		t.Fatalf("all-output set = %v", s.Shown())
	}
	if err := s.Set("DP-2", filepath.Join(dir, "b.png")); err != nil {
		t.Fatal(err)
	}
	if wallpaperOf(t, s, "DP-1") != filepath.Join(dir, "a.png") || wallpaperOf(t, s, "DP-2") != filepath.Join(dir, "b.png") {
		t.Errorf("one-output set leaked: %v", s.Shown())
	}
	if err := s.Set("HDMI-1", filepath.Join(dir, "b.png")); !errors.Is(err, dbusx.ErrNotFound) {
		t.Errorf("a wallpaper for an output that is not there = %v, want ErrNotFound", err)
	}
	if _, ok := s.Shown()["HDMI-1"]; ok {
		t.Error("setting a wallpaper added an output")
	}
	var nf *ImageNotFoundError
	if err := s.Set("", filepath.Join(dir, "missing.png")); !errors.As(err, &nf) {
		t.Errorf("missing image err = %v", err)
	}
	if wallpaperOf(t, s, "DP-1") != filepath.Join(dir, "a.png") {
		t.Error("a failed set changed state")
	}
}

func TestSetFitMode(t *testing.T) {
	s := newTestService("DP-1", "DP-2")
	_ = s.SetFit("DP-1", wallpapermode.FitCenter)
	if m := s.Shown(); m["DP-1"].FitMode != wallpapermode.FitCenter || m["DP-2"].FitMode != wallpapermode.FitFill {
		t.Errorf("per-output fit = %v", m)
	}
	_ = s.SetFit("", wallpapermode.FitStretch)
	if m := s.Shown(); m["DP-1"].FitMode != wallpapermode.FitStretch || m["DP-2"].FitMode != wallpapermode.FitStretch {
		t.Errorf("global fit = %v", m)
	}
	before := s.Shown()
	if err := s.SetFit("HDMI-1", wallpapermode.FitCenter); !errors.Is(err, dbusx.ErrNotFound) || !maps.Equal(s.Shown(), before) {
		t.Errorf("the fit of an output that is not there = %v and left %v, want ErrNotFound and %v", err, s.Shown(), before)
	}
}

func TestSequentialCyclingStartsEveryOutputAtTheFirstImage(t *testing.T) {
	dir := imageDir(t, "c.png", "a.png", "b.png")
	s := newTestService("DP-1", "DP-2")
	if err := s.StartCycling(dir, time.Hour, wallpapermode.CyclingSequential); err != nil {
		t.Fatal(err)
	}
	for _, m := range []string{"DP-1", "DP-2"} {
		if got := wallpaperOf(t, s, m); got != filepath.Join(dir, "a.png") {
			t.Errorf("%s starts at %q", m, got)
		}
	}
	if err := s.Next(); err != nil {
		t.Fatal(err)
	}
	if got := wallpaperOf(t, s, "DP-1"); got != filepath.Join(dir, "b.png") {
		t.Errorf("next = %q", got)
	}
	for range 2 {
		if err := s.Previous(); err != nil {
			t.Fatal(err)
		}
	}
	if got := wallpaperOf(t, s, "DP-2"); got != filepath.Join(dir, "c.png") {
		t.Errorf("previous wraps to %q", got)
	}
	s.StopCycling()
	if s.CyclingConfig() != nil {
		t.Fatal("still cycling")
	}
	before := s.Shown()
	for what, move := range map[string]func() error{"next": s.Next, "previous": s.Previous} {
		if err := move(); !errors.Is(err, dbusx.ErrNotFound) || !maps.Equal(s.Shown(), before) {
			t.Errorf("%s of a stopped cycle = %v and left %v, want ErrNotFound and %v", what, err, s.Shown(), before)
		}
	}
}

func TestRestartingTheSameCycleShowsItsFirstImageAgainAndAnEqualIntervalChangesNothing(t *testing.T) {
	dir := imageDir(t, "a.png", "b.png")
	s := newTestService("DP-1")
	if err := s.StartCycling(dir, time.Hour, wallpapermode.CyclingSequential); err != nil {
		t.Fatal(err)
	}
	_ = s.Next()
	s.SetCyclingInterval(time.Hour)
	if got := wallpaperOf(t, s, "DP-1"); got != filepath.Join(dir, "b.png") {
		t.Fatalf("an unchanged interval re-rendered the cycle to %q", got)
	}
	if err := s.StartCycling(dir, time.Hour, wallpapermode.CyclingSequential); err != nil {
		t.Fatal(err)
	}
	if got := wallpaperOf(t, s, "DP-1"); got != filepath.Join(dir, "a.png") {
		t.Errorf("the restarted cycle shows %q, want its first image", got)
	}
}

func TestAPendingReExtractionAbsorbsALaterKickForANewImage(t *testing.T) {
	for _, kicks := range [][]extraction{{extractAgain, extractNew}, {extractNew, extractAgain}} {
		s := newTestService()
		for _, k := range kicks {
			s.kickExtract(k)
		}
		if got := <-s.extractKick; got != extractAgain {
			t.Errorf("kicks %v leave %v pending, want a re-extraction", kicks, got)
		}
	}
	s := newTestService()
	s.kickExtract(extractNew)
	s.kickExtract(extractNew)
	if got := <-s.extractKick; got != extractNew {
		t.Errorf("two new-image kicks leave %v pending, want a new-image extraction", got)
	}
}

func TestSharedShuffleShowsOneImage(t *testing.T) {
	dir := imageDir(t, "1.png", "2.png", "3.png", "4.png", "5.png", "6.png", "7.png", "8.png")
	s := New(Options{Extractor: extract.Config{Tool: extract.None}, Rand: seeded(), SharedCycle: true})
	for _, m := range []string{"DP-1", "DP-2", "DP-3"} {
		s.AddOutput(m)
	}
	if err := s.StartCycling(dir, time.Hour, wallpapermode.CyclingShuffle); err != nil {
		t.Fatal(err)
	}
	m := s.Shown()
	if m["DP-1"].CycleIndex != m["DP-2"].CycleIndex || m["DP-2"].CycleIndex != m["DP-3"].CycleIndex {
		t.Fatalf("shared shuffle split the indices: %v", m)
	}
	// A output plugged in later joins the shared index.
	s.AddOutput("HDMI-1")
	if got := s.Shown()["HDMI-1"]; got.CycleIndex != m["DP-1"].CycleIndex || got.Wallpaper != m["DP-1"].Wallpaper {
		t.Errorf("hotplugged output = %+v, want the shared %+v", got, m["DP-1"])
	}
	// Turning sharing off hands out independent indices; on again
	// re-synchronizes on the lowest-named output.
	s.SetSharedCycle(false)
	s.SetSharedCycle(true)
	m = s.Shown()
	for _, name := range []string{"DP-2", "DP-3", "HDMI-1"} {
		if m[name].CycleIndex != m["DP-1"].CycleIndex {
			t.Errorf("resync left %s at %d, DP-1 at %d", name, m[name].CycleIndex, m["DP-1"].CycleIndex)
		}
	}
}

func TestIndependentShuffleDiffersAcrossOutputs(t *testing.T) {
	names := []string{}
	for i := range 32 {
		names = append(names, string(rune('a'+i%26))+string(rune('a'+i/26))+".png")
	}
	dir := imageDir(t, names...)
	s := newTestService("DP-1", "DP-2", "DP-3", "DP-4")
	if err := s.StartCycling(dir, time.Hour, wallpapermode.CyclingShuffle); err != nil {
		t.Fatal(err)
	}
	seen := map[int]bool{}
	for _, st := range s.Shown() {
		seen[st.CycleIndex] = true
	}
	if len(seen) < 2 {
		t.Errorf("four outputs share one index in independent shuffle: %v", s.Shown())
	}
}

func TestHotpluggedOutputSeededFromTheCycle(t *testing.T) {
	dir := imageDir(t, "a.png", "b.png")
	s := newTestService("DP-1")
	if err := s.StartCycling(dir, time.Hour, wallpapermode.CyclingSequential); err != nil {
		t.Fatal(err)
	}
	s.AddOutput("DP-2")
	if got := wallpaperOf(t, s, "DP-2"); got != filepath.Join(dir, "a.png") {
		t.Errorf("hotplugged output = %q", got)
	}
	s.StopCycling()
	s.AddOutput("DP-3")
	if got := wallpaperOf(t, s, "DP-3"); got != "" {
		t.Errorf("without cycling a new output got %q", got)
	}
	// Registering twice keeps the existing state.
	_ = s.Set("DP-3", filepath.Join(dir, "b.png"))
	s.AddOutput("DP-3")
	if got := wallpaperOf(t, s, "DP-3"); got != filepath.Join(dir, "b.png") {
		t.Errorf("re-registration reset DP-3 to %q", got)
	}
	s.RemoveOutput("DP-3")
	s.RemoveOutput("DP-9")
	if _, ok := s.Shown()["DP-3"]; ok {
		t.Error("DP-3 is still there")
	}
}

func TestThemingPath(t *testing.T) {
	m := map[string]Output{
		"DP-3":  {Wallpaper: "third.png"},
		"DP-1":  {Wallpaper: "first.png"},
		"eDP-1": {Wallpaper: "laptop.png"},
	}
	if _, p, skip := themingPath(m, ""); p != "first.png" || skip {
		t.Errorf("fallback = %q %v, want the lowest connector", p, skip)
	}
	if _, p, skip := themingPath(m, "eDP-1"); p != "laptop.png" || skip {
		t.Errorf("configured = %q %v", p, skip)
	}
	// An unplugged theming output must not hand theming elsewhere.
	if _, p, skip := themingPath(m, "HDMI-1"); !skip || p != "" {
		t.Errorf("unplugged theming output = %q %v, want a skip", p, skip)
	}
	// The lowest name wins even with nothing to show.
	m["DP-1"] = Output{}
	if _, p, _ := themingPath(m, ""); p != "" {
		t.Errorf("fallback skipped to %q", p)
	}
	if _, p, skip := themingPath(map[string]Output{}, ""); p != "" || skip {
		t.Error("no outputs resolved a path")
	}
}

// quietWindow is how long a test watches for a change that must not come.
const quietWindow = 150 * time.Millisecond

func TestChangesTickOnlyOnChange(t *testing.T) {
	s := newTestService("DP-1")
	ch, stop := s.Changes()
	defer stop()
	_ = s.SetFit("", wallpapermode.FitFill) // already fill
	select {
	case <-ch:
		t.Fatal("an unchanged set ticked")
	default:
	}
	_ = s.SetFit("", wallpapermode.FitFit)
	waittest.For(t, ch, "a change tick")
}

func TestTheStateIsWhatIsSetAndEveryChangeOfItTicks(t *testing.T) {
	dir := imageDir(t, "a.png", "b.png")
	a := filepath.Join(dir, "a.png")
	s := newTestService("DP-2", "DP-1")
	ticks, stop := s.Changes()
	defer stop()
	first := wallpaperipc.OutputState{Name: "DP-1", Fit: wallpapermode.FitFill}
	second := wallpaperipc.OutputState{Name: "DP-2", Fit: wallpapermode.FitFill}
	want := wallpaperipc.State{Outputs: []wallpaperipc.OutputState{first, second}}
	if got := s.State(); !reflect.DeepEqual(got, want) {
		t.Fatalf("the state at the start = %+v, want %+v", got, want)
	}
	shown := func(first, second string) []wallpaperipc.OutputState {
		return []wallpaperipc.OutputState{{Name: "DP-1", Path: first, Fit: wallpapermode.FitFill}, {Name: "DP-2", Path: second, Fit: wallpapermode.FitFill}}
	}
	for _, tc := range []struct {
		what   string
		change func() error
		want   wallpaperipc.State
	}{
		{"an image", func() error { return s.Set("DP-2", a) }, wallpaperipc.State{Outputs: shown("", a)}},
		{"a theming output that is not there", func() error { s.SetThemingOutput("HDMI-1"); return nil }, wallpaperipc.State{Outputs: shown("", a), ThemingOutput: "HDMI-1"}},
		{"a cycle", func() error { return s.StartCycling(dir, time.Hour, wallpapermode.CyclingSequential) }, wallpaperipc.State{
			Outputs: shown(a, a), ThemingOutput: "HDMI-1", Cycling: &wallpaperipc.Cycling{Directory: dir, Interval: time.Hour, Order: wallpapermode.CyclingSequential},
		}},
		{"an interval", func() error { s.SetCyclingInterval(time.Minute); return nil }, wallpaperipc.State{
			Outputs: shown(a, a), ThemingOutput: "HDMI-1", Cycling: &wallpaperipc.Cycling{Directory: dir, Interval: time.Minute, Order: wallpapermode.CyclingSequential},
		}},
		{"no cycle", func() error { s.StopCycling(); return nil }, wallpaperipc.State{Outputs: shown(a, a), ThemingOutput: "HDMI-1"}},
	} {
		if err := tc.change(); err != nil {
			t.Fatal(err)
		}
		waittest.For(t, ticks, "a tick for "+tc.what)
		if got := s.State(); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("the state after %s = %+v, want %+v", tc.what, got, tc.want)
		}
	}
	s.SetThemingOutput("HDMI-1")
	s.StopCycling()
	select {
	case <-ticks:
		t.Error("what changed nothing ticked")
	default:
	}
}

func TestACycleWhoseDirectoryEmptiedHasNoNextImage(t *testing.T) {
	dir := imageDir(t, "a.png")
	s := newTestService("DP-1")
	if err := s.StartCycling(dir, time.Hour, wallpapermode.CyclingSequential); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dir, "a.png")); err != nil {
		t.Fatal(err)
	}
	s.refreshCycling(dir)
	before := s.Shown()
	var none *NoImagesFoundError
	if err := s.Next(); !errors.As(err, &none) || none.Path != dir || !maps.Equal(s.Shown(), before) {
		t.Errorf("next in an emptied directory = %v and shows %v, want NoImagesFoundError and %v", err, s.Shown(), before)
	}
}

func TestTimerAdvancesTheCycle(t *testing.T) {
	dir := imageDir(t, "a.png", "b.png", "c.png")
	s := newTestService("DP-1")
	ctx := t.Context()
	go s.Run(ctx)
	if err := s.StartCycling(dir, 30*time.Millisecond, wallpapermode.CyclingSequential); err != nil {
		t.Fatal(err)
	}
	waittest.Until(t, func() bool { return wallpaperOf(t, s, "DP-1") != filepath.Join(dir, "a.png") }, "the timer to advance the cycle")
	s.StopCycling()
	frozen := wallpaperOf(t, s, "DP-1")
	time.Sleep(quietWindow)
	if got := wallpaperOf(t, s, "DP-1"); got != frozen {
		t.Errorf("a stopped cycle kept ticking: %q -> %q", frozen, got)
	}
}

func TestDirectoryChangeRefreshesThePool(t *testing.T) {
	dir := imageDir(t, "a.png")
	s := newTestService("DP-1")
	watched, stop := s.Watched()
	defer stop()
	go s.Run(t.Context())
	if err := s.StartCycling(dir, time.Hour, wallpapermode.CyclingSequential); err != nil {
		t.Fatal(err)
	}
	waittest.For(t, watched, "the watch on the cycling directory")
	if err := os.WriteFile(filepath.Join(dir, "b.png"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	waittest.For(t, watched, "the new file's events to be handled")
	if n := s.CyclingConfig().ImageCount(); n != 2 {
		t.Fatalf("a new file refreshed the pool to %d, want 2", n)
	}
	if err := os.Mkdir(filepath.Join(dir, "sub.png"), 0o700); err != nil {
		t.Fatal(err)
	}
	waittest.For(t, watched, "the new directory's events to be handled")
	if n := s.CyclingConfig().ImageCount(); n != 2 {
		t.Errorf("a new directory refreshed the pool to %d", n)
	}
}

func TestLostDirectoryEventsRefreshThePool(t *testing.T) {
	dir := imageDir(t, "a.png")
	s := newTestService("DP-1")
	events, errs := make(chan fsd.Event), make(chan error)
	s.watchDir = func(string) *dirWatcher { return &dirWatcher{ev: events, errc: errs} }
	watched, stop := s.Watched()
	defer stop()
	go s.Run(t.Context())
	if err := s.StartCycling(dir, time.Hour, wallpapermode.CyclingSequential); err != nil {
		t.Fatal(err)
	}
	waittest.For(t, watched, "the watch on the cycling directory")
	if err := os.WriteFile(filepath.Join(dir, "b.png"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	errs <- errors.New("watch broke")
	events <- fsd.Event{Kind: fsd.Create, Path: filepath.Join(dir, "sub.png"), IsDir: true}
	waittest.For(t, watched, "the directory event to be handled")
	if n := s.CyclingConfig().ImageCount(); n != 1 {
		t.Fatalf("a watch error that lost no events refreshed the pool to %d", n)
	}
	errs <- fmt.Errorf("queue: %w", fsd.ErrOverflow)
	waittest.For(t, watched, "the lost events to be handled")
	if n := s.CyclingConfig().ImageCount(); n != 2 {
		t.Errorf("lost events refreshed the pool to %d, want 2", n)
	}
}

func TestFileEventFilter(t *testing.T) {
	for event, want := range map[fsd.Event]bool{
		{Kind: fsd.Create, Path: "a.png"}:                true,
		{Kind: fsd.Delete, Path: "a.png"}:                true,
		{Kind: fsd.Create, Path: "sub.png", IsDir: true}: false,
		{Kind: fsd.Delete, Path: "sub.png", IsDir: true}: false,
		{Kind: fsd.Modify, Path: "a.png"}:                false,
	} {
		if got := filesChanged(event); got != want {
			t.Errorf("event %+v = %v, want %v", event, got, want)
		}
	}
}

// fakeExtractor installs a matugen that records its image argument.
func fakeExtractor(t *testing.T) (log string) {
	t.Helper()
	bin := t.TempDir()
	log = filepath.Join(t.TempDir(), "calls")
	script := "#!/bin/sh\necho \"$2\" >> " + log + "\necho '{}'\n"
	fdtest.WriteExecutable(t, filepath.Join(bin, "matugen"), []byte(script))
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv(xdg.CacheHomeEnv, t.TempDir())
	return log
}

func calls(t *testing.T, log string) []string {
	t.Helper()
	data, err := os.ReadFile(log)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	return strings.Fields(string(data))
}

func TestExtractColorsDeduplicatesAndFollowsTheming(t *testing.T) {
	log := fakeExtractor(t)
	dir := imageDir(t, "a.png", "b.png")
	s := New(Options{Extractor: extract.Config{Tool: extract.Matugen}, Rand: seeded()})
	s.AddOutput("DP-2")
	s.AddOutput("DP-1")
	ctx := context.Background()
	done, stop := s.Extracted()
	defer stop()

	// Nothing set: no tool runs, but the pass still completes.
	if err := s.ExtractColors(ctx); err != nil {
		t.Fatal(err)
	}
	waittest.For(t, done, "the extraction to finish")
	if got := calls(t, log); len(got) != 0 {
		t.Fatalf("extracted without a wallpaper: %v", got)
	}
	_ = s.Set("DP-1", filepath.Join(dir, "a.png"))
	_ = s.Set("DP-2", filepath.Join(dir, "b.png"))
	_ = s.ExtractColors(ctx)
	_ = s.ExtractColors(ctx) // same wallpaper: deduplicated
	if got := calls(t, log); !slices.Equal(got, []string{filepath.Join(dir, "a.png")}) {
		t.Fatalf("calls = %v, want one extraction of DP-1's wallpaper", got)
	}
	// A configured theming output that is unplugged keeps the palette.
	s.mu.Lock()
	s.themingOutput = "HDMI-1"
	s.mu.Unlock()
	_ = s.ExtractColors(ctx)
	if got := calls(t, log); len(got) != 1 {
		t.Fatalf("an unplugged theming output re-extracted: %v", got)
	}
	s.mu.Lock()
	s.themingOutput = "DP-2"
	s.mu.Unlock()
	_ = s.ExtractColors(ctx)
	if got := calls(t, log); len(got) != 2 || got[1] != filepath.Join(dir, "b.png") {
		t.Errorf("theming DP-2 = %v", got)
	}
}

func TestRunReExtractsOnExtractorChange(t *testing.T) {
	log := fakeExtractor(t)
	dir := imageDir(t, "a.png")
	s := New(Options{Extractor: extract.Config{Tool: extract.Matugen}, Rand: seeded()})
	s.AddOutput("DP-1")
	_ = s.Set("", filepath.Join(dir, "a.png"))
	ctx := t.Context()
	done, stop := s.Extracted()
	defer stop()
	go s.Run(ctx)
	waitCalls := func(n int) {
		t.Helper()
		waittest.Until(t, func() bool { return len(calls(t, log)) >= n }, fmt.Sprintf("%d extractor calls", n))
		if got := calls(t, log); len(got) != n {
			t.Fatalf("calls = %v, want %d", got, n)
		}
	}
	waitCalls(1) // the startup pass
	waittest.For(t, done, "the extraction to finish")
	// Same extractor config: nothing to do.
	s.SetExtractor(extract.Config{Tool: extract.Matugen})
	time.Sleep(quietWindow)
	if got := calls(t, log); len(got) != 1 {
		t.Fatalf("an unchanged extractor re-extracted: %v", got)
	}
	// A changed config forgets the last extraction and runs again.
	s.SetExtractor(extract.Config{Tool: extract.Matugen, MatugenLight: true})
	waitCalls(2)
	s.SetThemingOutput("DP-1")
	waitCalls(3)
}

func TestMaterialExtractionSamplesTheThemingOutput(t *testing.T) {
	cache := t.TempDir()
	t.Setenv(xdg.CacheHomeEnv, cache)
	t.Setenv("PATH", "")
	dir := imageDir(t, "a.png")
	var sampled []string
	s := New(Options{
		Extractor: extract.Config{Tool: extract.Material, MatugenScheme: config.MatugenSchemeTonalSpot},
		Rand:      seeded(),
		Sample: func(_ context.Context, output string) ([]material.ARGB, error) {
			sampled = append(sampled, output)
			return []material.ARGB{material.RGB(0x20, 0x60, 0xd0)}, nil
		},
	})
	s.AddOutput("DP-2")
	s.AddOutput("DP-1")
	ctx := context.Background()
	palette := filepath.Join(cache, identity.Name, "wallpaper-colors.json")
	if err := s.ExtractColors(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(palette); !errors.Is(err, fs.ErrNotExist) || len(sampled) != 0 {
		t.Fatalf("without a wallpaper: sampled %v, palette %v; want neither", sampled, err)
	}
	if err := s.Set("", filepath.Join(dir, "a.png")); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := s.ExtractColors(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if !slices.Equal(sampled, []string{"DP-1"}) {
		t.Fatalf("sampled %v, want DP-1 once", sampled)
	}
	if _, err := os.Stat(palette); err != nil {
		t.Fatalf("no palette after extraction: %v", err)
	}
	s.updateOutputs(func(m map[string]Output) {
		for name, st := range m {
			st.Wallpaper = ""
			m[name] = st
		}
	})
	if err := s.ExtractColors(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(palette); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the palette outlived the wallpaper: %v", err)
	}
}

func TestMaterialExtractionFailsLoudlyWithoutRasters(t *testing.T) {
	t.Setenv(xdg.CacheHomeEnv, t.TempDir())
	s := New(Options{Extractor: extract.Config{Tool: extract.Material}, Rand: seeded()})
	s.AddOutput("DP-1")
	if err := s.Set("", filepath.Join(imageDir(t, "a.png"), "a.png")); err != nil {
		t.Fatal(err)
	}
	if err := s.ExtractColors(context.Background()); err == nil {
		t.Error("material extraction without a sampler succeeded")
	}
	failing := New(Options{
		Extractor: extract.Config{Tool: extract.Material}, Rand: seeded(),
		Sample: func(context.Context, string) ([]material.ARGB, error) { return nil, errors.New("no raster") },
	})
	failing.AddOutput("DP-1")
	_ = failing.Set("", filepath.Join(imageDir(t, "b.png"), "b.png"))
	if err := failing.ExtractColors(context.Background()); err == nil || !strings.Contains(err.Error(), "DP-1") {
		t.Errorf("a failed sample = %v, want an error naming the output", err)
	}
}

func TestPreviewShowsOverTheSetImageAndThemesFromIt(t *testing.T) {
	t.Setenv(xdg.CacheHomeEnv, t.TempDir())
	dir := imageDir(t, "a.png", "b.png")
	sampled := 0
	s := New(Options{
		Extractor: extract.Config{Tool: extract.Material, MatugenScheme: config.MatugenSchemeTonalSpot},
		Rand:      seeded(),
		Sample: func(context.Context, string) ([]material.ARGB, error) {
			sampled++
			return []material.ARGB{material.RGB(0x20, 0x60, byte(0x40*sampled))}, nil
		},
	})
	s.AddOutput("DP-1")
	s.AddOutput("DP-2")
	a, b := filepath.Join(dir, "a.png"), filepath.Join(dir, "b.png")
	if err := s.Set("", a); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	_ = s.ExtractColors(ctx)
	changes, stop := s.Changes()
	defer stop()
	set, state := s.Shown(), s.State()
	if err := s.Preview("DP-1", b); err != nil {
		t.Fatal(err)
	}
	waittest.For(t, changes, "a change tick")
	if got := s.State(); !reflect.DeepEqual(got, state) {
		t.Errorf("a preview set %+v, want what was set, %+v", got, state)
	}
	if got := wallpaperOf(t, s, "DP-1"); got != b {
		t.Errorf("DP-1 shows %s during its preview, want b", got)
	}
	if got := wallpaperOf(t, s, "DP-2"); got != a {
		t.Errorf("DP-2 shows %s, want a", got)
	}
	_ = s.ExtractColors(ctx)
	if sampled != 2 {
		t.Errorf("the previewed theming output was sampled %d times in all, want 2", sampled)
	}
	s.EndPreview()
	waittest.For(t, changes, "a change tick")
	if got := wallpaperOf(t, s, "DP-1"); got != a {
		t.Errorf("DP-1 shows %s after the preview, want a again", got)
	}
	if err := s.Preview("", filepath.Join(dir, "missing.png")); err == nil {
		t.Error("previewing a missing image succeeded")
	}
	if err := s.Preview("HDMI-1", b); !errors.Is(err, dbusx.ErrNotFound) || !maps.Equal(s.Shown(), set) {
		t.Errorf("a preview on an output that is not there = %v and shows %v, want ErrNotFound and %v", err, s.Shown(), set)
	}
}

func TestPicturesDirIsTheUserPicturesDirectory(t *testing.T) {
	config := t.TempDir()
	if err := os.WriteFile(filepath.Join(config, "user-dirs.dirs"), []byte("XDG_DOCUMENTS_DIR=\"/docs\"\nXDG_PICTURES_DIR=\"/srv/pics\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := PicturesDir(fakeEnv{xdg.ConfigHomeEnv: config}.get); err != nil || got != "/srv/pics" {
		t.Errorf("pictures dir = %q, %v; want the one user-dirs.dirs sets", got, err)
	}
	if got, err := PicturesDir(fakeEnv{xdg.ConfigHomeEnv: t.TempDir()}.get); err != nil || got != "" {
		t.Errorf("pictures dir without user-dirs.dirs = %q, %v; want none", got, err)
	}
}

func TestPicturesDirReportsAUserDirsItCannotRead(t *testing.T) {
	config := t.TempDir()
	if err := os.WriteFile(filepath.Join(config, "user-dirs.dirs"), []byte(xdg.PicturesDirEnv+"=Pictures\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := PicturesDir(fakeEnv{xdg.ConfigHomeEnv: config}.get); err == nil || got != "" {
		t.Errorf("pictures dir from an unquoted value = %q, %v; want no folder and the error", got, err)
	}
}

type fakeEnv map[string]string

func (e fakeEnv) get(name string) string { return e[name] }

func TestTheCycleLeavesAnOutputItsOwnImage(t *testing.T) {
	for _, mode := range []wallpapermode.CyclingMode{wallpapermode.CyclingSequential, wallpapermode.CyclingShuffle} {
		t.Run(string(mode), func(t *testing.T) {
			dir, own := t.TempDir(), filepath.Join(t.TempDir(), "own.png")
			for _, path := range []string{filepath.Join(dir, "1.png"), filepath.Join(dir, "2.png"), own} {
				if err := os.WriteFile(path, nil, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			s := New(Options{Extractor: extract.Config{Tool: extract.None}})
			s.AddOutput("DP-1")
			s.AddOutput("DP-2")
			if err := s.SetImages("DP-2", Images{Own: own}); err != nil {
				t.Fatal(err)
			}
			for name, do := range map[string]func() error{
				"start":       func() error { return s.StartCycling(dir, time.Hour, mode) },
				"next":        s.Next,
				"previous":    s.Previous,
				"the timer":   func() error { s.tick(); return nil },
				"one for all": func() error { s.SetSharedCycle(true); return nil },
				"a rescan":    func() error { s.refreshCycling(dir); return nil },
			} {
				if err := s.StartCycling(dir, time.Hour, mode); err != nil {
					t.Fatal(err)
				}
				if err := do(); err != nil {
					t.Errorf("%s: %v", name, err)
				}
				if got := s.Shown(); got["DP-2"].Wallpaper != own || filepath.Dir(got["DP-1"].Wallpaper) != dir {
					t.Errorf("%s: DP-1 shows %q and DP-2 %q, want the cycle's and its own", name, got["DP-1"].Wallpaper, got["DP-2"].Wallpaper)
				}
				s.SetSharedCycle(false)
			}
		})
	}
}

func TestSetImagesShowsTheFirstThatThereIs(t *testing.T) {
	dir := t.TempDir()
	at := func(name string) string { return filepath.Join(dir, name) }
	for _, name := range []string{"own.png", "single.png", "was.png"} {
		if err := os.WriteFile(at(name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for name, tc := range map[string]struct {
		images  Images
		want    string
		missing string
	}{
		"its own":             {Images{Own: at("own.png"), Single: at("single.png")}, at("own.png"), ""},
		"the single one":      {Images{Single: at("single.png")}, at("single.png"), ""},
		"its own missing":     {Images{Own: at("gone.png"), Single: at("single.png")}, at("single.png"), at("gone.png")},
		"the single missing":  {Images{Single: at("gone.png")}, "", at("gone.png")},
		"a missing one after": {Images{Own: at("own.png"), Single: at("gone.png")}, at("own.png"), ""},
		"none":                {Images{}, "", ""},
	} {
		s := New(Options{Extractor: extract.Config{Tool: extract.None}})
		s.AddOutput("DP-1")
		if err := s.Set("DP-1", at("was.png")); err != nil {
			t.Fatal(err)
		}
		err := s.SetImages("DP-1", tc.images)
		if got, _ := s.Wallpaper("DP-1"); got != tc.want {
			t.Errorf("%s: shows %q, want %q", name, got, tc.want)
		}
		if missing, ok := errors.AsType[*ImageNotFoundError](err); ok != (tc.missing != "") || ok && missing.Path != tc.missing {
			t.Errorf("%s: %v, want %q missing", name, err, tc.missing)
		}
	}
	if err := New(Options{}).SetImages("DP-9", Images{}); err == nil {
		t.Error("an unknown output took images")
	}
}
