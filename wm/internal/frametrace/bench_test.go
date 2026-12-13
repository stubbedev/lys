package frametrace

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/stubbedev/lys/wm/internal/backend"
	"github.com/stubbedev/lys/wm/internal/render"
)

type benchSync struct{}

func (benchSync) NativeFences() bool     { return false }
func (benchSync) SyncFile() (int, error) { return -1, nil }
func (benchSync) Finish() error          { return nil }
func (benchSync) Counts() render.Counts  { return render.Counts{} }

func BenchmarkRecorderFrame(b *testing.B) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	now := time.Second
	out, err := os.Create(filepath.Join(b.TempDir(), "trace"))
	if err != nil {
		b.Fatal(err)
	}
	r, err := Create(out, Header{}, Env{Sync: benchSync{}, Clock: Clock{
		Now:    func() time.Duration { return now },
		Signal: func(int) (time.Duration, bool, error) { return now, true, nil },
	}, Process: Self(), Report: func(err error) { b.Error(err) }})
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		r.Begin("HEADLESS-1", Cost{})
		now += time.Millisecond
		r.Submit("HEADLESS-1")
		r.End("HEADLESS-1", true, Cost{})
		now += 15 * time.Millisecond
		r.Presented("HEADLESS-1", backend.Presentation{Time: now, Refresh: 16 * time.Millisecond})
	}
	if err := r.Close(); err != nil {
		b.Fatal(err)
	}
}
