package client

import (
	"context"
	"slices"
	"strings"

	"github.com/stubbedev/lys/agents/agentsapi"
)

const commandMark = "/"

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

// asCommand is the prompt as the command that it begins with, false for one
// that begins with none.
func asCommand(ctx context.Context, service Service, in agentsapi.WorkspaceID, session agentsapi.SessionID, d draft) (agentsapi.RunCommand, bool, error) {
	var none agentsapi.RunCommand
	text, begins := strings.CutPrefix(d.text, commandMark)
	word, _, _ := strings.Cut(text, "\n")
	word, _, _ = strings.Cut(word, " ")
	if !begins || word == "" {
		return none, false, nil
	}
	arguments := strings.TrimSpace(text[len(word):])
	run := agentsapi.RunCommand{Session: session, Command: agentsapi.CommandID(word), Arguments: arguments, Files: d.files}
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
