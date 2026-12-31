package settings

import (
	"log"
	"slices"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/settings/internal/keys"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

var launcherMouseTokens = []string{"MousePrimary", "MouseDPrimary", "MouseSecondary", "MouseDSecondary", "MouseMiddle", "ScrollUp", "ScrollDown", "ScrollLeft", "ScrollRight"}

// launcherKeySeparator parts the keys of one launcher action.
const launcherKeySeparator = ","

func launcherActionLabel(action string) string {
	t := locale.T()
	if n, ok := strings.CutPrefix(action, config.LauncherCustomActionPrefix); ok {
		if v, err := strconv.ParseInt(n, 10, 64); err == nil {
			return t.Get("settings-launcher-kb-custom", i18n.Int("n", v))
		}
	}
	return t.Get("settings-launcher-kb-" + action)
}

type launcherBindings struct {
	onBox
	k      *kit
	slot   slot[map[string]string]
	input  launcherInput
	rows   []func()
	resets []resetButton
}

// launcherInput is what a launcher binding is made with: its actions'
// default bindings, the editor picking an action's first binding, and
// how a binding's parts read.
type launcherInput struct {
	defaults []config.LauncherBinding
	pick     func(b *launcherBindings, d config.LauncherBinding) (widget.Widget, func(first string))
	labels   func(parts []string) []string
}

var (
	launcherKeyInput = launcherInput{
		defaults: config.LauncherDefaultKeybindings,
		pick:     (*launcherBindings).keyRecorder,
		labels:   func(parts []string) []string { return parts },
	}
	launcherMouseInput = launcherInput{
		defaults: config.LauncherDefaultMouseBindings,
		pick:     (*launcherBindings).mousePick,
		labels:   launcherMouseLabels,
	}
	launcherKeysRow  = launcherBindingsRow(launcherKeyInput)
	launcherMouseRow = launcherBindingsRow(launcherMouseInput)
)

func launcherBindingsRow(input launcherInput) rowOpt {
	return func(r *rowSpec) {
		r.fullWidth = true
		r.editor = func(k *kit, s valuePlace, _ config.FieldMeta) control {
			return newLauncherBindings(k, textsOf(s), input)
		}
	}
}

func newLauncherBindings(k *kit, s slot[map[string]string], input launcherInput) *launcherBindings {
	b := &launcherBindings{k: k, slot: s, input: input}
	b.root = rootBox{gapBox(widget.Column), owned{b}}
	b.root.AddClass("launcher-bindings")
	list := widget.NewItemGroup()
	for _, d := range input.defaults {
		list.Append(b.row(d))
	}
	b.root.Append(list, false)
	return b
}

func (b *launcherBindings) keys(d config.LauncherBinding) (string, bool) {
	if v, ok := b.slot.shown()[d.Action]; ok {
		return v, true
	}
	return d.Keys, false
}

// bind presses action with keys.
func (b *launcherBindings) bind(action, keys string) {
	b.slot.change(b, func(own map[string]string) map[string]string { return withText(own, action, keys) })
	b.refresh()
}

// release puts action back to its default keys.
func (b *launcherBindings) release(action string) {
	b.slot.change(b, func(own map[string]string) map[string]string {
		delete(own, action)
		return own
	})
	b.refresh()
}

func (b *launcherBindings) row(d config.LauncherBinding) widget.Widget {
	reset := b.k.resetButton("settings-launcher-kb-reset", func() { b.release(d.Action) })
	b.resets = append(b.resets, reset)
	editor, sync := b.input.pick(b, d)
	row := b.k.row(launcherActionLabel(d.Action), "").withActions(reset.button).withControl(editor)
	also := gapBox(widget.Row)
	row.AddDetail(also)
	shown := ""
	also.SetVisible(false)
	refresh := func() {
		stored, overridden := b.keys(d)
		first, rest, more := strings.Cut(stored, launcherKeySeparator)
		if rest != shown {
			shown = rest
			also.Clear()
			also.SetVisible(more)
			if more {
				b.showAlso(also, strings.Split(rest, launcherKeySeparator))
			}
		}
		reset.show(overridden)
		sync(strings.TrimSpace(first))
	}
	b.rows = append(b.rows, refresh)
	refresh()
	return row
}

// keyRecorder records an action's first key; emptying it puts the
// action back to its default keys.
func (b *launcherBindings) keyRecorder(d config.LauncherBinding) (widget.Widget, func(first string)) {
	rec := b.k.shortcutRecorder(launcherActionLabel(d.Action), unsetResets)
	syncing := false
	rec.OnChanged = func(accel string) {
		if syncing {
			return
		}
		if accel == "" {
			b.release(d.Action)
			return
		}
		c, err := keys.Accel.Parse(accel)
		if err != nil {
			log.Panicf("settings: the recorder recorded %v", err)
		}
		rofi, ok := c.Rofi()
		if !ok {
			log.Panicf("settings: the recorder recorded %q, which is no key", accel)
		}
		b.bind(d.Action, rofi)
	}
	return rec, func(first string) {
		syncing = true
		defer func() { syncing = false }()
		c, err := keys.Rofi.Parse(first)
		accel, ok := "", false
		if err == nil {
			accel, ok = c.Accel()
		}
		if !ok {
			rec.SetAccel("")
			rec.SetError(locale.T().Get("settings-launcher-kb-unreadable", i18n.Str("keys", keys.Rofi.Text(first))))
			return
		}
		rec.SetAccel(accel)
	}
}

// mousePick picks an action's first pointer binding from the buttons.
func (b *launcherBindings) mousePick(d config.LauncherBinding) (widget.Widget, func(first string)) {
	pick := widget.NewDropdown(widget.TextFace{Font: b.k.face, Px: b.k.textPx()}, launcherMouseLabels(launcherMouseTokens), 0)
	pick.SetAccessibleName(launcherActionLabel(d.Action))
	syncing := false
	pick.OnSelect = func(i int) {
		if !syncing && i >= 0 && i < len(launcherMouseTokens) {
			b.bind(d.Action, launcherMouseTokens[i])
		}
	}
	return pick, func(first string) {
		syncing = true
		defer func() { syncing = false }()
		if i := slices.Index(launcherMouseTokens, first); i >= 0 {
			pick.SetSelected(i)
		}
	}
}

// showAlso draws an action's further keys after the first in also, as
// keycaps after the word saying they work too.
func (b *launcherBindings) showAlso(also *widget.Box, more []string) {
	also.AppendAligned(b.k.label(locale.T().Get("settings-launcher-kb-also"), css.Caption, css.DimLabel), false, widget.AlignCenter)
	for _, key := range more {
		also.AppendAligned(b.k.keycaps(b.input.labels(keys.Rofi.Labels(strings.TrimSpace(key)))).widget(), false, widget.AlignCenter)
	}
}

// launcherMouseLabels are parts of a pointer binding as they read: a
// rofi mouse name by its message, any other part as it is.
func launcherMouseLabels(parts []string) []string {
	t := locale.T()
	out := make([]string, len(parts))
	for i, p := range parts {
		out[i] = p
		if slices.Contains(launcherMouseTokens, p) {
			out[i] = t.Get("settings-launcher-mouse-" + strings.ToLower(p))
		}
	}
	return out
}

func (b *launcherBindings) refresh() {
	for _, r := range b.rows {
		r()
	}
}
