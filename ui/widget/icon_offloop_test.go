package widget

import (
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"testing"

	"github.com/stubbedev/lys/lib/icons"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/waittest"
)

func settleAssets(t *testing.T, f *fakeInvoker) {
	t.Helper()
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		WaitAssetLoads()
	}()
	waittest.For(t, finished, "the asset queue to run out of work")
	f.mu.Lock()
	fns := f.fns
	f.fns = nil
	f.mu.Unlock()
	for range fns {
		<-f.got
	}
	for _, fn := range fns {
		fn()
	}
}

func onTime(t *testing.T, what string, fn func()) {
	t.Helper()
	done := make(chan struct{})
	l := currentLoop()
	go func() {
		defer close(done)
		if l != nil {
			defer adoptLoop(l)()
		}
		fn()
	}()
	waittest.For(t, done, what+" to return without blocking on the disk")
}

func fifoPath(t *testing.T, path string) {
	t.Helper()
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		t.Fatal(err)
	}
}

func holdRead(t *testing.T, path string) (f *fakeInvoker, feed func(data string)) {
	t.Helper()
	fx := realEffects()
	read := fx.read
	held := make(chan string)
	fed := false
	fx.read = func(name string, limit int64) ([]byte, error) {
		if name != path {
			return read(name, limit)
		}
		return []byte(<-held), nil
	}
	f = newFakeInvokerWith(t, fx)
	t.Cleanup(func() {
		if !fed {
			close(held)
		}
		WaitAssetLoads()
	})
	return f, func(data string) {
		fed = true
		onTime(t, "the off-loop read never started, so feeding it", func() { held <- data })
	}
}

type occupiedWorker int

func occupyAssetWorkers(t *testing.T) (release func()) {
	t.Helper()
	held := make(chan struct{})
	for n := range maxAssetWorkers {
		loadAsset(occupiedWorker(n), currentLoop(), func() { <-held }, func() {})
	}
	var once sync.Once
	release = func() { once.Do(func() { close(held) }) }
	t.Cleanup(func() {
		release()
		onTime(t, "the occupied workers' release", WaitAssetLoads)
	})
	return release
}

func TestThemeIconPaintNeverWaitsForTheIndex(t *testing.T) {
	f := newFakeInvoker(t)
	root := t.TempDir()
	theme := filepath.Join(root, "wfifo")
	if err := os.MkdirAll(filepath.Join(theme, "16x16/apps"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(theme, "16x16/apps/flag.svg"), []byte(testGreenSVG), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(theme, "index.theme"), []byte("[Icon Theme]\nName=W\nDirectories=16x16/apps\n\n[16x16/apps]\nSize=16\nType=Fixed\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	def := icons.Default()
	def.SetSearchPaths([]string{root})
	def.SetTheme("wfifo")
	t.Cleanup(func() {
		def.SetSearchPaths(nil)
		def.SetTheme("hicolor")
	})

	release := occupyAssetWorkers(t)
	w := NewThemeIcon("flag", 16)
	var data []byte
	onTime(t, "a paint", func() { data, _ = paintIcon(w, 16, render.DeviceScale{Num: 1, Denom: 1}) })
	if got := centerPx(data, 16); got != render.RGB(0, 0, 0) {
		t.Errorf("first paint center = %v, want blank", got)
	}
	onTime(t, "the generation", func() { _ = def.Generation() })
	CollectDamage(w)

	release()
	settleAssets(t, f)
	if _, any := CollectDamage(w); !any {
		t.Fatal("the decode's answer repainted nothing")
	}
	data, _ = paintIcon(w, 16, render.DeviceScale{Num: 1, Denom: 1})
	if got := centerPx(data, 16); got != render.RGB(0, 0xff, 0) {
		t.Errorf("settled center = %v, want green", got)
	}
	if _, any := CollectDamage(w); any {
		t.Error("a settled paint owes another")
	}
}

func TestFileIconPaintNeverReads(t *testing.T) {
	path := filepath.Join(t.TempDir(), "held.svg")
	f, feed := holdRead(t, path)
	w := NewFileIcon(path, 16)
	onTime(t, "a paint", func() { paintIcon(w, 16, render.DeviceScale{Num: 1, Denom: 1}) })
	onTime(t, "a second paint", func() { paintIcon(w, 16, render.DeviceScale{Num: 1, Denom: 1}) })
	feed(testGreenSVG)
	settleAssets(t, f)
	data, _ := paintIcon(w, 16, render.DeviceScale{Num: 1, Denom: 1})
	if got := centerPx(data, 16); got != render.RGB(0, 0xff, 0) {
		t.Errorf("settled center = %v, want green", got)
	}
}

func TestFileIconFailureSurfacesAfterItsDecode(t *testing.T) {
	f := newFakeInvoker(t)
	w := NewFileIcon(filepath.Join(t.TempDir(), "gone.png"), 16)
	paintIcon(w, 16, render.DeviceScale{Num: 1, Denom: 1})
	if w.Err() != nil {
		t.Errorf("failure before the decode: %v", w.Err())
	}
	settleAssets(t, f)
	paintIcon(w, 16, render.DeviceScale{Num: 1, Denom: 1})
	if w.Err() == nil {
		t.Error("no failure after the decode")
	}
}

func TestPreloadPatternPaintsFirstTimeWithoutAsking(t *testing.T) {
	newFakeInvoker(t)
	iconTree(t)
	for _, name := range []string{"flag", "flag-extra-name"} {
		if ThemeIconPreloaded(name, 16, render.DeviceScale{Num: 1, Denom: 1}) {
			t.Fatalf("%s: nothing has loaded it", name)
		}
		PreloadThemeIcon(name, 16, render.DeviceScale{Num: 1, Denom: 1})
		if !ThemeIconPreloaded(name, 16, render.DeviceScale{Num: 1, Denom: 1}) {
			t.Fatalf("%s: preload did not take", name)
		}
		w := NewThemeIconFallback(name, 16)
		data, _ := paintIcon(w, 16, render.DeviceScale{Num: 1, Denom: 1})
		if got := centerPx(data, 16); got != render.RGB(0, 0xff, 0) {
			t.Errorf("%s: first paint center = %v, want green", name, got)
		}
		assets.mu.Lock()
		queued := len(assets.jobs)
		assets.mu.Unlock()
		if queued != 0 {
			t.Errorf("%s: the paint queued %d decodes", name, queued)
		}
	}
}

func TestIconKeepsItsRasterUntilTheNextIsDecoded(t *testing.T) {
	f := newFakeInvoker(t)
	iconTree(t)
	w := NewThemeIcon("flag", 16)
	paintIcon(w, 16, render.DeviceScale{Num: 1, Denom: 1})
	settleAssets(t, f)
	paintIcon(w, 16, render.DeviceScale{Num: 1, Denom: 1})
	release := occupyAssetWorkers(t)
	icons.Default().SetTheme("wblue")
	data, _ := paintIcon(w, 16, render.DeviceScale{Num: 1, Denom: 1})
	if got := centerPx(data, 16); got != render.RGB(0, 0xff, 0) {
		t.Errorf("mid-switch center = %v, want the old green, not a blank frame", got)
	}
	release()
	settleAssets(t, f)
	data, _ = paintIcon(w, 16, render.DeviceScale{Num: 1, Denom: 1})
	if got := centerPx(data, 16); got != render.RGB(0, 0, 0xff) {
		t.Errorf("settled center = %v, want blue", got)
	}
}

func collectingInvoker(t *testing.T) (run func()) {
	t.Helper()
	var mu sync.Mutex
	var fns []func()
	SetInvoker(func(fn func()) {
		mu.Lock()
		defer mu.Unlock()
		fns = append(fns, fn)
	})
	t.Cleanup(func() { SetInvoker(nil) })
	return func() {
		mu.Lock()
		defer mu.Unlock()
		for _, fn := range fns {
			fn()
		}
		fns = nil
	}
}

func TestAssetQueueBoundsAndAnswersWhatItDrops(t *testing.T) {
	run := collectingInvoker(t)
	hold := make(chan struct{})
	answered := map[int]bool{}
	loadAsset(-1, currentLoop(), func() { <-hold }, func() { answered[-1] = true })
	for i := range maxAssetQueue + 3 {
		loadAsset(i, currentLoop(), func() {}, func() { answered[i] = true })
	}
	assets.mu.Lock()
	queued := len(assets.queue)
	assets.mu.Unlock()
	if queued > maxAssetQueue {
		t.Errorf("%d queued, bound %d", queued, maxAssetQueue)
	}
	close(hold)
	onTime(t, "the queue", WaitAssetLoads)
	run()
	for i := -1; i < maxAssetQueue+3; i++ {
		if !answered[i] {
			t.Fatalf("job %d never answered: its asker would stay blank", i)
		}
	}
}

func TestRetintReadsNothingAndAllocatesLittle(t *testing.T) {
	path := filepath.Join(t.TempDir(), "glyph.svg")
	if err := os.WriteFile(path, []byte(testSymbolicSVG), 0o600); err != nil {
		t.Fatal(err)
	}
	iconTree(t)
	for name, w := range map[string]*Icon{
		"file":  NewFileIcon(path, 16),
		"svg":   NewSVGIcon([]byte(testSymbolicSVG), 16),
		"theme": NewThemeIcon("face-symbolic", 16),
	} {
		t.Run(name, func(t *testing.T) {
			w.SetTint(render.RGB(1, 2, 3))
			data, _ := paintIcon(w, 16, render.DeviceScale{Num: 1, Denom: 1})
			if got := centerPx(data, 16); got != render.RGB(1, 2, 3) {
				t.Fatalf("center = %v", got)
			}
			if name == "file" {
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
			}
			pix := make([]byte, render.Stride(16)*16)
			cv := render.New(pix, render.Stride(16), 16, 16)
			step := uint32(0)
			retint := func() {
				step++
				w.SetTint(render.Color(0xff000000 | step))
				w.Paint(cv)
			}
			retint()
			want := render.Color(0xff000000 | (step + 1))
			retint()
			if w.err != nil {
				t.Fatalf("retint failed: %v", w.err)
			}
			if got := centerPx(pix, 16); got != want {
				t.Errorf("center = %v, want %v", got, want)
			}
			testbuild.SkipAllocBudget(t)
			if allocs := testbuild.AllocsPerRun(100, retint); allocs > 2 {
				t.Errorf("a retint step allocates %v, budget 2", allocs)
			}
		})
	}
}

func paintTreeAt(w Widget, size int, scale render.DeviceScale) {
	dev := (size*scale.Num + scale.Denom - 1) / scale.Denom
	cv := render.NewScaled(make([]byte, render.Stride(dev)*dev), render.Stride(dev), dev, dev, scale)
	SizeWithin(w, Size{W: size, H: size})
	w.Arrange(render.Rect{W: size, H: size})
	w.Paint(cv)
}

func TestAStyleAnchoredTreeOwesItsOwnIcons(t *testing.T) {
	f := newFakeInvoker(t)
	iconTree(t)
	window := NewBox(Column, 0, 0)
	anchor := NewBox(Column, 0, 0)
	window.Append(anchor, false)
	SetStyleRoot(window)
	content := NewBox(Column, 0, 0)
	content.Append(NewThemeIcon("flag", 16), false)
	SetStyleAnchor(content, anchor)

	paintTreeAt(content, 16, render.DeviceScale{Num: 3, Denom: 2})
	if owed := TreeAssetsOwed(content); owed != 1 {
		t.Errorf("the anchored tree owes %d icons while its icon decodes, want 1", owed)
	}
	if owed := TreeAssetsOwed(window); owed != 0 {
		t.Errorf("the tree it is anchored to owes %d icons for it, want 0", owed)
	}
	settleAssets(t, f)
	if a, b := TreeAssetsOwed(content), TreeAssetsOwed(window); a != 0 || b != 0 {
		t.Errorf("once the icon landed the anchored tree owes %d and its anchor's %d, want none", a, b)
	}

	anchor.Append(NewThemeIcon("flag", 16), false)
	paintTreeAt(window, 16, render.DeviceScale{Num: 5, Denom: 4})
	if a, b := TreeAssetsOwed(window), TreeAssetsOwed(content); a != 1 || b != 0 {
		t.Errorf("an icon of the window's own tree is owed %d by the window and %d by the anchored tree, want 1 and 0", a, b)
	}
	settleAssets(t, f)
}
