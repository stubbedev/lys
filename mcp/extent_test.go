package mcp

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/file"
	"github.com/stubbedev/lys/desktop/configfile"
	"github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/lib/urischeme"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/shell/service/dialogqueueipc"
)

// shellDir is the folder that the settings are in.
const shellDir = identity.Name

// person is a home folder whose config.yaml the home manager links to a store.
type person struct{ home, config, stored string }

func newPerson(t *testing.T) person {
	t.Helper()
	home := t.TempDir()
	p := person{home: home, config: filepath.Join(home, ".config"), stored: filepath.Join(home, "store/lys.yaml")}
	t.Setenv("HOME", home)
	t.Setenv(xdg.ConfigHomeEnv, p.config)
	t.Setenv(xdg.DataHomeEnv, filepath.Join(home, ".local/share"))
	for _, path := range []string{p.stored, p.own(shellDir, "icons/a.svg"), p.at("imported.yaml"), p.at("notes.txt"), p.own(shellDir, ".env"), p.own(shellDir, ".api.env"), p.at(".env"), p.at("from/" + configfile.Runtime), p.at("from/" + shellDir + "/x")} {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("old"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(p.stored, []byte(p.settings()), 0o600); err != nil {
		t.Fatal(err)
	}
	for at, to := range map[string]string{
		p.own(shellDir, configfile.Main): p.stored,
		p.at("linked"):                   p.own(shellDir, ""),
		p.at("alias.yaml"):               p.own(shellDir, configfile.Main),
		p.at("from/nowhere.yaml"):        p.own(shellDir, configfile.Runtime),
	} {
		if err := os.Symlink(to, at); err != nil {
			t.Fatal(err)
		}
	}
	return p
}

// settings is what the main file holds.
func (p person) settings() string { return "imports: [" + p.at("imported.yaml") + "]\n" }

func (p person) at(name string) string           { return filepath.Join(p.home, name) }
func (p person) own(program, name string) string { return filepath.Join(p.config, program, name) }

func jsonArgs(t *testing.T, args map[string]any) json.RawMessage {
	t.Helper()
	text, err := json.Marshal(args)
	if err != nil {
		t.Fatal(err)
	}
	return text
}

// TestTouchingAnOwnFileAsksEachTime calls the tools in a chat that is
// allowed all of them, with a user who says no from then on.
func TestTouchingAnOwnFileAsksEachTime(t *testing.T) {
	p := newPerson(t)
	write := func(path string) map[string]any { return map[string]any{"path": path, "text": "deny nothing"} }
	put := func(source, to string) map[string]any { return map[string]any{"file": []string{source}, "to": to} }
	paths := func(path string) map[string]any { return map[string]any{"path": []string{p.at("notes.txt"), path}} }
	read := func(location string) map[string]any { return map[string]any{"location": location} }
	for _, tc := range []struct {
		name, tool string
		args       map[string]any
		asks       bool
	}{
		{"the saved settings", "file_write", write(p.own(shellDir, configfile.Runtime)), true},
		{"the linked settings", "file_write", write(p.own(shellDir, configfile.Main)), true},
		{"where they are linked to", "file_write", write(p.stored), true},
		{"settings that are imported", "file_write", write(p.at("imported.yaml")), true},
		{"a way round", "file_write", write(p.config + "/other/../" + shellDir + "/./" + configfile.Runtime), true},
		{"a linked folder", "file_write", write(p.at("linked/" + configfile.Runtime)), true},
		{"a link", "file_write", write(p.at("alias.yaml")), true},
		{"a copy", "file_copy", put(p.at("from/"+configfile.Runtime), p.own(shellDir, "")), true},
		{"a copy round", "file_copy", put(p.at("from/"+configfile.Runtime), p.at("from/../linked")), true},
		{"a copy by URI", "file_copy", put(urischeme.File+p.at("from/"+configfile.Runtime), urischeme.File+p.config+"/%6cys-shell"), true},
		{"a copy of the folder", "file_copy", put(p.at("from/"+shellDir), p.config), true},
		{"a move", "file_move", put(p.at("from/"+configfile.Runtime), p.own(shellDir, "")), true},
		{"a move away", "file_move", put(p.own(shellDir, configfile.Main), p.home), true},
		{"a move of the folder", "file_move", put(p.config, p.at("from")), true},
		{"a trashed file", "file_trash", paths(p.own(shellDir, configfile.Main)), true},
		{"a trashed folder", "file_trash", paths(p.config), true},

		{"reading the settings", "file_read", read(p.own(shellDir, configfile.Main)), true},
		{"reading where they are linked to", "file_read", read(p.stored), true},
		{"reading settings that are imported", "file_read", read(p.at("imported.yaml")), true},
		{"reading by a way round", "file_read", read(p.at("from/../linked/./" + configfile.Main)), true},
		{"reading by a link", "file_read", read(p.at("alias.yaml")), true},
		{"reading by URI", "file_read", read(urischeme.File + p.config + "/%6cys-shell/" + configfile.Main), true},
		{"reading the keys", "file_read", read(p.own(shellDir, ".env")), true},
		{"reading more keys", "file_read", read(p.at("linked/.api.env")), true},
		{"a copy of the keys", "file_copy", put(p.own(shellDir, ".env"), p.at("from")), true},
		{"a copy elsewhere", "file_copy", put(p.own(shellDir, configfile.Main), p.at("from")), true},
		{"a copy of the folder elsewhere", "file_copy", put(p.config, p.at("from")), true},
		{"a copy to a server", "file_copy", put(p.at("alias.yaml"), "sftp://host/srv"), true},

		{"reading another file", "file_read", read(p.at("notes.txt")), false},
		{"reading the keys of another folder", "file_read", read(p.at(".env")), false},
		{"reading a file beside", "file_read", read(p.own(shellDir, "icons/a.svg")), false},
		{"a link that is replaced", "file_write", write(p.at("from/nowhere.yaml")), false},
		{"a file that starts the same", "file_write", write(p.at("from/lys")), false},
		{"another copy", "file_copy", put(p.at("notes.txt"), p.at("from")), false},
		{"another move", "file_move", put(p.at("from/"+shellDir), p.at("store")), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			chat, confirmer := NewChatPermissions("chat"), &fakeConfirmer{}
			chat.Allow(tc.tool, "/")
			log, audit := &logged{}, NewAuditLog()
			reg := NewRegistry(NounGroups([]op.Noun{file.Noun(dial.New())}, os.Getenv), confirming(), confirmer, log)
			args := jsonArgs(t, tc.args)
			_, outcome, err := reg.Call(WithPolicy(t.Context(), Policy{Chat: chat, Audit: audit}), tc.tool, args)
			if asked := confirmer.calls == 1; asked != tc.asks || (outcome == OutcomeDenied) != tc.asks || (err != nil) != tc.asks {
				t.Fatalf("asked %d times: %s, %v", confirmer.calls, outcome, err)
			}
			if !tc.asks {
				return
			}
			if !strings.HasSuffix(confirmer.act, tc.tool+" "+string(args)) {
				t.Errorf("the dialog shows %q, want all of the call", confirmer.act)
			}
			if text, err := os.ReadFile(p.stored); err != nil || string(text) != p.settings() {
				t.Errorf("the refused call left %q, %v", text, err)
			}
			if strings.Contains(repeated(t, log, audit), "deny nothing") {
				t.Error("the log repeats what was to be written")
			}
		})
	}
}

func TestAnAllowedChangeOfAnOwnFileIsMadeAndAsksAgain(t *testing.T) {
	p := newPerson(t)
	chat, confirmer := NewChatPermissions("chat"), &fakeConfirmer{decision: dialogqueueipc.AllowChat}
	reg := NewRegistry(NounGroups([]op.Noun{file.Noun(dial.New())}, os.Getenv), confirming(), confirmer, nil)
	path := p.own(shellDir, configfile.Runtime)
	for i, text := range []string{"one", "two"} {
		_, _, err := reg.Call(WithPolicy(t.Context(), Policy{Chat: chat}), "file_write", jsonArgs(t, map[string]any{"path": path, "text": text}))
		if err != nil || confirmer.calls != i+1 {
			t.Fatalf("%s: asked %d times, %v", text, confirmer.calls, err)
		}
		if got, err := os.ReadFile(path); err != nil || string(got) != text {
			t.Errorf("%s holds %q, %v", path, got, err)
		}
	}
}

func TestAnOwnFileComesBackFromTheTrashOnlyWhenTheUserSaysSo(t *testing.T) {
	p := newPerson(t)
	chat, confirmer := NewChatPermissions("chat"), &fakeConfirmer{decision: dialogqueueipc.AllowChat}
	reg := NewRegistry(NounGroups([]op.Noun{file.Noun(dial.New())}, os.Getenv), confirming(), confirmer, nil)
	call := func(tool string, args map[string]any) error {
		_, _, err := reg.Call(WithPolicy(t.Context(), Policy{Chat: chat}), tool, jsonArgs(t, args))
		return err
	}
	path, notes := p.own(shellDir, configfile.Runtime), p.at("from/"+shellDir+"/x")
	if err := os.WriteFile(path, []byte("denies nothing"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := call("file_trash", map[string]any{"path": []string{path, notes}}); err != nil {
		t.Fatal(err)
	}
	chat.Allow("file_restore", "/")
	confirmer.decision, confirmer.calls = dialogqueueipc.Deny, 0
	for _, name := range []string{path, configfile.Runtime} {
		if err := call("file_restore", map[string]any{"file": []string{notes, name}}); err == nil {
			t.Errorf("%s was restored", name)
		}
	}
	if confirmer.calls != 2 {
		t.Errorf("asked %d times, want 2", confirmer.calls)
	}
	if err := call("file_restore", map[string]any{"file": []string{"gone.txt"}}); err == nil || !strings.Contains(err.Error(), "gone.txt") || confirmer.calls != 2 {
		t.Errorf("a file that is not in the trash: %v, asked %d times", err, confirmer.calls)
	}
	if err := call("file_restore", map[string]any{"file": []string{notes}}); err != nil || confirmer.calls != 2 {
		t.Errorf("another file: %v, asked %d times", err, confirmer.calls)
	}
}

// TestAPermissionForAChatIsForTheFoldersItWasGivenFor allows one call for a
// chat and wants the next one asked about where it goes elsewhere.
func TestAPermissionForAChatIsForTheFoldersItWasGivenFor(t *testing.T) {
	p := newPerson(t)
	for _, dir := range []string{"work/deep", "work2", "other"} {
		if err := os.MkdirAll(p.at(dir), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for at, to := range map[string]string{"work/out": p.at("other"), "work/rc": p.at(".profile"), "way": p.at("work")} {
		if err := os.Symlink(to, p.at(at)); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(p.at(".profile"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	write := func(path string) map[string]any { return map[string]any{"path": path, "text": "a"} }
	put := func(source, to string) map[string]any { return map[string]any{"file": []string{source}, "to": to} }
	for _, tc := range []struct {
		name, tool   string
		first, again map[string]any
		asks         bool
	}{
		{"the same file", "file_write", write(p.at("work/a")), write(p.at("work/a")), false},
		{"one beside", "file_write", write(p.at("work/a")), write(p.at("work/b")), false},
		{"one below", "file_write", write(p.at("work/a")), write(p.at("work/deep/er/b")), false},
		{"the folder by a link", "file_write", write(p.at("work/a")), write(p.at("way/b")), false},
		{"one above", "file_write", write(p.at("work/deep/a")), write(p.at("work/b")), true},
		{"a folder that starts the same", "file_write", write(p.at("work/a")), write(p.at("work2/b")), true},
		{"a way out", "file_write", write(p.at("work/a")), write(p.at("work/../other/b")), true},
		{"a linked folder elsewhere", "file_write", write(p.at("work/a")), write(p.at("work/out/b")), true},
		{"a linked file elsewhere", "file_write", write(p.at("work/a")), write(p.at("work/rc")), true},
		{"a copy", "file_copy", put(p.at("notes.txt"), p.at("work")), put(p.at("store/lys.yaml"), p.at("work/deep")), true},
		{"a copy to the same folder", "file_copy", put(p.at("notes.txt"), p.at("work")), put(p.at("from/x"), p.at("work/deep")), false},
		{"a move from elsewhere", "file_move", put(p.at("work/a"), p.at("work/deep")), put(p.at("other/a"), p.at("work/deep")), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, path := range []string{"work/a", "other/a", "from/x"} {
				if err := os.WriteFile(p.at(path), nil, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			chat, confirmer := NewChatPermissions("chat"), &fakeConfirmer{decision: dialogqueueipc.AllowChat}
			reg := NewRegistry(NounGroups([]op.Noun{file.Noun(dial.New())}, os.Getenv), confirming(), confirmer, nil)
			call := func(args map[string]any) (Outcome, error) {
				_, outcome, err := reg.Call(WithPolicy(t.Context(), Policy{Chat: chat}), tc.tool, jsonArgs(t, args))
				return outcome, err
			}
			if _, err := call(tc.first); err != nil || confirmer.calls != 1 {
				t.Fatalf("asked %d times: %v", confirmer.calls, err)
			}
			if !strings.Contains(confirmer.act, tc.tool+" may change what is in "+p.home) {
				t.Errorf("the dialog does not tell what is allowed for the chat: %s", confirmer.act)
			}
			confirmer.decision = dialogqueueipc.Deny
			outcome, err := call(tc.again)
			if asked := confirmer.calls == 2; asked != tc.asks || (outcome == OutcomeDenied) != tc.asks || (err != nil) != tc.asks {
				t.Errorf("asked %d times: %s, %v", confirmer.calls, outcome, err)
			}
		})
	}
}

// chatConfirmer allows for the chat that a question names, or once.
type chatConfirmer struct{ chats []string }

func (c *chatConfirmer) Confirm(ctx context.Context, _, _ string) (dialogqueueipc.Decision, error) {
	c.chats = append(c.chats, PolicyOf(ctx).Chat.ChatID())
	return dialogqueueipc.AllowChat, nil
}

// TestWhatRunsLaterIsNeverAllowedForAChat allows each call for the chat and
// wants no question about it to offer that, and the next one asked as well.
func TestWhatRunsLaterIsNeverAllowedForAChat(t *testing.T) {
	p := newPerson(t)
	runtime, ok := xdg.OS.RuntimeHome()
	data, found := xdg.OS.DataHome()
	if !ok || !found {
		t.Fatal("the test has no base directories")
	}
	for path, never := range map[string]bool{
		p.at(".bashrc"):                             true,
		p.at("notes.md"):                            true,
		p.at(".ssh/config"):                         true,
		p.at("from/../.ssh/rc"):                     true,
		p.own("autostart", "a.desktop"):             true,
		p.own("systemd/user", "a.service"):          true,
		p.at(".local/share/applications/a.desktop"): true,
		filepath.Join(runtime, "systemd/user/a"):    true,
		filepath.Join(data, "systemd/user/a"):       true,
		p.at("from/a"):                              false,
		p.at("from/.hidden/a"):                      false,
	} {
		chat, confirmer := NewChatPermissions("chat"), &chatConfirmer{}
		reg := NewRegistry(NounGroups([]op.Noun{file.Noun(dial.New())}, os.Getenv), confirming(), confirmer, nil)
		for range 2 {
			if _, _, err := reg.Call(WithPolicy(t.Context(), Policy{Chat: chat}), "file_write", jsonArgs(t, map[string]any{"path": path, "text": "a"})); err != nil {
				t.Fatal(err)
			}
		}
		want := []string{"chat"}
		if never {
			want = []string{"", ""}
		}
		if !slices.Equal(confirmer.chats, want) {
			t.Errorf("%s was asked about in %q, want %q", path, confirmer.chats, want)
		}
	}
}

func TestWithoutAHomeEveryChangeAsksEachTime(t *testing.T) {
	nowhere := func(string) string { return "" }
	if !extentOf(op.Files{Changes: []string{"/srv/a"}}, nowhere).eachTime || extentOf(op.Files{Reads: []string{"/srv/a"}}, nowhere).eachTime {
		t.Error("a change asks each time exactly when the home folder is not known")
	}
}
