package groups

import (
	"context"
	"encoding/json"
	"time"

	"github.com/stubbedev/lys/mcp"
	"github.com/stubbedev/lys/shell/service/sysinfo"
)

type SystemMemory struct {
	Total       uint64  `json:"total"`
	Available   uint64  `json:"available"`
	Used        uint64  `json:"used"`
	SwapTotal   uint64  `json:"swap_total"`
	SwapFree    uint64  `json:"swap_free"`
	Usage       float64 `json:"usage_percent"`
	SwapPercent float64 `json:"swap_percent"`
}

type SystemDisk struct {
	MountPoint     string `json:"mount_point"`
	Filesystem     string `json:"filesystem"`
	TotalBytes     uint64 `json:"total_bytes"`
	AvailableBytes uint64 `json:"available_bytes"`
	UsedBytes      uint64 `json:"used_bytes"`
}

type SystemCore struct {
	UsagePercent float32 `json:"usage_percent"`
	FrequencyMHz uint64  `json:"frequency_mhz,omitempty"`
}

type SystemCPU struct {
	UsagePercent       float32      `json:"usage_percent"`
	AvgFrequencyMHz    uint64       `json:"avg_frequency_mhz,omitempty"`
	MaxFrequencyMHz    uint64       `json:"max_frequency_mhz,omitempty"`
	BusiestCoreFreqMHz uint64       `json:"busiest_core_freq_mhz,omitempty"`
	TemperatureC       float32      `json:"temperature_c,omitempty"`
	HasTemperature     bool         `json:"has_temperature"`
	Cores              []SystemCore `json:"cores,omitempty"`
}

type SystemSummary struct {
	Hostname      string       `json:"hostname"`
	UptimeSeconds int64        `json:"uptime_seconds"`
	Memory        SystemMemory `json:"memory"`
	Disks         []SystemDisk `json:"disks"`
}

type SystemService interface {
	Hostname(context.Context) (string, error)
	Uptime(context.Context) (time.Duration, error)
	Memory(context.Context) (sysinfo.Memory, error)
	CPU(context.Context) (sysinfo.CPU, error)
	Disks(context.Context) ([]sysinfo.Disk, error)
}

type SystemGroup struct {
	svc SystemService
}

func NewSystemGroup(svc SystemService) *SystemGroup { return &SystemGroup{svc: svc} }

func (g *SystemGroup) Name() string              { return "system" }
func (g *SystemGroup) Resources() []mcp.Resource { return nil }

func systemMemory(m sysinfo.Memory) SystemMemory {
	return SystemMemory{
		Total: m.Total, Available: m.Available, Used: m.Used(),
		SwapTotal: m.SwapTotal, SwapFree: m.SwapFree,
		Usage: m.UsagePercent(), SwapPercent: m.SwapPercent(),
	}
}

func systemDisks(disks []sysinfo.Disk) []SystemDisk {
	out := make([]SystemDisk, len(disks))
	for i, d := range disks {
		out[i] = SystemDisk{
			MountPoint: d.MountPoint, Filesystem: d.Filesystem,
			TotalBytes: d.TotalBytes, AvailableBytes: d.AvailableBytes, UsedBytes: d.UsedBytes,
		}
	}
	return out
}

func systemCPU(c sysinfo.CPU) SystemCPU {
	out := SystemCPU{
		UsagePercent: c.UsagePercent, AvgFrequencyMHz: c.AvgFrequencyMHz,
		MaxFrequencyMHz: c.MaxFrequencyMHz, BusiestCoreFreqMHz: c.BusiestCoreFreqMHz,
		TemperatureC: c.TemperatureC, HasTemperature: c.HasTemperature,
	}
	for _, core := range c.Cores {
		out.Cores = append(out.Cores, SystemCore{UsagePercent: core.UsagePercent, FrequencyMHz: core.FrequencyMHz})
	}
	return out
}

func (g *SystemGroup) Tools() []mcp.Tool {
	return []mcp.Tool{
		{
			Name: "system.info", Description: "Read hostname, uptime, memory and mounted disks.",
			Effect:      mcp.EffectRead,
			InputSchema: mcp.Schema(map[string]any{}),
			Call: func(ctx context.Context, _ json.RawMessage) (mcp.Result, error) {
				host, err := g.svc.Hostname(ctx)
				if err != nil {
					return mcp.Result{}, err
				}
				uptime, err := g.svc.Uptime(ctx)
				if err != nil {
					return mcp.Result{}, err
				}
				mem, err := g.svc.Memory(ctx)
				if err != nil {
					return mcp.Result{}, err
				}
				disks, err := g.svc.Disks(ctx)
				if err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: SystemSummary{
					Hostname: host, UptimeSeconds: int64(uptime / time.Second),
					Memory: systemMemory(mem), Disks: systemDisks(disks),
				}}, nil
			},
		},
		{
			Name: "system.cpu", Description: "Read CPU usage, frequencies, temperature and per-core load.",
			Effect:      mcp.EffectRead,
			InputSchema: mcp.Schema(map[string]any{}),
			Call: func(ctx context.Context, _ json.RawMessage) (mcp.Result, error) {
				cpu, err := g.svc.CPU(ctx)
				if err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: systemCPU(cpu)}, nil
			},
		},
		{
			Name: "system.memory", Description: "Read memory and swap usage.",
			Effect:      mcp.EffectRead,
			InputSchema: mcp.Schema(map[string]any{}),
			Call: func(ctx context.Context, _ json.RawMessage) (mcp.Result, error) {
				mem, err := g.svc.Memory(ctx)
				if err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: systemMemory(mem)}, nil
			},
		},
		{
			Name: "system.disks", Description: "List mounted filesystems with their capacity.",
			Effect:      mcp.EffectRead,
			InputSchema: mcp.Schema(map[string]any{}),
			Call: func(ctx context.Context, _ json.RawMessage) (mcp.Result, error) {
				disks, err := g.svc.Disks(ctx)
				if err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: systemDisks(disks)}, nil
			},
		},
	}
}
