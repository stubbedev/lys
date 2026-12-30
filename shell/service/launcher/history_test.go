package launcher

import (
	"errors"
	"math"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/lib/sqlitedb/sqlitedbtest"
	"github.com/stubbedev/lys/lib/xdg"
)

func memHistory(t *testing.T) *History {
	t.Helper()
	h, err := OpenHistoryAt(":memory:", time.Now)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = h.Close() })
	return h
}

func TestRecordAccumulatesUses(t *testing.T) {
	h := memHistory(t)
	_ = h.RecordAt("run", "htop", 1000, 25)
	_ = h.RecordAt("run", "htop", 2000, 25)
	w, err := h.FrecencyAt("run", 2000)
	if err != nil || math.Abs(w["htop"]-2.0) > 1e-9 {
		t.Errorf("weights = %v %v", w, err)
	}
}

func TestFrecencyDecaysWithAge(t *testing.T) {
	h := memHistory(t)
	_ = h.RecordAt("drun", "old.desktop", 0, 25)
	_ = h.RecordAt("drun", "new.desktop", 100*day, 25)
	w, _ := h.FrecencyAt("drun", 100*day)
	if w["new.desktop"] <= w["old.desktop"] || math.Abs(w["old.desktop"]-0.1) > 1e-9 {
		t.Errorf("weights = %v", w)
	}
}

func TestPruneKeepsMostRecent(t *testing.T) {
	h := memHistory(t)
	for i, name := range []string{"a", "b", "c", "d"} {
		_ = h.RecordAt("run", name, int64(i), 2)
	}
	if got, _ := h.Recent("run"); !reflect.DeepEqual(got, []string{"d", "c"}) {
		t.Errorf("recent = %v", got)
	}
}

func TestRemoveDeletesEntry(t *testing.T) {
	h := memHistory(t)
	_ = h.RecordAt("run", "htop", 0, 25)
	_ = h.Remove("run", "htop")
	if got, _ := h.Recent("run"); len(got) != 0 {
		t.Errorf("recent = %v", got)
	}
}

func TestClearForgetsEveryModeAndRecordingStartsOver(t *testing.T) {
	h := memHistory(t)
	_ = h.RecordAt("run", "htop", 0, 25)
	_ = h.RecordAt("drun", "firefox.desktop", 0, 25)
	if err := h.Clear(); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"run", "drun"} {
		if got, err := h.Recent(mode); err != nil || len(got) != 0 {
			t.Errorf("after a clear %s remembers %v (%v)", mode, got, err)
		}
	}
	_ = h.RecordAt("run", "top", 1, 25)
	if got, _ := h.Recent("run"); !reflect.DeepEqual(got, []string{"top"}) {
		t.Errorf("a launch after the clear is remembered as %v", got)
	}
}

func TestClearingAClosedHistoryIsAnError(t *testing.T) {
	h := DeferHistory(func() (*History, error) { return OpenHistoryAt(":memory:", time.Now) }, time.Now)
	_ = h.Close()
	if err := h.Clear(); !errors.Is(err, errHistoryClosed) {
		t.Errorf("clearing a closed history = %v, want it refused", err)
	}
}

func TestModesAreIsolated(t *testing.T) {
	h := memHistory(t)
	_ = h.RecordAt("run", "htop", 0, 25)
	_ = h.RecordAt("drun", "firefox.desktop", 0, 25)
	if got, _ := h.Recent("run"); !reflect.DeepEqual(got, []string{"htop"}) {
		t.Errorf("run = %v", got)
	}
	if got, _ := h.Recent("drun"); !reflect.DeepEqual(got, []string{"firefox.desktop"}) {
		t.Errorf("drun = %v", got)
	}
}

func TestHistoryPersistsInItsFileLayout(t *testing.T) {
	t.Setenv(xdg.DataHomeEnv, t.TempDir())
	h, err := OpenHistory(time.Now)
	if err != nil {
		t.Fatal(err)
	}
	_ = h.RecordAt("ssh", "host", 5, 25)
	_ = h.Close()
	dir, _ := DataDir()
	h2, err := OpenHistoryAt(filepath.Join(dir, "launcher.db"), time.Now)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = h2.Close() }()
	if got, _ := h2.Recent("ssh"); !reflect.DeepEqual(got, []string{"host"}) {
		t.Errorf("reopened = %v", got)
	}
}

// The data directory ignores a relative XDG_DATA_HOME, as the XDG spec
// says, and is an error when HOME is not absolute either.
func TestDataDirIgnoresARelativeXDGDataHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv(xdg.DataHomeEnv, "relative/data")
	if got, err := DataDir(); err != nil || got != filepath.Join(home, ".local", "share", identity.Name) {
		t.Errorf("DataDir = %q %v, want the HOME fallback", got, err)
	}
	t.Setenv(xdg.DataHomeEnv, "")
	t.Setenv("HOME", "relative/home")
	if got, err := DataDir(); err == nil {
		t.Errorf("DataDir = %q with no absolute base, want an error", got)
	}
}

func TestAnUnopenableHistoryIsAnError(t *testing.T) {
	if _, err := OpenHistoryAt(t.TempDir(), time.Now); err == nil {
		t.Error("a directory opened as a database")
	}
}

func TestDeferredHistoryOpensOnFirstUse(t *testing.T) {
	opens := 0
	h := DeferHistory(func() (*History, error) {
		opens++
		return OpenHistoryAt(":memory:", time.Now)
	}, time.Now)
	if opens != 0 {
		t.Fatal("deferring the history opened it")
	}
	if err := h.RecordAt("drun", "a", 1, 10); err != nil {
		t.Fatal(err)
	}
	if got, err := h.Recent("drun"); err != nil || len(got) != 1 {
		t.Errorf("Recent = %v, %v", got, err)
	}
	if opens != 1 {
		t.Errorf("opened %d times, want once", opens)
	}
	if err := h.Close(); err != nil {
		t.Error(err)
	}
}

func TestDeferredHistoryNobodyUsedNeverOpens(t *testing.T) {
	opens := 0
	h := DeferHistory(func() (*History, error) {
		opens++
		return OpenHistoryAt(":memory:", time.Now)
	}, time.Now)
	if err := h.Close(); err != nil {
		t.Error(err)
	}
	if _, err := h.Recent("drun"); !errors.Is(err, errHistoryClosed) {
		t.Errorf("a use after Close = %v, want its refusal", err)
	}
	if opens != 0 {
		t.Errorf("closing an unused history opened it %d times", opens)
	}
}

func TestALaunchIsStampedByTheHistorysClock(t *testing.T) {
	at := time.Unix(1_700_000_000, 0)
	h, err := OpenHistoryAt(":memory:", func() time.Time { return at })
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = h.Close() }()
	if err := h.Record("drun", "later", 10); err != nil {
		t.Fatal(err)
	}
	at = at.Add(-time.Hour)
	if err := h.Record("drun", "earlier", 10); err != nil {
		t.Fatal(err)
	}
	if got, err := h.Recent("drun"); err != nil || len(got) != 2 || got[0] != "later" {
		t.Errorf("Recent = %v, %v; want the launch stamped later first", got, err)
	}
}

func TestTheHistoryOf056IsKept(t *testing.T) {
	path := sqlitedbtest.Former(t, "0.5.6")
	for range 2 {
		h, err := OpenHistoryAt(path, time.Now)
		if err != nil {
			t.Fatal(err)
		}
		if got, err := h.Recent("drun"); err != nil || !reflect.DeepEqual(got, []string{"org.gnome.Maps.desktop"}) {
			t.Errorf("recent = %v, %v", got, err)
		}
		if err := h.Close(); err != nil {
			t.Fatal(err)
		}
	}
}
