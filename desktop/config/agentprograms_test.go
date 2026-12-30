package config

import (
	"reflect"
	"strings"
	"testing"
)

func TestTheProgramsOfTheAgents(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "config.yaml", `
agents:
  hooks:
    - {event: PreToolUse, name: no-lockfile, matcher: "edit|write", command: [/opt/check, --strict], timeout-seconds: 10}
    - {event: Stop, command: [tests-pass]}
  mcp-servers:
    tickets: {command: [tickets-mcp], env: {TOKEN: "${TICKETS_TOKEN}"}}
    wiki: {url: https://wiki.example/mcp, transport: sse, enabled: false}
  language-servers:
    biome:
      command: [biome, lsp-proxy]
      languages: {.json: json}
      options: {trace: off, deep: {list: [1, {a: b}]}}
    gopls: {command: [my-gopls]}
`)
	svc := Load(dir, DiscardDiagnostics)
	if err := svc.Unread(AgentsPath); err != nil {
		t.Fatal(err)
	}
	agents := svc.Config().Agents
	if want := []AgentHook{
		{Event: AgentHookPreToolUse, Name: "no-lockfile", Matcher: "edit|write", Command: []string{"/opt/check", "--strict"}, TimeoutSeconds: 10},
		{Event: AgentHookStop, Command: []string{"tests-pass"}, TimeoutSeconds: 30},
	}; !reflect.DeepEqual(agents.Hooks, want) {
		t.Errorf("the hooks are %+v", agents.Hooks)
	}
	if want := map[string]AgentMCPServer{
		"tickets": {Enabled: true, Command: []string{"tickets-mcp"}, Env: map[string]string{"TOKEN": "${TICKETS_TOKEN}"}, Transport: AgentMCPHTTP, TimeoutSeconds: 30},
		"wiki":    {URL: "https://wiki.example/mcp", Transport: AgentMCPSSE, TimeoutSeconds: 30},
	}; !reflect.DeepEqual(agents.MCPServers, want) {
		t.Errorf("the MCP servers are %+v", agents.MCPServers)
	}
	if want := map[string]AgentLanguageServer{
		"biome": {
			Command: []string{"biome", "lsp-proxy"}, Languages: map[string]string{".json": "json"},
			Options: AgentServerValues{"trace": "off", "deep": map[string]any{"list": []any{int64(1), map[string]any{"a": "b"}}}},
		},
		"gopls": {Command: []string{"my-gopls"}},
	}; !reflect.DeepEqual(agents.LanguageServers, want) {
		t.Errorf("the language servers are %+v", agents.LanguageServers)
	}
}

func TestProgramsOfTheAgentsThatCannotBe(t *testing.T) {
	for text, path := range map[string]string{
		"hooks: [{event: Never, command: [a]}]":    AgentHooksPath,
		"hooks: [{event: Stop}]":                   AgentHooksPath,
		"hooks: [{event: Stop, command: a}]":       AgentHooksPath,
		"mcp-servers: {a: {transport: ws}}":        AgentMCPServersPath,
		"mcp-servers: {a: {args: [b]}}":            AgentMCPServersPath,
		"language-servers: {a: {options: [1]}}":    AgentLanguageServersPath,
		"language-servers: {a: {languages: [.a]}}": AgentLanguageServersPath,
	} {
		dir := t.TempDir()
		writeFile(t, dir, "config.yaml", "agents: {model: a/b, "+text+"}\n")
		svc := Load(dir, DiscardDiagnostics)
		held, err := Whole(svc, path, func(c *Config) AgentsConfig { return c.Agents })()
		if err == nil || !strings.Contains(err.Error(), path) {
			t.Errorf("%s: %v", text, err)
		}
		if len(held.Hooks)+len(held.MCPServers)+len(held.LanguageServers) != 0 || held.Model != "a/b" {
			t.Errorf("%s: what is in effect is %+v", text, held)
		}
	}
}
