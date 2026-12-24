package search

import (
	"context"
	"errors"
	"log"
	"strconv"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/shell/service/launcher"
	"github.com/stubbedev/lys/shell/service/launcher/modes"
)

// iconKeyboard leads a keyboard layout's row.
const iconKeyboard = symbolic.Keyboard

// KeyboardLayouts offers each keyboard layout the compositor is
// configured with, but the active one, to switch to.
type KeyboardLayouts struct{ backend modes.LayoutBackend }

// NewKeyboardLayouts uses backend; nil (a compositor that lists no
// layouts) offers nothing.
func NewKeyboardLayouts(backend modes.LayoutBackend) *KeyboardLayouts {
	return &KeyboardLayouts{backend: backend}
}

// Spec implements Provider.
func (*KeyboardLayouts) Spec() Spec { return Spec{Section: SectionCommands, MinQuery: 2} }

// keyboardLayout is a layout's row data: where it stood in the list,
// and its name.
type keyboardLayout struct {
	index int
	name  string
}

// Load implements Loader. A single layout has nothing to switch to.
func (k *KeyboardLayouts) Load(ctx context.Context, publish func([]Entry)) {
	if k.backend == nil {
		return
	}
	layouts, err := k.backend.KeyboardLayouts(ctx)
	if err != nil {
		if ctx.Err() == nil {
			log.Printf("launcher: list keyboard layouts: %v", err)
		}
		return
	}
	if len(layouts.Names) < 2 {
		return
	}
	entries := make([]Entry, 0, len(layouts.Names))
	for i, name := range layouts.Names {
		if i == layouts.Current {
			continue
		}
		key := "keyboard-layout:" + name
		entries = append(entries, Entry{
			ID: key + "\x00" + strconv.Itoa(i), Learn: key, Title: shelllocale.T("launcher-keyboard-layout", i18n.Str("layout", name)),
			Subtitle: shelllocale.T("launcher-keyboard-layout-subtitle"), Keywords: "keyboard layout language input xkb",
			Icon: launcher.IconName(iconKeyboard), Data: keyboardLayout{index: i, name: name},
		})
	}
	publish(entries)
}

// Actions implements Provider: switch to the layout while the compositor
// still has it where it was listed.
func (k *KeyboardLayouts) Actions(e Entry) []Action {
	l, ok := e.Data.(keyboardLayout)
	if !ok || k.backend == nil {
		return nil
	}
	title := shelllocale.T("launcher-action-switch-layout")
	return []Action{{Title: title, Icon: iconKeyboard, Run: func(ctx context.Context) Outcome {
		layouts, err := k.backend.KeyboardLayouts(ctx)
		if err != nil {
			return failed(title, err)
		}
		if l.index >= len(layouts.Names) || layouts.Names[l.index] != l.name {
			return Failed{Summary: shelllocale.T("launcher-keyboard-layout-gone", i18n.Str("layout", l.name)), Err: errLayoutGone}
		}
		if err := k.backend.SwitchKeyboardLayout(ctx, l.index); err != nil {
			return failed(title, err)
		}
		return Close{}
	}}}
}

// errLayoutGone is a layout the compositor no longer has where it was
// listed.
var errLayoutGone = errors.New("the keyboard layout is no longer configured")
