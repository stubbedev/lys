package avif

import (
	"runtime"
	"runtime/metrics"
	"testing"
)

func goroutinesCreated(t *testing.T) uint64 {
	t.Helper()
	s := []metrics.Sample{{Name: "/sched/goroutines-created:goroutines"}}
	metrics.Read(s)
	if s[0].Value.Kind() != metrics.KindUint64 {
		t.Fatalf("%s has kind %v", s[0].Name, s[0].Value.Kind())
	}
	return s[0].Value.Uint64()
}

func TestDecodingLeavesAProcessorToTheFrameLoop(t *testing.T) {
	runtime.GC()
	old := runtime.GOMAXPROCS(0)
	defer runtime.GOMAXPROCS(old)
	for _, c := range []struct {
		procs   int
		spreads bool
	}{{1, false}, {2, false}, {4, true}} {
		runtime.GOMAXPROCS(c.procs)
		for _, name := range []string{"grid", "yuv420-8-bt601", "alpha-420"} {
			data := fixture(t, name+".avif")
			before := goroutinesCreated(t)
			if _, err := Decode(data); err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			created := goroutinesCreated(t) - before
			if spread := created > 0; spread != c.spreads {
				t.Errorf("GOMAXPROCS %d: decoding %s started %d goroutines, want spreading %v", c.procs, name, created, c.spreads)
			}
		}
	}
}
