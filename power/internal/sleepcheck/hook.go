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
// HookHibernationFailed is the system suspending again after a
// hibernation failed; HookNothing is every other call.
const (
	HookNothing HookStep = iota + 1
	HookHibernating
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
// of the operation it is called around.
func ParseHook(args []string, action string) (HookStep, error) {
	if len(args) != 2 || (args[0] != "pre" && args[0] != "post") {
		return 0, fmt.Errorf("called with %q, want pre or post and the sleep operation", args)
	}
	step, ok := hookActions[action]
	if !ok {
		return 0, fmt.Errorf("SYSTEMD_SLEEP_ACTION %q is no sleep action this hook knows", action)
	}
	if args[0] == "post" {
		return HookNothing, nil
	}
	return step, nil
}

// Hook takes step: as the system is about to hibernate it keeps, at
// path, a Hibernation of a snapshot taken by probe at now, for the
// sleep's report; as a hibernation failed it adds the snapshot as the
// system suspends again, so the report leaves the attempt out.
func Hook(step HookStep, probe Probe, path string, now time.Time) error {
	var h Hibernation
	switch step {
	case HookHibernating:
		s, err := probe.Snapshot(now)
		if err != nil {
			return fmt.Errorf("measuring the machine as it hibernates: %w", err)
		}
		h.Hibernating = s
	case HookHibernationFailed:
		raw, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("reading the snapshot taken as the machine went to hibernate, which failed: %w", err)
		}
		if h, err = parseHibernation(path, raw); err != nil {
			return err
		}
		if h.Resuspended != nil {
			return fmt.Errorf("a second failed hibernation in %s, after the one at %s", path, h.Resuspended.At)
		}
		s, err := probe.Snapshot(now)
		if err != nil {
			return fmt.Errorf("measuring the machine as it suspends after a failed hibernation: %w", err)
		}
		h.Resuspended = &s
	case HookNothing:
		return nil
	default:
		return fmt.Errorf("hook step %d", step)
	}
	raw, err := json.Marshal(h)
	if err != nil {
		return fmt.Errorf("encoding the snapshots of the hibernation: %w", err)
	}
	if err := statefile.Write(path, raw); err != nil {
		return fmt.Errorf("keeping the snapshots of the hibernation: %w", err)
	}
	return nil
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
	h, err := parseHibernation(path, raw)
	if err != nil {
		return nil, err
	}
	return &h, nil
}

func parseHibernation(path string, raw []byte) (Hibernation, error) {
	var h Hibernation
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&h); err != nil {
		return Hibernation{}, fmt.Errorf("parsing the snapshots taken as the machine hibernated, in %s: %w", path, err)
	}
	shots := []Snapshot{h.Hibernating}
	if h.Resuspended != nil {
		if h.Resuspended.At.Before(h.Hibernating.At) {
			return Hibernation{}, fmt.Errorf("the machine suspended again at %s, before it went to hibernate at %s, in %s", h.Resuspended.At, h.Hibernating.At, path)
		}
		shots = append(shots, *h.Resuspended)
	}
	for _, s := range shots {
		if s.At.IsZero() {
			return Hibernation{}, fmt.Errorf("a snapshot without its time in %s", path)
		}
		if s.Residency != nil && s.Residency.Counter != CounterLPIT && s.Residency.Counter != CounterSLPS0 {
			return Hibernation{}, fmt.Errorf("a snapshot in %s reads residency counter %d", path, s.Residency.Counter)
		}
	}
	return h, nil
}
