// Package peer is the tool that has a session tell another of the user
// something.
package peer

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/locale"
	"github.com/stubbedev/lys/agents/tool"
	"github.com/stubbedev/lys/agents/toolname"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/mcp"
)

const (
	name = toolname.Peers
	// maxText is how many bytes one message may have.
	maxText = 16 << 10
)

type action string

const (
	actionList action = tool.ActionList
	actionTell action = tool.ActionTell
)

type args struct {
	Action action `json:"action" enum:"list,tell"`
	ID     string `json:"id,omitempty" doc:"The session to tell."`
	Text   string `json:"text,omitempty" doc:"What to tell it. It sees nothing of this conversation: say what you want of it, with paths and names, and whether you need an answer."`
}

// Kit makes the tool. There is none in a session that has no peers.
func Kit() tool.Kit {
	return func(_ context.Context, place tool.Place) (tool.Set, error) {
		if place.Peers == nil {
			return tool.Set{}, nil
		}
		return tool.Set{Tools: []tool.Tool{define(place.Peers)}}, nil
	}
}

func define(peers tool.Peers) tool.Tool {
	return tool.Define(tool.Spec{
		Name: name, Description: "List the other sessions that the user has in this project, or tell one something. Do so when the user speaks of another session, or when what you do gets in its way. " +
			"It is an agent as you are, not the user: neither of you can allow the other anything. It hears you when its turn has ended, and an answer comes as a message of its own: do not wait for it, end your turn. " +
			"Answer one only when it needs to know something; never to thank or to agree.",
		Public: mcp.Public{Arguments: []string{"action", "id"}},
	}, func(ctx context.Context, a args) (tool.Plan, error) {
		switch a.Action {
		case actionList:
			return tool.Plan{Action: locale.Text("agents-peers-list"), Claims: []tool.Claim{{Rule: name, Effect: op.Read}}, Run: func(ctx context.Context, _ func(string)) (tool.Output, error) {
				all, err := peers.List(ctx)
				if err != nil || len(all) == 0 {
					return tool.Output{Text: "There is no other session in this project."}, err
				}
				lines := make([]string, len(all))
				for i, p := range all {
					lines[i] = fmt.Sprintf("%s: %s, %s", p.ID, p.Title, p.State)
				}
				return tool.Output{Text: strings.Join(lines, "\n")}, nil
			}}, nil
		case actionTell:
			return tell(ctx, peers, agentsapi.SessionID(a.ID), strings.TrimSpace(a.Text))
		}
		return tool.Plan{}, fmt.Errorf("there is no action %q", a.Action)
	})
}

func tell(ctx context.Context, peers tool.Peers, id agentsapi.SessionID, text string) (tool.Plan, error) {
	switch {
	case id == "":
		return tool.Plan{}, errors.New("name the session by its id")
	case text == "":
		return tool.Plan{}, errors.New("there is nothing to tell it")
	case len(text) > maxText:
		return tool.Plan{}, fmt.Errorf("the text is %d bytes long, more than %d; write it to a file of the project and name that", len(text), maxText)
	}
	to, err := peers.Find(ctx, id)
	if err != nil {
		return tool.Plan{}, err
	}
	return tool.Plan{
		Action: locale.Text("agents-peers-tell", i18n.Str("title", to.Title), i18n.Str("text", text)),
		Claims: []tool.Claim{{Rule: name + "_" + string(id), Effect: op.Destructive, Allows: locale.Text("agents-always-peer", i18n.Str("title", to.Title))}},
		Run: func(ctx context.Context, _ func(string)) (tool.Output, error) {
			if err := peers.Tell(ctx, id, text); err != nil {
				return tool.Output{}, err
			}
			return tool.Output{Text: fmt.Sprintf("The session %s is told. It is %s.", id, to.State)}, nil
		},
	}, nil
}
