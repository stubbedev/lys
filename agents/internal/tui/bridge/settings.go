package bridge

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/stubbedev/lys/agents/internal/tui/config"
	"github.com/stubbedev/lys/lib/atomicfile"
)

// settings are what the client keeps for itself: the models it asks, and how it
// looks and is led.
type settings struct {
	Models           map[config.SelectedModelType]config.SelectedModel   `json:"models,omitempty"`
	RecentModels     map[config.SelectedModelType][]config.SelectedModel `json:"recent_models,omitempty"`
	ReasoningEfforts map[string]string                                   `json:"reasoning_efforts,omitempty"`
	Options          *config.Options                                     `json:"options,omitempty"`
}

func readRaw(path string) (map[string]any, error) {
	raw := map[string]any{}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return raw, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	return raw, nil
}

func settingsOf(raw map[string]any) (settings, error) {
	var out settings
	data, err := json.Marshal(raw)
	if err != nil {
		return out, err
	}
	err = json.Unmarshal(data, &out)
	if out.Options == nil {
		out.Options = &config.Options{}
	}
	if out.Options.TUI == nil {
		out.Options.TUI = &config.TUIOptions{}
	}
	if out.Options.Notifications == "" {
		// The service tells of the sessions that nobody looks at.
		out.Options.Notifications = config.NotificationsDisabled
	}
	return out, err
}

func readSettings(path string) (settings, error) {
	raw, err := readRaw(path)
	if err != nil {
		return settings{}, err
	}
	out, err := settingsOf(raw)
	if err != nil {
		return settings{}, fmt.Errorf("read %s: %w", path, err)
	}
	return out, nil
}

// SetConfigField implements workspace.Workspace. What else the file says
// stays.
func (w *Workspace) SetConfigField(_ config.Scope, key string, value any) error {
	w.writes.Lock()
	defer w.writes.Unlock()
	raw, err := readRaw(w.cfg.Settings)
	if err != nil {
		return err
	}
	at := raw
	steps := strings.Split(key, ".")
	for _, step := range steps[:len(steps)-1] {
		next, ok := at[step].(map[string]any)
		if !ok {
			next = map[string]any{}
			at[step] = next
		}
		at = next
	}
	at[steps[len(steps)-1]] = value
	kept, err := settingsOf(raw)
	if err != nil {
		return fmt.Errorf("set %s: %w", key, err)
	}
	data, err := json.MarshalIndent(raw, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(w.cfg.Settings), 0o750); err != nil {
		return err
	}
	if err := atomicfile.WriteFile(w.cfg.Settings, append(data, '\n'), 0o644); err != nil {
		return err
	}
	w.mu.Lock()
	w.kept = kept
	w.config = w.assemble()
	w.mu.Unlock()
	return nil
}
