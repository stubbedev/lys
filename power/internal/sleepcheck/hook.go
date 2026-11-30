package sleepcheck

import (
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
// HookHibernationFailed is a hibernation that failed, after which the
// system suspends again; HookNothing is every other call.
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

// Hook takes step: as the system is about to hibernate it keeps a
// snapshot at path, taken by probe at now, for the sleep's report; as a
// hibernation failed it drops that snapshot, since the system sleeps on.
func Hook(step HookStep, probe Probe, path string, now time.Time) error {
	switch step {
	case HookHibernating:
		s, err := probe.Snapshot(now)
		if err != nil {
			return fmt.Errorf("measuring the machine as it hibernates: %w", err)
		}
		raw, err := json.Marshal(s)
		if err != nil {
			return fmt.Errorf("encoding the snapshot as the machine hibernates: %w", err)
		}
		if err := statefile.Write(path, raw); err != nil {
			return fmt.Errorf("keeping the snapshot as the machine hibernates: %w", err)
		}
	case HookHibernationFailed:
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("dropping the snapshot of a failed hibernation: %w", err)
		}
	case HookNothing:
	default:
		return fmt.Errorf("hook step %d", step)
	}
	return nil
}

// TakeHibernating reads and removes the snapshot Hook kept at path, nil
// when there is none.
func TakeHibernating(path string) (*Snapshot, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading the snapshot taken as the machine hibernated: %w", err)
	}
	if err := os.Remove(path); err != nil {
		return nil, fmt.Errorf("dropping the snapshot taken as the machine hibernated: %w", err)
	}
	var s Snapshot
	if err := json.Unmarshal(raw, &s); err != nil {
		return nil, fmt.Errorf("parsing the snapshot taken as the machine hibernated, in %s: %w", path, err)
	}
	if s.Residency != nil && s.Residency.Counter != CounterLPIT && s.Residency.Counter != CounterSLPS0 {
		return nil, fmt.Errorf("the snapshot taken as the machine hibernated, in %s, reads residency counter %d", path, s.Residency.Counter)
	}
	return &s, nil
}
