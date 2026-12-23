package settings

import (
	"log"
	"maps"
	"reflect"
	"slices"
	"strings"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/settings/internal/keys"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/settings/internal/wmconfig"
	"github.com/stubbedev/lys/ui/widget"
)

const (
	actionKey      = "action"
	descriptionKey = "description"
	execAction     = wmconfig.ExecAction
	// emptyIsolate is what an empty argument reads as in a message.
	emptyIsolate = "\u2068\u2069"
	// argOmitted stands for the arguments an action is given without: the
	// first one its label selects on, and an optional slot left out.
	argOmitted = "default"
)

// boundAction is a bind's action split into lys-wm's action name and its
// arguments.
type boundAction struct {
	name string
	args []string
}

func splitAction(text string) boundAction {
	words := strings.Fields(text)
	if len(words) == 0 {
		return boundAction{}
	}
	return boundAction{name: words[0], args: words[1:]}
}

func (a boundAction) argText() string { return strings.Join(a.args, " ") }

// bindNames names binds by what they do: lys-wm's actions, and the
// installed apps by the command that launches each.
type bindNames struct {
	actions  []wmconfig.Action
	launches map[string]string
}

func (n bindNames) known(name string) bool {
	return slices.ContainsFunc(n.actions, func(a wmconfig.Action) bool { return a.Name == name })
}

// actionLabel is what the action text does, and whether lys-wm knows its
// action; an unknown one reads as written.
func (n bindNames) actionLabel(text string) (string, bool) {
	a := splitAction(text)
	if !n.known(a.name) {
		return strings.TrimSpace(text), false
	}
	t := locale.T()
	if app, ok := n.launches[a.argText()]; ok && a.name == execAction {
		return t.Get("wm-action-launch", i18n.Str("app", app)), true
	}
	key := "wm-action-" + a.name
	if !t.Has(key) {
		log.Panicf("settings: lys-wm's action %s has no label", a.name)
	}
	first, rest := argOmitted, ""
	if len(a.args) > 0 {
		first, rest = a.args[0], strings.Join(a.args[1:], " ")
	}
	label := t.Get(key, i18n.Str("first", first), i18n.Str("args", a.argText()), i18n.Str("rest", rest))
	return strings.TrimSpace(strings.ReplaceAll(label, emptyIsolate, "")), true
}

// bindLabel titles a bind: its own description, else what its action
// does, else that it is a new shortcut, nothing set yet.
func (n bindNames) bindLabel(item map[string]any) string {
	if d, _ := item[descriptionKey].(string); strings.TrimSpace(d) != "" {
		return d
	}
	if text, _ := item[actionKey].(string); strings.TrimSpace(text) != "" {
		label, _ := n.actionLabel(text)
		return label
	}
	return locale.T().Get("wm-binds-new")
}

func (n bindNames) unknown(item map[string]any) bool {
	text, _ := item[actionKey].(string)
	return strings.TrimSpace(text) != "" && !n.known(splitAction(text).name)
}

const (
	bindsKey   = "binds"
	submapsKey = "submaps"
)

// clashOwner is a chord held outside a card list by a bind, in mode
// when the bind is a submap's. It is named only when a clash shows it:
// a list checks its chords against every other bind's on each refresh,
// and naming a bind reads its action's label.
type clashOwner struct {
	value string
	bind  map[string]any
	names *bindNames
	mode  string
}

// owner is what holds the chord: what its bind does, in its mode.
func (o clashOwner) owner() string {
	label := o.names.bindLabel(o.bind)
	if o.mode == "" {
		return label
	}
	return locale.T().Get("wm-binds-clash-mode", i18n.Str("label", label), i18n.Str("mode", o.mode))
}

// bindOwners are the chords of binds, each held by its bind, in mode
// when they are a submap's.
func bindOwners(items any, names *bindNames, mode string) []clashOwner {
	list, _ := items.([]any)
	out := make([]clashOwner, 0, len(list))
	for _, it := range list {
		m, _ := it.(map[string]any)
		chord, _ := m[chordKey].(string)
		if strings.TrimSpace(chord) == "" {
			continue
		}
		out = append(out, clashOwner{value: chord, bind: m, names: names, mode: mode})
	}
	return out
}

// submapOwners are the chords every submap binds, the submaps in name
// order.
func submapOwners(w *wmBackend, names *bindNames) []clashOwner {
	submaps, _ := w.held(submapsKey).(map[string]any)
	var out []clashOwner
	for _, mode := range slices.Sorted(maps.Keys(submaps)) {
		out = append(out, bindOwners(submaps[mode], names, mode)...)
	}
	return out
}

// normalBind is a bind compared by meaning: its chord as the clash check
// reads it and its action's words, the rest as written.
func normalBind(m map[string]any) map[string]any {
	out := maps.Clone(m)
	out[chordKey] = bindChord(m)
	out[actionKey] = bindAction(m)
	return out
}

func bindChord(m map[string]any) chordIdentity {
	chord, _ := m[chordKey].(string)
	return identifyChord(chord)
}

// bindDefaults are the built-in binds a bind can go back to, each read
// once with its meaning beside it, chord and action, so going through a
// list of binds reads each built-in once, not once for every bind.
type bindDefaults struct {
	builtIn []map[string]any
	normal  []map[string]any
	chords  []chordIdentity
	actions []string
	// held is the chords the binds asked about hold, and identities the
	// chords written read as, both kept between asks.
	held       map[chordIdentity]bool
	identities map[string]chordIdentity
}

func newBindDefaults(defaults []any) *bindDefaults {
	b := &bindDefaults{held: map[chordIdentity]bool{}, identities: map[string]chordIdentity{}}
	for _, d := range defaults {
		m, ok := d.(map[string]any)
		if !ok {
			continue
		}
		b.builtIn = append(b.builtIn, m)
		b.normal = append(b.normal, normalBind(m))
		b.chords = append(b.chords, bindChord(m))
		b.actions = append(b.actions, bindAction(m))
	}
	return b
}

// chordOf is the bind's chord as the clash check reads it, each chord
// written read once.
func (b *bindDefaults) chordOf(m map[string]any) chordIdentity {
	chord, _ := m[chordKey].(string)
	id, ok := b.identities[chord]
	if !ok {
		id = identifyChord(chord)
		b.identities[chord] = id
	}
	return id
}

// of is the built-in bind that bind i of items goes back to: the one it
// repeats with other flags or description, else the one doing its action
// on a chord no bind holds, else the one on its chord. A bind that is
// built in, or has none to go back to, has no default.
func (b *bindDefaults) of(items []map[string]any, i int) (map[string]any, bool) {
	chord, action := b.chordOf(items[i]), bindAction(items[i])
	var own map[string]any
	for j, d := range b.normal {
		if b.chords[j] != chord || b.actions[j] != action {
			continue
		}
		if own == nil {
			own = normalBind(items[i])
		}
		if reflect.DeepEqual(d, own) {
			return nil, false
		}
	}
	clear(b.held)
	for _, m := range items {
		b.held[b.chordOf(m)] = true
	}
	for _, match := range []func(j int) bool{
		func(j int) bool { return b.chords[j] == chord && b.actions[j] == action },
		func(j int) bool { return b.actions[j] == action && !b.held[b.chords[j]] },
		func(j int) bool { return b.chords[j] == chord },
	} {
		for j := range b.builtIn {
			if match(j) {
				return maps.Clone(b.builtIn[j]), true
			}
		}
	}
	return nil, false
}

// clashWith is the first of others holding chord, by the clash check the
// card lists use.
func clashWith(chord string, others []clashOwner) (clashOwner, bool) {
	if strings.TrimSpace(chord) == "" {
		return clashOwner{}, false
	}
	values := make([]string, 0, len(others)+1)
	values = append(values, chord)
	for _, o := range others {
		values = append(values, o.value)
	}
	p := chordClashes(values, identifyChord)[0]
	if p < 1 {
		return clashOwner{}, false
	}
	return others[p-1], true
}

// launchNames are the installed apps' names by the command each launches.
func launchNames(ix installedApps) map[string]string {
	out := make(map[string]string, len(ix.shown))
	for _, a := range ix.shown {
		cmd, err := appCommand(a)
		if err != nil {
			log.Printf("settings: %v", err)
			continue
		}
		if _, taken := out[cmd]; !taken {
			out[cmd] = a.DisplayName()
		}
	}
	return out
}

// bindAside is a bind card's header beside its title: the unknown-action
// mark and the chord's keycaps.
type bindAside struct {
	*widget.Box
	k       *kit
	names   *bindNames
	unknown *widget.Badge
	keys    *widget.Box
	shown   []string
}

func newBindAside(k *kit, names *bindNames) cardAside {
	t := locale.T()
	a := &bindAside{Box: gapBox(widget.Row), k: k, names: names, keys: gapBox(widget.Row)}
	a.unknown = k.badge(t.Get("wm-binds-unknown-action"), "warning")
	a.unknown.SetTooltip(t.Attr("wm-binds-unknown-action", "description"))
	a.AppendAligned(a.unknown, false, widget.AlignCenter)
	a.AppendAligned(a.keys, false, widget.AlignCenter)
	return a
}

func (a *bindAside) show(item map[string]any) {
	a.unknown.SetVisible(a.names.unknown(item))
	chord, _ := item[chordKey].(string)
	var labels []string
	if strings.TrimSpace(chord) != "" {
		labels = keys.WM.Labels(chord)
	}
	if slices.Equal(labels, a.shown) {
		return
	}
	a.shown = labels
	a.keys.Clear()
	if len(labels) > 0 {
		a.keys.AppendAligned(a.k.keycaps(labels), false, widget.AlignCenter)
	}
}
