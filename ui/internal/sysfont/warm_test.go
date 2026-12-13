package sysfont

import (
	"context"
	"errors"
	"testing"

	"github.com/stubbedev/lys/lib/third_party/typesetting/fontscan"
)

// testStore is a store over build's font map that indexes no installed
// face and declares no alias.
func testStore(build func(context.Context) (*fontscan.FontMap, error)) *store {
	return newStore(func(ctx context.Context) (scanned, error) {
		fm, err := build(ctx)
		return scanned{fm: fm}, err
	}, func(context.Context) ([]fontscan.Footprint, error) { return nil, nil })
}

func TestWarmReturnsOnceItsContextIsDone(t *testing.T) {
	entered := make(chan struct{})
	s := testStore(func(ctx context.Context) (*fontscan.FontMap, error) {
		close(entered)
		<-ctx.Done()
		return nil, ctx.Err()
	})
	ctx, cancel := context.WithCancel(context.Background())
	warmed := make(chan struct{})
	go func() {
		defer close(warmed)
		s.warm(ctx)
	}()
	<-entered
	cancel()
	<-warmed
}

func TestACancelledWarmLeavesTheStoreToTheNextCaller(t *testing.T) {
	builds := 0
	want := fontscan.NewFontMap(quietLogger{})
	s := testStore(func(ctx context.Context) (*fontscan.FontMap, error) {
		builds++
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		return want, nil
	})
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	s.warm(cancelled)
	fm, err := s.fontmap(context.Background())
	if err != nil || fm != want {
		t.Fatalf("the store after a cancelled warm-up = %p, %v, want the built store", fm, err)
	}
	if builds != 2 {
		t.Errorf("%d builds, want the cancelled one and the next caller's", builds)
	}
}

func TestAFailedStoreBuildSticks(t *testing.T) {
	builds := 0
	failure := errors.New("no fonts")
	s := testStore(func(context.Context) (*fontscan.FontMap, error) {
		builds++
		return nil, failure
	})
	for range 2 {
		if _, err := s.fontmap(context.Background()); !errors.Is(err, failure) {
			t.Fatalf("fontmap = %v, want the build's failure", err)
		}
	}
	if builds != 1 {
		t.Errorf("a failed build ran %d times, want once", builds)
	}
}
