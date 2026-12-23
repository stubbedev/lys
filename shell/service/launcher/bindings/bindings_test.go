package bindings

import (
	"testing"

	"github.com/stubbedev/lys/desktop/config"
)

func keysOf(bindings []config.LauncherBinding, action string) (string, bool) {
	for _, b := range bindings {
		if b.Action == action {
			return b.Keys, true
		}
	}
	return "", false
}

func TestKeybindingOverridesReplaceDefaults(t *testing.T) {
	b := Keys(map[string]string{"cancel": "Control+q", "no-such-action": "x"})
	if k, _ := keysOf(b, "cancel"); k != "Control+q" {
		t.Errorf("cancel = %q", k)
	}
	if k, _ := keysOf(b, "accept-entry"); k != "Return,KP_Enter" {
		t.Errorf("accept-entry kept its default, got %q", k)
	}
	if _, ok := keysOf(b, "no-such-action"); ok {
		t.Error("an override for an unknown action must not add one")
	}
	if len(b) != len(config.LauncherDefaultKeybindings) {
		t.Errorf("table size changed: %d", len(b))
	}
}

func TestMouseOverridesReplaceDefaults(t *testing.T) {
	b := Mouse(map[string]string{"me-accept-entry": "MouseDPrimary"})
	if k, _ := keysOf(b, "me-accept-entry"); k != "MouseDPrimary" {
		t.Errorf("me-accept-entry = %q", k)
	}
	if k, _ := keysOf(b, "ml-row-down"); k != "ScrollDown" {
		t.Errorf("ml-row-down = %q", k)
	}
}

func TestMergeOverridesLaterWins(t *testing.T) {
	got := Merge(map[string]string{"a": "1", "b": "1"}, map[string]string{"b": "2"})
	if got["a"] != "1" || got["b"] != "2" {
		t.Errorf("got %v", got)
	}
}
