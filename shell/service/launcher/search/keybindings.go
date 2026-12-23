package search

import (
	"context"
	"errors"
	"log"
	"slices"
	"strings"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/shell/service/launcher"
	"github.com/stubbedev/lys/shell/service/launcher/modes"
)

// iconKeybinding leads a keybinding row.
var iconKeybinding launcher.Icon = launcher.IconName(symbolic.Keyboard)

// Keybindings offers the compositor's binds, found by chord or action,
// from two typed letters: Enter runs the bound action.
type Keybindings struct {
	backend modes.KeybindingBackend
}

// NewKeybindings uses backend; nil (no compositor that lists its binds)
// offers nothing.
func NewKeybindings(backend modes.KeybindingBackend) *Keybindings {
	return &Keybindings{backend: backend}
}

// Spec implements Provider.
func (*Keybindings) Spec() Spec { return Spec{Section: SectionKeybindings, MinQuery: 2} }

// Load implements Loader.
func (k *Keybindings) Load(ctx context.Context, publish func([]Entry)) {
	if k.backend == nil {
		return
	}
	list, err := k.backend.Keybindings(ctx)
	if err != nil {
		if ctx.Err() == nil {
			log.Printf("launcher: list keybindings: %v", err)
		}
		return
	}
	entries := make([]Entry, len(list))
	for i, b := range list {
		entries[i] = keybindingEntry(b)
	}
	publish(entries)
}

// keybindingAboutSeparator joins what a keybinding row's subtitle says.
const keybindingAboutSeparator = " · "

// keybindingEntry is b's row: its description, else its action, over its
// action and submap, its chord at the end, found by any of them.
func keybindingEntry(b modes.Keybinding) Entry {
	key := "keybinding:" + b.Submap + "\x00" + b.Chord + "\x00" + b.Action
	title, about := b.Action, make([]string, 0, 2)
	if b.Description != "" {
		title, about = b.Description, append(about, b.Action)
	}
	if b.Submap != "" {
		about = append(about, i18n.T("launcher-keybinding-in-submap", i18n.Str("submap", b.Submap)))
	}
	subtitle := strings.Join(about, keybindingAboutSeparator)
	return Entry{
		ID: key, Learn: key, Title: title, Subtitle: subtitle, Hint: b.Chord,
		Keywords: strings.Join([]string{b.Chord, b.Action, b.Submap}, " "),
		Icon:     iconKeybinding, Data: b,
		Preview: launcher.Preview{Facts: keybindingFacts(b)},
	}
}

// keybindingFacts are b's chord, action, description and submap.
func keybindingFacts(b modes.Keybinding) []launcher.PreviewFact {
	facts := []launcher.PreviewFact{
		{Label: i18n.T("launcher-keybinding-chord"), Value: b.Chord},
		{Label: i18n.T("launcher-keybinding-action"), Value: b.Action},
	}
	if b.Description != "" {
		facts = append(facts, launcher.PreviewFact{Label: i18n.T("launcher-keybinding-description"), Value: b.Description})
	}
	if b.Submap != "" {
		facts = append(facts, launcher.PreviewFact{Label: i18n.T("launcher-keybinding-submap"), Value: b.Submap})
	}
	return facts
}

// Actions implements Provider: run the bound action, while the bind is
// still in the compositor's config, and copy the chord.
func (k *Keybindings) Actions(e Entry) []Action {
	b, ok := e.Data.(modes.Keybinding)
	if !ok || k.backend == nil {
		return nil
	}
	title := i18n.T("launcher-action-run-keybinding")
	return []Action{
		{Title: title, Icon: symbolic.Keyboard, Run: func(ctx context.Context) Outcome { return k.run(ctx, title, b) }},
		copyAction(i18n.T("launcher-action-copy-chord"), b.Chord),
	}
}

// run runs b's action while b is still bound; a bind a reload took away
// says so and leaves the panel open.
func (k *Keybindings) run(ctx context.Context, title string, b modes.Keybinding) Outcome {
	list, err := k.backend.Keybindings(ctx)
	if err != nil {
		return failed(title, err)
	}
	if !slices.Contains(list, b) {
		return Failed{Summary: i18n.T("launcher-keybinding-gone", i18n.Str("chord", b.Chord)), Err: errKeybindingGone}
	}
	if err := k.backend.RunKeybinding(ctx, b); err != nil {
		return failed(title, err)
	}
	return Close{}
}

// errKeybindingGone is a bind no longer in the compositor's config.
var errKeybindingGone = errors.New("the keybinding is no longer bound")
