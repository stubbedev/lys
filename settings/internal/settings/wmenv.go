package settings

import (
	"cmp"
	"slices"
	"unicode/utf8"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
)

type knownVariable struct{ name, value, key string }

var knownVariables = []knownVariable{
	{"MOZ_ENABLE_WAYLAND", "1", "wm-env-moz-wayland"},
	{"QT_QPA_PLATFORM", "wayland", "wm-env-qt-wayland"},
	{"GDK_BACKEND", "wayland", "wm-env-gdk-wayland"},
	{"SDL_VIDEODRIVER", "wayland", "wm-env-sdl-wayland"},
	{"ELECTRON_OZONE_PLATFORM_HINT", "auto", "wm-env-electron-wayland"},
	{"_JAVA_AWT_WM_NONREPARENTING", "1", "wm-env-java-tiling"},
}

func knownVariableChoices() []choice {
	t := locale.T()
	out := make([]choice, len(knownVariables))
	for i, v := range knownVariables {
		out[i] = choice{value: v.name, label: t.Get(v.key), group: v.name}
	}
	return out
}

func validVariableName(name string) bool {
	if name == "" {
		return false
	}
	for i, r := range name {
		switch {
		case r == '_', r >= 'A' && r <= 'Z', r >= 'a' && r <= 'z':
		case r >= '0' && r <= '9' && i > 0:
		default:
			return false
		}
	}
	return true
}

type envItem struct {
	onBox
	name    string
	value   string
	names   *choiceEditor
	entry   *widget.Entry
	problem *widget.Label
}

func (e *envItem) itemValue() pair { return pair{e.name, e.value} }

func (e *envItem) showProblem() {
	e.problem.SetVisible(e.name != "" && !validVariableName(e.name))
}

func newEnvItem(k *kit, p pair, changed func() error) *envItem {
	t := locale.T()
	e := &envItem{name: p[0], value: p[1]}
	e.root = rootBox{gapBox(widget.Column), owned{e}}
	e.entry = k.entry()
	e.entry.SetPlaceholder(t.Get("settings-map-value-placeholder"))
	e.entry.SetText(e.value)
	e.entry.OnChanged = func(s string) {
		e.value = s
		typed(e.entry, changed)(s)
	}
	name := stringSlot(&e.name, func() error {
		if i := knownVariableIndex(e.name); i >= 0 && e.value == "" {
			e.entry.SetText(knownVariables[i].value)
		}
		e.showProblem()
		return changed()
	})
	e.names = newChoiceEditor(k, name, choiceSpec{list: knownVariableChoices, free: true})
	e.names.entry.root.SetPlaceholder(t.Get("wm-env-name-placeholder"))
	e.problem = k.errorText(t.Get("wm-env-name-invalid"))
	e.names.combo.Entry().SetWidthText(widestKnownVariable())
	line := newReflow(widget.Current().Spacing).addWhole(&e.names.root, widget.AlignCenter).add(e.entry, true, widget.AlignCenter)
	e.root.Append(line, false)
	e.root.Append(e.problem, false)
	e.showProblem()
	return e
}

// widestKnownVariable is the known variable name with the most
// characters: the text a name field is sized to, so every known name
// reads whole and the values beside the names start at one x.
func widestKnownVariable() string {
	return slices.MaxFunc(knownVariables, func(a, b knownVariable) int {
		return cmp.Compare(utf8.RuneCountInString(a.name), utf8.RuneCountInString(b.name))
	}).name
}

func knownVariableIndex(name string) int {
	return slices.IndexFunc(knownVariables, func(v knownVariable) bool { return v.name == name })
}

var wmEnvRow = listRow(func(*kit, config.FieldMeta) listSpec[pair] {
	return mapSpec(func(k *kit, p pair, changed func() error) listItem[pair] { return newEnvItem(k, p, changed) }, validVariableName)
})
