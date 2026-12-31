package mcpserver

import (
	"errors"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/desktop/config/configtest"
)

func (u *user) lists(servers string) Lister {
	u.Helper()
	own := OwnOf(configtest.Main(u.T, "agents: {mcp-servers: {"+servers+"}}"))
	return NewLister(own, u.start, http.DefaultTransport, u.signer, filepath.Join(filepath.Dir(u.root), "scratch"), []string{"PATH=" + u.bin, "TOKEN=hunter2"})
}

func TestAllToolsOfAServerAreListedToChooseAmong(t *testing.T) {
	u := newUser(t)
	got, err := u.lists(`mine: {command: [serve], enabled: false, env: {KEY: "${TOKEN}"}, only-tools: [echo], without-tools: [hidden]}`).Tools(t.Context(), "mine")
	if err != nil {
		t.Fatal(err)
	}
	if names := []string{got[0].Name, got[1].Name, got[2].Name}; len(got) != 3 || !slices.Equal(names, []string{"echo", "draw", "hidden"}) || got[0].Description != "Says it again" {
		t.Errorf("the tools are %+v", got)
	}
	if c := u.started[0].command; !slices.Contains(c.Env, "KEY=hunter2") {
		t.Errorf("it was started with %v", c.Env)
	}
	<-u.started[0].conn.Done()
}

func TestToolsThatCannotBeListed(t *testing.T) {
	u := newUser(t)
	l := u.lists(`gone: {command: [nothere]}, unset: {command: [serve], env: {KEY: "${NONE}"}}, empty: {}`)
	for name, want := range map[string]string{"gone": "not found", "unset": "variable NONE is not set", "empty": "no command", "other": "no MCP server"} {
		if got, err := l.Tools(t.Context(), name); err == nil || !strings.Contains(err.Error(), want) || errors.Is(err, agentsapi.ErrNotFound) != (name == "other") {
			t.Errorf("%s gives %v, %v, want %q", name, got, err, want)
		}
	}
	if len(u.started) > 0 {
		t.Error("one was started")
	}
}
