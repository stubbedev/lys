package mcp

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops"
	"github.com/stubbedev/lys/ctl/ops/bluetooth"
	"github.com/stubbedev/lys/ctl/ops/config"
	settings "github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	bluetoothservice "github.com/stubbedev/lys/desktop/service/bluetooth"
	"github.com/stubbedev/lys/desktop/service/bluetooth/bluetoothtest"
	own "github.com/stubbedev/lys/mcp/identity"
	"github.com/stubbedev/lys/shell/service/dialogqueueipc"
)

const canary = "hunter2"

// answering is every operation of lysctl that is a tool, whose calls take any
// arguments, reach no service and answer as run does.
func answering(run func(context.Context) (Result, error)) []Group {
	groups := NounGroups(ops.Nouns(dial.New()), os.Getenv)
	for _, group := range groups {
		for i := range group.Tools {
			group.Tools[i].begin = func(json.RawMessage) (call, error) {
				return call{action: "act", extent: noFile, run: run, say: sayIn(locale.English)}, nil
			}
		}
	}
	return groups
}

func toolsOf(groups []Group) []Tool {
	var tools []Tool
	for _, group := range groups {
		tools = append(tools, group.Tools...)
	}
	return tools
}

type logged struct{ lines []string }

func (l *logged) Logf(format string, args ...any) {
	l.lines = append(l.lines, fmt.Sprintf(format, args...))
}

// repeated is everything that a registry repeats of its calls elsewhere than
// in their answer.
func repeated(t *testing.T, log *logged, audit *AuditLog) string {
	t.Helper()
	entries, err := json.Marshal(audit.Entries())
	if err != nil {
		t.Fatal(err)
	}
	return strings.Join(log.lines, "\n") + string(entries)
}

func confirming(patterns ...string) Settings { return Settings{Confirm: patterns} }

func TestEveryOperationIsAToolOrLeftOutForAReason(t *testing.T) {
	tools := map[string]bool{}
	for _, tool := range toolsOf(NounGroups(ops.Nouns(dial.New()), os.Getenv)) {
		tools[tool.Name] = true
	}
	unused := map[string]string{}
	for _, o := range leftOut {
		if o.why == "" || unused[o.tool] != "" {
			t.Errorf("%s is left out twice or without a reason", o.tool)
		}
		unused[o.tool] = o.why
	}
	for _, noun := range ops.Nouns(dial.New()) {
		for _, operation := range noun.Operations() {
			name := toolName(operation)
			left := unused[name] != ""
			delete(unused, name)
			if want := !operation.Streams && !left; tools[name] != want {
				t.Errorf("%s is a tool: %t, want %t", name, tools[name], want)
			}
			if operation.Streams && left == (operation.Effect == op.Read) {
				t.Errorf("%s streams and is left out: %t, though only a stream that does more than read needs a reason", name, left)
			}
		}
	}
	for name := range unused {
		t.Errorf("%s is left out and is no operation", name)
	}
}

func TestANounWithoutToolsIsNoGroup(t *testing.T) {
	groups := map[string]bool{}
	for _, group := range NounGroups(ops.Nouns(dial.New()), os.Getenv) {
		groups[group.Name] = true
		if len(group.Tools) == 0 {
			t.Errorf("%s is a group without a tool", group.Name)
		}
	}
	for _, tc := range []struct {
		noun  string
		group bool
	}{{"login", false}, {"portal", true}} {
		if groups[tc.noun] != tc.group {
			t.Errorf("%s is a group: %t, want %t", tc.noun, groups[tc.noun], tc.group)
		}
	}
}

func TestEveryToolIsOneAClientTakes(t *testing.T) {
	name := regexp.MustCompile(`^[a-z]+(_[a-z]+)+$`)
	property := regexp.MustCompile(`^[a-z][a-z0-9]*(_[a-z0-9]+)*$`)
	seen := map[string]bool{}
	for _, tool := range toolsOf(NounGroups(ops.Nouns(dial.New()), os.Getenv)) {
		if !name.MatchString(tool.Name) || len(tool.Name) > 64 || seen[tool.Name] {
			t.Errorf("%s is taken, or no name every client takes", tool.Name)
		}
		seen[tool.Name] = true
		if annotations(tool.Effect) == nil || tool.Description == "" {
			t.Errorf("%s declares no effect or no description", tool.Name)
		}
		text, err := json.Marshal(tool.InputSchema)
		if err != nil {
			t.Errorf("%s: %v", tool.Name, err)
			continue
		}
		var schema struct {
			Type       string
			Properties map[string]struct {
				Description string
				Type        string
				WriteOnly   bool
				Items       *struct{ Type string }
			}
			Required []string
		}
		if err := json.Unmarshal(text, &schema); err != nil || schema.Type != "object" || schema.Properties == nil || schema.Required == nil {
			t.Errorf("%s: the schema is %s, %v", tool.Name, text, err)
		}
		for key, p := range schema.Properties {
			if !property.MatchString(key) || p.Description == "" || p.Type == "" || (p.Type == "array") != (p.Items != nil) {
				t.Errorf("%s: %s is %+v", tool.Name, key, p)
			}
			if p.WriteOnly && slices.Contains(tool.Public.Arguments, key) {
				t.Errorf("%s: the secret %s is public", tool.Name, key)
			}
		}
		for _, key := range schema.Required {
			if _, ok := schema.Properties[key]; !ok {
				t.Errorf("%s requires %s, which it does not take", tool.Name, key)
			}
		}
	}
}

// TestNoDescriptionIsOfTheCommandLine reads every text a model gets of a tool.
func TestNoDescriptionIsOfTheCommandLine(t *testing.T) {
	commandLine := regexp.MustCompile(`(^|[\s(])--?[a-z]|lysctl|command line|standard (input|output)`)
	for _, tool := range toolsOf(NounGroups(ops.Nouns(dial.New()), os.Getenv)) {
		texts := []string{tool.Description}
		for name, schema := range tool.InputSchema["properties"].(map[string]any) {
			text, err := json.Marshal(schema)
			if err != nil {
				t.Fatal(err)
			}
			var p struct{ Description string }
			if err := json.Unmarshal(text, &p); err != nil || p.Description == "" {
				t.Errorf("%s: %s has no description: %v", tool.Name, name, err)
			}
			texts = append(texts, name+": "+p.Description)
		}
		for _, text := range texts {
			if found := commandLine.FindString(text); found != "" {
				t.Errorf("%s speaks of the command line, %q in %q", tool.Name, found, text)
			}
		}
	}
}

func TestNoOperationTakesACursorOfItsOwn(t *testing.T) {
	for _, noun := range ops.Nouns(dial.New()) {
		for _, operation := range noun.Operations() {
			for _, p := range operation.Call().Params {
				if p.Name == cursorParam {
					t.Errorf("%v takes a %s", operation.Path(), cursorParam)
				}
			}
		}
	}
}

func TestEveryResultHasSnakeCaseKeys(t *testing.T) {
	key := regexp.MustCompile(`^[a-z][a-z0-9]*(_[a-z0-9]+)*$`)
	seen := map[reflect.Type]bool{}
	var check func(tool string, typ reflect.Type)
	check = func(tool string, typ reflect.Type) {
		for slices.Contains([]reflect.Kind{reflect.Pointer, reflect.Slice, reflect.Array, reflect.Map}, typ.Kind()) {
			typ = typ.Elem()
		}
		if typ.Kind() != reflect.Struct || seen[typ] || typ.PkgPath() == "time" {
			return
		}
		seen[typ] = true
		for field := range typ.Fields() {
			tag, _, _ := strings.Cut(field.Tag.Get("json"), ",")
			if !field.IsExported() || tag == "-" {
				continue
			}
			if !field.Anonymous && !key.MatchString(tag) {
				t.Errorf("%s: %s.%s is sent as %q", tool, typ, field.Name, tag)
			}
			check(tool, field.Type)
		}
	}
	for _, noun := range ops.Nouns(dial.New()) {
		for _, operation := range noun.Operations() {
			check(toolName(operation), operation.Returns)
		}
	}
}

// TestEveryOperationGoesThroughThePolicy runs each of them under rules that
// ask and rules that do not, and answers the question each way.
func TestEveryOperationGoesThroughThePolicy(t *testing.T) {
	ran := 0
	groups := answering(func(context.Context) (Result, error) { ran++; return Result{}, nil })
	for _, tc := range []struct {
		name     string
		settings Settings
		asks     func(Tool) bool
	}{
		{"by default", confirming(), func(t Tool) bool { return t.Effect == op.Destructive }},
		{"when all are to ask", confirming("*"), func(Tool) bool { return true }},
		{"with a rule for a tool that is gone", confirming("tray.invoke_menu"), func(Tool) bool { return true }},
		{"with rules that cannot be read", Settings{Confirm: []string{}, Unread: errors.New("broken")}, func(Tool) bool { return true }},
	} {
		for _, allow := range []bool{true, false} {
			conf := &fakeConfirmer{allow: allow}
			reg := NewRegistry(groups, tc.settings, conf, nil)
			for _, tool := range toolsOf(groups) {
				ran, conf.calls = 0, 0
				_, outcome, err := reg.Call(t.Context(), tool.Name, nil)
				asked := tc.asks(tool)
				if (conf.calls == 1) != asked || conf.calls > 1 {
					t.Errorf("%s, %s: asked %d times, want it to ask: %t", tc.name, tool.Name, conf.calls, asked)
				}
				if runs := allow || !asked; (ran == 1) != runs || (err == nil) != runs || (outcome == OutcomeOK) != runs {
					t.Errorf("%s, %s: ran %d times with %s, %v, want it to run: %t", tc.name, tool.Name, ran, outcome, err, runs)
				}
			}
		}
	}
}

// TestWhatChangesTheDesktopAsksByDefaultOrHasAReasonNotTo goes over the nouns
// of the desktop itself: what can keep the session from locking, let a source of
// input in or speak in the name of the shell asks.
func TestWhatChangesTheDesktopAsksByDefaultOrHasAReasonNotTo(t *testing.T) {
	calm := map[string]string{
		"auth_revoke":              "it takes away what an app was allowed",
		"bar_dashboard":            "it opens a panel",
		"bar_focus":                "it gives the bar the keyboard, which Escape takes back",
		"bar_hide":                 "bar_show brings it back",
		"bar_reveal":               "it shows the bar",
		"bar_show":                 "it shows the bar",
		"bar_toggle":               "it can be toggled back",
		"bluetooth_connect":        "it asks by itself each time it is to pair a device",
		"bluetooth_disconnect":     "it takes a source of input away",
		"bluetooth_name":           "it lets nothing in",
		"bluetooth_power":          "only devices that are trusted already come back with it",
		"bluetooth_rename":         "a question about the device still tells what it calls itself",
		"bluetooth_scan":           "it only listens",
		"focus_start":              "it hides windows and notifications, and keeps them",
		"focus_stop":               "it shows them again",
		"icon_export":              "it writes images and nothing else",
		"icon_import":              "an icon says nothing and runs nothing",
		"icon_install":             "an icon says nothing and runs nothing",
		"icon_open":                "it opens a folder",
		"icon_setup":               "it installs what lys ships",
		"icon_sync":                "an icon says nothing and runs nothing",
		"idle_off":                 "it lets the session lock",
		"input_layout":             "it chooses among the layouts of the settings",
		"input_slow_keys":          "it takes no input that did not count before",
		"input_sticky_keys":        "it takes no input that did not count before",
		"shell_start":              "it starts what the session has anyway",
		"wallpaper_cycle":          "it shows images",
		"wallpaper_extract_colors": "it reads the colors of the wallpaper",
		"wallpaper_fit":            "it shows images",
		"wallpaper_next":           "it shows images",
		"wallpaper_previous":       "it shows images",
		"wallpaper_set":            "it shows an image",
		"wallpaper_stop":           "it leaves the image that shows",
		"wallpaper_theming":        "it changes colors",
		"widget_update":            "it fills a widget that the user made for a program to fill",
	}
	nouns := []string{"auth", "bar", "bluetooth", "focus", "icon", "idle", "input", "login", "portal", "shell", "wallpaper", "widget"}
	defaults := DefaultSettings()
	for _, group := range operations() {
		if !slices.Contains(nouns, group.Name) {
			continue
		}
		for _, tool := range group.Tools {
			if tool.Effect == op.Read {
				continue
			}
			why, excused := calm[tool.Name]
			delete(calm, tool.Name)
			if asked := asks(tool.Effect) || defaults.NeedsConfirm(tool.Name); asked == excused || excused && why == "" {
				t.Errorf("%s asks by default: %t, with the reason not to %q", tool.Name, asked, why)
			}
		}
	}
	for name := range calm {
		t.Errorf("%s is no tool that changes anything", name)
	}
}

func TestWhatWeakensTheLockOrLetsADeviceInAsksByDefault(t *testing.T) {
	for _, name := range []string{"bluetooth_discoverable", "bluetooth_trust", "idle_duration", "idle_on", "idle_toggle", "portal_revoke_permission", "widget_toast"} {
		conf, ran := &fakeConfirmer{decision: dialogqueueipc.Deny}, 0
		groups := answering(func(context.Context) (Result, error) { ran++; return Result{}, nil })
		if _, _, err := NewRegistry(groups, DefaultSettings(), conf, nil).Call(t.Context(), name, nil); err == nil || conf.calls != 1 || ran != 0 {
			t.Errorf("%s: %v, asked %d times and ran %d times", name, err, conf.calls, ran)
		}
	}
}

func TestAClientPairsNoDeviceOnItsOwn(t *testing.T) {
	bluez := bluetoothtest.Start(t)
	bluez.Bus.UseAsSystemBus(t)
	bluez.Add(bluetoothtest.HCI0, bluetoothtest.Adapter, bluetoothtest.AdapterProps("00:11", true), false)
	bluez.Add(bluetoothtest.Dev1, bluetoothtest.Device, bluetoothtest.DeviceProps("AA:01", "K380", bluetoothtest.HCI0), false)
	desktop, err := bluetoothservice.New(t.Context(), bluez.Bus.Conn(t), bluetoothservice.DefaultAgent)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = desktop.Close() })
	connections := dial.New()
	t.Cleanup(func() { _ = connections.Close() })
	rules, conf := confirming(), &fakeConfirmer{}
	reg := NewRegistry(NounGroups([]op.Noun{bluetooth.Noun(connections)}, os.Getenv), rules, conf, nil)
	ctx := WithPolicy(t.Context(), Policy{Settings: rules, Chat: NewChatPermissions("chat")})
	run := func(tool string) error {
		_, _, err := reg.Call(ctx, tool, json.RawMessage(`{"device":"K380"}`))
		return err
	}
	for _, step := range []struct {
		tool     string
		decision dialogqueueipc.Decision
		refused  bool
		asked    int
		paired   bool
	}{
		{"bluetooth_connect", dialogqueueipc.Deny, true, 1, false},
		{"bluetooth_connect", dialogqueueipc.AllowChat, false, 2, true},
		{"bluetooth_disconnect", dialogqueueipc.Deny, false, 2, true},
		{"bluetooth_connect", dialogqueueipc.Deny, false, 2, true},
		{"bluetooth_trust", dialogqueueipc.Deny, false, 2, true},
		{"bluetooth_forget", dialogqueueipc.AllowOnce, false, 3, false},
		{"bluetooth_connect", dialogqueueipc.AllowOnce, true, 3, false},
	} {
		conf.decision, conf.act = step.decision, ""
		err := run(step.tool)
		paired := bluez.Prop(bluetoothtest.Dev1, bluetoothtest.Device, "Paired") == true
		if (err != nil) != step.refused || conf.calls != step.asked || paired != step.paired {
			t.Errorf("%s: %v, asked %d times, paired %t; want %d and %t", step.tool, err, conf.calls, paired, step.asked, step.paired)
		}
		if step.tool == "bluetooth_connect" && conf.act != "" && conf.act != "Pair with \"K380\" (audio-headphones, AA:01)? From then on it connects without asking, and a keyboard or a mouse controls this computer.\n\nbluetooth_connect {\"device\":\"K380\"}" {
			t.Errorf("asked %q", conf.act)
		}
	}
}

func TestADeniedOperationIsNoTool(t *testing.T) {
	ran := 0
	groups := answering(func(context.Context) (Result, error) { ran++; return Result{}, nil })
	for _, tool := range toolsOf(groups) {
		noun, _, _ := strings.Cut(tool.Name, "_")
		for _, deny := range []string{tool.Name, noun + "_*"} {
			settings := confirming()
			settings.DenyTools = []string{deny}
			reg := NewRegistry(groups, settings, &fakeConfirmer{allow: true}, nil)
			listed := slices.ContainsFunc(reg.Tools(), func(other Tool) bool { return other.Name == tool.Name })
			if _, _, err := reg.Call(t.Context(), tool.Name, nil); !errors.Is(err, ErrUnknownTool) || listed || ran != 0 {
				t.Errorf("%s under %s: %v, listed %t, ran %d times", tool.Name, deny, err, listed, ran)
			}
		}
	}
}

func TestWhatHoldsSecretsAndPrivateWordsCallsNothingPublic(t *testing.T) {
	private := map[string]bool{"clipboard": true, "mail": true, "notification": true, "secret": true, "vault": true}
	for _, noun := range ops.Nouns(dial.New()) {
		if !private[noun.Name] {
			continue
		}
		delete(private, noun.Name)
		for _, operation := range noun.Operations() {
			if operation.Public {
				t.Errorf("%v is public", operation.Path())
			}
		}
	}
	for name := range private {
		t.Errorf("there is no noun %s", name)
	}
}

// TestNoOperationRepeatsWhatItDoesNotCallPublic answers, fails and refuses
// every tool with a secret, and reads the log and the audit log for it.
func TestNoOperationRepeatsWhatItDoesNotCallPublic(t *testing.T) {
	outcomes := []struct {
		allow  bool
		result Result
		err    error
	}{
		{allow: true, result: Result{Data: json.RawMessage(`"` + canary + `"`)}},
		{allow: true, err: errors.New(canary)},
		{allow: true, err: op.Kinded(op.Misused, errors.New(canary))},
		{allow: false},
	}
	for _, answer := range outcomes {
		groups := answering(func(context.Context) (Result, error) { return answer.result, answer.err })
		for _, tool := range toolsOf(groups) {
			log, audit := &logged{}, NewAuditLog()
			reg := NewRegistry(groups, confirming("*"), &fakeConfirmer{allow: answer.allow}, log)
			args := map[string]any{"no_such_argument": canary}
			for name := range tool.InputSchema["properties"].(map[string]any) {
				if !slices.Contains(tool.Public.Arguments, name) {
					args[name] = canary
				}
				if tool.scopeOf(name) == op.LauncherRow {
					args[name] = "links/" + canary
				}
			}
			raw, err := json.Marshal(args)
			if err != nil {
				t.Fatal(err)
			}
			if _, _, err := reg.Call(WithPolicy(t.Context(), Policy{Settings: confirming("*"), Audit: audit}), tool.Name, raw); (err == nil) != (answer.allow && answer.err == nil) {
				t.Errorf("%s: %v", tool.Name, err)
			}
			text := repeated(t, log, audit)
			if len(log.lines) == 0 || len(audit.Entries()) == 0 {
				t.Errorf("%s was not logged: %s", tool.Name, text)
			}
			if strings.Contains(text, canary) != (answer.err != nil && tool.Public.Result) {
				t.Errorf("%s repeats what it does not call public: %s", tool.Name, text)
			}
		}
	}
}

type unlockParams struct {
	Name string
	Pass op.Secret
	File op.File
	All  bool
}

type unlocked struct {
	Name string `json:"name"`
}

// vault is a noun whose operations record what runs.
var aVault = op.Service[struct{}]{Name: locale.Verbatim("the vault"), Dial: func(context.Context) (struct{}, error) { return struct{}{}, nil }}

func vault(ran *[]string) op.Noun {
	return op.Noun{Name: "vault", Declare: func() []op.Operation {
		unlock := op.Spec[struct{}, unlockParams, unlocked]{
			Verb: "unlock-now", Effect: op.Write, Summary: locale.Verbatim("Unlock"), Help: locale.Verbatim("It asks."),
			Params: func(p *unlockParams) []op.Param {
				return []op.Param{
					op.Arg("name", &p.Name, locale.Verbatim("The name")), op.Flag("pass", &p.Pass, locale.Verbatim("The passphrase")),
					op.Flag("key-file", &p.File, locale.Verbatim("The key")), op.Flag("all", &p.All, locale.Verbatim("Every one")),
				}
			},
			Confirm: func(p unlockParams) locale.Text {
				if !p.All {
					return nil
				}
				return locale.Verbatim("Unlock all of " + p.Name + "?")
			},
			Run: func(_ context.Context, _ struct{}, p unlockParams) (unlocked, error) {
				*ran = append(*ran, p.Name+" "+string(p.Pass))
				return unlocked{Name: "<" + p.Name + ">"}, nil
			},
		}
		list := op.Spec[struct{}, op.None, []int]{
			Verb: "list", Effect: op.Read, Public: true, Summary: locale.Verbatim("List"),
			Run: func(context.Context, struct{}, op.None) ([]int, error) {
				*ran = append(*ran, "list")
				numbers := make([]int, 250)
				for i := range numbers {
					numbers[i] = i
				}
				return numbers, nil
			},
		}
		empty := list
		empty.Verb, empty.Effect = "empty", op.Write
		return []op.Operation{op.New(aVault, unlock), op.New(aVault, list), op.New(aVault, empty)}
	}}
}

func TestADialogShowsTheQuestionOrTheWholeCallWithoutItsSecrets(t *testing.T) {
	for _, tc := range []struct {
		confirm []string
		args    string
		want    string
		asked   int
	}{
		{nil, `{"name":"home"}`, "", 0},
		{nil, `{"name":"home\u202e\u001b","all":true}`, "Unlock all of home?", 1},
		{[]string{"vault_unlock_now"}, `{"name":"home\u202e","pass":"hunter2"}`, `vault_unlock_now {"name":"home\u202e","pass":"[redacted]"}`, 1},
	} {
		var ran []string
		conf := &fakeConfirmer{allow: true}
		reg := NewRegistry(NounGroups([]op.Noun{vault(&ran)}, os.Getenv), confirming(tc.confirm...), conf, nil)
		if _, _, err := reg.Call(t.Context(), "vault_unlock_now", json.RawMessage(tc.args)); err != nil {
			t.Error(err)
		}
		if conf.calls != tc.asked || conf.act != tc.want || len(ran) != 1 {
			t.Errorf("%s: asked %d times for %q and ran %q, want %d times for %q", tc.args, conf.calls, conf.act, ran, tc.asked, tc.want)
		}
	}
}

func TestACallThatIsWrongAsksNothing(t *testing.T) {
	for _, args := range []string{`{}`, `{"name":7}`, `{"name":"a","all":"hunter2"}`, `{"name":"a","more":"hunter2"}`, `[]`, `{`} {
		var ran []string
		conf, log := &fakeConfirmer{allow: true}, &logged{}
		reg := NewRegistry(NounGroups([]op.Noun{vault(&ran)}, os.Getenv), confirming("*"), conf, log)
		if _, outcome, err := reg.Call(t.Context(), "vault_unlock_now", json.RawMessage(args)); err == nil || outcome != OutcomeError {
			t.Errorf("%s: %s, %v", args, outcome, err)
		}
		if conf.calls != 0 || len(ran) != 0 || len(log.lines) != 1 || strings.Contains(log.lines[0], canary) {
			t.Errorf("%s: asked %d times, ran %q, logged %q", args, conf.calls, ran, log.lines)
		}
	}
}

func TestAFileOfAnOperationFollowsThePathRules(t *testing.T) {
	for file, denied := range map[string]bool{"/private/key": true, "/public/key": false} {
		var ran []string
		settings := confirming()
		settings.DenyPaths = []string{"/private"}
		reg := NewRegistry(NounGroups([]op.Noun{vault(&ran)}, os.Getenv), settings, nil, nil)
		_, outcome, err := reg.Call(WithPolicy(t.Context(), Policy{Settings: settings}), "vault_unlock_now", json.RawMessage(`{"name":"a","key_file":"`+file+`"}`))
		if (outcome == OutcomeDenied) != denied || (err != nil) != denied || (len(ran) == 0) != denied {
			t.Errorf("%s: %s, %v, ran %q, want it denied: %t", file, outcome, err, ran, denied)
		}
	}
}

func TestAListComesInPagesAndIsReadOnceForEach(t *testing.T) {
	var ran []string
	reg := NewRegistry(NounGroups([]op.Noun{vault(&ran)}, os.Getenv), confirming(), nil, nil)
	page := func(tool, args string) (page Page[int], err error) {
		result, _, err := reg.Call(t.Context(), tool, json.RawMessage(args))
		if err != nil {
			return page, err
		}
		return page, json.Unmarshal(result.Data.(json.RawMessage), &page)
	}
	for _, tc := range []struct {
		tool, args   string
		first, items int
		next         string
	}{
		{"vault_list", `{}`, 0, 100, "100"},
		{"vault_list", `{"cursor":"100"}`, 100, 100, "200"},
		{"vault_list", `{"cursor":"200"}`, 200, 50, ""},
		{"vault_list", `{"cursor":"900"}`, 0, 0, ""},
		{"vault_empty", `{}`, 0, 250, ""},
	} {
		ran = nil
		got, err := page(tc.tool, tc.args)
		if err != nil || got.Items == nil || len(got.Items) != tc.items || got.NextCursor != tc.next || (tc.items > 0 && got.Items[0] != tc.first) || len(ran) != 1 {
			t.Errorf("%s %s: %d items from %v, next %q, %v, read %d times", tc.tool, tc.args, len(got.Items), got.Items[:min(1, len(got.Items))], got.NextCursor, err, len(ran))
		}
	}
	ran = nil
	for tool, args := range map[string]string{"vault_list": `{"cursor":"-1"}`, "vault_empty": `{"cursor":"100"}`} {
		if _, err := page(tool, args); op.KindOf(err) != op.Misused || len(ran) != 0 {
			t.Errorf("%s %s: %v, ran %q", tool, args, err, ran)
		}
	}
}

func TestAResultReachesTheClientAsLysctlPrintsIt(t *testing.T) {
	var ran []string
	reg := NewRegistry(NounGroups([]op.Noun{vault(&ran)}, os.Getenv), confirming(), nil, nil)
	result, _, err := reg.Call(t.Context(), "vault_unlock_now", json.RawMessage(`{"name":"a&b"}`))
	if err != nil {
		t.Fatal(err)
	}
	out, err := toolResult(result)
	if err != nil {
		t.Fatal(err)
	}
	if got := string(out["structuredContent"].(json.RawMessage)); got != `{"name":"<a&b>"}` {
		t.Errorf("structured: %s", got)
	}
	if got := out["content"].([]any)[0].(map[string]any)["text"]; got != "{\n  \"name\": \"<a&b>\"\n}" {
		t.Errorf("text: %s", got)
	}
}

// The settings hold the policy, which a client could lift, and commands that
// lys runs later, when nobody is asked any more.
func TestAChangeThatOutlastsTheChatAsksEachTime(t *testing.T) {
	for _, tc := range []struct {
		tool, args string
		asks       bool
	}{
		{"config_set", `{"path":"mcp.confirm","value":"[]"}`, true},
		{"config_set", `{"path":"mcp","value":"{confirm: []}"}`, true},
		{"config_set", `{"path":"mcp.deny-tools","value":"[]"}`, true},
		{"config_set", `{"path":"","value":"{mcp: {confirm: []}}"}`, true},
		{"config_reset", `{"path":"mcp.deny-apps"}`, true},
		{"config_reset_all", `{}`, true},
		{"config_set", `{"path":"launcher.terminal","value":"reboot"}`, true},
		{"config_set", `{"path":"modules.audio.left-click","value":"reboot"}`, true},
		{"config_set", `{"path":"modules.audio","value":"{left-click: reboot}"}`, true},
		{"config_set", `{"path":"launcher.scripts","value":"{mine: reboot}"}`, true},
		{"config_set", `{"path":"launcher.search.ai.backends","value":"{mine: {kind: command, command: reboot}}"}`, true},
		{"config_set", `{"path":"bar.location","value":"nowhere"}`, true},
		{"config_set", `{"path":"modules.audio","value":"{icon-show: false}"}`, false},
		{"config_set", `{"path":"bar.location","value":"left"}`, false},
		{"config_reset", `{"path":"bar.location"}`, false},
		{"config_reset", `{"path":"launcher.terminal"}`, false},
		{"config_get", `{"path":"mcp.confirm"}`, false},
	} {
		chat, asked := NewChatPermissions("chat"), &fakeConfirmer{}
		chat.Allow(tc.tool)
		reg := NewRegistry(NounGroups([]op.Noun{config.Noun(settings.DiscardDiagnostics)}, os.Getenv), confirming(), asked, nil)
		_, outcome, err := reg.Call(WithPolicy(t.Context(), Policy{Settings: confirming(), Chat: chat}), tc.tool, json.RawMessage(tc.args))
		if tc.asks != (asked.calls == 1) || tc.asks != (outcome == OutcomeDenied) || tc.asks != (err != nil) {
			t.Errorf("%s %s: asked %d times and ended with %s, %v", tc.tool, tc.args, asked.calls, outcome, err)
		}
		if tc.asks && tc.tool != "config_reset_all" && asked.act != tc.tool+" "+tc.args {
			t.Errorf("the user is asked about %s", asked.act)
		}
	}
}

func TestAClientReadsNoSecretOfTheSettings(t *testing.T) {
	const key = "modules.weather.visual-crossing-key"
	reg := NewRegistry(NounGroups([]op.Noun{config.Noun(settings.DiscardDiagnostics)}, os.Getenv), confirming(), nil, nil)
	call := func(tool string, args map[string]string) string {
		t.Helper()
		raw, err := json.Marshal(args)
		if err != nil {
			t.Fatal(err)
		}
		result, _, err := reg.Call(t.Context(), tool, raw)
		if err != nil {
			t.Fatalf("%s %s: %v", tool, raw, err)
		}
		return string(result.Data.(json.RawMessage))
	}
	for value, hides := range map[string]bool{canary: true, "$WEATHER_KEY": false} {
		call("config_set", map[string]string{"path": key, "value": value})
		for path, below := key, true; below; path, _, below = strings.CutLast(path, ".") {
			if got := call("config_get", map[string]string{"path": path}); strings.Contains(got, value) == hides {
				t.Errorf("%s with %s answers %s", path, value, got)
			}
		}
	}
	if _, _, err := reg.Call(t.Context(), "config_get", json.RawMessage(`{"path":""}`)); err == nil {
		t.Error("the settings can be read as a whole, where nothing is masked")
	}
}

func TestAClientLearnsWhatOfItsChangeHadNoEffect(t *testing.T) {
	reg := NewRegistry(NounGroups([]op.Noun{config.Noun(settings.DiscardDiagnostics)}, os.Getenv), confirming(), nil, nil)
	for value, tells := range map[string]bool{
		"{dropdown-reboot-command: reboot-now, icon-override: star}": true,
		"{icon-override: star}": false,
	} {
		args, err := json.Marshal(map[string]string{"path": "modules.dashboard", "value": value})
		if err != nil {
			t.Fatal(err)
		}
		result, _, err := reg.Call(t.Context(), "config_set", args)
		if err != nil {
			t.Fatal(err)
		}
		if text := string(result.Data.(json.RawMessage)); strings.Contains(text, "modules.dashboard.dropdown-reboot-command") != tells {
			t.Errorf("%s answers %s", value, text)
		}
	}
}

type slide struct {
	Name  string `json:"name"`
	image string
	err   error
}

func (s slide) Picture() ([]byte, any, error) {
	return []byte(s.image), slide{Name: s.Name}, s.err
}

func TestAnOperationKnowsTheClientItRunsFor(t *testing.T) {
	for given, want := range map[string]string{"Codex": "Codex", "": own.Name} {
		var client string
		noun := op.Noun{Name: "demo", Declare: func() []op.Operation {
			return []op.Operation{op.New(aVault, op.Spec[struct{}, op.None, op.None]{
				Verb: "show", Effect: op.Read, Summary: locale.Verbatim("Show"),
				Run: func(ctx context.Context, _ struct{}, _ op.None) (op.None, error) {
					client, _ = op.ClientOf(ctx)
					return op.None{}, nil
				},
				View: op.Done,
			})}
		}}
		reg := NewRegistry(NounGroups([]op.Noun{noun}, os.Getenv), confirming(), nil, nil)
		if _, _, err := reg.Call(WithPolicy(t.Context(), Policy{Settings: confirming(), Client: given}), "demo_show", nil); err != nil || client != want {
			t.Errorf("a client called %q is %q, %v, want %q", given, client, err, want)
		}
	}
}

func TestAPictureIsShownBesideTheRestOfItsResult(t *testing.T) {
	for _, tc := range []struct {
		shown     slide
		data, err string
		pictured  bool
	}{
		{slide{Name: "png", image: "\x89PNG\r\n\x1a\n"}, `{"name":"png"}`, "", true},
		{slide{Name: "none"}, `{"name":"none"}`, "", false},
		{slide{Name: "archive", image: "PK\x03\x04"}, `{"name":"archive"}`, "", false},
		{slide{Name: "gone", err: os.ErrNotExist}, "", os.ErrNotExist.Error(), false},
	} {
		noun := op.Noun{Name: "deck", Declare: func() []op.Operation {
			return []op.Operation{op.New(op.Service[int]{Dial: func(context.Context) (int, error) { return 0, nil }}, op.Spec[int, op.None, slide]{
				Verb: "show", Effect: op.Read, Summary: locale.Verbatim("Show"),
				Run:  func(context.Context, int, op.None) (slide, error) { return tc.shown, nil },
				View: func(slide) op.Document { return nil },
			})}
		}}
		result, _, err := NewRegistry(NounGroups([]op.Noun{noun}, os.Getenv), confirming(), nil, nil).Call(t.Context(), "deck_show", nil)
		if tc.err != "" {
			if err == nil || !strings.Contains(err.Error(), tc.err) {
				t.Errorf("%s: %v, want %s", tc.shown.Name, err, tc.err)
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		var image string
		if tc.pictured {
			image = tc.shown.image
		}
		if string(result.Data.(json.RawMessage)) != tc.data || strings.HasPrefix(result.MimeType, "image/") != tc.pictured || string(result.Blob) != image {
			t.Errorf("%s: %s with %q of type %q", tc.shown.Name, result.Data, result.Blob, result.MimeType)
		}
	}
}

func TestAClientLearnsWhatMayBeRepeated(t *testing.T) {
	var ran []string
	srv := NewServer(NewRegistry(NounGroups([]op.Noun{vault(&ran)}, os.Getenv), confirming(), nil, nil), func(string) Policy { return Policy{} })
	var list struct {
		Result struct {
			Tools []struct {
				Name string   `json:"name"`
				Meta toolMeta `json:"_meta"`
			} `json:"tools"`
		} `json:"result"`
	}
	var out bytes.Buffer
	if err := srv.Serve(t.Context(), strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`), &out); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(out.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	got := map[string]Public{}
	for _, tool := range list.Result.Tools {
		got[tool.Name] = tool.Meta.Public
	}
	want := map[string]Public{
		"vault_unlock_now": {},
		"vault_list":       {Arguments: []string{cursorParam}, Result: true},
		"vault_empty":      {Result: true},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestARuleForNoToolMakesEveryCallAsk(t *testing.T) {
	for name, tc := range map[string]struct {
		change func(*Settings)
		rule   string
	}{
		"a denied tool that is gone":     {func(s *Settings) { s.DenyTools = []string{"mail_gone"} }, `"mail_gone"`},
		"a denied group that is gone":    {func(s *Settings) { s.DenyTools = []string{"tray_*"} }, `"tray_*"`},
		"a confirmed tool that is gone":  {func(s *Settings) { s.Confirm = []string{"tray.*"} }, `"tray.*"`},
		"rules for what there is":        {func(s *Settings) { s.DenyTools = []string{"mail_send", "vault_*"} }, ""},
		"the default rules, saved again": {func(s *Settings) { *s = DefaultSettings() }, ""},
	} {
		var ran []string
		settings := confirming()
		tc.change(&settings)
		conf, log := &fakeConfirmer{decision: dialogqueueipc.Deny}, &logged{}
		groups := append(NounGroups([]op.Noun{vault(&ran)}, os.Getenv), testGroup("mail", "mail_list", "mail_send"))
		reg := NewRegistry(groups, settings, conf, log)
		_, _, err := reg.Call(t.Context(), "mail_list", nil)
		if stale := tc.rule != ""; (err != nil) != stale || (conf.calls == 1) != stale || !strings.Contains(conf.act, tc.rule) {
			t.Errorf("%s: %v, asked %d times: %s", name, err, conf.calls, conf.act)
		}
		if tc.rule != "" && !strings.Contains(strings.Join(log.lines, "\n"), tc.rule) {
			t.Errorf("%s: logged %q", name, log.lines)
		}
	}
}

// doors is a noun of one operation, open, on the door with the focus unless
// it names one: the focus moves to door 4 while the user is asked.
type doors struct {
	focused int
	opened  []int
}

type doorParams struct{ Door *int }

type movingConfirmer struct {
	fakeConfirmer

	doors *doors
}

func (m *movingConfirmer) Confirm(ctx context.Context, tool, action string) (dialogqueueipc.Decision, error) {
	m.doors.focused = 4
	return m.fakeConfirmer.Confirm(ctx, tool, action)
}

func (d *doors) noun() op.Noun {
	on := op.Service[*doors]{Name: locale.Verbatim("the doors"), Dial: func(context.Context) (*doors, error) { return d, nil }}
	target := func(p doorParams) int { return *cmp.Or(p.Door, &d.focused) }
	return op.Noun{Name: "door", Declare: func() []op.Operation {
		return []op.Operation{op.New(on, op.Spec[*doors, doorParams, op.None]{
			Verb: "open", Effect: op.Write, Public: true, Summary: locale.Verbatim("Open"), View: op.Done,
			Params: func(p *doorParams) []op.Param {
				return []op.Param{op.Flag("door", &p.Door, locale.Verbatim("The door"))}
			},
			Subject: func(_ context.Context, d *doors, p *doorParams) (locale.Text, error) {
				door := target(*p)
				if door == 0 {
					return nil, errors.New("no door has the focus")
				}
				p.Door = &door
				return locale.Verbatim(fmt.Sprintf("door %d\u202e", door)), nil
			},
			Run: func(_ context.Context, d *doors, p doorParams) (op.None, error) {
				d.opened = append(d.opened, target(p))
				return op.None{}, nil
			},
		})}
	}}
}

func TestTheDialogNamesWhatTheCallActsOnAndThatIsWhatIsDone(t *testing.T) {
	for _, tc := range []struct {
		confirm []string
		focused int
		args    string
		asked   string
		opened  []int
		fails   string
	}{
		{[]string{"door_open"}, 3, `{}`, "door_open {}\n\nIt acts on door 3.", []int{3}, ""},
		{[]string{"door_open"}, 3, `{"door":5}`, "door_open {\"door\":5}\n\nIt acts on door 5.", []int{5}, ""},
		{nil, 3, `{}`, "", []int{3}, ""},
		{[]string{"door_open"}, 0, `{}`, "", nil, "no door has the focus"},
	} {
		d := &doors{focused: tc.focused}
		conf := &movingConfirmer{doors: d}
		conf.allow = true
		reg := NewRegistry(NounGroups([]op.Noun{d.noun()}, os.Getenv), confirming(tc.confirm...), conf, nil)
		_, _, err := reg.Call(t.Context(), "door_open", json.RawMessage(tc.args))
		if (err != nil) != (tc.fails != "") || (err != nil && !strings.Contains(err.Error(), tc.fails)) {
			t.Errorf("%v %s: %v, want %q", tc.confirm, tc.args, err, tc.fails)
		}
		if conf.act != tc.asked || !slices.Equal(d.opened, tc.opened) {
			t.Errorf("%v %s: asked %q and opened %v, want %q and %v", tc.confirm, tc.args, conf.act, d.opened, tc.asked, tc.opened)
		}
	}
}

func TestTheQuestionIsInTheLanguageOfTheDesktop(t *testing.T) {
	german := func() *i18n.Loader {
		l, err := i18n.Select(locale.Assets(), []i18n.LangID{i18n.MustLangID("de")})
		if err != nil {
			t.Fatal(err)
		}
		return l
	}
	asking := op.Noun{Name: "door", Declare: func() []op.Operation {
		return []op.Operation{op.New(op.Service[struct{}]{Name: locale.Verbatim("the doors"), Dial: func(context.Context) (struct{}, error) { return struct{}{}, nil }},
			op.Spec[struct{}, op.None, op.None]{
				Verb: "close", Effect: op.Write, Summary: locale.Verbatim("Close"), View: op.Done,
				Confirm: func(op.None) locale.Text { return locale.Say("ctl-error-missing", locale.Str("name", "DOOR")) },
				Run:     func(context.Context, struct{}, op.None) (op.None, error) { return op.None{}, nil },
			})}
	}}
	for _, tc := range []struct {
		name  string
		noun  op.Noun
		tool  string
		words func() *i18n.Loader
		asked string
	}{
		{"what the operation asks, in German", asking, "door_close", german, "DOOR fehlt"},
		{"what the operation asks, in English", asking, "door_close", locale.English, "DOOR is missing"},
		{"what the call acts on, in German", (&doors{focused: 3}).noun(), "door_open", german, "door_open {}\n\nEs betrifft door 3."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			conf := &fakeConfirmer{allow: true}
			reg := NewRegistry(nounGroups([]op.Noun{tc.noun}, os.Getenv, tc.words), confirming(tc.tool), conf, nil)
			if _, _, err := reg.Call(t.Context(), tc.tool, json.RawMessage(`{}`)); err != nil {
				t.Fatal(err)
			}
			if conf.act != tc.asked {
				t.Errorf("asked %q, want %q", conf.act, tc.asked)
			}
		})
	}
}
