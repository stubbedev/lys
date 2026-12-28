package bar

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/configfile"
	"github.com/stubbedev/lys/desktop/fakeclock"
	"github.com/stubbedev/lys/desktop/service/idleinhibit/inhibitduration"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/portaldialogs"
	"github.com/stubbedev/lys/lib/shellbus/shellbustest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/mcp"
	mcpidentity "github.com/stubbedev/lys/mcp/identity"
	"github.com/stubbedev/lys/shell/service/dialogqueueipc"
	"github.com/stubbedev/lys/shell/service/idleinhibit"
	"github.com/stubbedev/lys/shell/service/launcher/search"
)

// saveRules saves document as lys-mcp's own config.
func saveRules(t *testing.T, document string) {
	t.Helper()
	dir := filepath.Join(filepath.Dir(isolateConfigDir(t)), mcpidentity.Name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, configfile.Main), []byte(document), 0o600); err != nil {
		t.Fatal(err)
	}
}

// chatUser answers every question with a decision.
type chatUser struct {
	decision dialogqueueipc.Decision
	asked    dbustest.Var[[]dialogqueueipc.Request]
}

func (u *chatUser) Decide(_ context.Context, _ portaldialogs.Caller, r dialogqueueipc.Request) dialogqueueipc.Decision {
	u.asked.Store(append(u.asked.Load(), r))
	return u.decision
}

// aiShell is a shell on a bus that nothing in the environment names, which
// keeps the desktop awake as state says and asks user.
func aiShell(t *testing.T, user *chatUser) (*dbus.Conn, *idleinhibit.State) {
	t.Helper()
	return aiShellOn(t, dbustest.Start(t), user)
}

func aiShellOn(t *testing.T, bus *dbustest.Bus, user *chatUser) (*dbus.Conn, *idleinhibit.State) {
	t.Helper()
	conn := bus.Conn(t)
	state := idleinhibit.NewState(fakeclock.New(), inhibitduration.Duration{})
	shellbustest.Serve(t, conn, idleinhibit.NewDaemon(state).Export)
	shellbustest.Serve(t, conn, dialogqueueipc.NewDaemon(user).Export)
	return conn, state
}

func aiTools(conn *dbus.Conn) launcherAITools {
	settings := func() mcp.Settings { return launcherAISettings(config.DefaultsMCP(), os.Getenv) }
	return newLauncherAITools(launcherAIRegistry(launcherShell{session: conn}, os.Getenv), settings, "")
}

func inAIChat(t *testing.T, id string) context.Context { return search.WithAIChatID(t.Context(), id) }

func TestAChatsToolsRunOnTheShellsOwnConnection(t *testing.T) {
	saveRules(t, "mcp:\n  confirm: []\n")
	user := &chatUser{decision: dialogqueueipc.Deny}
	conn, state := aiShell(t, user)
	tools := aiTools(conn)
	if text, err := tools.Call(inAIChat(t, "one"), "idle_on", nil); err != nil || !state.Active() {
		t.Errorf("keep the desktop awake: %q, %v; awake %t", text, err, state.Active())
	}
	if text, err := tools.Call(inAIChat(t, "one"), "idle_status", nil); err != nil || !json.Valid([]byte(text)) {
		t.Errorf("status: %q, %v", text, err)
	}
	if asked := user.asked.Load(); asked != nil {
		t.Errorf("asked %+v", asked)
	}
}

func TestAChatsToolsAreRefused(t *testing.T) {
	isolateConfigDir(t)
	conn, _ := aiShell(t, &chatUser{decision: dialogqueueipc.Deny})
	for name, tc := range map[string]struct {
		session    *dbus.Conn
		tool, args string
		outcome    mcp.Outcome
		is         error
	}{
		"by the user":              {conn, "session_shutdown", "", mcp.OutcomeDenied, nil},
		"with nobody to ask":       {nil, "session_shutdown", "", mcp.OutcomeDenied, mcp.ErrUnconfirmed},
		"without a bus":            {nil, "idle_off", "", mcp.OutcomeError, nil},
		"that the shell must not":  {conn, "shell_restart", "", mcp.OutcomeError, mcp.ErrUnknownTool},
		"that are no tools at all": {conn, "bash", "", mcp.OutcomeError, mcp.ErrUnknownTool},
	} {
		_, err := aiTools(tc.session).Call(inAIChat(t, "one"), tc.tool, json.RawMessage(tc.args))
		failure, ok := errors.AsType[*mcp.ToolFailure](err)
		if !ok || failure.Outcome != tc.outcome || (tc.is != nil && !errors.Is(err, tc.is)) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestAChatFollowsTheRulesAsTheyAreSaved(t *testing.T) {
	conn, _ := aiShell(t, &chatUser{decision: dialogqueueipc.Deny})
	tools := aiTools(conn)
	offers := func(name string) bool {
		return slices.ContainsFunc(tools.Groups(t.Context()), func(group search.AIToolGroup) bool {
			return slices.ContainsFunc(group.Tools, func(tool search.AITool) bool { return tool.Name == name && group.Summary != "" })
		})
	}
	saveRules(t, "mcp:\n  confirm: []\n")
	if !offers("idle_on") {
		t.Error("idle_on is not offered")
	}
	saveRules(t, "mcp:\n  confirm: []\n  deny:\n    groups: [idle]\n")
	if offers("idle_on") || !offers("audio_status") {
		t.Error("a denied group is offered, or another one is not")
	}
	if _, err := tools.Call(t.Context(), "idle_on", nil); !errors.Is(err, mcp.ErrUnknownTool) {
		t.Errorf("a denied tool: %v", err)
	}
	if decision, err := tools.Judge(t.Context(), search.AIChatToolCall{Name: "idle_on"}); decision != dialogqueueipc.Deny || !errors.Is(err, mcp.ErrPolicyDenied) {
		t.Errorf("a denied tool of a backend: %s, %v", decision, err)
	}
}

func TestABackendsCallsAreJudgedByTheRulesOfItsChat(t *testing.T) {
	user := &chatUser{decision: dialogqueueipc.AllowChat}
	conn, _ := aiShell(t, user)
	call := search.AIChatToolCall{Name: "bash", Arguments: json.RawMessage(`{"command":"ls"}`)}
	for name, tc := range map[string]struct {
		rules string
		asked []string
	}{
		"no rule":        {"mcp:\n  confirm: []\n", nil},
		"a rule":         {"mcp:\n  confirm: [bash, files.write]\n", []string{"one", "another"}},
		"outdated rules": {"mcp:\n  confirm: [files.write]\n", []string{"one", "another"}},
	} {
		saveRules(t, tc.rules)
		user.asked.Store(nil)
		tools := aiTools(conn)
		for _, chat := range []string{"one", "one", "another"} {
			if decision, err := tools.Judge(inAIChat(t, chat), call); err != nil || decision == dialogqueueipc.Deny {
				t.Errorf("%s: %s, %v", name, decision, err)
			}
		}
		var asked []string
		for _, r := range user.asked.Load() {
			asked = append(asked, r.ChatID)
			if !strings.Contains(r.Body, `bash {"command":"ls"}`) || !strings.Contains(r.Body, "files.write") {
				t.Errorf("%s: asked %q", name, r.Body)
			}
		}
		if !slices.Equal(asked, tc.asked) {
			t.Errorf("%s: asked in the chats %q, want %q", name, asked, tc.asked)
		}
	}
}

func TestTheRulesOfAChat(t *testing.T) {
	cfg := config.DefaultsMCP()
	cfg.Deny.Tools = []string{"file_delete"}
	for name, tc := range map[string]struct {
		document      string
		denied, asked []string
	}{
		"none are saved":          {denied: []string{"file_delete"}, asked: []string{"secret_get", "mail_send"}},
		"those of a file":         {document: "mcp:\n  deny:\n    groups: [secret]\n  confirm: []\n", denied: []string{"secret_get"}},
		"a file that is no rules": {document: "mcp: [not a mapping]\n", denied: []string{"file_delete"}, asked: []string{"file_delete", "secret_get", "mail_send", "file_list"}},
	} {
		isolateConfigDir(t)
		if tc.document != "" {
			saveRules(t, tc.document)
		}
		settings := launcherAISettings(cfg, os.Getenv)
		for _, tool := range []string{"file_delete", "secret_get", "mail_send", "file_list"} {
			if got := !settings.ToolAllowed(tool); got != slices.Contains(tc.denied, tool) {
				t.Errorf("%s: %s is denied: %t", name, tool, got)
			}
			if got := settings.NeedsConfirm(tool); got != slices.Contains(tc.asked, tool) {
				t.Errorf("%s: %s asks: %t", name, tool, got)
			}
		}
	}
}

func TestTheShellOpensNoConnectionForAChat(t *testing.T) {
	isolateConfigDir(t)
	bus := dbustest.Start(t)
	bus.UseAsSessionBus(t)
	bus.UseAsSystemBus(t)
	conn, _ := aiShellOn(t, bus, &chatUser{decision: dialogqueueipc.AllowOnce})
	names := func() (list []string) {
		if err := conn.BusObject().CallWithContext(t.Context(), "org.freedesktop.DBus.ListNames", 0).Store(&list); err != nil {
			t.Fatal(err)
		}
		slices.Sort(list)
		return list
	}
	before := names()
	tools := aiTools(conn)
	for _, group := range tools.Groups(t.Context()) {
		for _, tool := range group.Tools {
			if strings.HasSuffix(tool.Name, "_list") || strings.HasSuffix(tool.Name, "_status") {
				_, _ = tools.Call(t.Context(), tool.Name, nil)
			}
		}
	}
	if after := names(); !slices.Equal(after, before) {
		t.Errorf("the bus has %q, had %q", after, before)
	}
}
