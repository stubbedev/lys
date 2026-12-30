package mcpserver

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/tool"
)

func TestThePromptsOfTheServers(t *testing.T) {
	u := newUser(t)
	u.trusted = true
	u.open(`"travel":{"command":["serve"]},"gone":{"command":["nothere"]}`, `"theirs":{"command":"./own"}`)
	all, err := u.set.Commands(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 6 || all[0].ID != "mcp:gone" || !strings.Contains(all[0].Problem, "not found") || all[1].ID != "mcp:theirs" || !strings.Contains(all[1].Problem, "have not let") {
		t.Fatalf("there are %+v", all)
	}
	plan := all[2]
	if plan.ID != "mcp:travel:plan" || plan.Description != "Plan it" || plan.Hint != "<city> [days]" || !slices.Equal(plan.Values, []string{"city"}) || plan.Problem != "" {
		t.Errorf("the prompt with arguments is %+v", plan)
	}
	if greet := all[3]; greet.ID != "mcp:travel:greet" || greet.Description != "Says hello" {
		t.Errorf("the other is %+v", greet)
	}
	if len(u.started) != 1 {
		t.Errorf("%d servers were started", len(u.started))
	}

	said, err := u.set.Say(t.Context(), agentsapi.RunCommand{Command: plan.ID, Arguments: "Rome 3 or 4"})
	want := "I run the prompt plan of the MCP server travel. The server wrote what follows:\n\nPlan with {\"city\":\"Rome\",\"days\":\"3 or 4\"}\n\nYou are to have said: Gladly.\n\nheld"
	if err != nil || said.Text != want || len(said.Files) != 1 {
		t.Errorf("it says %q with %d files, %v, want %q", said.Text, len(said.Files), err, want)
	}
	if said, err := u.set.Say(t.Context(), agentsapi.RunCommand{Command: plan.ID, Values: map[string]string{"city": "New York"}}); err != nil || !strings.Contains(said.Text, `{"city":"New York"}`) {
		t.Errorf("a value by its name gives %q, %v", said.Text, err)
	}
	for _, c := range []struct {
		req  agentsapi.RunCommand
		want string
	}{
		{agentsapi.RunCommand{Command: plan.ID}, "it needs city"},
		{agentsapi.RunCommand{Command: plan.ID, Values: map[string]string{"town": "Rome"}}, "it takes no value town"},
		{agentsapi.RunCommand{Command: "mcp:travel:greet", Arguments: "Ada"}, `it takes nothing for "Ada"`},
		{agentsapi.RunCommand{Command: "mcp:travel:empty"}, "has nothing for it"},
		{agentsapi.RunCommand{Command: "mcp:travel:long"}, "longer than"},
		{agentsapi.RunCommand{Command: "mcp:theirs:plan", Arguments: "Rome"}, "have not let"},
		{agentsapi.RunCommand{Command: "mcp:none:plan", Arguments: "Rome"}, `no MCP server "none"`},
	} {
		if _, err := u.set.Say(t.Context(), c.req); !errors.Is(err, agentsapi.ErrInvalid) || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%+v gives %v, want %q", c.req, err, c.want)
		}
	}
	for _, id := range []agentsapi.CommandID{"mcp:travel:other", "mcp:travel", "user:plan"} {
		if _, err := u.set.Prompts[0].Say(t.Context(), agentsapi.RunCommand{Command: id}); !errors.Is(err, tool.ErrNoPrompt) {
			t.Errorf("%s gives %v", id, err)
		}
	}
	if len(u.started) != 1 {
		t.Errorf("%d servers were started", len(u.started))
	}

	if err := u.started[0].conn.Notify(t.Context(), methodNewPrompts, nil); err != nil {
		t.Fatal(err)
	}
	u.do("mcp_tools", listArgs{Server: "theirs"})
	if all, err := u.set.Commands(t.Context()); err != nil || len(all) != 9 || all[1].ID != "mcp:theirs:plan" {
		t.Errorf("once the project's server may start there are %+v, %v", all, err)
	}
}
