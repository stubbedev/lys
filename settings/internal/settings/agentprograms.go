package settings

import (
	"cmp"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/stubbedev/lys/agents/library"
	"github.com/stubbedev/lys/agents/programs"
	"github.com/stubbedev/lys/agents/toolname"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shlex"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
)

// programWords is a program and its arguments as the one line a command field
// shows. No shell reads it.
func programWords(at valuePlace) slot[string] {
	return mapped(slotOf[[]string](at), func(words []string) (string, error) {
		quoted := make([]string, len(words))
		for i, word := range words {
			var err error
			if quoted[i], err = shlex.Quote(word); err != nil {
				return "", fmt.Errorf("word %d of the command: %w", i+1, err)
			}
		}
		return strings.Join(quoted, " "), nil
	}, func(line string) ([]string, error) {
		words, ok := shlex.Split(line)
		if !ok {
			return nil, errors.New("a quote of the command is not closed")
		}
		return words, nil
	})
}

func programWordsEditor(k *kit, at valuePlace, _ config.FieldMeta) control {
	return newChoiceEditor(k, programWords(at), choiceSpec{list: k.lists["Program"], free: true, browse: (*kit).appCommandButton})
}

func patienceEditor(k *kit, at valuePlace, meta config.FieldMeta) control {
	return k.numberField(newNumber(k, numberSlot(at, meta.Kind), wholeSpin(1, programs.MostPatience)), unitSeconds)
}

// withoutBlank is item without what it leaves empty, which then is as it is
// when nobody sets it.
func withoutBlank(item map[string]any) map[string]any {
	out := make(map[string]any, len(item))
	for key, v := range item {
		if inner, ok := v.(map[string]any); ok {
			v = withoutBlank(inner)
		}
		if !isBlank(v) {
			out[key] = v
		}
	}
	return out
}

func isBlank(v any) bool {
	switch v := v.(type) {
	case nil:
		return true
	case string:
		return v == ""
	case []any:
		return len(v) == 0
	case map[string]any:
		return len(v) == 0
	}
	return false
}

func hasItems(item map[string]any, key string) bool {
	held, _ := item[key].([]any)
	return len(held) > 0
}

const (
	hookEvent   = "event"
	hookMatcher = "matcher"
	hookCommand = "command"
)

var agentHookForm = formOf(config.AgentHook{TimeoutSeconds: 30})

func agentHookCards(*kit) cardSpec {
	f := agentHookForm
	return cardSpec{
		title: hookTitle,
		icon:  func(map[string]any) string { return symbolic.Zap },
		fields: []cardField{
			filled(f.group(f.label(hookEvent), []string{hookEvent, hookMatcher}, newHookMoment)),
			filled(f.with(hookCommand, programWordsEditor)),
			f.with(itemNameKey, liveTextEditor),
			f.with("timeout-seconds", patienceEditor),
		},
		blank: func() map[string]any { return map[string]any{hookEvent: string(config.AgentHookPreToolUse)} },
		keep:  func(item map[string]any) bool { return hasItems(item, hookCommand) },
		clean: withoutBlank,
		check: func(items []map[string]any) func() error {
			return func() error {
				hooks, err := config.Decoded[[]config.AgentHook](plainOf(items))
				if err != nil {
					return err
				}
				return programs.CheckHooks(hooks)
			}
		},
		addKey:    "settings-agents-hook-add",
		collapsed: true,
	}
}

func hookEventLabel(event string) string {
	return locale.T().Get(config.EnumLabelKey("AgentHookEvent", event))
}

// hookTitle is what a hook is called, or its program, with when it runs.
func hookTitle(item map[string]any, _ int) string {
	name := valueText(item[itemNameKey])
	if command, err := decodeAs[[]string](item[hookCommand]); err == nil && len(command) > 0 {
		name = cmp.Or(name, filepath.Base(command[0]))
	}
	when := hookEventLabel(valueText(item[hookEvent]))
	if name == "" {
		return when
	}
	return i18n.Detail(name, when)
}

// nameAlternatives is a matcher that only lists names.
var nameAlternatives = regexp.MustCompile(`^[A-Za-z0-9_-]+(\|[A-Za-z0-9_-]+)*$`)

// matchedNames is the matcher at at as the names it lists. An expression that
// somebody wrote is one item, kept as it is.
func matchedNames(at valuePlace) slot[[]string] {
	return mapped(slotOf[string](at), func(matcher string) ([]string, error) {
		switch {
		case matcher == "":
			return nil, nil
		case nameAlternatives.MatchString(matcher):
			return strings.Split(matcher, "|"), nil
		}
		return []string{matcher}, nil
	}, func(names []string) (string, error) { return strings.Join(names, "|"), nil })
}

// hookMoment is when a hook runs: the event and, where there are several of
// what it is about, for which of them.
type hookMoment struct {
	onBox
	event   slot[string]
	pick    *choiceControl
	matches []hookMatches
}

// hookMatches are the names that the hooks of some events may be for.
type hookMatches struct {
	of          func(config.AgentHookEvent) bool
	every, only string
	box         *widget.Box
	note        *widget.Label
	list        *choiceListEditor[string]
}

func ofAgents(e config.AgentHookEvent) bool { return e == config.AgentHookSubagentStop }

func ofTools(e config.AgentHookEvent) bool { return programs.Matched(e) && !ofAgents(e) }

func newHookMoment(k *kit, places []valuePlace) control {
	matcher := slotOf[string](places[1])
	m := &hookMoment{event: slotOf[string](places[0])}
	m.root = rootBox{gapBox(widget.Column), owned{m}}
	event := m.event
	event.write = func(to string) error {
		if !programs.Matched(config.AgentHookEvent(to)) || ofAgents(config.AgentHookEvent(to)) != ofAgents(config.AgentHookEvent(m.event.shown())) {
			if err := matcher.unset(); err != nil {
				return err
			}
		}
		return m.event.set(to)
	}
	m.pick = newChoiceControl(k, event.then(func() { m.refresh() }), enumChoice(agentHookForm.meta(hookEvent)))
	m.pick.SetAccessibleName(locale.T().Get(agentHookForm.label(hookEvent)))
	m.root.AppendAligned(m.pick.widget(), false, widget.AlignEnd)
	for _, one := range []struct {
		of          func(config.AgentHookEvent) bool
		every, only string
		names       lister
	}{
		{ofTools, "settings-agents-hook-every-tool", "settings-agents-hook-tools", withExpression(matcher, fixed(toolname.All()...))},
		{ofAgents, "settings-agents-hook-every-agent", "settings-agents-hook-agents", withExpression(matcher, agentKinds(k))},
	} {
		h := hookMatches{of: one.of, every: one.every, only: one.only, box: gapBox(widget.Column), note: k.note("")}
		h.list = newChoiceListEditor(k, matchedNames(places[1]).then(func() { h.tell(matcher) }), one.names, unorderedChoices)
		h.box.Append(h.note, false)
		h.box.Append(h.list.widget(), false)
		m.root.Append(h.box, false)
		h.tell(matcher)
		m.matches = append(m.matches, h)
	}
	m.show()
	return m
}

func (h hookMatches) tell(matcher slot[string]) {
	key := h.only
	if matcher.shown() == "" {
		key = h.every
	}
	h.note.SetText(locale.T().Get(key))
}

func (m *hookMoment) show() {
	event := config.AgentHookEvent(m.event.shown())
	for _, h := range m.matches {
		h.box.SetVisible(h.of(event))
	}
}

func (m *hookMoment) refresh() {
	m.pick.refresh()
	for _, h := range m.matches {
		h.list.refresh()
	}
	m.show()
}

// withExpression are names, and the expression that is the matcher now, which
// is none of them.
func withExpression(matcher slot[string], names lister) lister {
	held := matcher.shown()
	return func() []choice {
		out := names()
		if held != "" && !nameAlternatives.MatchString(held) {
			out = append(out, choice{value: held, label: held})
		}
		return out
	}
}

// agentKinds are the kinds of agent there are, those of the user too.
func agentKinds(k *kit) lister {
	return func() []choice {
		kinds, err := library.New(k.env).Agents(library.Project{})
		if err != nil {
			logUnread(config.AgentHooksPath, fmt.Errorf("list the kinds of agent: %w", err))
			kinds = library.Builtin()
		}
		names := make([]string, len(kinds))
		for i, kind := range kinds {
			names[i] = kind.Name
		}
		return fixed(names...)()
	}
}

// checkedByName is a check of cards that are the entries of a map of T.
func checkedByName[T any](check func(map[string]T) error) func([]map[string]any) func() error {
	return func(items []map[string]any) func() error {
		return func() error {
			held, err := namedItems(items)
			if err != nil {
				return err
			}
			named, err := config.Decoded[map[string]T](held)
			if err != nil {
				return err
			}
			return check(named)
		}
	}
}

func namedCardsRow(spec cardSpec) rowOpt {
	return func(r *rowSpec) {
		r.fullWidth = true
		r.editor = func(k *kit, at valuePlace, _ config.FieldMeta) control {
			return newCardList(k, namedItemsSlot(slotOf[map[string]any](at)), spec)
		}
	}
}
