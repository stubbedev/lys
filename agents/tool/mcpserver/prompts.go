package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/model"
	"github.com/stubbedev/lys/agents/tool"
)

// maxPrompt is how many characters a prompt of a server may have.
const maxPrompt = 256 << 10

// prompt is a prompt as its server lists it.
type prompt struct {
	Name        string `json:"name"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Arguments   []struct {
		Name     string `json:"name"`
		Required bool   `json:"required"`
	} `json:"arguments"`
}

// takes are the names of the arguments of p.
func (p prompt) takes() (needed, optional []string) {
	for _, a := range p.Arguments {
		if a.Required {
			needed = append(needed, a.Name)
		} else {
			optional = append(optional, a.Name)
		}
	}
	return needed, optional
}

func (p prompt) command(server string) agentsapi.Command {
	needed, optional := p.takes()
	hint := make([]string, 0, len(p.Arguments))
	for _, name := range needed {
		hint = append(hint, "<"+plainly(name, maxTitle)+">")
	}
	for _, name := range optional {
		hint = append(hint, "["+plainly(name, maxTitle)+"]")
	}
	description := p.Description
	if strings.TrimSpace(description) == "" {
		description = p.Title
	}
	return agentsapi.Command{
		ID: commandID(server, p.Name), Description: plainly(description, maxText), Hint: strings.Join(hint, " "), Values: needed,
	}
}

func commandID(server, prompt string) agentsapi.CommandID {
	return agentsapi.CommandID(agentsapi.CommandOfServer + server + ":" + prompt)
}

var _ tool.Prompts = (*servers)(nil)

// Prompts implements tool.Prompts.
func (s *servers) Prompts(ctx context.Context) ([]agentsapi.Command, error) {
	named, err := s.load()
	if err != nil {
		return nil, err
	}
	named = slices.DeleteFunc(named, func(one server) bool { return s.place.Off(one.name) })
	found := make([][]agentsapi.Command, len(named))
	var all sync.WaitGroup
	for i, one := range named {
		all.Go(func() {
			prompts, err := s.promptsOf(ctx, one.name)
			if err != nil {
				found[i] = []agentsapi.Command{{ID: agentsapi.CommandID(agentsapi.CommandOfServer + one.name), Problem: err.Error()}}
				return
			}
			for _, p := range prompts {
				found[i] = append(found[i], p.command(one.name))
			}
		})
	}
	all.Wait()
	if ctx.Err() != nil {
		return nil, context.Cause(ctx)
	}
	return slices.Concat(found...), nil
}

// promptsOf are the prompts of the server called name. One that wants the user
// to sign in has none yet: a list does not ask them to.
func (s *servers) promptsOf(ctx context.Context, name string) ([]prompt, error) {
	w, err := s.known(ctx, name)
	if err != nil {
		return nil, err
	}
	c, err := s.client(ctx, w)
	if err != nil {
		return nil, err
	}
	return c.listPrompts(ctx)
}

// known is the server called name. One of a project that the user has not let
// start is not: they are asked when the agent needs it.
func (s *servers) known(ctx context.Context, name string) (wanted, error) {
	w, err := s.want(ctx, name)
	if err != nil {
		return w, err
	}
	return w, w.let()
}

// let is nil when the user let w start.
func (w wanted) let() error {
	if w.project && !w.start.Known {
		return agentsapi.Errorf(agentsapi.CodeInvalid, "you have not let the server %s of this project start; ask the agent to use it", w.name)
	}
	return nil
}

func (c *client) listPrompts(ctx context.Context) ([]prompt, error) {
	if !c.prompting {
		return nil, nil
	}
	return c.prompts.get(func() ([]prompt, error) {
		found, err := pages(ctx, c, methodPrompts, func(page json.RawMessage) ([]prompt, error) {
			var p struct {
				Prompts []prompt `json:"prompts"`
			}
			return p.Prompts, json.Unmarshal(page, &p)
		})
		return slices.DeleteFunc(found, func(p prompt) bool { return p.Name == "" || p.Name != plainly(p.Name, maxText) }), err
	})
}

// Say implements tool.Prompts.
func (s *servers) Say(ctx context.Context, req agentsapi.RunCommand) (tool.Said, error) {
	id, ok := strings.CutPrefix(string(req.Command), agentsapi.CommandOfServer)
	if !ok {
		return tool.Said{}, tool.ErrNoPrompt
	}
	server, name, _ := strings.Cut(id, ":")
	refuse := func(err error) (tool.Said, error) {
		return tool.Said{}, agentsapi.Errorf(agentsapi.CodeInvalid, "run %s: %v", req.Command, err)
	}
	w, err := s.known(ctx, server)
	if err != nil {
		return refuse(err)
	}
	var messages []message
	if err := s.use(ctx, w, func(ctx context.Context, c *client) (err error) {
		messages, err = c.prompt(ctx, name, req)
		return err
	}); err != nil {
		if errors.Is(err, tool.ErrNoPrompt) {
			return tool.Said{}, err
		}
		return refuse(err)
	}
	said := tool.Said{Text: fmt.Sprintf("I run the prompt %s of the MCP server %s. The server wrote what follows:", name, server)}
	for _, m := range messages {
		out := s.output([]content{m.Content})
		said.Files = append(said.Files, out.Files...)
		if m.Role == model.RoleAssistant && out.Text != "" {
			out.Text = "You are to have said: " + out.Text
		}
		if out.Text != "" {
			said.Text += "\n\n" + out.Text
		}
	}
	if utf8.RuneCountInString(said.Text) > maxPrompt {
		return refuse(fmt.Errorf("what the server %s has for it is longer than %d characters", server, maxPrompt))
	}
	return said, nil
}

// message is a part of a prompt.
type message struct {
	Role    model.Role `json:"role"`
	Content content    `json:"content"`
}

// prompt is what the server has for its prompt called name, as req runs it.
func (c *client) prompt(ctx context.Context, name string, req agentsapi.RunCommand) ([]message, error) {
	all, err := c.listPrompts(ctx)
	if err != nil {
		return nil, err
	}
	at := slices.IndexFunc(all, func(p prompt) bool { return p.Name == name })
	if at < 0 {
		return nil, tool.ErrNoPrompt
	}
	given, left, err := req.Given(all[at].takes())
	if err != nil {
		return nil, err
	}
	if left != "" {
		return nil, fmt.Errorf("it takes nothing for %q", left)
	}
	var got struct {
		Messages []message `json:"messages"`
	}
	if err := c.run(ctx, methodPrompt, map[string]any{"name": name, "arguments": given}, &got); err != nil {
		return nil, err
	}
	if len(got.Messages) == 0 {
		return nil, fmt.Errorf("the server %s has nothing for it", c.server.name)
	}
	return got.Messages, nil
}
