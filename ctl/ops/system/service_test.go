package system

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stubbedev/lys/lib/kernfs"
	"github.com/stubbedev/lys/shell/service/sysinfo"
)

func writeTree(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, body := range files {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestTheKernelsCounters(t *testing.T) {
	proc := writeTree(t, map[string]string{
		"stat":    "cpu  0 0 0 100 0 0 0 0 0 0\ncpu0 0 0 0 100 0 0 0 0 0 0\n",
		"meminfo": "MemTotal: 1000 kB\nMemAvailable: 250 kB\nSwapTotal: 400 kB\nSwapFree: 100 kB\n",
		"uptime":  "93780.50 1.00\n",
		"mounts":  "/dev/a / ext4 rw 0 0\nproc /proc proc rw 0 0\n",
	})
	hwmon0 := kernfs.ClassDir + "/" + kernfs.HWMon + "/hwmon0"
	sys := writeTree(t, map[string]string{
		"devices/system/cpu/cpu0/cpufreq/scaling_cur_freq": "3400000\n",
		hwmon0 + "/name":        "k10temp\n",
		hwmon0 + "/temp1_label": "Tctl\n",
		hwmon0 + "/temp1_input": "45000\n",
	})
	k := kernel{sysinfo.Mounted(proc, sys)}

	if got, err := k.Host(t.Context()); err != nil || got.Name == "" || got.Uptime != 93780500*time.Millisecond {
		t.Errorf("host: got %+v, %v", got, err)
	}
	memory := Memory{
		TotalBytes: 1000 << 10, UsedBytes: 750 << 10, AvailableBytes: 250 << 10, UsedPercent: 75,
		SwapTotalBytes: 400 << 10, SwapFreeBytes: 100 << 10, SwapUsedPercent: 75,
	}
	if got, err := k.Memory(t.Context()); err != nil || got != memory {
		t.Errorf("memory: got %+v, %v; want %+v", got, err, memory)
	}
	if got, err := k.Disks(t.Context()); err != nil || len(got) != 1 || got[0].MountPoint != "/" || got[0].TotalBytes == 0 {
		t.Errorf("disks: got %+v, %v", got, err)
	}
	synctest.Test(t, func(t *testing.T) {
		time.AfterFunc(sysinfo.SampleSpan/2, func() {
			if err := os.WriteFile(filepath.Join(proc, "stat"), []byte("cpu  50 0 0 150 0 0 0 0 0 0\ncpu0 50 0 0 150 0 0 0 0 0 0\n"), 0o600); err != nil {
				t.Error(err)
			}
		})
		warm := float32(45)
		want := CPU{
			UsedPercent: 50, AverageFrequencyMHz: 3400, HighestFrequencyMHz: 3400, BusiestFrequencyMHz: 3400,
			TemperatureCelsius: &warm, Cores: []Core{{UsedPercent: 50, FrequencyMHz: 3400}},
		}
		if got, err := k.CPU(t.Context()); err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("cpu: got %+v, %v; want %+v", got, err, want)
		}
	})
}

func TestCountersThatAreNotThereAreAnError(t *testing.T) {
	k := kernel{sysinfo.Mounted(t.TempDir(), t.TempDir())}
	if _, err := k.Host(t.Context()); err == nil {
		t.Error("an uptime was read from nothing")
	}
	if _, err := k.Memory(t.Context()); err == nil {
		t.Error("a memory was read from nothing")
	}
	if _, err := k.CPU(t.Context()); err == nil {
		t.Error("a processor was read from nothing")
	}
}
