package settings

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
)

// workspaceStyle is one workspace_style_map row: the workspace key and
// its WorkspaceStyle, "" for what it leaves unset.
type workspaceStyle struct {
	key, label, icon, color string
}

// workspaceStyleItem is the row: key entry, icon picker, label entry
// and the optional color, editing a local style.
type workspaceStyleItem struct {
	onBox
	key, label *widget.Entry
	icon       *iconEditor
	color      control
	style      *workspaceStyle
}

func (w *workspaceStyleItem) itemValue() workspaceStyle {
	s := *w.style
	s.key, s.label = w.key.Text(), w.label.Text()
	return s
}

// workspaceStyleMap edits the workspace-map: styles keyed by a workspace's
// name or number, numbers first in numeric order, an empty key dropped.
var workspaceStyleMap = listRow(func(*kit, config.FieldMeta) listSpec[workspaceStyle] {
	t := locale.T()
	return listSpec[workspaceStyle]{
		addKey: "settings-map-add", rowClass: "string-map-row", blank: always(workspaceStyle{}),
		classes: []string{"workspace-style-editor"}, listCls: "string-map",
		item: func(k *kit, style workspaceStyle, changed func() error) listItem[workspaceStyle] {
			w := &workspaceStyleItem{key: k.entry(), label: k.entry(), style: &style}
			w.root = rootBox{gapBox(widget.Row), owned{w}}
			w.key.SetPlaceholder(t.Get("settings-workspace-key-placeholder"))
			w.label.SetPlaceholder(t.Get("settings-workspace-label-placeholder"))
			w.key.SetText(style.key)
			w.label.SetText(style.label)
			w.key.OnChanged = typed(w.key, changed)
			w.label.OnChanged = typed(w.label, changed)
			w.icon = newIconEditor(k, stringSlot(&style.icon, changed))
			w.color = optionalColor(k, stringSlot(&style.color, changed))
			w.root.Append(w.key, true)
			w.root.AppendAligned(w.icon.widget(), false, widget.AlignCenter)
			w.root.Append(w.label, true)
			w.root.AppendAligned(w.color.widget(), false, widget.AlignCenter)
			return w
		},
		decode: decodeWorkspaceStyles,
		encode: encodeWorkspaceStyles,
	}
})

// fields are the style's parts by their keys in the config.
func (s *workspaceStyle) fields() map[string]*string {
	return map[string]*string{"icon": &s.icon, "color": &s.color, "label": &s.label}
}

func decodeWorkspaceStyles(v any) ([]workspaceStyle, error) {
	m, err := decodeAs[map[string]any](v)
	if err != nil {
		return nil, err
	}
	out := make([]workspaceStyle, 0, len(m))
	for _, key := range slices.SortedFunc(maps.Keys(m), workspaceKeyOrder) {
		held, err := decodeAs[map[string]any](m[key])
		if err != nil {
			return nil, fmt.Errorf("%s: %w", key, err)
		}
		style := workspaceStyle{key: key}
		for name, field := range style.fields() {
			if held[name] == nil {
				continue
			}
			if *field, err = decodeAs[string](held[name]); err != nil {
				return nil, fmt.Errorf("%s.%s: %w", key, name, err)
			}
		}
		out = append(out, style)
	}
	return out, nil
}

func encodeWorkspaceStyles(styles []workspaceStyle) any {
	out := map[string]any{}
	for _, s := range styles {
		key := strings.TrimSpace(s.key)
		if key == "" {
			continue
		}
		held := map[string]any{}
		for name, field := range s.fields() {
			if *field != "" {
				held[name] = *field
			}
		}
		out[key] = held
	}
	return out
}

func workspaceKeyOrder(a, b string) int {
	x, errA := strconv.Atoi(a)
	y, errB := strconv.Atoi(b)
	switch {
	case errA == nil && errB == nil:
		return cmp.Compare(x, y)
	case errA == nil:
		return -1
	case errB == nil:
		return 1
	}
	return cmp.Compare(a, b)
}
