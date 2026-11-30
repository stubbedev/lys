package sleepcheck

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/stubbedev/lys/lib/intconv"

	"github.com/stubbedev/lys/power/internal/supply"
	"github.com/stubbedev/lys/power/internal/sysfs"
)

const (
	lpitPath       = "devices/system/cpu/cpuidle/low_power_idle_system_residency_us"
	slpS0Path      = "kernel/debug/pmc_core/slp_s0_residency_usec"
	s0ixBlockPath  = "kernel/debug/pmc_core/s0ix_blocker"
	wakeupClassDir = "class/wakeup"
)

var counterPaths = [...]struct {
	counter Counter
	path    string
}{
	{CounterLPIT, lpitPath},
	{CounterSLPS0, slpS0Path},
}

// Probe reads snapshots from the sysfs mounted at Sys, debugfs at its
// kernel/debug, the kernel log at Kmsg, and the power supplies of Supply.
type Probe struct {
	Sys    string
	Kmsg   string
	Supply supply.Supply
}

// Snapshot reads the machine as it is at at.
func (p Probe) Snapshot(at time.Time) (Snapshot, error) {
	s := Snapshot{At: at}
	var err error
	if s.Residency, err = p.residency(); err != nil {
		return Snapshot{}, err
	}
	if s.OnBattery, s.Energy, err = p.battery(); err != nil {
		return Snapshot{}, err
	}
	if s.Wakeups, err = p.wakeups(); err != nil {
		return Snapshot{}, err
	}
	if s.S0ixBlocks, err = p.s0ixBlocks(); err != nil {
		return Snapshot{}, err
	}
	if s.S0ixBlocks != nil {
		return s, nil
	}
	if s.S0ixFailures, err = p.s0ixFailures(); err != nil {
		return Snapshot{}, err
	}
	return s, nil
}

func (p Probe) residency() (*Residency, error) {
	for _, c := range counterPaths {
		n, err := sysfs.ReadUint(filepath.Join(p.Sys, c.path))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		return &Residency{Counter: c.counter, Micros: n}, nil
	}
	return nil, nil
}

func (p Probe) battery() (bool, *uint64, error) {
	battery, err := p.Supply.Battery()
	if err != nil || battery == nil {
		return false, nil, err
	}
	onAC, err := p.Supply.OnAC()
	if err != nil {
		return false, nil, err
	}
	energy, known, err := battery.EnergyMicrowattHours()
	if err != nil || !known {
		return !onAC, nil, err
	}
	return !onAC, &energy, nil
}

func (p Probe) wakeups() (map[string]uint64, error) {
	dir := filepath.Join(p.Sys, wakeupClassDir)
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]uint64{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", dir, err)
	}
	counts := make(map[string]uint64, len(entries))
	for _, e := range entries {
		source := filepath.Join(dir, e.Name())
		name, err := os.ReadFile(filepath.Join(source, "name"))
		if err != nil {
			return nil, fmt.Errorf("reading the name of %s: %w", source, err)
		}
		n, err := sysfs.ReadUint(filepath.Join(source, "wakeup_count"))
		if err != nil {
			return nil, err
		}
		counts[strings.TrimSpace(string(name))] += n
	}
	return counts, nil
}

func (p Probe) s0ixBlocks() (map[string]uint64, error) {
	path := filepath.Join(p.Sys, s0ixBlockPath)
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", path, err)
	}
	blocks, err := ParseS0ixBlocks(string(raw))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return blocks, nil
}

// ParseS0ixBlocks reads Intel pmc_core's s0ix_blocker: a line per
// element, PMC<index>:<element> and the times the element kept the
// platform out of S0ix since boot, which the kernel prints as a signed
// 32-bit number of an unsigned counter. An element of the primary PMC is
// named as is, one of another PMC as pmc<index>/<element>.
func ParseS0ixBlocks(table string) (map[string]uint64, error) {
	blocks := map[string]uint64{}
	for line := range strings.Lines(table) {
		fields := strings.Fields(line)
		if len(fields) != 2 {
			return nil, fmt.Errorf("line %q is not PMC<index>:<element> and a count", line)
		}
		element, err := s0ixElement(fields[0])
		if err != nil {
			return nil, err
		}
		times, err := strconv.ParseInt(fields[1], 10, 32)
		if err != nil {
			return nil, fmt.Errorf("the count of %s: %w", element, err)
		}
		if _, dup := blocks[element]; dup {
			return nil, fmt.Errorf("%s is listed twice", element)
		}
		blocks[element] = uint64(intconv.Uint32Bits(intconv.Must[int32](times)))
	}
	return blocks, nil
}

func s0ixElement(cell string) (string, error) {
	pmc, name, ok := strings.Cut(cell, ":")
	index, isPMC := strings.CutPrefix(pmc, "PMC")
	if !ok || !isPMC || name == "" {
		return "", fmt.Errorf("%q is not PMC<index>:<element>", cell)
	}
	n, err := strconv.ParseUint(index, 10, 8)
	if err != nil {
		return "", fmt.Errorf("the PMC of %q: %w", cell, err)
	}
	if n == 0 {
		return name, nil
	}
	return fmt.Sprintf("pmc%d/%s", n, name), nil
}
