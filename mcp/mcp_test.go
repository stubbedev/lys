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

	"github.com/stubbedev/lys/ctl/locale"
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
	settings.Deny.Groups = []string{"secret"}
	settings.Deny.Tools = []string{"mail_delete", "power_*"}
	reg := NewRegistry([]Group{
		testGroup("mail", "mail_list", "mail_delete"),
		testGroup("secret", "secret_get"),
		testGroup("power", "power_off"),
	}, settings, nil, nil)
	tools := reg.Tools()
	if len(tools) != 1 || tools[0].Name != "mail_list" {
		t.Fatalf("tools = %+v", tools)
	}
	for _, name := range []string{"secret_get", "mail_delete", "power_off"} {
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
		{"allow", []string{"mail_send"}, &fakeConfirmer{allow: true}, context.Background, false, 1, 1},
		{"deny", []string{"mail_send"}, &fakeConfirmer{allow: false}, context.Background, true, 1, 0},
		{"timeout", []string{"mail_send"}, &fakeConfirmer{err: context.DeadlineExceeded}, func() context.Context {
			ctx, cancel := context.WithTimeout(context.Background(), 1)
			_ = cancel
			return ctx
		}, true, 1, 0},
		{"no shell", []string{"mail_send"}, nil, context.Background, true, 0, 0},
		{"removed", []string{}, &fakeConfirmer{allow: false}, context.Background, false, 0, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			settings := DefaultSettings()
			c := tc.confirm
			settings.Confirm = &c
			var called bool
			g := testGroupWith("mail", testTool("mail_send", op.Write, func(context.Context, json.RawMessage) (Result, error) {
				called = true
				return Result{Text: "sent"}, nil
			}))
			reg := NewRegistry([]Group{g}, settings, tc.conf, nil)
			ctx := tc.ctx()
			_, _, err := reg.Call(ctx, "mail_send", []byte(`{"to":["a@b"]}`))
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
	reg := NewRegistry([]Group{testGroup("mail", "mail_list", "mail_delete")}, DefaultSettings(), nil, nil)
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
	scoped := testTool("app_start", op.Write, func(_ context.Context, raw json.RawMessage) (Result, error) {
		var a struct {
			App string `json:"app"`
		}
		err := json.Unmarshal(raw, &a)
		launched = append(launched, a.App)
		return Result{}, err
	})
	scoped.ScopeArgs = map[string]op.Scope{"app": op.App}
	reg := NewRegistry([]Group{testGroupWith("app", scoped)}, settings, nil, nil)
	ctx := WithPolicy(t.Context(), Policy{Settings: settings})
	for _, args := range []string{`{"app":"Slack"}`, `{"app":"slack"}`, `{"App":"Slack"}`, `{"APP":"SLACK","app":"foot"}`} {
		if _, outcome, err := reg.Call(ctx, "app_start", json.RawMessage(args)); err == nil || outcome != OutcomeDenied {
			t.Errorf("%s: %s, %v, want it denied", args, outcome, err)
		}
	}
	if _, _, err := reg.Call(ctx, "app_start", json.RawMessage(`{"App":"foot"}`)); err != nil || len(launched) != 1 {
		t.Errorf("another app: %v, launched %q", err, launched)
	}
}

func testGroup(group string, names ...string) Group {
	tools := make([]Tool, len(names))
	for i, n := range names {
		tools[i] = testTool(n, op.Write, func(context.Context, json.RawMessage) (Result, error) { return Result{}, nil })
	}
	return testGroupWith(group, tools...)
}

func testGroupWith(group string, tools ...Tool) Group { return Group{Name: group, Tools: tools} }

// noFile is the extent of a call that touches no file.
func noFile(context.Context) (extent, error) { return extent{}, nil }

func testTool(name string, effect op.Effect, run func(context.Context, json.RawMessage) (Result, error)) Tool {
	return Tool{Name: name, Effect: effect, begin: func(args json.RawMessage) (call, error) {
		return call{
			action: name + " " + string(args),
			extent: noFile,
			run:    func(ctx context.Context) (Result, error) { return run(ctx, args) },
			say:    sayIn(locale.English),
		}, nil
	}}
}

func TestSettingsDecodeAndPathSymlinkDenial(t *testing.T) {
	s := savedSettings(t, "mcp:\n  deny:\n    groups: [secret]\n    tools: [mail_delete]\n  confirm: []\n")
	if s.Unread != nil {
		t.Fatal(s.Unread)
	}
	if s.GroupAllowed("secret") || s.ToolAllowed("mail_delete") || len(s.ConfirmPatterns()) != 0 {
		t.Fatalf("decoded wrong: %+v", s)
	}
	if !s.ToolAllowed("mail_send") {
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
	if p.Limits()(op.Path, link+"/id_rsa") {
		t.Fatal("symlink to denied path was allowed")
	}
}

func TestConfirmationTimesOutWithoutACallerDeadline(t *testing.T) {
	settings := DefaultSettings()
	settings.Confirm = &[]string{"mail_send"}
	called := false
	g := testGroupWith("mail", testTool("mail_send", op.Write, func(context.Context, json.RawMessage) (Result, error) {
		called = true
		return Result{}, nil
	}))
	reg := NewRegistry([]Group{g}, settings, &fakeConfirmer{err: context.DeadlineExceeded}, nil)
	reg.opts.ConfirmTimeout = time.Millisecond
	_, outcome, err := reg.Call(context.Background(), "mail_send", []byte(`{"to":["a@b"]}`))
	if outcome != OutcomeTimeout || err == nil || called {
		t.Fatalf("Call = %v, %v, called %t; want a timeout without calling the tool", outcome, err, called)
	}
}
