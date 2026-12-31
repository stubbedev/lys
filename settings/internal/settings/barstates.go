package settings

import (
	"fmt"
	"maps"
	"slices"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/barview"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
)

// barState is a real state a bar item preview shows, named for the chip
// that picks it.
type barState struct {
	name  string
	state barview.State
}

// barStates reads the states a module's preview steps through under cfg.
type barStates func(k *kit, cfg *config.Config) ([]barState, error)

// steppedPreview is a module's bar item preview in one of its real
// states: a chip per state, under a caption naming what they are,
// picks the one shown, and a press on the module's own chip shows the
// next, as the bar steps through them.
type steppedPreview struct {
	onBox
	k       *kit
	module  config.BarModule
	read    barStates
	states  []barState
	at      int
	shown   *livePreview
	chips   *widget.ChoiceChips
	picker  *widget.Box
	problem *inlineState
}

// steppingThrough is a module's preview stepping through the states
// read gives, its chips captioned by the message captionKey.
func steppingThrough(module config.BarModule, read barStates, captionKey string) func(k *kit) previewWidget {
	return func(k *kit) previewWidget { return newSteppedPreview(k, module, read, captionKey) }
}

func newSteppedPreview(k *kit, module config.BarModule, read barStates, captionKey string) *steppedPreview {
	p := &steppedPreview{k: k, module: module, read: read}
	p.root = rootBox{gapBox(widget.Column), owned{p}}
	p.chips = newChipGroup(k, widget.ChooseOne, nil)
	p.chips.OnChanged = func(i int, _ bool) { p.show(i) }
	p.picker = k.captioned(locale.T().Get(captionKey), p.chips)
	p.problem = k.inlineState()
	p.readStates()
	p.shown = newLivePreview(k, "settings-bar-item-preview", moduleSettings(module), previewDrawing{draw: p.draw, beside: p.shownState})
	p.root.Append(p.shown.widget(), false)
	p.root.Append(p.picker, false)
	p.root.Append(p.problem.widget(), false)
	return p
}

// shownState is the state the preview is in, none while the module has none.
func (p *steppedPreview) shownState() any {
	if p.at < len(p.states) {
		return p.states[p.at]
	}
	return nil
}

func (p *steppedPreview) draw(k *kit, cfg *config.Config, font render.Font) widget.Widget {
	var states []barview.State
	if p.at < len(p.states) {
		states = append(states, p.states[p.at].state.OnPress(p.next))
	}
	return moduleSample(barview.Sampler{Config: cfg, Font: font, On: k.parts.session, States: states}, p.module)
}

func (p *steppedPreview) readStates() {
	held := ""
	if p.at < len(p.states) {
		held = p.states[p.at].name
	}
	states, err := p.read(p.k, p.k.store.config(p.module.Path()))
	if err != nil {
		p.problem.Unavailable("", locale.T().Get("settings-bar-states-unread"), err)
	} else {
		p.problem.Clear()
	}
	shown := stateNames(p.states)
	p.states, p.at = states, max(0, slices.IndexFunc(states, func(s barState) bool { return s.name == held }))
	if names := stateNames(states); !slices.Equal(names, shown) {
		setChips(p.k, p.chips, names)
	}
	p.picker.SetVisible(len(states) > 1)
	p.mark()
}

func stateNames(states []barState) []string {
	names := make([]string, len(states))
	for i, s := range states {
		names[i] = s.name
	}
	return names
}

func (p *steppedPreview) mark() {
	markChips(p.chips, func(i int) bool { return i == p.at })
}

func (p *steppedPreview) show(i int) {
	p.at = i
	p.mark()
	p.shown.configChanged()
}

func (p *steppedPreview) next() { p.show((p.at + 1) % len(p.states)) }

func (p *steppedPreview) configChanged() {
	p.readStates()
	p.shown.configChanged()
}

// submapStates are keybind-mode in the default submap and in each of
// lys-wm's submaps, by name.
func submapStates(k *kit, _ *config.Config) ([]barState, error) {
	if !k.parts.wm {
		return nil, nil
	}
	w, err := k.wmBackend()
	if err != nil {
		return nil, fmt.Errorf("read lys-wm's submaps: %w", err)
	}
	submaps, err := slotAt[map[string]any](w, submapsKey).get()
	if err != nil {
		return nil, fmt.Errorf("read lys-wm's submaps: %w", err)
	}
	out := []barState{{name: locale.T().Get("settings-keybind-mode-default"), state: barview.KeybindModeState("")}}
	for _, name := range slices.Sorted(maps.Keys(submaps)) {
		out = append(out, barState{name: name, state: barview.KeybindModeState(name)})
	}
	return out, nil
}

// layoutStates are keyboard-input on each of lys-wm's keyboard layouts in
// their order, by the name the compositor reports, under cfg's aliases.
func layoutStates(k *kit, cfg *config.Config) ([]barState, error) {
	if !k.parts.wm {
		return nil, nil
	}
	w, err := k.wmBackend()
	if err != nil {
		return nil, fmt.Errorf("read lys-wm's keyboard layouts: %w", err)
	}
	names := k.lists[listLayoutNames]()
	codes := layoutCodes(keyboardNames{layout: wmText(w, wmLayoutPath), variant: wmText(w, wmVariantPath)})
	out := make([]barState, 0, len(codes))
	for _, code := range codes {
		i := slices.IndexFunc(names, func(c choice) bool { return c.group == code })
		if i < 0 {
			return out, fmt.Errorf("keyboard layout %s is not in the xkb registry", code)
		}
		out = append(out, barState{name: names[i].value, state: barview.KeyboardInputState(names[i].value, cfg.KeyboardInput.LayoutAliasMap)})
	}
	return out, nil
}
