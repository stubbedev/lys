// Package system is the operations on the machine: how long it has run,
// and how much of its processor, memory and disks is in use.
package system

import (
	"context"
	"strconv"
	"time"

	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
)

func Noun() op.Noun { return noun(onKernel()) }

func noun(on op.Service[machine]) op.Noun {
	return op.Noun{
		Name:    "system",
		Area:    op.System,
		Summary: locale.Key("system-summary"),
		Declare: func() []op.Operation { return []op.Operation{status(on), cpu(on), memory(on), disks(on)} },
	}
}

type Status struct {
	Hostname      string `json:"hostname"`
	UptimeSeconds int64  `json:"uptime_seconds"`
	Memory        Memory `json:"memory"`
	Disks         []Disk `json:"disks"`
}

var statusFields = op.Fields[Status]{
	{Label: "system-label-host", Value: func(s Status) op.Value { return op.Text(s.Hostname) }},
	{Label: "system-label-uptime", Value: func(s Status) op.Value { return op.Duration(time.Duration(s.UptimeSeconds) * time.Second) }},
}

func (s Status) view() op.Document {
	document := append(statusFields.Record(s), s.Memory.view()...)
	return append(document, diskTable(s.Disks)...)
}

func status(on op.Service[machine]) op.Operation {
	return op.New(on, op.Spec[machine, op.None, Status]{
		Verb: "status", Effect: op.Read, Public: true,
		Summary: locale.Key("system-status"),
		Run: func(ctx context.Context, m machine, _ op.None) (Status, error) {
			host, err := m.Host(ctx)
			if err != nil {
				return Status{}, err
			}
			memory, err := m.Memory(ctx)
			if err != nil {
				return Status{}, err
			}
			disks, err := m.Disks(ctx)
			return Status{
				Hostname: host.Name, UptimeSeconds: int64(host.Uptime / time.Second),
				Memory: memory, Disks: disks,
			}, err
		},
		View: Status.view,
	})
}

type Core struct {
	UsedPercent  float32 `json:"used_percent"`
	FrequencyMHz uint64  `json:"frequency_mhz,omitzero"`
}

type CPU struct {
	UsedPercent         float32  `json:"used_percent"`
	AverageFrequencyMHz uint64   `json:"average_frequency_mhz,omitzero"`
	HighestFrequencyMHz uint64   `json:"highest_frequency_mhz,omitzero"`
	BusiestFrequencyMHz uint64   `json:"busiest_frequency_mhz,omitzero"`
	TemperatureCelsius  *float32 `json:"temperature_celsius,omitempty"`
	Cores               []Core   `json:"cores"`
}

var cpuFields = op.Fields[CPU]{
	{Label: "ctl-label-used", Value: func(c CPU) op.Value { return op.Percent(float64(c.UsedPercent)) }},
	{Label: "system-label-temperature", Value: func(c CPU) op.Value { return celsius(c.TemperatureCelsius) }},
	{Label: "system-label-average", Value: func(c CPU) op.Value { return megahertz(c.AverageFrequencyMHz) }},
	{Label: "system-label-highest", Value: func(c CPU) op.Value { return megahertz(c.HighestFrequencyMHz) }},
	{Label: "system-label-busiest-core", Value: func(c CPU) op.Value { return megahertz(c.BusiestFrequencyMHz) }},
}

type numberedCore struct {
	Core

	number int
}

var coreFields = op.Fields[numberedCore]{
	{Label: "system-label-core", Value: func(c numberedCore) op.Value { return op.Count(c.number) }},
	{Label: "ctl-label-used", Value: func(c numberedCore) op.Value { return op.Percent(float64(c.UsedPercent)) }},
	{Label: "system-label-frequency", Value: func(c numberedCore) op.Value { return megahertz(c.FrequencyMHz) }},
}

func (c CPU) view() op.Document {
	cores := make([]numberedCore, len(c.Cores))
	for i, core := range c.Cores {
		cores[i] = numberedCore{Core: core, number: i}
	}
	return append(cpuFields.Record(c), coreFields.Table(nil, nil)(cores)...)
}

func celsius(degrees *float32) op.Value {
	if degrees == nil {
		return op.Value{}
	}
	return op.Value{Text: strconv.FormatFloat(float64(*degrees), 'f', 0, 32) + " °C", Number: true}
}

func megahertz(frequency uint64) op.Value {
	return op.If(frequency != 0, op.Value{Text: strconv.FormatUint(frequency, 10) + " MHz", Number: true})
}

func cpu(on op.Service[machine]) op.Operation {
	return op.New(on, op.Spec[machine, op.None, CPU]{
		Verb: "cpu", Effect: op.Read, Public: true,
		Summary: locale.Key("system-cpu"),
		Run:     func(ctx context.Context, m machine, _ op.None) (CPU, error) { return m.CPU(ctx) },
		View:    CPU.view,
	})
}

type Memory struct {
	TotalBytes      uint64  `json:"total_bytes"`
	UsedBytes       uint64  `json:"used_bytes"`
	AvailableBytes  uint64  `json:"available_bytes"`
	UsedPercent     float64 `json:"used_percent"`
	SwapTotalBytes  uint64  `json:"swap_total_bytes"`
	SwapFreeBytes   uint64  `json:"swap_free_bytes"`
	SwapUsedPercent float64 `json:"swap_used_percent"`
}

type share struct {
	name             locale.Key
	total, available uint64
	used             float64
}

var shareFields = op.Fields[share]{
	{Label: "system-label-memory", Value: func(s share) op.Value { return op.Message(s.name) }},
	{Label: "ctl-label-used", Value: func(s share) op.Value { return op.Percent(s.used).In(fullness(s.used)) }},
	{Label: "ctl-label-available", Value: func(s share) op.Value { return op.Bytes(s.available) }},
	{Label: "ctl-label-total", Value: func(s share) op.Value { return op.Bytes(s.total) }},
}

func (m Memory) view() op.Document {
	shares := []share{{name: "system-ram", total: m.TotalBytes, available: m.AvailableBytes, used: m.UsedPercent}}
	if m.SwapTotalBytes > 0 {
		shares = append(shares, share{name: "system-swap", total: m.SwapTotalBytes, available: m.SwapFreeBytes, used: m.SwapUsedPercent})
	}
	return shareFields.Table(nil, nil)(shares)
}

func fullness(percent float64) op.Tone {
	const nearlyFull = 90
	if percent >= nearlyFull {
		return op.Bad
	}
	return op.Plain
}

func memory(on op.Service[machine]) op.Operation {
	return op.New(on, op.Spec[machine, op.None, Memory]{
		Verb: "memory", Effect: op.Read, Public: true,
		Summary: locale.Key("system-memory"),
		Run:     func(ctx context.Context, m machine, _ op.None) (Memory, error) { return m.Memory(ctx) },
		View:    Memory.view,
	})
}

type Disk struct {
	MountPoint     string `json:"mount_point"`
	Filesystem     string `json:"filesystem"`
	TotalBytes     uint64 `json:"total_bytes"`
	UsedBytes      uint64 `json:"used_bytes"`
	AvailableBytes uint64 `json:"available_bytes"`
}

func (d Disk) usedPercent() float64 { return float64(d.UsedBytes) / float64(d.TotalBytes) * 100 }

var diskFields = op.Fields[Disk]{
	{Label: "system-label-mounted-at", Value: func(d Disk) op.Value { return op.Text(d.MountPoint) }},
	{Label: "ctl-label-used", Value: func(d Disk) op.Value { return op.Percent(d.usedPercent()).In(fullness(d.usedPercent())) }},
	{Label: "ctl-label-available", Value: func(d Disk) op.Value { return op.Bytes(d.AvailableBytes) }},
	{Label: "ctl-label-total", Value: func(d Disk) op.Value { return op.Bytes(d.TotalBytes) }},
	{Label: "system-label-filesystem", Value: func(d Disk) op.Value { return op.Text(d.Filesystem).In(op.Muted) }},
}

func diskTable(disks []Disk) op.Document {
	return diskFields.Table(locale.Key("system-disks-empty"), nil)(disks)
}

func disks(on op.Service[machine]) op.Operation {
	return op.New(on, op.Spec[machine, op.None, []Disk]{
		Verb: "disks", Effect: op.Read, Public: true,
		Summary: locale.Key("system-disks"),
		Run:     func(ctx context.Context, m machine, _ op.None) ([]Disk, error) { return m.Disks(ctx) },
		View:    diskTable,
	})
}
