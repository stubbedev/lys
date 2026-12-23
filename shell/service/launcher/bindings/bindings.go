// Package bindings is the launcher's keys and mouse buttons: the defaults
// with what the config and a session set over them.
package bindings

import (
	"maps"

	"github.com/stubbedev/lys/desktop/config"
)

// Keys is config.LauncherDefaultKeybindings with per-action overrides
// applied ([launcher.keybindings], then per-session -kb-*).
func Keys(overrides map[string]string) []config.LauncherBinding {
	return withOverrides(config.LauncherDefaultKeybindings, overrides)
}

// Mouse is config.LauncherDefaultMouseBindings with per-action
// overrides applied ([launcher.mouse-bindings], then -me-*/-ml-*).
func Mouse(overrides map[string]string) []config.LauncherBinding {
	return withOverrides(config.LauncherDefaultMouseBindings, overrides)
}

// withOverrides keeps the default table's actions and order; an
// override for an action the table does not name is ignored.
func withOverrides(defaults []config.LauncherBinding, overrides map[string]string) []config.LauncherBinding {
	out := make([]config.LauncherBinding, len(defaults))
	for i, b := range defaults {
		if keys, ok := overrides[b.Action]; ok {
			b.Keys = keys
		}
		out[i] = b
	}
	return out
}

// Merge layers later maps over earlier ones: config first,
// then the session's flags.
func Merge(layers ...map[string]string) map[string]string {
	out := map[string]string{}
	for _, layer := range layers {
		maps.Copy(out, layer)
	}
	return out
}
