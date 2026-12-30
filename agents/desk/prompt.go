package desk

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/client/locale"
	"github.com/stubbedev/lys/desktop/i18n"
)

// CommandMark begins a command, and FileMark the name of a file.
const (
	CommandMark = "/"
	FileMark    = "@"
)

// NoModelMessage says that there is no model to talk to.
const NoModelMessage = "agents-no-model"

// Draft is a prompt that is written.
type Draft struct {
	Text  string
	Files []agentsapi.File
}

// Empty reports a draft that there is nothing in to send.
func (d Draft) Empty() bool { return strings.TrimSpace(d.Text) == "" && len(d.Files) == 0 }

// Before is d with next after it.
func (d Draft) Before(next Draft) Draft {
	if strings.TrimSpace(d.Text) == "" {
		d.Text = next.Text
	} else if strings.TrimSpace(next.Text) != "" {
		d.Text += "\n\n" + next.Text
	}
	d.Files = slices.Concat(d.Files, next.Files)
	return d
}

// WrittenAgain is what waited, to be written again. What another session said
// is not the user's to write.
func WrittenAgain(waited []agentsapi.Waiting) Draft {
	var back Draft
	for _, q := range waited {
		if q.From == nil {
			back = back.Before(Draft{Text: q.Text, Files: q.Files})
		}
	}
	return back
}

// QueuedLine tells of a prompt that waits in one line.
func QueuedLine(q agentsapi.Queued) string {
	text := strings.Join(strings.Fields(q.Text), " ")
	if q.From != nil {
		return locale.T().Get("agents-queued-from", i18n.Str("session", q.From.Title), i18n.Str("text", text))
	}
	return text
}

// Told is what Send asks of the service.
type Told interface {
	Prompt(ctx context.Context, req agentsapi.Prompt) (agentsapi.Accepted, error)
	Commands(ctx context.Context, id agentsapi.WorkspaceID) ([]agentsapi.Command, error)
	RunCommand(ctx context.Context, req agentsapi.RunCommand) (agentsapi.Accepted, error)
}

// Send sends a draft to a session of the workspace in: as the command that it
// begins with, or as a prompt.
func Send(ctx context.Context, service Told, in agentsapi.WorkspaceID, session agentsapi.SessionID, d Draft) (agentsapi.Accepted, error) {
	run, isCommand, err := asCommand(ctx, service, in, session, d)
	switch {
	case err != nil:
		return agentsapi.Accepted{}, err
	case isCommand:
		return service.RunCommand(ctx, run)
	}
	return service.Prompt(ctx, agentsapi.Prompt{Session: session, Text: d.Text, Files: d.Files})
}

// asCommand is the prompt as the command that it begins with, false for one
// that begins with none.
func asCommand(ctx context.Context, service Told, in agentsapi.WorkspaceID, session agentsapi.SessionID, d Draft) (agentsapi.RunCommand, bool, error) {
	var none agentsapi.RunCommand
	text, begins := strings.CutPrefix(d.Text, CommandMark)
	word, _, _ := strings.Cut(text, "\n")
	word, _, _ = strings.Cut(word, " ")
	if !begins || word == "" {
		return none, false, nil
	}
	arguments := strings.TrimSpace(text[len(word):])
	run := agentsapi.RunCommand{Session: session, Command: agentsapi.CommandID(word), Arguments: arguments, Files: d.Files}
	if strings.HasPrefix(word, agentsapi.CommandOfServer) {
		return run, true, nil
	}
	commands, err := service.Commands(ctx, in)
	if err != nil {
		return none, false, err
	}
	i := slices.IndexFunc(commands, func(c agentsapi.Command) bool { return string(c.ID) == word || spelled(c.ID, commands) == word })
	if i < 0 {
		return none, false, nil
	}
	run.Command = commands[i].ID
	return run, true, nil
}

// spelled is what the user types to run a command: its name alone, or its whole
// id where another has the same name or a server has it.
func spelled(id agentsapi.CommandID, among []agentsapi.Command) string {
	name, of := bareName(id)
	if !of || slices.ContainsFunc(among, func(o agentsapi.Command) bool {
		other, _ := bareName(o.ID)
		return o.ID != id && other == name
	}) {
		return string(id)
	}
	return name
}

func bareName(id agentsapi.CommandID) (name string, ok bool) {
	for _, owner := range []string{agentsapi.CommandOfUser, agentsapi.CommandOfProject, agentsapi.CommandOfSkill} {
		if name, ok := strings.CutPrefix(string(id), owner); ok {
			return name, true
		}
	}
	return string(id), false
}

// WhyNotSent tells why a prompt was not sent.
func WhyNotSent(err error) string {
	t := locale.T()
	if errors.Is(err, &agentsapi.Error{Code: agentsapi.CodeNoModel}) {
		return t.Get(NoModelMessage)
	}
	return t.Get("agents-send-failed", i18n.Str("why", err.Error()))
}
