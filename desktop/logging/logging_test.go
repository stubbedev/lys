package logging

import (
	"bytes"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/lib/logtest"
	"github.com/stubbedev/lys/lib/xdg"
)

func TestDirFollowsXDGStateHome(t *testing.T) {
	t.Setenv(xdg.StateHomeEnv, "/xdg/state")
	if got, _ := Dir(); got != "/xdg/state/lys-shell" {
		t.Errorf("Dir = %q", got)
	}
	t.Setenv("HOME", "/home/u")
	for _, ignored := range []string{"", "relative/state"} {
		t.Setenv(xdg.StateHomeEnv, ignored)
		if got, _ := Dir(); got != "/home/u/.local/state/lys-shell" {
			t.Errorf("XDG_STATE_HOME %q: fallback = %q", ignored, got)
		}
	}
	t.Setenv("HOME", "")
	if _, err := Dir(); err == nil {
		t.Error("no HOME and no XDG_STATE_HOME resolved")
	}
}

func TestDailyFileRollsAndPrunes(t *testing.T) {
	dir := t.TempDir()
	// Stale files: nine older days of this prefix and one of another.
	for day := 1; day <= 9; day++ {
		name := filepath.Join(dir, "lys-shell.2026-01-0"+string(rune('0'+day))+".log")
		if err := os.WriteFile(name, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	other := filepath.Join(dir, "lys-shell-cli.2026-01-01.log")
	if err := os.WriteFile(other, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 9, 30, 23, 59, 0, 0, time.UTC)
	w := &dailyFile{dir: dir, prefix: identity.Name, now: func() time.Time { return now }}
	defer w.Close()
	if _, err := w.Write([]byte("one\n")); err != nil {
		t.Fatal(err)
	}
	now = now.Add(2 * time.Minute) // past midnight: a new file
	if _, err := w.Write([]byte("two\n")); err != nil {
		t.Fatal(err)
	}
	first, _ := os.ReadFile(filepath.Join(dir, "lys-shell.2026-09-30.log"))
	second, _ := os.ReadFile(filepath.Join(dir, "lys-shell.2026-10-01.log"))
	if string(first) != "one\n" || string(second) != "two\n" {
		t.Errorf("files = %q, %q", first, second)
	}
	entries, _ := os.ReadDir(dir)
	var ours []string
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "lys-shell.") {
			ours = append(ours, e.Name())
		}
	}
	if len(ours) != daysToKeep || !slices.Contains(ours, "lys-shell.2026-10-01.log") {
		t.Errorf("kept %v", ours)
	}
	if _, err := os.Stat(other); err != nil {
		t.Errorf("another prefix's log was pruned: %v", err)
	}
}

// unremovable makes prefix's log of day one no os.Remove takes away: a
// directory that is not empty.
func unremovable(t *testing.T, dir, prefix, day string) string {
	t.Helper()
	name := filepath.Join(dir, prefix+"."+day+".log")
	if err := os.MkdirAll(filepath.Join(name, "kept"), 0o700); err != nil {
		t.Fatal(err)
	}
	return name
}

func olderLogs(t *testing.T, dir, prefix string) {
	t.Helper()
	for day := 2; day <= daysToKeep+1; day++ {
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("%s.2026-01-%02d.log", prefix, day)), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestAnOldLogThatCannotBeRemovedIsHandedOnWithTheLineWritten(t *testing.T) {
	dir := t.TempDir()
	stuck := unremovable(t, dir, identity.Name, "2026-01-01")
	olderLogs(t, dir, identity.Name)
	w := &dailyFile{dir: dir, prefix: identity.Name, now: func() time.Time { return time.Date(2026, 9, 30, 12, 0, 0, 0, time.UTC) }}
	defer w.Close()
	n, err := w.Write([]byte("one\n"))
	if n != len("one\n") || !errors.Is(err, unix.ENOTEMPTY) || !strings.Contains(err.Error(), stuck) {
		t.Errorf("the first line of a day = %d, %v; want it written and the failure to remove %s", n, err, stuck)
	}
	if _, err := os.Stat(filepath.Join(dir, "lys-shell.2026-01-02.log")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the next old log was not pruned: %v", err)
	}
	if n, err := w.Write([]byte("two\n")); n != len("two\n") || err != nil {
		t.Errorf("the second line = %d, %v; want it written alone", n, err)
	}
	if body, _ := os.ReadFile(filepath.Join(dir, "lys-shell.2026-09-30.log")); string(body) != "one\ntwo\n" {
		t.Errorf("the log is %q", body)
	}
}

func TestAnOldLogThatCannotBeRemovedIsLogged(t *testing.T) {
	t.Setenv(xdg.StateHomeEnv, t.TempDir())
	logtest.Capture(t)
	dir, err := Dir()
	if err != nil {
		t.Fatal(err)
	}
	stuck := unremovable(t, dir, identity.Name, "2026-01-01")
	olderLogs(t, dir, identity.Name)
	var console bytes.Buffer
	closer, err := Setup(identity.Name, &console)
	if err != nil {
		t.Fatalf("an old log that stays keeps the shell from logging: %v", err)
	}
	defer closer.Close()
	log.Print("hello")
	files, _ := filepath.Glob(filepath.Join(dir, "lys-shell.*.log"))
	body, err := os.ReadFile(files[len(files)-1])
	if err != nil {
		t.Fatal(err)
	}
	for name, got := range map[string]string{"file": string(body), "console": console.String()} {
		if strings.Count(got, stuck) != 1 || !strings.Contains(got, "hello") {
			t.Errorf("the %s has %q, want %s named once and the line after it", name, got, stuck)
		}
	}
}

type failing struct{ err error }

func (f failing) Write([]byte) (int, error) { return 0, f.err }

func TestALineTheFileDoesNotTakeIsStillEchoedWithTheReason(t *testing.T) {
	var console, own bytes.Buffer
	out := &output{file: failing{unix.ENOSPC}, console: &console, own: log.New(&own, "", 0)}
	if n, err := out.Write([]byte("line\n")); n != len("line\n") || !errors.Is(err, unix.ENOSPC) {
		t.Errorf("Write = %d, %v; want the echo's length and why the file did not take it", n, err)
	}
	if console.String() != "line\n" || own.String() != unix.ENOSPC.Error()+"\n" {
		t.Errorf("echoed %q and logged %q", console.String(), own.String())
	}
}

func TestSetupRoutesTheStandardLogger(t *testing.T) {
	t.Setenv(xdg.StateHomeEnv, t.TempDir())
	logtest.Capture(t)
	var console bytes.Buffer
	closer, err := Setup(identity.Name, &console)
	if err != nil {
		t.Fatal(err)
	}
	log.Print("hello")
	_ = closer.Close()
	dir, _ := Dir()
	files, _ := filepath.Glob(filepath.Join(dir, "lys-shell.*.log"))
	if len(files) != 1 {
		t.Fatalf("files = %v", files)
	}
	body, _ := os.ReadFile(files[0])
	if !strings.Contains(string(body), "hello") || !strings.Contains(console.String(), "hello") {
		t.Errorf("file %q console %q", body, console.String())
	}

	// File-only (the CLI): nothing on the console.
	console.Reset()
	closer, err = Setup(identity.Name, nil)
	if err != nil {
		t.Fatal(err)
	}
	log.Print("quiet")
	_ = closer.Close()
	if console.Len() != 0 {
		t.Errorf("CLI logged to the console: %q", console.String())
	}
}

// lys-ui's warnings and errors reach lys-shell's log; its debug chatter does
// not.
func TestLibraryLogsWarningsToTheLog(t *testing.T) {
	logs := logtest.Capture(t)
	l := Library()
	l.Debug("bound an optional global")
	l.Info("chatter")
	l.Warn("optional protocol failed to bind")
	l.Error("compositor fatal protocol error")
	out := logs.String()
	for _, want := range []string{"optional protocol failed to bind", "compositor fatal protocol error"} {
		if !strings.Contains(out, want) {
			t.Errorf("log %q lacks %q", out, want)
		}
	}
	for _, unwanted := range []string{"bound an optional global", "chatter"} {
		if strings.Contains(out, unwanted) {
			t.Errorf("log %q carries the below-warning %q", out, unwanted)
		}
	}
}
