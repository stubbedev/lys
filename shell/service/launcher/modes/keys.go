package modes

import (
	"context"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/shell/service/launcher"
)

// Keys lists the launcher's own keybindings. Read-only: the
// rows are informational.
type Keys struct {
	bindings []config.LauncherBinding
}

// NewKeys lists the session's effective bindings.
func NewKeys(bindings []config.LauncherBinding) *Keys { return &Keys{bindings: bindings} }

// Name is "keys".
func (*Keys) Name() string { return config.LauncherModeKeys }

// Load lists "kb-<action>: <keys>" rows, none selectable.
func (k *Keys) Load(context.Context) launcher.ModeState {
	items := make([]launcher.Item, len(k.bindings))
	for i, b := range k.bindings {
		items[i] = launcher.NewItem("kb-" + b.Action + ": " + b.Keys)
		items[i].Flags |= launcher.FlagNonselectable
	}
	return launcher.ModeState{Items: items, Prompt: config.LauncherModeKeys, NoCustom: true}
}

// Activate does nothing.
func (*Keys) Activate(context.Context, launcher.Target, launcher.ActivateKind, string) launcher.Action {
	return launcher.ActionNothing{}
}

// AllowsCustom is false: typed text is not a binding.
func (*Keys) AllowsCustom() bool { return false }
