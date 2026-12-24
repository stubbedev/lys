// Package sysinfo reads the kernel's own counters: /proc/stat for CPU
// time, /proc/meminfo for memory, /proc/uptime for how long it has run,
// and statfs for storage.
package sysinfo

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/stubbedev/lys/lib/kernfs"
)

// Kernel is where the counters are read: the procfs and sysfs mounts,
// and how a mounted filesystem's size is asked for.
type Kernel struct {
	proc, sys string
	statfs    func(path string) (total, available uint64, ok bool)
}

// Linux is the running kernel's procfs and sysfs.
func Linux() Kernel { return Mounted(kernfs.Proc, kernfs.Sys) }

// Mounted is the kernel whose procfs and sysfs are mounted at proc and
// sys.
func Mounted(proc, sys string) Kernel { return Kernel{proc: proc, sys: sys, statfs: statfs} }

// Memory is one /proc/meminfo snapshot, in bytes.
type Memory struct {
	Total     uint64
	Available uint64
	SwapTotal uint64
	SwapFree  uint64
}

// memFields are the meminfo lines Memory holds.
var memFields = [...]struct {
	name  string
	field func(*Memory) *uint64
}{
	{"MemTotal", func(m *Memory) *uint64 { return &m.Total }},
	{"MemAvailable", func(m *Memory) *uint64 { return &m.Available }},
	{"SwapTotal", func(m *Memory) *uint64 { return &m.SwapTotal }},
	{"SwapFree", func(m *Memory) *uint64 { return &m.SwapFree }},
}

// MemoryReader polls the meminfo totals through a kept descriptor.
type MemoryReader struct{ file keptFile }

// MemoryReader polls the kernel's meminfo.
func (k Kernel) MemoryReader() *MemoryReader {
	return &MemoryReader{file: keptFile{path: filepath.Join(k.proc, "meminfo")}}
}

// Close releases the descriptor; a later Read opens it again.
func (r *MemoryReader) Close() { r.file.Close() }

// meminfoLast is the last line Read needs; the rest is not read.
var meminfoLast = []byte("\nSwapFree:")

// Read parses the totals in place; a missing line is an error, not a
// zero.
func (r *MemoryReader) Read() (Memory, error) {
	content, err := r.file.read(meminfoLast)
	if err != nil {
		return Memory{}, err
	}
	var mem Memory
	var seen [len(memFields)]bool
	for data := content; len(data) > 0; {
		var line []byte
		line, data, _ = bytes.Cut(data, []byte{'\n'})
		name, rest, found := bytes.Cut(line, []byte{':'})
		if !found {
			continue
		}
		for i := range memFields {
			if string(name) != memFields[i].name {
				continue
			}
			field, _ := nextField(rest)
			if len(field) == 0 {
				break
			}
			kb, err := parseDecimal(field)
			if err != nil {
				return Memory{}, fmt.Errorf("sysinfo: meminfo %s: %w", memFields[i].name, err)
			}
			*memFields[i].field(&mem) = kb * 1024
			seen[i] = true
			break
		}
	}
	for i := range memFields {
		if !seen[i] {
			return Memory{}, fmt.Errorf("sysinfo: meminfo misses %s", memFields[i].name)
		}
	}
	return mem, nil
}

// Used returns total minus available (sysinfo's definition).
func (m Memory) Used() uint64 { return m.Total - m.Available }

// UsagePercent maps used onto 0..100.
func (m Memory) UsagePercent() float64 {
	if m.Total == 0 {
		return 0
	}
	return float64(m.Used()) / float64(m.Total) * 100
}

// SwapPercent maps swap usage onto 0..100.
func (m Memory) SwapPercent() float64 {
	if m.SwapTotal == 0 {
		return 0
	}
	return float64(m.SwapTotal-m.SwapFree) / float64(m.SwapTotal) * 100
}

// GiB renders a byte count in GiB with one decimal.
func GiB(bytes uint64) string {
	const gib = 1024.0 * 1024.0 * 1024.0
	return strconv.FormatFloat(float64(bytes)/gib, 'f', 1, 64)
}

// Uptime is how long the kernel has run, /proc/uptime's first field.
func (k Kernel) Uptime() (time.Duration, error) {
	path := filepath.Join(k.proc, "uptime")
	data, err := os.ReadFile(path) //nolint:gosec // under the procfs mount
	if err != nil {
		return 0, err
	}
	first, _, _ := bytes.Cut(bytes.TrimSpace(data), []byte(" "))
	seconds, err := strconv.ParseFloat(string(first), 64)
	if err != nil || seconds < 0 {
		return 0, fmt.Errorf("%s: no uptime in %q", path, data)
	}
	return time.Duration(seconds * float64(time.Second)), nil
}
