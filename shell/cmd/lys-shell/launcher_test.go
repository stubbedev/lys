package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/shellbus/shellbustest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/shell/service/launcher"
	"github.com/stubbedev/lys/shell/service/launcher/search"
	"github.com/stubbedev/lys/shell/service/launcherbus"
)

// launched is a history of two launches and what the search learned of one,
// and tells what is left of both.
func launched(t *testing.T) (left func() (launches, learned int)) {
	t.Helper()
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	h, err := launcher.OpenHistory(time.Now)
	if err != nil {
		t.Fatal(err)
	}
	_ = h.RecordAt("drun", "firefox.desktop", 1, 25)
	_ = h.RecordAt("run", "htop", 1, 25)
	_ = h.Close()
	open := func() *search.Frecency {
		f, err := search.OpenLearned(xdg.OS, time.Now)
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	if err := open().Record("app:firefox.desktop", "fire"); err != nil {
		t.Fatal(err)
	}
	return func() (launches, learned int) {
		h, err := launcher.OpenHistory(time.Now)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = h.Close() }()
		for _, mode := range []string{"drun", "run"} {
			got, err := h.Recent(mode)
			if err != nil {
				t.Fatal(err)
			}
			launches += len(got)
		}
		return launches, len(open().Boosts())
	}
}

func clearHistory(t *testing.T) {
	t.Helper()
	var out, stderr bytes.Buffer
	if code := runLauncher(t.Context(), []string{"-clear-history"}, nil, &out, &stderr); code != 0 || out.Len() != 0 || stderr.Len() != 0 {
		t.Fatalf("clear-history = %d, stdout %q, stderr %q", code, out.String(), stderr.String())
	}
}

func TestClearHistoryForgetsEveryLaunchWithoutAShell(t *testing.T) {
	dbustest.Session(t)
	left := launched(t)
	if launches, learned := left(); launches != 2 || learned != 1 {
		t.Fatalf("before, %d launches and %d learned", launches, learned)
	}
	clearHistory(t)
	if launches, learned := left(); launches != 0 || learned != 0 {
		t.Errorf("after clear-history %d launches and %d learned are left", launches, learned)
	}
}

type servedLauncher struct {
	launcherbus.Launcher
	cleared atomic.Int32
	fails   error
}

func (l *servedLauncher) ClearHistory(context.Context) error {
	l.cleared.Add(1)
	return l.fails
}

func TestClearHistoryAsksTheRunningShell(t *testing.T) {
	dbustest.Session(t)
	left := launched(t)
	l := &servedLauncher{}
	conn := dbustest.SessionConn(t)
	shellbustest.Serve(t, conn, func(conn *dbus.Conn) (func(), error) { return launcherbus.Export(conn, l) })
	clearHistory(t)
	if launches, learned := left(); l.cleared.Load() != 1 || launches != 2 || learned != 1 {
		t.Errorf("the shell cleared %d times, and %d launches and %d learned are left of its files", l.cleared.Load(), launches, learned)
	}
	l.fails = errors.New("the disk is full")
	var stderr bytes.Buffer
	if code := runLauncher(t.Context(), []string{"-clear-history"}, nil, io.Discard, &stderr); code != 1 || !strings.Contains(stderr.String(), "the disk is full") {
		t.Errorf("a shell that fails: code %d, stderr %q", code, stderr.String())
	}
	if launches, _ := left(); launches != 2 {
		t.Error("a shell that fails had its files cleared under it")
	}
}

func TestClearHistoryOfAShellWithoutALauncher(t *testing.T) {
	dbustest.Session(t)
	left := launched(t)
	shellbustest.Own(t, dbustest.SessionConn(t))
	clearHistory(t)
	if launches, learned := left(); launches != 0 || learned != 0 {
		t.Errorf("%d launches and %d learned are left", launches, learned)
	}
}

func TestClearHistoryWithoutADataDirectoryFails(t *testing.T) {
	dbustest.Session(t)
	t.Setenv("XDG_DATA_HOME", "relative")
	t.Setenv("HOME", "relative")
	var stderr bytes.Buffer
	if code := runLauncher(t.Context(), []string{"-clear-history"}, nil, io.Discard, &stderr); code != 1 || !strings.Contains(stderr.String(), "Error: clear the launcher history: ") {
		t.Errorf("code = %d, stderr = %q", code, stderr.String())
	}
}

func TestBareLauncherAsksForTheSearchPanel(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	var stderr strings.Builder
	if code := runLauncher(t.Context(), nil, nil, io.Discard, &stderr); code != 1 || strings.Contains(stderr.String(), "nothing to show") {
		t.Errorf("code %d, stderr %q: want it to reach for the shell, which is not running here", code, stderr.String())
	}
}
