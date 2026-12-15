package groups

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stubbedev/lys/mcp"
	"github.com/stubbedev/lys/shell/service/sysinfo"
)

type fakeSystem struct {
	hostname string
	uptime   time.Duration
	memory   sysinfo.Memory
	cpu      sysinfo.CPU
	disks    []sysinfo.Disk
	err      error
}

func (f *fakeSystem) Hostname(context.Context) (string, error) { return f.hostname, f.err }
func (f *fakeSystem) Uptime(context.Context) (time.Duration, error) {
	return f.uptime, f.err
}
func (f *fakeSystem) Memory(context.Context) (sysinfo.Memory, error) { return f.memory, f.err }
func (f *fakeSystem) CPU(context.Context) (sysinfo.CPU, error)       { return f.cpu, f.err }
func (f *fakeSystem) Disks(context.Context) ([]sysinfo.Disk, error)  { return f.disks, f.err }

func systemFixture() *fakeSystem {
	return &fakeSystem{
		hostname: "desk",
		uptime:   2*time.Hour + 30*time.Minute,
		memory:   sysinfo.Memory{Total: 16 << 30, Available: 4 << 30, SwapTotal: 2 << 30, SwapFree: 1 << 30},
		cpu: sysinfo.CPU{
			UsagePercent: 25, AvgFrequencyMHz: 3200, MaxFrequencyMHz: 4500,
			TemperatureC: 45, HasTemperature: true,
			Cores: []sysinfo.Core{{UsagePercent: 10, FrequencyMHz: 3000}, {UsagePercent: 40, FrequencyMHz: 3400}},
		},
		disks: []sysinfo.Disk{{MountPoint: "/", Filesystem: "ext4", TotalBytes: 1000, AvailableBytes: 250, UsedBytes: 750}},
	}
}

func TestSystemInfoCPUAndDisks(t *testing.T) {
	g := NewSystemGroup(systemFixture())
	res, err := callTool(t, g, mcp.DefaultSettings(), nil, "system.info", "")
	if err != nil {
		t.Fatal(err)
	}
	info := res.Data.(SystemSummary)
	if info.Hostname != "desk" || info.UptimeSeconds != 9000 || info.Memory.Used != 12<<30 || len(info.Disks) != 1 || info.Disks[0].MountPoint != "/" {
		t.Fatalf("info = %+v", info)
	}
	res, err = callTool(t, g, mcp.DefaultSettings(), nil, "system.cpu", "")
	if err != nil {
		t.Fatal(err)
	}
	cpu := res.Data.(SystemCPU)
	if cpu.UsagePercent != 25 || cpu.AvgFrequencyMHz != 3200 || !cpu.HasTemperature || len(cpu.Cores) != 2 {
		t.Fatalf("cpu = %+v", cpu)
	}
	res, err = callTool(t, g, mcp.DefaultSettings(), nil, "system.memory", "")
	if err != nil {
		t.Fatal(err)
	}
	mem := res.Data.(SystemMemory)
	if mem.Used != 12<<30 || mem.Usage != 75 || mem.SwapPercent != 50 {
		t.Fatalf("memory = %+v", mem)
	}
	res, err = callTool(t, g, mcp.DefaultSettings(), nil, "system.disks", "")
	if err != nil {
		t.Fatal(err)
	}
	if disks := res.Data.([]SystemDisk); len(disks) != 1 || disks[0].UsedBytes != 750 {
		t.Fatalf("disks = %+v", disks)
	}
}

func TestSystemErrorsFromMissingCounters(t *testing.T) {
	sentinel := errors.New("proc is not mounted")
	g := NewSystemGroup(&fakeSystem{err: sentinel})
	for _, tool := range []string{"system.info", "system.cpu", "system.memory", "system.disks"} {
		if _, err := callTool(t, g, mcp.DefaultSettings(), nil, tool, ""); !errors.Is(err, sentinel) {
			t.Errorf("%s error = %v, want %v", tool, err, sentinel)
		}
	}
}
