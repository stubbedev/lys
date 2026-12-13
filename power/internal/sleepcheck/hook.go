package sleepcheck

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"time"

	"github.com/stubbedev/lys/power/internal/statefile"
)

// HookStep is what one call of the systemd-sleep hook marks in a sleep.
type HookStep uint8

// The steps. HookHibernating is the system about to hibernate, at the end
// of a suspend-then-hibernate's suspend or at the start of a hibernation;
// HookHibernated is that attempt over, whether the machine hibernated or
// the attempt failed; HookHibernationFailed is the system suspending again
// after a hibernation failed; HookNothing is every other call.
const (
	HookNothing HookStep = iota + 1
	HookHibernating
	HookHibernated
	HookHibernationFailed
)

var hookActions = map[string]HookStep{
	"suspend":                           HookNothing,
	"hybrid-sleep":                      HookNothing,
	"suspend-after-failed-hybrid-sleep": HookNothing,
	"hibernate":                         HookHibernating,
	"suspend-after-failed-hibernate":    HookHibernationFailed,
}

// ParseHook reads a call of the systemd-sleep hook: args, pre or post and
// the sleep operation, and action, the SYSTEMD_SLEEP_ACTION of the phase
// of the operation it is called around. systemd-sleep calls post with the
// same arguments whether the phase slept or failed.
func ParseHook(args []string, action string) (HookStep, error) {
	if len(args) != 2 || (args[0] != "pre" && args[0] != "post") {
		return 0, fmt.Errorf("called with %q, want pre or post and the sleep operation", args)
	}
	step, ok := hookActions[action]
	if !ok {
		return 0, fmt.Errorf("SYSTEMD_SLEEP_ACTION %q is no sleep action this hook knows", action)
	}
	if args[0] == "pre" {
		return step, nil
	}
	if step == HookHibernating {
		return HookHibernated, nil
	}
	return HookNothing, nil
}

// Prober snapshots the machine; Probe is one.
type Prober interface {
	Snapshot(at time.Time) (Snapshot, error)
}

// hookRecord is what Hook keeps of a hibernation: the machine and the
// time the kernel had spent suspended since boot as it went to
// hibernate, how long the attempt held the kernel suspended once it was
// over, and the machine as it suspended again after it failed.
type hookRecord struct {
	Hibernating Snapshot
	Suspended   time.Duration
	Held        *time.Duration
	Resuspended *Snapshot
}

// Moment is when a hook step runs: the wall clock, and how long the
// kernel had spent suspended in all since boot, CLOCK_BOOTTIME less
// CLOCK_MONOTONIC.
type Moment struct {
	At        time.Time
	Suspended time.Duration
}

// Hook takes step at m: as the system is about to hibernate it keeps, at
// path, a snapshot taken by probe and the time suspended; as the attempt
// is over it adds how long the attempt held the kernel suspended, the
// time hibernated; as a hibernation failed it adds the snapshot as the
// system suspends again, so the report leaves the attempt out.
func Hook(step HookStep, probe Prober, path string, m Moment) error {
	var rec hookRecord
	switch step {
	case HookNothing:
		return nil
	case HookHibernating:
		s, err := probe.Snapshot(m.At)
		if err != nil {
			return fmt.Errorf("measuring the machine as it hibernates: %w", err)
		}
		rec = hookRecord{Hibernating: s, Suspended: m.Suspended}
	case HookHibernated:
		var err error
		if rec, err = readRecord(path, "the hibernation attempt is over"); err != nil {
			return err
		}
		if rec.Held != nil {
			return fmt.Errorf("the hibernation from %s in %s ended a second time", rec.Hibernating.At, path)
		}
		held := m.Suspended - rec.Suspended
		if held < 0 {
			return fmt.Errorf("the kernel was suspended %s since boot as the hibernation ended, less than the %s as it began, in %s", m.Suspended, rec.Suspended, path)
		}
		rec.Held = &held
	case HookHibernationFailed:
		var err error
		if rec, err = readRecord(path, "the machine suspends again after a failed hibernation"); err != nil {
			return err
		}
		if rec.Held == nil {
			return fmt.Errorf("the machine suspends again after the hibernation from %s in %s, which never ended", rec.Hibernating.At, path)
		}
		if rec.Resuspended != nil {
			return fmt.Errorf("a second failed hibernation in %s, after the one at %s", path, rec.Resuspended.At)
		}
		s, err := probe.Snapshot(m.At)
		if err != nil {
			return fmt.Errorf("measuring the machine as it suspends after a failed hibernation: %w", err)
		}
		rec.Resuspended = &s
	default:
		return fmt.Errorf("hook step %d", step)
	}
	raw, err := json.Marshal(rec)
	if err != nil {
		return fmt.Errorf("encoding the snapshots of the hibernation: %w", err)
	}
	if err := statefile.Write(path, raw); err != nil {
		return fmt.Errorf("keeping the snapshots of the hibernation: %w", err)
	}
	return nil
}

func readRecord(path, as string) (hookRecord, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return hookRecord{}, fmt.Errorf("reading the snapshot taken as the machine went to hibernate, as %s: %w", as, err)
	}
	return parseRecord(path, raw)
}

// TakeHibernation reads and removes the Hibernation Hook kept at path,
// nil when there is none.
func TakeHibernation(path string) (*Hibernation, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading the snapshots taken as the machine hibernated: %w", err)
	}
	if err := os.Remove(path); err != nil {
		return nil, fmt.Errorf("dropping the snapshots taken as the machine hibernated: %w", err)
	}
	rec, err := parseRecord(path, raw)
	if err != nil {
		return nil, err
	}
	if rec.Held == nil {
		return nil, fmt.Errorf("the hibernation from %s in %s never ended", rec.Hibernating.At, path)
	}
	return &Hibernation{Hibernating: rec.Hibernating, Held: *rec.Held, Resuspended: rec.Resuspended}, nil
}

func parseRecord(path string, raw []byte) (hookRecord, error) {
	var rec hookRecord
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&rec); err != nil {
		return hookRecord{}, fmt.Errorf("parsing the snapshots taken as the machine hibernated, in %s: %w", path, err)
	}
	if rec.Suspended < 0 || (rec.Held != nil && *rec.Held < 0) {
		return hookRecord{}, fmt.Errorf("a negative time suspended in %s", path)
	}
	shots := []Snapshot{rec.Hibernating}
	if rec.Resuspended != nil {
		if rec.Resuspended.At.Before(rec.Hibernating.At) {
			return hookRecord{}, fmt.Errorf("the machine suspended again at %s, before it went to hibernate at %s, in %s", rec.Resuspended.At, rec.Hibernating.At, path)
		}
		shots = append(shots, *rec.Resuspended)
	}
	for _, s := range shots {
		if s.At.IsZero() {
			return hookRecord{}, fmt.Errorf("a snapshot without its time in %s", path)
		}
		if s.Residency != nil && s.Residency.Counter != CounterLPIT && s.Residency.Counter != CounterSLPS0 {
			return hookRecord{}, fmt.Errorf("a snapshot in %s reads residency counter %d", path, s.Residency.Counter)
		}
	}
	return rec, nil
}
