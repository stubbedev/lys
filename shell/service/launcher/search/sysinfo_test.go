package search

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/shell/service/sysinfo"
)

// writeTree writes files, by their paths under root.
func writeTree(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// machineFixture is a kernel whose CPU went from idle to half busy
// between the two readings Sample waits between, with 4 GiB of 16 used,
// up a day, two hours and three minutes, and one process of the user's.
func machineFixture(t *testing.T) (Machine, string) {
	t.Helper()
	proc := t.TempDir()
	writeTree(t, proc, map[string]string{
		"stat":    "cpu  0 0 0 100 0 0 0 0 0 0\n",
		"meminfo": "MemTotal:       16777216 kB\nMemFree: 1 kB\nMemAvailable:   12582912 kB\nSwapTotal: 0 kB\nSwapFree: 0 kB\n",
		"uptime":  "93780.50 1.00\n",
		"mounts":  "/dev/a / ext4 rw 0 0\n",
	})
	procs := t.TempDir()
	writeTree(t, procs, map[string]string{
		"4242/stat":    "4242 (firefox) S 1 2 3 4 5 6 7 8 9 10 11 12 13 14 15 16 17 18 987654 20 21",
		"4242/cmdline": "firefox\x00--new",
		"4242/statm":   "1000 2048 0 0 0 0 0",
	})
	m := Machine{Kernel: sysinfo.Mounted(proc, t.TempDir()), Disk: "/home/u", Sample: func() {
		writeTree(t, proc, map[string]string{"stat": "cpu  50 0 0 150 0 0 0 0 0 0\n"})
	}}
	return m, procs
}

func TestSystemAnswersItsWordsAndNothingElse(t *testing.T) {
	m, procs := machineFixture(t)
	s := NewSystemInfo(m, procs, nil)
	for _, q := range []string{"system", " CPU ", "memory", "ram", "disk", "uptime", "sysinfo", "System Info"} {
		if rows := s.Answer(q); len(rows) != 1 || rows[0].Title != shelllocale.T("launcher-sysinfo-title") {
			t.Errorf("%q: rows %+v", q, rows)
		}
	}
	for _, q := range []string{"sys", "systemd", "cpu usage", "", "firefox"} {
		if rows := s.Answer(q); len(rows) != 0 {
			t.Errorf("%q answered %+v", q, rows)
		}
	}
}

func TestTheSystemPreviewShowsTheLoadOnlyOnceSelected(t *testing.T) {
	m, procs := machineFixture(t)
	samples := 0
	sample := m.Sample
	m.Sample = func() {
		samples++
		sample()
	}
	row := NewSystemInfo(m, procs, nil).Answer("system")[0]
	if samples != 0 {
		t.Fatal("answering read the machine")
	}
	data, err := row.Preview.Load()
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	loader := shelllocale.Desktop()
	for _, want := range []string{
		shelllocale.T("launcher-sysinfo-cpu", i18n.Str("percent", loader.Decimal(50, 0))),
		shelllocale.T("launcher-sysinfo-memory", i18n.Str("used", loader.ByteSize(4<<30)), i18n.Str("capacity", loader.ByteSize(16<<30))),
		shelllocale.T("launcher-sysinfo-uptime", i18n.Str("time", shelllocale.T("launcher-sysinfo-uptime-value", i18n.Int("days", 1), i18n.Int("hours", 2), i18n.Int("minutes", 3)))),
		shelllocale.T("launcher-sysinfo-top", i18n.Str("processes", shelllocale.T("launcher-sysinfo-process", i18n.Str("name", "firefox"), i18n.Str("memory", loader.ByteSize(2048*uint64(os.Getpagesize())))))),
	} {
		if !strings.Contains(text, want) {
			t.Errorf("preview %q lacks %q", text, want)
		}
	}
	if !strings.Contains(text, "/") || samples != 1 {
		t.Errorf("preview %q after %d samples, want the root disk and one sample", text, samples)
	}
}

func TestAMachineWithNoCountersSaysSo(t *testing.T) {
	m := Machine{Kernel: sysinfo.Mounted(t.TempDir(), t.TempDir()), Disk: "/home/u", Sample: func() { t.Error("sampled a CPU it could not read") }}
	_, err := NewSystemInfo(m, t.TempDir(), nil).Answer("cpu")[0].Preview.Load()
	if !errors.Is(err, errNoCounters) {
		t.Errorf("err %v", err)
	}
}

func TestKillProcessListsTheProcesses(t *testing.T) {
	m, procs := machineFixture(t)
	level := &Level{Title: "processes"}
	s := NewSystemInfo(m, procs, func() *Level { return level })
	actions := s.Actions(s.Answer("cpu")[0])
	if len(actions) != 1 || actions[0].Title != shelllocale.T("launcher-action-kill-process") {
		t.Fatalf("actions %q", actionTitles(actions))
	}
	if push, ok := actions[0].Run(context.Background()).(Push); !ok || push.Level != level {
		t.Errorf("Kill Process: %#v", push)
	}
}

func TestTheSystemAnswerFollowsTheConfigAndItsMachine(t *testing.T) {
	cfg := config.DefaultsLauncher().Search
	cfg.Providers = []config.LauncherSearchProvider{config.SearchSystemInfo}
	m, _ := machineFixture(t)
	if got := len(NewRoot(cfg, config.DefaultsPower(), Deps{Getenv: os.Getenv, Now: time.Now, Machine: &m}, t.TempDir()).Providers); got != 1 {
		t.Errorf("providers %d with a machine", got)
	}
	if got := len(NewRoot(cfg, config.DefaultsPower(), Deps{Getenv: os.Getenv, Now: time.Now}, t.TempDir()).Providers); got != 0 {
		t.Errorf("providers %d without one", got)
	}
}
