package rastercache

import (
	"bytes"
	"image"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stubbedev/memory-go"

	"github.com/stubbedev/lys/desktop/offheap"
	"github.com/stubbedev/lys/lib/xdg"
)

func sourceFile(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "a.png")
	if err := os.WriteFile(path, []byte("source"), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func raster(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := range img.Pix {
		img.Pix[i] = byte(i)
	}
	return img
}

func stored(t *testing.T) (*Cache, Key, *image.RGBA) {
	t.Helper()
	c := New(t.TempDir())
	key := Key{Path: sourceFile(t), Variant: []string{"fill", "64"}}
	source, ok := StatSource(key.Path)
	if !ok {
		t.Fatal("no source to key by")
	}
	img := raster(5, 3)
	if err := c.Store(key, source, img); err != nil {
		t.Fatal(err)
	}
	return c, key, img
}

func load(t *testing.T, c *Cache, key Key) (*image.RGBA, error) {
	t.Helper()
	var mem memory.Shared
	img, pix, err := c.Load(&mem, key)
	if img == nil {
		if st := mem.Stats(); st.Live != 0 {
			t.Errorf("a load that read nothing holds %d allocations", st.Live)
		}
		return nil, err
	}
	got := &image.RGBA{Pix: bytes.Clone(img.Pix), Stride: img.Stride, Rect: img.Rect}
	if err := offheap.Free(&mem, pix); err != nil {
		t.Fatal(err)
	}
	return got, err
}

func TestAStoredRasterLoadsBackAsItWas(t *testing.T) {
	c, key, want := stored(t)
	got, err := load(t, c, key)
	if err != nil || got == nil {
		t.Fatalf("load: %v, %v", got, err)
	}
	if got.Rect != want.Rect || !bytes.Equal(got.Pix, want.Pix) {
		t.Errorf("loaded %v, want the %v raster stored", got.Rect, want.Rect)
	}
}

func TestAFoundRasterOutlivesItsFile(t *testing.T) {
	for name, change := range map[string]func(c *Cache, key Key) error{
		"pruned": func(c *Cache, key Key) error { return os.Remove(c.file(key)) },
		"replaced": func(c *Cache, key Key) error {
			source, _ := StatSource(key.Path)
			return c.Store(key, source, raster(7, 7))
		},
	} {
		t.Run(name, func(t *testing.T) {
			c, key, want := stored(t)
			found, err := c.Find(key)
			if err != nil || found == nil {
				t.Fatalf("found %v, %v", found, err)
			}
			if err := change(c, key); err != nil {
				t.Fatal(err)
			}
			var mem memory.Shared
			img, pix, err := found.Read(&mem)
			if err != nil {
				t.Fatal(err)
			}
			if err := found.Close(); err != nil {
				t.Fatal(err)
			}
			if img.Rect != want.Rect || !bytes.Equal(img.Pix, want.Pix) {
				t.Errorf("read %v, want the %v raster found", img.Rect, want.Rect)
			}
			if err := offheap.Free(&mem, pix); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestAFoundRasterCutShortIsAnErrorWhenRead(t *testing.T) {
	c, key, _ := stored(t)
	found, err := c.Find(key)
	if err != nil || found == nil {
		t.Fatalf("found %v, %v", found, err)
	}
	defer found.Close()
	if err := os.Truncate(c.file(key), int64(headerBytes)+4); err != nil {
		t.Fatal(err)
	}
	var mem memory.Shared
	if img, _, err := found.Read(&mem); img != nil || err == nil {
		t.Errorf("read %v, %v; want an error", img, err)
	}
	if st := mem.Stats(); st.Live != 0 {
		t.Errorf("a failed read holds %d allocations", st.Live)
	}
}

func TestAMissIsNoError(t *testing.T) {
	c, key, _ := stored(t)
	for name, k := range map[string]Key{
		"another variant": {Path: key.Path, Variant: []string{"fit", "64"}},
		"no source":       {Path: filepath.Join(t.TempDir(), "gone.png"), Variant: key.Variant},
	} {
		if got, err := load(t, c, k); got != nil || err != nil {
			t.Errorf("%s: %v, %v; want a miss", name, got, err)
		}
	}
}

func TestAChangedSourceIsAMiss(t *testing.T) {
	c, key, _ := stored(t)
	later := time.Now().Add(time.Hour)
	if err := os.Chtimes(key.Path, later, later); err != nil {
		t.Fatal(err)
	}
	if got, err := load(t, c, key); got != nil || err != nil {
		t.Errorf("a changed source loaded %v, %v; want a miss", got, err)
	}
}

func TestADamagedRasterIsAnError(t *testing.T) {
	for name, damage := range map[string]func([]byte) []byte{
		"truncated":   func(b []byte) []byte { return b[:len(b)-1] },
		"header only": func(b []byte) []byte { return b[:headerBytes] },
		"short":       func(b []byte) []byte { return b[:3] },
		"not a cache": func(b []byte) []byte { c := bytes.Clone(b); c[0] = 'X'; return c },
		"empty size":  func(b []byte) []byte { c := bytes.Clone(b); clear(c[len(magic) : len(magic)+4]); return c },
		"empty":       func([]byte) []byte { return nil },
	} {
		t.Run(name, func(t *testing.T) {
			c, key, _ := stored(t)
			file := c.file(key)
			data, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(file, damage(data), 0o600); err != nil {
				t.Fatal(err)
			}
			if got, err := load(t, c, key); got != nil || err == nil {
				t.Errorf("a damaged raster loaded %v, %v; want an error", got, err)
			}
		})
	}
}

func TestKeysApartAreFilesApart(t *testing.T) {
	c := New(t.TempDir())
	seen := map[string]Key{}
	for _, k := range []Key{
		{Path: "/a"},
		{Path: "/b"},
		{Path: "/a", Variant: []string{"fill"}},
		{Path: "/a", Variant: []string{"fit"}},
		{Path: "/a", Variant: []string{"fi", "ll"}},
		{Path: "/a", Variant: []string{"fill", ""}},
	} {
		f := c.file(k)
		if other, ok := seen[f]; ok {
			t.Errorf("%+v shares a file with %+v", k, other)
		}
		seen[f] = k
	}
}

func TestAnUnpackedRasterIsNotStored(t *testing.T) {
	c := New(t.TempDir())
	img := raster(8, 8).SubImage(image.Rect(0, 0, 4, 4)).(*image.RGBA)
	if err := c.Store(Key{Path: "/a"}, Source{}, img); err == nil {
		t.Error("stored a raster whose rows are not packed")
	}
}

func TestOpenMakesTheDirectory(t *testing.T) {
	t.Setenv(xdg.CacheHomeEnv, t.TempDir())
	c, err := Open("lys-test", "rasters")
	if err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(c.dir); err != nil || !info.IsDir() {
		t.Errorf("%s: %v", c.dir, err)
	}
	t.Setenv(xdg.CacheHomeEnv, "relative")
	t.Setenv("HOME", "relative")
	if _, err := Open("lys-test", "rasters"); err == nil {
		t.Error("opened a cache with no absolute cache directory")
	}
}

func TestPruneKeepsTheBudgetAndTheNewest(t *testing.T) {
	dir := t.TempDir()
	c := New(dir)
	now := time.Now()
	write := func(name string, size int64, age time.Duration) string {
		path := filepath.Join(dir, name)
		f, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := f.Truncate(size); err != nil {
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
		when := now.Add(-age)
		if err := os.Chtimes(path, when, when); err != nil {
			t.Fatal(err)
		}
		return path
	}
	newest := write("newest", budget/2, 0)
	next := write("next", budget/4, time.Minute)
	old := write("old", budget/2, time.Hour)
	if err := c.prune(newest); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]bool{newest: true, next: true, old: false} {
		_, err := os.Stat(path)
		if got := err == nil; got != want {
			t.Errorf("%s kept = %v, want %v", path, got, want)
		}
	}
	huge := write("huge", 2*budget, 2*time.Hour)
	if err := c.prune(huge); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(huge); err != nil {
		t.Errorf("the file just written was pruned: %v", err)
	}
}
