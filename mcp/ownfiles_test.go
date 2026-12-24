package mcp

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/file"
	"github.com/stubbedev/lys/desktop/configfile"
	"github.com/stubbedev/lys/lib/urischeme"
	"github.com/stubbedev/lys/shell/service/dialogqueueipc"
)

// person is a home folder whose config.yaml the home manager links to a store.
type person struct{ home, config, stored string }

func newPerson(t *testing.T) person {
	t.Helper()
	home := t.TempDir()
	p := person{home: home, config: filepath.Join(home, ".config"), stored: filepath.Join(home, "store/lys.yaml")}
	t.Setenv("HOME", home)
	t.Setenv(configHome, p.config)
	t.Setenv(explicitFile, filepath.Join(home, "explicit.yaml"))
	for _, path := range []string{p.stored, p.own(shellDir, "icons/a.svg"), p.own(ownDir, "x"), p.at("notes.txt"), p.at("from/" + configfile.Runtime), p.at("from/" + shellDir + "/x")} {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("old"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for at, to := range map[string]string{
		p.own(shellDir, configfile.Main): p.stored,
		p.at("linked"):                   p.own(shellDir, ""),
		p.at("alias.yaml"):               p.own(shellDir, configfile.Main),
		p.at("nowhere.yaml"):             p.own(shellDir, configfile.Runtime),
	} {
		if err := os.Symlink(to, at); err != nil {
			t.Fatal(err)
		}
	}
	return p
}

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
		{"the named settings", "file_write", write(p.at("explicit.yaml")), true},
		{"a new file of its own", "file_write", write(p.own(ownDir, "a/b.yaml")), true},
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
		{"reading the named settings", "file_read", read(p.at("explicit.yaml")), true},
		{"reading a file of its own", "file_read", read(p.own(ownDir, "x")), true},
		{"reading by a way round", "file_read", read(p.at("from/../linked/./" + configfile.Main)), true},
		{"reading by a link", "file_read", read(p.at("alias.yaml")), true},
		{"reading by URI", "file_read", read(urischeme.File + p.config + "/%6cys-shell/" + configfile.Main), true},
		{"a copy elsewhere", "file_copy", put(p.own(shellDir, configfile.Main), p.at("from")), true},
		{"a copy of the folder elsewhere", "file_copy", put(p.config, p.at("from")), true},
		{"a copy to a server", "file_copy", put(p.at("alias.yaml"), "sftp://host/srv"), true},

		{"reading another file", "file_read", read(p.at("notes.txt")), false},
		{"reading a file beside", "file_read", read(p.own(shellDir, "icons/a.svg")), false},
		{"a link that is replaced", "file_write", write(p.at("nowhere.yaml")), false},
		{"a file beside", "file_write", write(p.own(shellDir, "notes.yaml")), false},
		{"a file that starts the same", "file_write", write(p.own(ownDir+"-notes", "x")), false},
		{"another copy", "file_copy", put(p.at("notes.txt"), p.own(shellDir, "")), false},
		{"another move", "file_move", put(p.at("notes.txt"), p.at("from")), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			chat, confirmer := NewChatPermissions("chat"), &fakeConfirmer{}
			chat.remember(tc.tool)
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
			if text, err := os.ReadFile(p.stored); err != nil || string(text) != "old" {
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
	path, notes := p.own(shellDir, configfile.Runtime), p.at("notes.txt")
	if err := os.WriteFile(path, []byte("denies nothing"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := call("file_trash", map[string]any{"path": []string{path, notes}}); err != nil {
		t.Fatal(err)
	}
	chat.remember("file_restore")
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
