package sleepcheck

import (
	"errors"
	"fmt"
	"io/fs"
	"math/bits"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/stubbedev/lys/lib/intconv"

	"github.com/stubbedev/lys/power/internal/supply"
	"github.com/stubbedev/lys/power/internal/sysfs"
)

const (
	lpitPath        = "devices/system/cpu/cpuidle/low_power_idle_system_residency_us"
	slpS0Path       = "kernel/debug/pmc_core/slp_s0_residency_usec"
	s0ixBlockPath   = "kernel/debug/pmc_core/s0ix_blocker"
	residenciesPath = "kernel/debug/pmc_core/substate_residencies"
	lpmStatusPath   = "kernel/debug/pmc_core/substate_status_registers"
	wakeupClassDir  = "class/wakeup"
	acpiGPEDir      = "firmware/acpi/interrupts"
	cpuidleDir      = "devices/system/cpu/cpuidle"
	cpuidleCPUDir   = "devices/system/cpu/cpu0/cpuidle"
)

// acpiGPECollective are the rows of the ACPI GPE listing that count every
// GPE rather than one: the block's total, the SCI they arrive on, and the
// fixed hardware's own line.
var acpiGPECollective = [...]string{"gpe_all", "sci", "sci_not", "ff_rt_clk"}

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
	if s.GPEs, err = p.gpes(); err != nil {
		return Snapshot{}, err
	}
	if s.Idle, err = p.idle(); err != nil {
		return Snapshot{}, err
	}
	if s.Substates, err = p.substates(); err != nil {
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
	mains, err := p.Supply.Mains()
	if err != nil {
		return false, nil, err
	}
	energy, known, err := battery.EnergyMicrowattHours()
	if err != nil || !known {
		return mains == supply.Unplugged, nil, err
	}
	return mains == supply.Unplugged, &energy, nil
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

func (p Probe) idle() (*Idle, error) {
	dir := filepath.Join(p.Sys, cpuidleDir)
	raw, err := os.ReadFile(filepath.Join(dir, "current_driver"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", filepath.Join(dir, "current_driver"), err)
	}
	states, err := os.ReadDir(filepath.Join(p.Sys, cpuidleCPUDir))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("reading %s: %w", filepath.Join(p.Sys, cpuidleCPUDir), err)
	}
	return &Idle{Driver: strings.TrimSpace(string(raw)), States: len(states)}, nil
}

func (p Probe) gpes() (map[string]uint64, error) {
	dir := filepath.Join(p.Sys, acpiGPEDir)
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", dir, err)
	}
	counts := make(map[string]uint64, len(entries))
	for _, e := range entries {
		name := e.Name()
		if !strings.HasPrefix(name, "gpe") || slices.Contains(acpiGPECollective[:], name) {
			continue
		}
		path := filepath.Join(dir, name)
		fields, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("reading %s: %w", path, err)
		}
		first := strings.Fields(string(fields))
		if len(first) == 0 {
			return nil, fmt.Errorf("reading %s: no count", path)
		}
		n, err := strconv.ParseUint(first[0], 10, 64)
		if err != nil {
			return nil, fmt.Errorf("parsing the count of %s %q: %w", path, first[0], err)
		}
		counts[name] = n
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

// substates reads the platform's S0ix substates: their residencies and the
// LPM status registers latched beside them, either of which a platform
// without low-power modes does not publish.
func (p Probe) substates() (*Substates, error) {
	residencyPath := filepath.Join(p.Sys, residenciesPath)
	residencies, err := os.ReadFile(residencyPath)
	if errors.Is(err, fs.ErrNotExist) {
		residencies = nil
	} else if err != nil {
		return nil, fmt.Errorf("reading %s: %w", residencyPath, err)
	}
	statusPath := filepath.Join(p.Sys, lpmStatusPath)
	status, err := os.ReadFile(statusPath)
	if errors.Is(err, fs.ErrNotExist) {
		status = nil
	} else if err != nil {
		return nil, fmt.Errorf("reading %s: %w", statusPath, err)
	}
	if residencies == nil && status == nil {
		return nil, nil
	}
	substates := &Substates{}
	if residencies != nil {
		if substates.Residency, err = ParseSubstateResidencies(string(residencies)); err != nil {
			return nil, fmt.Errorf("%s: %w", residencyPath, err)
		}
	}
	if status != nil {
		if substates.Latched, err = ParseSubstateStatusRegisters(string(status)); err != nil {
			return nil, fmt.Errorf("%s: %w", statusPath, err)
		}
	}
	return substates, nil
}

// substateNames are the S0ix substates Intel pmc_core publishes a
// residency for: S0i2's three and S0i3's five.
var substateNames = [...]string{"S0i2.0", "S0i2.1", "S0i2.2", "S0i3.0", "S0i3.1", "S0i3.2", "S0i3.3", "S0i3.4"}

// ParseSubstateResidencies reads Intel pmc_core's substate_residencies: a
// header, then a line per substate the platform publishes and the time it
// spent in it since boot, in µs.
func ParseSubstateResidencies(table string) (map[string]uint64, error) {
	residency := map[string]uint64{}
	header := false
	for line := range strings.Lines(table) {
		fields := strings.Fields(line)
		if !header {
			if !slices.Equal(fields, []string{"Substate", "Residency"}) {
				return nil, fmt.Errorf("%q is not a substate residency header", line)
			}
			header = true
			continue
		}
		if len(fields) != 2 {
			return nil, fmt.Errorf("the line %q is not a substate and its residency", line)
		}
		if !slices.Contains(substateNames[:], fields[0]) {
			return nil, fmt.Errorf("%q is not one of the substates %v", fields[0], substateNames)
		}
		if _, dup := residency[fields[0]]; dup {
			return nil, fmt.Errorf("%s is listed twice", fields[0])
		}
		micros, err := strconv.ParseUint(fields[1], 10, 64)
		if err != nil {
			return nil, fmt.Errorf("the residency of %s: %w", fields[0], err)
		}
		residency[fields[0]] = micros
	}
	if !header {
		return nil, errors.New("no substate is listed")
	}
	if len(residency) == 0 {
		return nil, errors.New("no substate is listed")
	}
	return residency, nil
}

// ParseSubstateStatusRegisters reads Intel pmc_core's
// substate_status_registers: for each latched LPM status register its
// value, then a line per element with the status bit the register holds
// for it.
func ParseSubstateStatusRegisters(table string) ([]LPMStatus, error) {
	var latched []LPMStatus
	var current *LPMStatus
	set := map[string]bool{}
	for line := range strings.Lines(table) {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		if len(fields) != 2 {
			return nil, fmt.Errorf("the line %q is not a register and its value or an element and its bit", line)
		}
		pmc, element, err := pmcElement(fields[0])
		if err != nil {
			return nil, err
		}
		if index, isRegister := strings.CutPrefix(element, "LPM_STATUS_"); isRegister {
			register, err := strconv.ParseUint(index, 10, 8)
			if err != nil {
				return nil, fmt.Errorf("the register of %q: %w", fields[0], err)
			}
			value, err := strconv.ParseUint(strings.TrimPrefix(fields[1], "0x"), 16, 32)
			if err != nil {
				return nil, fmt.Errorf("the value of %q: %w", fields[0], err)
			}
			latched = append(latched, LPMStatus{PMC: pmc, Index: uint8(register), Value: uint32(value)})
			current = &latched[len(latched)-1]
			set = map[string]bool{}
			continue
		}
		if current == nil || current.PMC != pmc {
			return nil, fmt.Errorf("%q is in no register", fields[0])
		}
		bit, err := strconv.ParseUint(fields[1], 10, 1)
		if err != nil {
			return nil, fmt.Errorf("the status of %s: %w", element, err)
		}
		if bit == 0 {
			continue
		}
		if set[element] {
			return nil, fmt.Errorf("%s is listed twice in PMC%d:LPM_STATUS_%d", element, pmc, current.Index)
		}
		set[element] = true
		current.Set = append(current.Set, element)
		if len(current.Set) > bits.OnesCount32(current.Value) {
			return nil, fmt.Errorf("PMC%d:LPM_STATUS_%d holds %d bits set and names %d elements set", pmc, current.Index, bits.OnesCount32(current.Value), len(current.Set))
		}
	}
	if len(latched) == 0 {
		return nil, errors.New("no LPM status register is listed")
	}
	return latched, nil
}

// pmcElement reads an element cell of Intel pmc_core's tables,
// PMC<index>:<element>, as the PMC it belongs to and the element.
func pmcElement(cell string) (uint8, string, error) {
	pmc, element, ok := strings.Cut(cell, ":")
	index, isPMC := strings.CutPrefix(pmc, "PMC")
	element = strings.TrimSuffix(element, ":")
	if !ok || !isPMC || element == "" {
		return 0, "", fmt.Errorf("%q is not PMC<index>:<element>", cell)
	}
	n, err := strconv.ParseUint(index, 10, 8)
	if err != nil {
		return 0, "", fmt.Errorf("the PMC of %q: %w", cell, err)
	}
	return uint8(n), element, nil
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
	pmc, element, err := pmcElement(cell)
	if err != nil || pmc == 0 {
		return element, err
	}
	return fmt.Sprintf("pmc%d/%s", pmc, element), nil
}
