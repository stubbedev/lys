package settings

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/toolname"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/authchallenge"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

const plainSecret = "hunter2-hunter2"

const programsYAML = `agents:
  hooks:
    - event: PostToolUse
      command: [/usr/bin/gofmt, "-w", "a file.go"]
      matcher: edit|write
    - event: PreToolUse
      command: [notify]
      matcher: mcp_.*
      name: Tell me
  mcp-servers:
    tracker:
      command: [tracker-mcp, serve]
      env: {TRACKER_TOKEN: "${TRACKER}", OLD_TOKEN: ` + plainSecret + `}
      without-tools: [remove]
    wiki:
      enabled: false
      url: https://wiki.example.org/mcp
      headers: {Authorization: "Bearer ${WIKI}"}
      oauth: {client-id: lys, client-secret: ` + plainSecret + `}
  language-servers:
    gopls:
      settings: {gopls: {staticcheck: true}}
    nixd:
      command: [nixd]
      languages: {.nix: nix}
      roots: [flake.nix]
`

func programsKit(t *testing.T, yaml string, ctl *fakeAgents) *kit {
	t.Helper()
	k := testKit(t, yaml)
	k.host.environ = func() []string {
		return []string{"TRACKER=" + plainSecret, "WIKI=" + plainSecret, "HOME=/home/ada", "=odd"}
	}
	k.host.env = atHome
	k.agents = func() (agentsControl, error) { return ctl, nil }
	return k
}

// withPrograms gives k the programs of programsYAML.
func withPrograms(t *testing.T, k *kit) {
	t.Helper()
	from := programsKit(t, programsYAML, &fakeAgents{})
	for _, path := range []string{config.AgentHooksPath, config.AgentMCPServersPath, config.AgentLanguageServersPath} {
		if err := k.store.set(path, slotOf[any](from.store.place(path)).shown()); err != nil {
			t.Fatal(err)
		}
	}
	k.host.env, k.host.environ, k.agents = from.host.env, from.host.environ, from.agents
}

func agentCards(t *testing.T, k *kit, path string) *cardList {
	t.Helper()
	return cardListFor(t, k, k.store, pageRow(t, agentsPageID, path))
}

// openedCard is card i of c, opened.
func openedCard(t *testing.T, c *cardList, i int) *card {
	t.Helper()
	cd := cardListCard(t, c, i)
	cd.disclose.setOpen(true)
	layOutCards(c)
	return cd
}

func optionLabelled(t *testing.T, c *choiceControl, label string) int {
	t.Helper()
	i := slices.Index(c.labels(), label)
	if i < 0 {
		t.Fatalf("no option %q among %q", label, c.labels())
	}
	return i
}

func TestAHookIsBuiltWithoutTyping(t *testing.T) {
	k := programsKit(t, "", &fakeAgents{})
	hooks := func() []config.AgentHook { return k.store.svc.Config().Agents.Hooks }
	c := agentCards(t, k, config.AgentHooksPath)
	c.end.add.ClickAt(widget.Point{})
	cd := cardListCard(t, c, 0)
	if !cd.disclose.open {
		t.Fatal("a hook just added is shut")
	}
	if len(hooks()) != 0 {
		t.Fatalf("a hook without a command was written: %v", hooks())
	}
	partsIn[*choiceEditor](cd.root)[0].slot.commit(nil, "notify 'all done'")
	if got := hooks(); len(got) != 1 || !slices.Equal(got[0].Command, []string{"notify", "all done"}) || got[0].Event != config.AgentHookPreToolUse {
		t.Fatalf("the hook is %+v", got)
	}
	moment := firstPart[*hookMoment](t, cd.root)
	for _, name := range toolname.All()[:2] {
		moment.matches[0].list.addValue(name)
	}
	if got, want := hooks()[0].Matcher, toolname.All()[0]+"|"+toolname.All()[1]; got != want {
		t.Fatalf("the matcher is %q, want %q", got, want)
	}
	if !moment.matches[0].box.Visible() || moment.matches[1].box.Visible() {
		t.Error("a hook of a tool is not for tools")
	}
	moment.pick.slot.commit(moment.pick, string(config.AgentHookStop))
	if got := hooks()[0]; got.Event != config.AgentHookStop || got.Matcher != "" {
		t.Errorf("at another event the hook is %+v", got)
	}
	if moment.matches[0].box.Visible() || moment.matches[1].box.Visible() {
		t.Error("an event that matches nothing asks what for")
	}
	moment.pick.slot.commit(moment.pick, string(config.AgentHookSubagentStop))
	if !moment.matches[1].box.Visible() {
		t.Error("the kinds of agent are not offered")
	}
}

func TestTheMatcherOfAHook(t *testing.T) {
	for _, tc := range []struct {
		matcher string
		names   []string
	}{{"", nil}, {"Edit", []string{"Edit"}}, {"edit|write", []string{"edit", "write"}}, {"mcp_.*|Edit", []string{"mcp_.*|Edit"}}} {
		var stored any = tc.matcher
		s := matchedNames(memoryPlace(&stored, nil))
		if got := s.shown(); !slices.Equal(got, tc.names) {
			t.Errorf("%q is for %q, want %q", tc.matcher, got, tc.names)
		}
		if err := s.set(s.shown()); err != nil || stored != tc.matcher {
			t.Errorf("%q written back is %v, %v", tc.matcher, stored, err)
		}
	}
}

func TestACommandOfAProgramIsWords(t *testing.T) {
	var stored any
	s := programWords(memoryPlace(&stored, nil))
	if err := s.set(`run "two words"`); err != nil {
		t.Fatal(err)
	}
	if got := s.shown(); got != "run 'two words'" {
		t.Errorf("it reads %q", got)
	}
	if err := s.set(`run "half`); err == nil {
		t.Error("an open quote was taken")
	}
}

func TestAnMCPServerIsOneOfTwoThings(t *testing.T) {
	k := programsKit(t, programsYAML, &fakeAgents{})
	server := func() config.AgentMCPServer { return k.store.svc.Config().Agents.MCPServers["tracker"] }
	c := agentCards(t, k, config.AgentMCPServersPath)
	w := firstPart[*serverForm](t, openedCard(t, c, 0).root)
	if w.web.Visible() || !w.program.Visible() {
		t.Fatal("a server with a command is shown as one on the web")
	}
	pickChoice(w.pick, 1)
	if !w.web.Visible() || len(server().Command) == 0 {
		t.Fatal("looking at the other kind changed the server")
	}
	partsIn[*liveText](w.web)[0].slot.commit(nil, "https://tracker.example.org/mcp")
	if got := server(); got.URL != "https://tracker.example.org/mcp" || len(got.Command) != 0 {
		t.Errorf("the server is %+v", got)
	}
}

func TestAnMCPServerOnTheWebBecomesAProgram(t *testing.T) {
	k := programsKit(t, programsYAML, &fakeAgents{})
	server := func() config.AgentMCPServer { return k.store.svc.Config().Agents.MCPServers["wiki"] }
	w := firstPart[*serverForm](t, openedCard(t, agentCards(t, k, config.AgentMCPServersPath), 1).root)
	command := firstPart[*choiceEditor](t, w.program)
	command.slot.commit(nil, "")
	if got := server(); got.URL == "" {
		t.Fatalf("a command left empty made the server %+v", got)
	}
	command.slot.commit(nil, "wiki-mcp serve")
	if got := server(); got.URL != "" || !slices.Equal(got.Command, []string{"wiki-mcp", "serve"}) {
		t.Errorf("the server is %+v", got)
	}
}

func TestAnMCPServerKeepsItsPlaceWhileItIsRenamed(t *testing.T) {
	k := programsKit(t, programsYAML, &fakeAgents{})
	c := agentCards(t, k, config.AgentMCPServersPath)
	servers := func() map[string]config.AgentMCPServer { return k.store.svc.Config().Agents.MCPServers }
	if err := c.fieldSlot(0, itemNameKey).set("zeta"); err != nil {
		t.Fatal(err)
	}
	if _, ok := servers()["zeta"]; !ok || len(servers()) != 2 {
		t.Fatalf("the servers are %v", servers())
	}
	c.refresh()
	if got := valueText(c.local[0][itemNameKey]); got != "zeta" {
		t.Errorf("the first card is %q", got)
	}
	if err := c.fieldSlot(0, itemNameKey).set("wiki"); err != nil {
		t.Logf("said: %v", err)
	}
	if _, ok := servers()["zeta"]; !ok || len(servers()) != 2 {
		t.Errorf("a name given twice left %v", servers())
	}
	if name := mustPartAt[*liveText](cardListCard(t, c, 0).identity.widget()); !slices.Contains(name.root.Classes(), css.Error) {
		t.Error("a name given twice is not marked")
	}
}

func TestSecretsAreNeverShown(t *testing.T) {
	k := programsKit(t, programsYAML, &fakeAgents{})
	hidden := locale.T().Get("settings-agents-secret-hidden")
	c := agentCards(t, k, config.AgentMCPServersPath)
	var kept int
	for i := range c.cards {
		cd := openedCard(t, c, i)
		treetest.Walk(cd.root, func(w widget.Widget) {
			d := widget.Describe(w)
			if strings.Contains(d.Name+d.Description+d.Text, plainSecret) {
				t.Errorf("%T of card %d says the secret", w, i)
			}
			switch w := w.(type) {
			case *widget.Label:
				if strings.Contains(w.Text(), plainSecret) {
					t.Errorf("a label of card %d says the secret", i)
				}
			case *widget.Entry:
				if strings.Contains(w.Text(), plainSecret) {
					t.Errorf("a field of card %d says the secret", i)
				}
			}
		})
		for _, s := range partsIn[*secretChoice](cd.root) {
			if slices.Contains(s.labels(), hidden) {
				kept++
			}
			if strings.Contains(strings.Join(s.labels(), " "), plainSecret) {
				t.Error("an option says the secret")
			}
		}
	}
	if kept != 2 {
		t.Errorf("%d secrets are said to be in the config file, want 2", kept)
	}
	if got := k.store.svc.Config().Agents.MCPServers["tracker"].Env["OLD_TOKEN"]; got != plainSecret {
		t.Errorf("looking at a secret made it %q", got)
	}
}

func TestASecretIsTheNameOfAVariable(t *testing.T) {
	k := programsKit(t, "", &fakeAgents{})
	for _, tc := range []struct {
		name, held, scheme, pick, want string
	}{
		{"of a program", "", "", "TRACKER", "${TRACKER}"},
		{"of a new header", "", authchallenge.Bearer, "WIKI", "Bearer ${WIKI}"},
		{"with its own scheme", "Token ${TRACKER}", authchallenge.Bearer, "WIKI", "Token ${WIKI}"},
		{"in place of plain text", plainSecret, "", "WIKI", "${WIKI}"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var stored any = tc.held
			s := newSecretChoice(k, slotOf[string](memoryPlace(&stored, nil)), func() string { return tc.scheme })
			s.choose(optionLabelled(t, s.choiceControl, tc.pick))
			if stored != tc.want {
				t.Errorf("stored %v, want %q", stored, tc.want)
			}
		})
	}
	var stored any = "${GONE}"
	s := newSecretChoice(k, slotOf[string](memoryPlace(&stored, nil)), func() string { return "" })
	optionLabelled(t, s.choiceControl, "GONE")
}

func TestTheToolsOfAnMCPServerAreChosen(t *testing.T) {
	ctl := &fakeAgents{tools: map[string][]agentsapi.ServerTool{"tracker": {{Name: "find", Description: "Finds"}, {Name: "remove"}}}}
	k := programsKit(t, programsYAML, ctl)
	server := func() config.AgentMCPServer { return k.store.svc.Config().Agents.MCPServers["tracker"] }
	tools := firstPart[*serverTools](t, openedCard(t, agentCards(t, k, config.AgentMCPServersPath), 0).root)
	if !slices.Equal(tools.names, []string{"remove"}) || tools.offered("remove") {
		t.Fatalf("before the server is asked its tools are %q", tools.names)
	}
	tools.ask.ClickAt(widget.Point{})
	tools.chips.OnChanged(0, false)
	if got := server().WithoutTools; !slices.Equal(got, []string{"remove", "find"}) {
		t.Errorf("without %q", got)
	}
	tools.chips.OnChanged(1, true)
	if got := server().WithoutTools; !slices.Equal(got, []string{"find"}) {
		t.Errorf("without %q", got)
	}
	tools.only.commit(tools, []string{"other"})
	tools.chips.OnChanged(1, true)
	if got := server().OnlyTools; !slices.Equal(got, []string{"other", "remove"}) {
		t.Errorf("only %q", got)
	}
	ctl.readErr = errors.New("it did not start")
	tools.ask.ClickAt(widget.Point{})
	if !tools.state.root.Visible() || tools.state.Text() != locale.T().Get("settings-agents-server-tools-unread") || !tools.ask.Enabled() {
		t.Error("a server that tells nothing is not said")
	}
}

func TestALanguageServerIsPicked(t *testing.T) {
	k := programsKit(t, programsYAML, &fakeAgents{})
	held := func() map[string]config.AgentLanguageServer { return k.store.svc.Config().Agents.LanguageServers }
	c := agentCards(t, k, config.AgentLanguageServersPath)
	kept := locale.T().Get("settings-agents-language-kept")
	if !slices.Contains(shownTexts(openedCard(t, c, 0).root), kept) || slices.Contains(shownTexts(openedCard(t, c, 1).root), kept) {
		t.Error("what only the config file holds is not said where it is")
	}
	known := locale.T().Get("settings-agents-language-known")
	rest := firstPart[*languageRest](t, c.cards[1].root)
	if rest.note.Visible() {
		t.Error("a server that nobody knows is said to be known")
	}
	if err := c.fieldSlot(1, itemNameKey).set("zls"); err != nil {
		t.Fatal(err)
	}
	if rest.refresh(); !rest.note.Visible() || rest.note.Text() != known {
		t.Error("a server that lys knows is not said to be known")
	}
	if err := c.fieldSlot(0, "command").set([]any{"gopls", "-v"}); err != nil {
		t.Fatal(err)
	}
	if got := held()["gopls"]; len(got.Settings) == 0 || got.Languages != nil || got.Roots != nil {
		t.Errorf("a command given made it %+v", got)
	}
	c.appendItem(c.spec.blank())
	name := mustPartAt[languageServerName](cardListCard(t, c, 2).identity.widget())
	if !slices.ContainsFunc(name.spec.list(), func(o choice) bool { return o.value == "rust-analyzer" }) {
		t.Error("the servers that lys knows are not offered")
	}
	if len(held()) != 2 {
		t.Errorf("a server without a name was written: %v", held())
	}
}

func TestTheFilesOfAProjectAreThoseNamed(t *testing.T) {
	k := programsKit(t, "", &fakeAgents{})
	var stored any
	spec := projectFileList
	list := newListEditor(k, spec.slot(memoryPlace(&stored, nil)), spec)
	for _, name := range []string{"", "flake.nix"} {
		list.addValue(name)
	}
	if got, err := decodeAs[[]string](stored); err != nil || !slices.Equal(got, []string{"flake.nix"}) {
		t.Errorf("stored %v, %v", stored, err)
	}
}

func TestTheProgramsOfTheAgentsMatchTheirGolden(t *testing.T) {
	treetest.BundledIcons(t)
	for i, name := range []string{"servers", "hooks", "languages"} {
		for _, look := range appearances {
			for _, width := range []int{windowWidth, narrowWindowWidth} {
				k := testKit(t, "styling:\n  appearance: "+string(look)+"\n  palette_base_theme: gruvbox-dark\n")
				withPrograms(t, k)
				win := laidOutPageOf(k, agentsPageID, width)
				c := partsIn[*cardList](win.page)[i]
				for j := range c.cards {
					c.cards[j].disclose.setOpen(true)
				}
				checkCardGolden(t, win, c.widget(), width, fmt.Sprintf("agents-%s-%s-%d", name, look, width))
			}
		}
	}
}
