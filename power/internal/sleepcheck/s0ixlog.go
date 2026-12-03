package sleepcheck

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"

	"github.com/stubbedev/lys/power/internal/sysfs"
)

const (
	substatesPath  = "kernel/debug/pmc_core/substate_requirements"
	s0ixWarnParam  = "module/intel_pmc_core/parameters/warn_on_s0ix_failures"
	kmsgRecordMax  = 8192
	pmcCoreDriver  = "intel_pmc_core "
	s0ixFailedText = "CPU did not enter "
	s0ixState      = "SLP_S0"
	cstateCounter  = "Prev "
	mainPMCElement = "PMC0:"
)

// S0ixFailure is one failed S0ix attempt pmc_core logged as the platform
// resumed, with warn_on_s0ix_failures set: Seq is the sequence number of
// its "CPU did not enter SLP_S0!!!" record, and Blockers are the required
// elements of the primary PMC the LPM status lines after it read 0 for,
// in their order. When the CPU never reached its deepest package C-state
// pmc_core logs "CPU did not enter Package C10!!!" instead, and that
// C-state is the blocker, unless every count the verdict prints beside it
// reads 0: then the counters say nothing about this sleep and it names no
// blocker. Other PMCs' lines are not read: 6.18 prints them with the
// primary PMC's register offset and element names.
type S0ixFailure struct {
	Seq      uint64
	Blockers []string
}

// LogS0ixFailures has pmc_core log each failed S0ix attempt as the
// platform resumes, where that log is the only record of what blocked
// it: the platform names its required elements in substate_requirements
// and counts no blocks in s0ix_blocker. Elsewhere it changes nothing.
func (p Probe) LogS0ixFailures() error {
	for _, c := range [...]struct {
		path string
		want bool
	}{{s0ixBlockPath, false}, {substatesPath, true}} {
		path := filepath.Join(p.Sys, c.path)
		_, err := os.Stat(path)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("looking for %s: %w", path, err)
		}
		if (err == nil) != c.want {
			return nil
		}
	}
	err := sysfs.Write(filepath.Join(p.Sys, s0ixWarnParam), "Y")
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

func (p Probe) s0ixFailures() ([]S0ixFailure, error) {
	on, err := sysfs.ReadTrim(filepath.Join(p.Sys, s0ixWarnParam))
	if errors.Is(err, fs.ErrNotExist) || err == nil && on != "Y" {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	path := filepath.Join(p.Sys, substatesPath)
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", path, err)
	}
	required, err := ParseRequiredElements(string(raw))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	failures := s0ixFailures{required: required, failed: []S0ixFailure{}, cstate: -1}
	if err := scanKmsg(p.Kmsg, failures.add); err != nil {
		return nil, err
	}
	failures.flush()
	return failures.failed, nil
}

// ParseRequiredElements reads Intel pmc_core's substate_requirements: per
// PMC a header of Element, the enabled low-power modes, Status and Live
// Status, then a row per element, pmc<index>: and its name, holding
// Required under each mode that needs it. It returns the elements of the
// primary PMC some mode requires.
func ParseRequiredElements(table string) (map[string]bool, error) {
	required := map[string]bool{}
	modes := -1
	for line := range strings.Lines(table) {
		row := cells(line)
		if row[0] == "Element" {
			if len(row) < 4 || row[len(row)-2] != "Status" || row[len(row)-1] != "Live Status" {
				return nil, fmt.Errorf("header %q is not Element, the modes, Status and Live Status", line)
			}
			modes = len(row) - 3
			continue
		}
		if modes < 0 || len(row) != modes+3 {
			return nil, fmt.Errorf("row %q does not fit the header before it", line)
		}
		pmc, name, ok := strings.Cut(row[0], ":")
		index, isPMC := strings.CutPrefix(pmc, "pmc")
		name = strings.TrimSpace(name)
		if !ok || !isPMC || name == "" {
			return nil, fmt.Errorf("row %q does not start with pmc<index>: and an element", line)
		}
		n, err := strconv.ParseUint(index, 10, 8)
		if err != nil {
			return nil, fmt.Errorf("the PMC of row %q: %w", line, err)
		}
		if n == 0 && slices.Contains(row[1:1+modes], "Required") {
			required[name] = true
		}
	}
	if modes < 0 {
		return nil, errors.New("no header")
	}
	return required, nil
}

func cells(line string) []string {
	parts := strings.Split(strings.TrimSuffix(strings.TrimSpace(line), "|"), "|")
	for i, p := range parts {
		parts[i] = strings.TrimSpace(p)
	}
	return parts
}

type s0ixFailures struct {
	required map[string]bool
	failed   []S0ixFailure
	open     bool
	cstate   int
	moved    bool
}

func (f *s0ixFailures) add(seq uint64, msg string) {
	rest, ok := strings.CutPrefix(msg, pmcCoreDriver)
	if !ok {
		return
	}
	_, text, ok := strings.Cut(rest, ": ")
	if !ok {
		return
	}
	text = strings.TrimSpace(text)
	if f.cstate >= 0 && strings.HasPrefix(text, cstateCounter) {
		if count, ok := cutCurrentCount(text); ok && count != 0 {
			f.moved = true
		}
		return
	}
	if state, ok := strings.CutPrefix(text, s0ixFailedText); ok {
		f.flush()
		f.failed = append(f.failed, S0ixFailure{Seq: seq})
		name, _, _ := strings.Cut(state, "!!!")
		f.open = name == s0ixState
		if !f.open {
			f.failed[len(f.failed)-1].Blockers = []string{name}
			f.cstate, f.moved = len(f.failed)-1, false
		}
		return
	}
	element, ok := strings.CutPrefix(text, mainPMCElement)
	if !f.open || !ok {
		return
	}
	fields := strings.Fields(element)
	if len(fields) != 2 || fields[1] != "0" || !f.required[fields[0]] {
		return
	}
	last := &f.failed[len(f.failed)-1]
	if !slices.Contains(last.Blockers, fields[0]) {
		last.Blockers = append(last.Blockers, fields[0])
	}
}

func (f *s0ixFailures) flush() {
	if f.cstate < 0 {
		return
	}
	if !f.moved {
		f.failed[f.cstate].Blockers = nil
	}
	f.cstate = -1
}

func cutCurrentCount(line string) (uint64, bool) {
	_, current, ok := strings.Cut(line, ", Current ")
	if !ok {
		return 0, false
	}
	_, hex, ok := strings.Cut(current, "cnt = 0x")
	if !ok {
		return 0, false
	}
	count, err := strconv.ParseUint(strings.TrimSpace(hex), 16, 64)
	return count, err == nil
}

func scanKmsg(path string, record func(seq uint64, msg string)) error {
	fd, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
	if err != nil {
		return fmt.Errorf("opening %s: %w", path, err)
	}
	defer func() { _ = syscall.Close(fd) }()
	buf := make([]byte, kmsgRecordMax)
	var pending []byte
	for {
		n, err := syscall.Read(fd, buf)
		switch {
		case errors.Is(err, syscall.EINTR), errors.Is(err, syscall.EPIPE):
			continue
		case errors.Is(err, syscall.EAGAIN):
			n = 0
		case err != nil:
			return fmt.Errorf("reading %s: %w", path, err)
		}
		if n == 0 {
			if len(pending) > 0 {
				return fmt.Errorf("%s ends inside the record %q", path, pending)
			}
			return nil
		}
		data := buf[:n]
		if len(pending) > 0 {
			data = append(pending, data...)
		}
		end := bytes.LastIndexByte(data, '\n') + 1
		for line := range strings.Lines(string(data[:end])) {
			if err := kmsgLine(line, record); err != nil {
				return fmt.Errorf("%s: %w", path, err)
			}
		}
		pending = append(pending[:0], data[end:]...)
	}
}

func kmsgLine(line string, record func(seq uint64, msg string)) error {
	if strings.HasPrefix(line, " ") {
		return nil
	}
	header, msg, ok := strings.Cut(strings.TrimSuffix(line, "\n"), ";")
	fields := strings.Split(header, ",")
	if !ok || len(fields) < 4 {
		return fmt.Errorf("record %q is not prio,seq,time,flags;message", line)
	}
	prio, err := strconv.ParseUint(fields[0], 10, 32)
	if err != nil {
		return fmt.Errorf("the priority of record %q: %w", line, err)
	}
	seq, err := strconv.ParseUint(fields[1], 10, 64)
	if err != nil {
		return fmt.Errorf("the sequence number of record %q: %w", line, err)
	}
	if prio>>3 != 0 {
		return nil
	}
	text, err := unescapeKmsg(msg)
	if err != nil {
		return fmt.Errorf("record %q: %w", line, err)
	}
	record(seq, text)
	return nil
}

func unescapeKmsg(msg string) (string, error) {
	if !strings.Contains(msg, `\x`) {
		return msg, nil
	}
	var b strings.Builder
	b.Grow(len(msg))
	for {
		before, after, found := strings.Cut(msg, `\x`)
		b.WriteString(before)
		if !found {
			return b.String(), nil
		}
		if len(after) < 2 {
			return "", fmt.Errorf("an escape cut short in %q", msg)
		}
		c, err := strconv.ParseUint(after[:2], 16, 8)
		if err != nil {
			return "", fmt.Errorf("the escape \\x%s: %w", after[:2], err)
		}
		b.WriteByte(byte(c))
		msg = after[2:]
	}
}
