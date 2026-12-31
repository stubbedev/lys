package settings

import (
	"context"
	"errors"
	"maps"
	"math"
	"slices"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/programs"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
)

const (
	serverCommand = "command"
	serverURL     = "url"
	serverOAuth   = "oauth"

	// serverToolsWait is how long a server may take to start and tell its tools.
	serverToolsWait = 2 * time.Minute
)

var (
	agentServerForm = formOf(config.AgentMCPServer{Enabled: true, Transport: config.AgentMCPHTTP, TimeoutSeconds: 30})
	agentOAuthForm  = formOf(config.AgentMCPOAuth{})

	agentServersRow = namedCardsRow(agentServerCards())
)

func nameField(key string) *identityField {
	return &identityField{key: itemNameKey, label: key, unique: true, editor: func(k *kit, at valuePlace) identityControl {
		return newLiveText(k, slotOf[string](at), "")
	}}
}

func agentServerCards() cardSpec {
	f := agentServerForm
	return cardSpec{
		identity: nameField("settings-agents-server-name"),
		toggle:   &cardToggle{key: "enabled", nameKey: f.label("enabled")},
		fields: []cardField{{item: newServerForm, keys: []string{
			serverCommand, "env", serverURL, "transport", "headers", serverOAuth, "only-tools", "without-tools", "timeout-seconds",
		}}},
		blank: func() map[string]any { return map[string]any{itemNameKey: ""} },
		keep: func(item map[string]any) bool {
			return keyed(itemNameKey)(item) && (hasItems(item, serverCommand) || keyed(serverURL)(item))
		},
		clean:     withoutBlank,
		check:     checkedByName(programs.CheckMCPServers),
		addKey:    "settings-agents-server-add",
		collapsed: true,
	}
}

// serverForm is what a server is, a program on this computer or one on the
// web, and what the agents have of it.
type serverForm struct {
	onBox
	command      slot[[]string]
	url          slot[string]
	pick         *choicePick
	program, web *widget.Box
	controls     []control
}

func newServerForm(k *kit, field func(key string) valuePlace) control {
	t, f, grid := locale.T(), agentServerForm, k.formGrid()
	w := &serverForm{command: slotOf[[]string](field(serverCommand)), url: slotOf[string](field(serverURL)), program: gapBox(widget.Column), web: gapBox(widget.Column)}
	w.root = rootBox{gapBox(widget.Column), owned{w}}
	w.pick = newChoicePick(k, []string{t.Get("settings-agents-server-program"), t.Get("settings-agents-server-web")}, 0)
	w.pick.SetAccessibleName(t.Get("settings-agents-server-kind"))
	w.pick.OnSelect = func(i int) { w.show(i == 1) }
	w.root.Append(grid.row(grid.label(t.Get("settings-agents-server-kind")), w.pick, false), false)

	// A server is one of the two: what makes it one ends the other.
	either := func(key string) valuePlace {
		at := field(key)
		instead, one := map[string]string{serverCommand: serverURL, serverURL: serverCommand}[key]
		if !one {
			return at
		}
		return partPlace{valuePlace: at, write: func(v any) error {
			if err := at.set(v); err != nil || isBlank(v) {
				return err
			}
			return field(instead).unset()
		}}
	}
	rows := func(box *widget.Box, at func(key string) valuePlace, fields ...cardField) {
		controls, _ := fieldRows(k, box, fields, grid, at)
		w.controls = append(w.controls, controls...)
	}
	rows(w.program, either,
		filled(f.with(serverCommand, programWordsEditor)),
		filled(f.with("env", listOf(func(*kit) listSpec[pair] { return programVariables.spec() }))),
	)
	rows(w.web, either,
		filled(f.with(serverURL, func(k *kit, at valuePlace, _ config.FieldMeta) control {
			return newLiveText(k, slotOf[string](at), "https://mcp.example.org")
		})),
		f.field("transport"),
		filled(f.with("headers", listOf(func(*kit) listSpec[pair] { return addressHeaders.spec() }))),
	)
	w.web.Append(w.signIn(k, field(serverOAuth), rows), false)
	w.root.Append(w.program, false)
	w.root.Append(w.web, false)
	w.root.Append(k.note(t.Get("settings-agents-secret-note")), false)
	rows(w.root.Box, field,
		cardField{label: f.label("only-tools"), fill: true, item: newServerTools},
		f.with("timeout-seconds", patienceEditor),
	)
	w.follow()
	return w
}

// signIn is the program that the user registered for the sign-in of a server,
// out of sight while there is none: most servers need none.
func (w *serverForm) signIn(k *kit, at valuePlace, rows func(*widget.Box, func(key string) valuePlace, ...cardField)) *widget.Box {
	t, f := locale.T(), agentOAuthForm
	box, more := gapBox(widget.Column), gapBox(widget.Column)
	rows(more, func(key string) valuePlace { return within(at, key) },
		filled(f.with("client-id", liveTextEditor)),
		filled(f.with("client-secret", func(k *kit, at valuePlace, _ config.FieldMeta) control {
			c := newSecretChoice(k, slotOf[string](at), func() string { return "" })
			c.filling()
			return c
		})),
		filled(f.with("issuer", liveTextEditor)),
		f.with("callback-port", func(k *kit, at valuePlace, meta config.FieldMeta) control {
			return k.numberField(newNumber(k, numberSlot(at, meta.Kind), wholeSpin(0, math.MaxUint16)), bareCount)
		}),
	)
	toggle := k.modeToggle(t.Get("settings-agents-oauth-more"), t.Get("settings-agents-oauth-fewer"), more.SetVisible)
	box.AppendAligned(toggle.widget(), false, widget.AlignStart)
	box.Append(more, false)
	toggle.set(len(withoutZeros(slotOf[map[string]any](at).shown())) > 0)
	return box
}

func (w *serverForm) show(web bool) {
	w.program.SetVisible(!web)
	w.web.SetVisible(web)
}

// follow shows what the server is. One that is neither yet stays what the user
// chose.
func (w *serverForm) follow() {
	web := w.pick.Selected() == 1
	if w.url.shown() != "" {
		web = true
	} else if len(w.command.shown()) > 0 {
		web = false
	}
	at := 0
	if web {
		at = 1
	}
	w.pick.show(at)
	w.show(web)
}

func (w *serverForm) refresh() {
	for _, c := range w.controls {
		c.refresh()
	}
	w.follow()
}

// within is the part under key of the map at at.
func within(at valuePlace, key string) valuePlace {
	held := func() map[string]any { return slotOf[map[string]any](at).shown() }
	with := func(change func(map[string]any)) error {
		next := map[string]any{}
		maps.Copy(next, held())
		change(next)
		return at.set(next)
	}
	return partPlace{
		valuePlace: at,
		read:       func() (any, error) { return held()[key], nil },
		write:      func(v any) error { return with(func(m map[string]any) { m[key] = v }) },
		drop:       func() error { return with(func(m map[string]any) { delete(m, key) }) },
	}
}

// withoutZeros are the entries of held that say something.
func withoutZeros(held map[string]any) map[string]any {
	out := map[string]any{}
	for key, v := range held {
		if v != "" && v != int64(0) {
			out[key] = v
		}
	}
	return out
}

// serverTools are the tools of a server, those checked that the agents have.
// The server tells them once it is asked, which starts it.
type serverTools struct {
	onBox
	k             *kit
	name          slot[string]
	only, without slot[[]string]
	told          []agentsapi.ServerTool
	names         []string
	chips         *widget.ChoiceChips
	all           *widget.Label
	ask           *widget.Button
	state         *inlineState
}

func newServerTools(k *kit, field func(key string) valuePlace) control {
	t := locale.T()
	s := &serverTools{k: k, name: slotOf[string](field(itemNameKey)), only: slotOf[[]string](field("only-tools")), without: slotOf[[]string](field("without-tools")), state: k.inlineState()}
	s.root = rootBox{gapBox(widget.Column), owned{s}}
	s.all = k.note(t.Get("settings-agents-server-tools-all"))
	s.chips = newChipGroup(k, widget.ChooseMany, nil)
	s.chips.OnChanged = func(i int, on bool) { s.offer(s.names[i], on) }
	s.ask = k.iconTextButton(symbolic.ListChecks, t.Get("settings-agents-server-tools-ask"), s.read)
	s.root.Append(s.all, false)
	s.root.Append(s.chips, false)
	s.root.AppendAligned(s.ask, false, widget.AlignStart)
	s.root.Append(s.state.widget(), false)
	s.refresh()
	return s
}

func (s *serverTools) read() {
	type answer struct {
		tools []agentsapi.ServerTool
		err   error
	}
	name := s.name.shown()
	s.ask.SetEnabled(false)
	s.state.Loading(locale.T().Get("settings-agents-server-tools-asking"))
	async(s.k, func() answer {
		service, err := s.k.agents()
		if err != nil {
			return answer{err: err}
		}
		tools, err := callWithin(serverToolsWait, func(ctx context.Context) ([]agentsapi.ServerTool, error) { return service.ServerTools(ctx, name) })
		return answer{tools, errors.Join(err, service.Close())}
	}, func(a answer) {
		s.ask.SetEnabled(true)
		s.state.Result(locale.T().Get("settings-agents-server-tools-unread"), a.err)
		if a.err == nil {
			s.told = a.tools
			s.refresh()
		}
	})
}

func (s *serverTools) offered(tool string) bool {
	only := s.only.shown()
	return (len(only) == 0 || slices.Contains(only, tool)) && !slices.Contains(s.without.shown(), tool)
}

// offer has the agents have a tool, or not.
func (s *serverTools) offer(tool string, on bool) {
	if s.offered(tool) == on {
		return
	}
	if !on {
		s.without.change(s, func(names []string) []string { return append(slices.Clone(names), tool) })
		return
	}
	s.without.change(s, func(names []string) []string {
		return slices.DeleteFunc(slices.Clone(names), func(n string) bool { return n == tool })
	})
	if only := s.only.shown(); len(only) > 0 && !slices.Contains(only, tool) {
		s.only.commit(s, append(slices.Clone(only), tool))
	}
}

func (s *serverTools) refresh() {
	says := map[string]string{}
	var names []string
	for _, t := range s.told {
		names, says[t.Name] = append(names, t.Name), t.Description
	}
	for _, name := range slices.Concat(s.only.shown(), s.without.shown()) {
		if !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	if !slices.Equal(names, s.names) {
		s.names = names
		s.chips.Clear()
		for _, name := range names {
			label := s.k.label(name)
			label.SetTooltip(says[name])
			s.chips.Append(label)
		}
	}
	markChips(s.chips, func(i int) bool { return s.offered(s.names[i]) })
	s.chips.SetVisible(len(s.names) > 0)
	s.all.SetVisible(len(s.names) == 0)
}
