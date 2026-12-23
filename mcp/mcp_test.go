package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/shell/service/dialogqueueipc"
)

type fakeConfirmer struct {
	allow    bool
	decision dialogqueueipc.Decision
	err      error
	calls    int
	tool     string
	act      string
}

func (f *fakeConfirmer) Confirm(ctx context.Context, tool, action string) (dialogqueueipc.Decision, error) {
	f.calls++
	f.tool, f.act = tool, action
	if errors.Is(f.err, context.DeadlineExceeded) {
		<-ctx.Done()
		return dialogqueueipc.Deny, ctx.Err()
	}
	if f.decision != "" {
		return f.decision, f.err
	}
	if f.allow {
		return dialogqueueipc.AllowOnce, f.err
	}
	return dialogqueueipc.Deny, f.err
}

func TestDeniedGroupAndToolAreAbsentAndUnknown(t *testing.T) {
	settings := DefaultSettings()
	settings.Deny.Groups = []string{"secrets"}
	settings.Deny.Tools = []string{"mail.delete", "power.*"}
	reg := NewRegistry([]Group{
		testGroup("mail", "mail.list", "mail.delete"),
		testGroup("secrets", "secrets.read"),
		testGroup("power", "power.shutdown"),
	}, settings, nil, nil)
	tools := reg.Tools()
	if len(tools) != 1 || tools[0].Name != "mail.list" {
		t.Fatalf("tools = %+v", tools)
	}
	for _, name := range []string{"secrets.read", "mail.delete", "power.shutdown"} {
		_, _, err := reg.Call(context.Background(), name, nil)
		if !errors.Is(err, ErrUnknownTool) {
			t.Errorf("%s err = %v, want unknown tool", name, err)
		}
	}
}

func TestDenyingAGroupDeniesTheGroupsThatArePartOfIt(t *testing.T) {
	tools := []string{"network_status", "power_status", "session_reboot", "tray_list", "vpn_connect", "wifi_forget"}
	for rule, denied := range map[string][]string{
		"power":   {"power_status", "session_reboot"},
		"power.*": {"power_status", "session_reboot"},
		"session": {"session_reboot"},
		"network": {"network_status", "vpn_connect", "wifi_forget"},
		"wifi":    {"wifi_forget"},
		"tray":    {"tray_list"},
	} {
		s := Settings{Deny: DenySettings{Groups: []string{rule}}}
		if got := slices.DeleteFunc(slices.Clone(tools), s.ToolAllowed); !slices.Equal(got, denied) {
			t.Errorf("denying %s denies %q, want %q", rule, got, denied)
		}
	}
}

func TestConfirmAllowDenyTimeoutNoShellAndEmptyList(t *testing.T) {
	cases := []struct {
		name        string
		confirm     []string
		conf        Confirmer
		ctx         func() context.Context
		wantErr     bool
		wantConfirm int
		wantCalled  int
	}{
		{"allow", []string{"mail.send"}, &fakeConfirmer{allow: true}, context.Background, false, 1, 1},
		{"deny", []string{"mail.send"}, &fakeConfirmer{allow: false}, context.Background, true, 1, 0},
		{"timeout", []string{"mail.send"}, &fakeConfirmer{err: context.DeadlineExceeded}, func() context.Context {
			ctx, cancel := context.WithTimeout(context.Background(), 1)
			_ = cancel
			return ctx
		}, true, 1, 0},
		{"no shell", []string{"mail.send"}, nil, context.Background, true, 0, 0},
		{"removed", []string{}, &fakeConfirmer{allow: false}, context.Background, false, 0, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			settings := DefaultSettings()
			c := tc.confirm
			settings.Confirm = &c
			var called bool
			g := testGroupWith("mail", Tool{Name: "mail.send", Effect: op.Write, Call: func(context.Context, json.RawMessage) (Result, error) {
				called = true
				return Result{Text: "sent"}, nil
			}})
			reg := NewRegistry([]Group{g}, settings, tc.conf, nil)
			ctx := tc.ctx()
			_, _, err := reg.Call(ctx, "mail.send", []byte(`{"to":["a@b"]}`))
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr = %t", err, tc.wantErr)
			}
			if called != (tc.wantCalled == 1) {
				t.Errorf("called = %t, want %t", called, tc.wantCalled == 1)
			}
			if fc, ok := tc.conf.(*fakeConfirmer); ok {
				if fc.calls != tc.wantConfirm {
					t.Errorf("confirmer calls = %d, want %d", fc.calls, tc.wantConfirm)
				}
				if tc.wantConfirm == 1 && fc.act == "" {
					t.Error("confirmer saw no action summary")
				}
			}
		})
	}
}

func TestSettingsChangeUpdatesTools(t *testing.T) {
	reg := NewRegistry([]Group{testGroup("mail", "mail.list", "mail.delete")}, DefaultSettings(), nil, nil)
	if len(reg.Tools()) != 2 {
		t.Fatal("initial tools")
	}
	s := DefaultSettings()
	s.Deny.Groups = []string{"mail"}
	reg.SetSettings(s)
	if len(reg.Tools()) != 0 {
		t.Fatal("denied group still listed")
	}
}

func TestRedactArgsHidesBodiesAndSecrets(t *testing.T) {
	got := RedactArgs("mail.send", []byte(`{"to":["a@b"],"body":"secret body","text":"hello"}`))
	if contains(string(got), "secret body") || contains(string(got), "hello") {
		t.Fatalf("logs leaked body: %s", got)
	}
	if !contains(string(got), "a@b") {
		t.Fatalf("recipient missing: %s", got)
	}
	got = RedactArgs("secrets.read", []byte(`{"item":"x","value":"topsecret"}`))
	if contains(string(got), "topsecret") || contains(string(got), "x") {
		t.Fatalf("secrets arguments leaked: %s", got)
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

func TestAScopeIsCheckedAsTheToolReadsItsArguments(t *testing.T) {
	settings := DefaultSettings()
	settings.Apps.Deny = []string{"Slack"}
	var launched []string
	reg := NewRegistry([]Group{testGroupWith("apps", Tool{
		Name: "apps.launch", Effect: op.Write, ScopeArgs: map[string]op.Scope{"app": "app"},
		Call: func(_ context.Context, raw json.RawMessage) (Result, error) {
			var a struct {
				App string `json:"app"`
			}
			err := json.Unmarshal(raw, &a)
			launched = append(launched, a.App)
			return Result{}, err
		},
	})}, settings, nil, nil)
	ctx := WithPolicy(t.Context(), Policy{Settings: settings})
	for _, args := range []string{`{"app":"Slack"}`, `{"app":"slack"}`, `{"App":"Slack"}`, `{"APP":"SLACK","app":"foot"}`} {
		if _, outcome, err := reg.Call(ctx, "apps.launch", json.RawMessage(args)); err == nil || outcome != OutcomeDenied {
			t.Errorf("%s: %s, %v, want it denied", args, outcome, err)
		}
	}
	if _, _, err := reg.Call(ctx, "apps.launch", json.RawMessage(`{"App":"foot"}`)); err != nil || len(launched) != 1 {
		t.Errorf("another app: %v, launched %q", err, launched)
	}
}

func testGroup(group string, names ...string) Group {
	tools := make([]Tool, len(names))
	for i, n := range names {
		tools[i] = Tool{Name: n, Effect: op.Write, Call: func(context.Context, json.RawMessage) (Result, error) { return Result{}, nil }}
	}
	return testGroupWith(group, tools...)
}

func testGroupWith(group string, tools ...Tool) Group {
	return &fakeGroup{name: group, tools: tools}
}

type fakeGroup struct {
	name  string
	tools []Tool
}

func (g *fakeGroup) Name() string          { return g.name }
func (g *fakeGroup) Tools() []Tool         { return g.tools }
func (g *fakeGroup) Resources() []Resource { return nil }

func TestSettingsDecodeAndPathSymlinkDenial(t *testing.T) {
	s := savedSettings(t, "mcp:\n  deny:\n    groups: [secrets]\n    tools: [mail.delete]\n  confirm: []\n")
	if s.Unread != nil {
		t.Fatal(s.Unread)
	}
	if s.GroupAllowed("secrets") || s.ToolAllowed("mail.delete") || len(s.ConfirmPatterns()) != 0 {
		t.Fatalf("decoded wrong: %+v", s)
	}
	if !s.ToolAllowed("mail.send") {
		t.Fatal("unrelated tool denied")
	}
	home := t.TempDir()
	ssh := home + "/.ssh"
	if err := os.MkdirAll(ssh, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(home, "link")
	if err := os.Symlink(ssh, link); err != nil {
		t.Fatal(err)
	}
	p := Policy{Settings: DefaultSettings(), Home: home}
	p.Settings.Files.Paths.Deny = []string{"~/.ssh"}
	if p.PathAllowed(link + "/id_rsa") {
		t.Fatal("symlink to denied path was allowed")
	}
}

type fakeResourceGroup struct {
	name      string
	resources []Resource
}

func (g *fakeResourceGroup) Name() string          { return g.name }
func (g *fakeResourceGroup) Tools() []Tool         { return nil }
func (g *fakeResourceGroup) Resources() []Resource { return g.resources }

func readText(text string) func(context.Context) (Result, error) {
	return func(context.Context) (Result, error) { return Result{Text: text}, nil }
}

func TestDeniedResourcesAreAbsentAndUnknown(t *testing.T) {
	home := t.TempDir()
	settings := DefaultSettings()
	settings.Deny.Groups = []string{"secrets"}
	settings.Mail.Accounts.Deny = []string{"private"}
	settings.Files.Paths.Deny = []string{"~/.ssh"}
	settings.Apps.Deny = []string{"org.gnome.Terminal"}
	reg := NewRegistry([]Group{
		&fakeResourceGroup{name: "secrets", resources: []Resource{{URI: "secrets://all", Name: "all"}}},
		&fakeResourceGroup{name: "mail", resources: []Resource{
			{URI: "mail://account/private", Name: "private", Account: "private", Read: readText("private")},
			{URI: "mail://account/work", Name: "work", Account: "work", Read: readText("work")},
			{URI: "mail://folder/work/Spam", Name: "spam", Account: "work", Folder: "Spam", Read: readText("spam")},
		}},
		&fakeResourceGroup{name: "files", resources: []Resource{{URI: "file://ssh", Name: "ssh", Path: home + "/.ssh/id_rsa"}, {URI: "file://doc", Name: "doc", Path: home + "/doc"}}},
		&fakeResourceGroup{name: "apps", resources: []Resource{{URI: "app://terminal", Name: "terminal", App: "org.gnome.Terminal"}, {URI: "app://files", Name: "files", App: "org.gnome.Nautilus"}}},
	}, settings, nil, nil)
	ctx := WithPolicy(context.Background(), Policy{Settings: settings, Home: home})
	resources := reg.Resources(ctx, Policy{Settings: settings, Home: home})
	var uris []string
	for _, r := range resources {
		uris = append(uris, r.URI)
	}
	want := []string{"mail://account/work", "mail://folder/work/Spam", "file://doc", "app://files"}
	if len(uris) != len(want) {
		t.Fatalf("resources = %q, want %q", uris, want)
	}
	for i := range want {
		if uris[i] != want[i] {
			t.Fatalf("resources = %q, want %q", uris, want)
		}
	}
	for _, uri := range []string{"secrets://all", "mail://account/private", "file://ssh", "app://terminal"} {
		if _, _, err := reg.ReadResource(ctx, uri); err == nil {
			t.Errorf("denied resource %s was readable", uri)
		}
	}
	if res, _, err := reg.ReadResource(ctx, "mail://account/work"); err != nil || res.Text != "work" {
		t.Errorf("allowed resource = %+v, %v", res, err)
	}
}

func TestConfirmationTimesOutWithoutACallerDeadline(t *testing.T) {
	settings := DefaultSettings()
	settings.Confirm = &[]string{"mail.send"}
	called := false
	g := testGroupWith("mail", Tool{Name: "mail.send", Effect: op.Write, Call: func(context.Context, json.RawMessage) (Result, error) {
		called = true
		return Result{}, nil
	}})
	reg := NewRegistry([]Group{g}, settings, &fakeConfirmer{err: context.DeadlineExceeded}, nil)
	reg.opts.ConfirmTimeout = time.Millisecond
	_, outcome, err := reg.Call(context.Background(), "mail.send", []byte(`{"to":["a@b"]}`))
	if outcome != OutcomeTimeout || err == nil || called {
		t.Fatalf("Call = %v, %v, called %t; want a timeout without calling the tool", outcome, err, called)
	}
}
