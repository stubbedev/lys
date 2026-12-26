package settings

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/settings/internal/wmconfig"
	"github.com/stubbedev/lys/ui/widget"
)

const wmArgType = "WmArg"

// actionForm is how an action's arguments are edited.
type actionForm int

const (
	formNone actionForm = iota
	formFields
	formText
	formOutside
)

// wmActionEditor edits a lys-wm action: the action picked from lys-wm's
// list, its arguments by the form lys-wm describes for it, and as text
// where the arguments are outside that form or it has none the editor
// builds.
type wmActionEditor struct {
	onBox
	k        *kit
	slot     slot[string]
	names    bindNames
	grammars map[string]argGrammar
	pick     *widget.Button
	picked   *widget.Label
	outside  *widget.Badge
	args     *widget.Box
	controls []control
	name     string
	form     actionForm
	values   argValues
	shape    string
	written  string
}

func newWMActionEditor(k *kit, s slot[string], actions []wmconfig.Action) *wmActionEditor {
	t := locale.T()
	e := &wmActionEditor{k: k, slot: s, names: bindNames{actions: actions}, grammars: map[string]argGrammar{}}
	e.root = rootBox{gapBox(widget.Column), owned{e}}
	for _, a := range actions {
		if a.Args == "" {
			e.grammars[a.Name] = argGrammar{}
			continue
		}
		if g, err := parseArgGrammar(a.Args); err == nil {
			e.grammars[a.Name] = g
		}
	}
	e.picked = k.label("", "action-picked")
	e.picked.SetEllipsize(widget.EllipsizeEnd)
	content := gapBox(widget.Row)
	content.AppendAligned(e.picked, true, widget.AlignCenter)
	content.AppendAligned(k.icon(symbolic.ChevronDown, "action-pick-icon"), false, widget.AlignCenter)
	e.pick = k.roleButton(rolePicker, content, e.open)
	e.pick.SetAccessibleName(t.Get("wm-action-pick"))
	e.pick.SetTooltip(t.Get("wm-action-pick"))
	e.outside = k.badge(t.Get("wm-action-args-outside"), "warning")
	e.outside.SetTooltip(t.Attr("wm-action-args-outside", "description"))
	head := gapBox(widget.Row)
	head.AppendAligned(e.pick, true, widget.AlignCenter)
	head.AppendAligned(e.outside, false, widget.AlignCenter)
	e.args = gapBox(widget.Column)
	e.root.Append(head, false)
	e.root.Append(e.args, false)
	e.refresh()
	return e
}

func (e *wmActionEditor) open() {
	if e.k.pickers == nil {
		return
	}
	openChoicePicker(e.k, e.pick, e.choices(), e.choose)
}

// choices are lys-wm's actions by group, each read as what it does and
// found by its name too.
func (e *wmActionEditor) choices() []choice {
	type entry struct {
		choice
		category bindCategory
	}
	entries := make([]entry, 0, len(e.names.actions))
	for _, a := range e.names.actions {
		entries = append(entries, entry{choice{value: a.Name, label: e.names.actionLabel(a.Name), group: a.Name}, e.names.category(map[string]any{actionKey: a.Name})})
	}
	slices.SortStableFunc(entries, func(x, y entry) int {
		return cmp.Or(cmp.Compare(x.category, y.category), strings.Compare(x.label, y.label))
	})
	out := make([]choice, len(entries))
	for i, en := range entries {
		out[i] = en.choice
	}
	return out
}

// choose takes the picked action with the arguments its form starts with.
func (e *wmActionEditor) choose(name string) {
	if name == e.name {
		return
	}
	text := name
	if g, ok := e.grammars[name]; ok {
		text = strings.TrimSpace(name + " " + g.format(g.blank()))
	}
	e.write(text)
}

func (e *wmActionEditor) write(text string) {
	e.written = text
	e.slot.commit(e, text)
	e.refresh()
}

func (e *wmActionEditor) refresh() {
	text := e.slot.shown()
	a := splitAction(text)
	if text != e.written || a.name != e.name || e.form != formFields {
		e.parse(a)
	}
	e.written = text
	label := e.names.actionLabel(text)
	if a.name == "" {
		label = locale.T().Get("wm-action-pick")
	}
	e.picked.SetText(label)
	e.outside.SetVisible(e.form == formOutside)
	if shape := e.shapeKey(); shape != e.shape {
		e.shape = shape
		e.build()
		return
	}
	for _, c := range e.controls {
		c.refresh()
	}
}

func (e *wmActionEditor) parse(a boundAction) {
	e.name, e.values = a.name, nil
	g, ok := e.grammars[a.name]
	switch {
	case a.name == "":
		e.form = formNone
	case !e.names.known(a.name):
		e.form = formText
	case !ok:
		e.form = formText
	case len(g) == 0 && len(a.args) == 0:
		e.form = formNone
	default:
		values, matched := g.match(a.argText())
		e.form, e.values = formFields, values
		if !matched {
			e.form, e.values = formOutside, nil
		}
	}
}

func (e *wmActionEditor) shapeKey() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s|%d", e.name, e.form)
	for _, v := range e.values {
		fmt.Fprintf(&b, "|%d", v.alt)
	}
	return b.String()
}

func (e *wmActionEditor) build() {
	e.args.Clear()
	e.controls = nil
	switch e.form {
	case formText, formOutside:
		e.add(nil, newText(e.k, e.argsText(), false))
	case formFields:
		g := e.grammars[e.name]
		for i, s := range g {
			e.buildSlot(i, s)
		}
	}
	e.args.SetVisible(len(e.controls) > 0)
}

func (e *wmActionEditor) add(lead widget.Widget, controls ...control) {
	row := gapBox(widget.Row)
	if lead != nil {
		row.AppendAligned(lead, false, widget.AlignCenter)
	}
	for _, c := range controls {
		row.AppendAligned(c.widget(), true, widget.AlignCenter)
		e.controls = append(e.controls, c)
	}
	e.args.Append(row, false)
}

// argsText is the arguments as one text, the action's name kept.
func (e *wmActionEditor) argsText() slot[string] {
	return keptSlot(func() string { return splitAction(e.slot.shown()).argText() }, func(args string) {
		e.write(strings.TrimSpace(e.name + " " + collapseSpaces(args)))
	})
}

func (e *wmActionEditor) store() {
	g := e.grammars[e.name]
	e.write(strings.TrimSpace(e.name + " " + g.format(e.values)))
}

func argMeta(variants []string) config.FieldMeta {
	return config.FieldMeta{Kind: config.FieldEnum, Variants: variants, Type: wmArgType}
}

func argLabel(key string) string {
	return enumLabels(argMeta([]string{key}))[0]
}

func (e *wmActionEditor) buildSlot(i int, s argSlot) {
	if lits, ok := s.literals(); ok && s.optional && len(lits) == 1 {
		on := keptSlot(func() bool { return e.values[i].alt == 0 }, func(on bool) {
			e.values[i] = slotValue{alt: -1}
			if on {
				e.values[i] = s.choose(0)
			}
			e.store()
		})
		e.add(e.k.label(argLabel(lits[0]), "action-arg-label"), newToggle(e.k, on))
		return
	}
	keys := s.altKeys()
	pick := keptSlot(func() string {
		if e.values[i].alt < 0 {
			return argOmitted
		}
		return argAltKey(s.alts[e.values[i].alt])
	}, func(key string) {
		e.values[i] = slotValue{alt: -1}
		if j := slices.IndexFunc(s.alts, func(a argAlt) bool { return argAltKey(a) == key }); j >= 0 {
			e.values[i] = s.choose(j)
		}
		e.store()
	})
	var controls []control
	if len(keys) > 1 {
		controls = append(controls, newChoiceControl(e.k, pick, enumChoice(argMeta(keys))))
	}
	if alt := e.values[i].alt; alt >= 0 {
		for j, w := range s.alts[alt] {
			for h, hole := range w.holes() {
				controls = append(controls, hole.kind().control(e.k, e.holeSlot(holeAt{i, j, h}, w), w, hole))
			}
		}
	}
	if len(controls) > 0 {
		e.add(nil, controls...)
	}
}

type holeAt struct{ slot, word, hole int }

func (e *wmActionEditor) holeSlot(at holeAt, w argWord) slot[string] {
	word := func() *wordValue { return &e.values[at.slot].words[at.word] }
	s := keptSlot(func() string { return word().holes[at.hole] }, func(text string) {
		wv := word()
		wv.holes[at.hole] = strings.TrimSpace(text)
		wv.present = !w.optional || wv.holes[at.hole] != ""
		e.store()
	})
	s.drop = func() error { return s.write("") }
	s.say = e.slot.unread
	return s
}

func (textHole) control(k *kit, s slot[string], w argWord, hole argHole) control {
	return placeholderText(k, s, w, hole)
}

func (restHole) control(k *kit, s slot[string], w argWord, hole argHole) control {
	return placeholderText(k, s, w, hole)
}

func placeholderText(k *kit, s slot[string], w argWord, hole argHole) control {
	c := newText(k, s, w.optional)
	c.root.SetPlaceholder(argLabel(string(hole)))
	return c
}

func (commandHole) control(k *kit, s slot[string], _ argWord, _ argHole) control {
	return newChoiceEditor(k, s, choiceSpec{list: fixed(), free: true, browse: (*kit).appCommandButton})
}

func (n numberHole) control(k *kit, s slot[string], _ argWord, _ argHole) control {
	number := mapped(s, func(text string) (float64, error) {
		if text == "" {
			return 0, nil
		}
		return strconv.ParseFloat(text, 64)
	}, func(v float64) (string, error) { return strconv.FormatFloat(v, 'f', -1, 64), nil })
	return newNumber(k, number, n.bounds)
}
