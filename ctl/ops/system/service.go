package system

import (
	"context"
	"os"
	"time"

	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/shell/service/sysinfo"
)

type host struct {
	Name   string
	Uptime time.Duration
}

type machine interface {
	Host(context.Context) (host, error)
	CPU(context.Context) (CPU, error)
	Memory(context.Context) (Memory, error)
	Disks(context.Context) ([]Disk, error)
}

func onKernel() op.Service[machine] {
	return op.Service[machine]{
		Name: locale.Key("system-service"),
		Dial: func(context.Context) (machine, error) { return kernel{sysinfo.Linux()}, nil },
	}
}

type kernel struct{ counters sysinfo.Kernel }

func (k kernel) Host(context.Context) (host, error) {
	name, err := os.Hostname()
	if err != nil {
		return host{}, locale.Wrap(err, "system-error-hostname")
	}
	uptime, err := k.counters.Uptime()
	if err != nil {
		return host{}, locale.Wrap(err, "system-error-uptime")
	}
	return host{Name: name, Uptime: uptime}, nil
}

func (k kernel) CPU(ctx context.Context) (CPU, error) {
	now, err := k.counters.CPUNow(ctx, sysinfo.CPUConfig{Sensor: sysinfo.AutoSensor})
	if err != nil {
		return CPU{}, err
	}
	cpu := CPU{
		UsedPercent: now.UsagePercent, AverageFrequencyMHz: now.AvgFrequencyMHz,
		HighestFrequencyMHz: now.MaxFrequencyMHz, BusiestFrequencyMHz: now.BusiestCoreFreqMHz,
		Cores: make([]Core, len(now.Cores)),
	}
	if now.HasTemperature {
		cpu.TemperatureCelsius = &now.TemperatureC
	}
	for i, core := range now.Cores {
		cpu.Cores[i] = Core{UsedPercent: core.UsagePercent, FrequencyMHz: core.FrequencyMHz}
	}
	return cpu, nil
}

func (k kernel) Memory(context.Context) (Memory, error) {
	reader := k.counters.MemoryReader()
	defer reader.Close()
	now, err := reader.Read()
	if err != nil {
		return Memory{}, err
	}
	return Memory{
		TotalBytes: now.Total, UsedBytes: now.Used(), AvailableBytes: now.Available, UsedPercent: now.UsagePercent(),
		SwapTotalBytes: now.SwapTotal, SwapFreeBytes: now.SwapFree, SwapUsedPercent: now.SwapPercent(),
	}, nil
}

func (k kernel) Disks(context.Context) ([]Disk, error) {
	mounted := k.counters.Disks()
	disks := make([]Disk, len(mounted))
	for i, d := range mounted {
		disks[i] = Disk{
			MountPoint: d.MountPoint, Filesystem: d.Filesystem,
			TotalBytes: d.TotalBytes, UsedBytes: d.UsedBytes, AvailableBytes: d.AvailableBytes,
		}
	}
	return disks, nil
}
