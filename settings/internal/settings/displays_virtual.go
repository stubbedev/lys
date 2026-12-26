package settings

import (
	"slices"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/settings/internal/locale"
)

const virtualOutputsPath = "virtual_outputs"

// virtualModes are the sizes a virtual display is offered in, the second
// the one a new display takes.
var virtualModes = []string{"1280x720@60", "1920x1080@60", "2560x1440@60", "3840x2160@60"}

// virtualNames are the names of the virtual displays, in their order.
func virtualNames(displays []map[string]any) []string {
	out := make([]string, 0, len(displays))
	for _, d := range displays {
		if name := valueText(d["name"]); name != "" {
			out = append(out, name)
		}
	}
	return out
}

func virtualOutputs(w *wmBackend) slot[[]map[string]any] {
	return slotAt[[]map[string]any](w, virtualOutputsPath)
}

func virtualAt(displays []map[string]any, name string) int {
	return slices.IndexFunc(displays, func(d map[string]any) bool { return valueText(d["name"]) == name })
}

func (p *displaysPanel) addVirtualOutput() {
	w, err := p.k.wmBackend()
	if err != nil {
		p.fail("settings-wm-unreadable", err)
		return
	}
	items, err := virtualOutputs(w).get()
	if err != nil {
		p.fail("settings-wm-unreadable", err)
		return
	}
	taken := virtualNames(items)
	for _, h := range p.heads {
		taken = append(taken, h.Name)
	}
	items = append(items, map[string]any{"name": wmipc.FreeOutputName(func(name string) bool { return slices.Contains(taken, name) }), "mode": virtualModes[1]})
	if err := virtualOutputs(w).set(items); err != nil {
		p.fail("settings-displays-save-failed", err)
	}
	p.render()
}

// virtualPlace is the virtual display named name in lys-wm's config:
// unset removes it.
func virtualPlace(w *wmBackend, name string) valuePlace {
	list := w.place(virtualOutputsPath)
	displays := slotOf[[]map[string]any](list)
	return partPlace{valuePlace: list, read: func() (any, error) {
		all, err := displays.get()
		if i := virtualAt(all, name); i >= 0 {
			return all[i], err
		}
		return nil, err
	}, write: func(v any) error {
		display, err := decodeAs[map[string]any](v)
		if err != nil {
			return err
		}
		all, err := displays.get()
		if err != nil {
			return err
		}
		i := virtualAt(all, name)
		if i < 0 {
			return errNoVirtual(name)
		}
		all[i] = display
		return displays.set(all)
	}, drop: func() error {
		all, err := displays.get()
		if err != nil {
			return err
		}
		i := virtualAt(all, name)
		if i < 0 {
			return nil
		}
		all = slices.Delete(all, i, i+1)
		if len(all) == 0 && emptyStored(w.baseValue(virtualOutputsPath)) {
			return displays.unset()
		}
		return displays.set(all)
	}}
}

type errNoVirtual string

func (e errNoVirtual) Error() string {
	return "settings: lys-wm's config has no virtual display " + strconv.Quote(string(e))
}

func virtualModeLabel(mode string) string {
	size, rate, _ := strings.Cut(mode, "@")
	width, height, ok := strings.Cut(size, "x")
	if !ok || rate == "" {
		return mode
	}
	return locale.T().Get("settings-displays-virtual-mode-choice", i18n.Str("width", width), i18n.Str("height", height), i18n.Str("rate", rate))
}

func virtualModeChoices() []choice {
	out := make([]choice, len(virtualModes))
	for i, m := range virtualModes {
		out[i] = choice{value: m, label: virtualModeLabel(m)}
	}
	return out
}

// showVirtualRows puts the selected display's size and a remove button
// over its other rows when it is a virtual one.
func (p *displaysPanel) showVirtualRows(w *wmBackend, name string) {
	displays, err := virtualOutputs(w).get()
	if err != nil {
		p.fail("settings-wm-unreadable", err)
		return
	}
	if virtualAt(displays, name) < 0 {
		return
	}
	mode := newChoiceEditor(p.k, slotOf[string](nestedPlace(virtualPlace(w, name), []string{"mode"})), choiceSpec{list: fixedChoices(virtualModeChoices()), free: true})
	p.addExtra(p.k.keyRow("settings-displays-virtual-mode").withControl(mode.widget()))
	remove := p.k.removeButton("settings-displays-virtual-remove", func() { p.removeVirtual(w, name) })
	p.addExtra(p.k.keyRow("settings-displays-virtual").withControl(remove))
}

// removeVirtual takes the virtual display name out of lys-wm's config,
// its Undo putting it back where it stood.
func (p *displaysPanel) removeVirtual(w *wmBackend, name string) {
	displays := virtualOutputs(w)
	stored, err := displays.get()
	if err != nil {
		p.fail("settings-wm-unreadable", err)
		return
	}
	at := virtualAt(stored, name)
	if at < 0 {
		return
	}
	display := stored[at]
	if err := virtualPlace(w, name).unset(); err != nil {
		p.fail("settings-displays-save-failed", err)
	}
	p.render()
	p.k.offerUndo(name, func() {
		now, err := displays.get()
		if err != nil {
			p.fail("settings-wm-unreadable", err)
			return
		}
		if virtualAt(now, name) >= 0 {
			return
		}
		if err := displays.set(insertAt(now, at, display)); err != nil {
			p.fail("settings-displays-save-failed", err)
		}
		p.render()
	})
}
