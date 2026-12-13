package bar

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/fakeclock"

	timeclock "github.com/stubbedev/lys/shell/internal/clock"
	"github.com/stubbedev/lys/shell/internal/clock/clocktest"
)

func testWall(tb testing.TB) *timeclock.Wall {
	tb.Helper()
	return clocktest.Wall(tb, filepath.Join(tb.TempDir(), "localtime"))
}

// fakeWall is a fake clock in a module context: it stands where it is
// set until advanced, and never changes zone.
type fakeWall struct{ *fakeclock.Clock }

func (fakeWall) Changes() (<-chan struct{}, func()) { return nil, func() {} }

func fakeWallAt(at time.Time) fakeWall { return fakeWall{fakeclock.At(at)} }
