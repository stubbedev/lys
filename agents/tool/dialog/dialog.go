// Package dialog is the tools a model talks to its user with beside its
// answers: questions, and the list of what it set out to do.
package dialog

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/locale"
	"github.com/stubbedev/lys/agents/tool"
	"github.com/stubbedev/lys/agents/toolname"
	"github.com/stubbedev/lys/desktop/i18n"
)

// Kit makes the tools.
func Kit() tool.Kit {
	return func(_ context.Context, place tool.Place) (tool.Set, error) {
		return tool.Set{Tools: []tool.Tool{questions(place.Host), todos(place.Host)}}, nil
	}
}

type questionArgs struct {
	Questions []questionArg `json:"questions" doc:"From one to five questions, which are asked together."`
}

type questionArg struct {
	Label       string                 `json:"label" doc:"A word or two to know the question by."`
	Question    string                 `json:"question"`
	Description string                 `json:"description,omitempty" doc:"What the user needs to know to answer."`
	Kind        agentsapi.QuestionKind `json:"kind" enum:"yes-no,single,multiple,text" doc:"What is answered: yes or no, one of the choices, several of them, or a text."`
	Choices     []choiceArg            `json:"choices,omitempty" doc:"From two to ten answers to choose from, the one you recommend first."`
}

type choiceArg struct {
	Label       string `json:"label"`
	Description string `json:"description,omitempty"`
}

func questions(host tool.Host) tool.Tool {
	return tool.Define(tool.Spec{
		Name: toolname.Question, Description: "Ask the user, and wait for the answer. Ask only what changes what you would do and what you cannot find out yourself. " +
			"The user can always answer in words of their own.",
		AsksUser: true,
	}, func(_ context.Context, args questionArgs) (tool.Plan, error) {
		asked := make([]agentsapi.Question, len(args.Questions))
		labels := make([]string, len(args.Questions))
		for i, q := range args.Questions {
			asked[i] = agentsapi.Question{Label: q.Label, Question: q.Question, Description: q.Description, Kind: q.Kind}
			for _, c := range q.Choices {
				asked[i].Choices = append(asked[i].Choices, agentsapi.Choice(c))
			}
			labels[i] = q.Label
		}
		if err := agentsapi.CheckQuestions(asked); err != nil {
			return tool.Plan{}, err
		}
		return tool.Plan{Action: locale.Text("agents-ask", i18n.Str("questions", strings.Join(labels, ", "))), Run: func(ctx context.Context, _ func(string)) (tool.Output, error) {
			replies, answered, err := host.Ask(ctx, asked)
			switch {
			case err != nil:
				return tool.Output{}, err
			case !answered:
				return tool.Output{Text: "The user dismissed the questions. Go on as you think best, or stop if you cannot."}, nil
			}
			var out strings.Builder
			for i, r := range replies {
				fmt.Fprintf(&out, "%s: %s\n", asked[i].Label, spoken(r))
			}
			return tool.Output{Text: out.String()}, nil
		}}, nil
	})
}

func spoken(r agentsapi.Reply) string {
	said := slices.Clone(r.Chosen)
	if r.Text != "" {
		said = append(said, r.Text)
	}
	if len(said) == 0 {
		return "(no answer)"
	}
	return strings.Join(said, "; ")
}

const (
	maxTodos = 50
	maxTodo  = 300
)

type todosArgs struct {
	Todos []todoArg `json:"todos" doc:"The whole list, in order, in place of the one before."`
}

type todoArg struct {
	Text   string               `json:"text" doc:"The step, in a few words."`
	Status agentsapi.TodoStatus `json:"status" enum:"pending,in-progress,completed"`
}

func todos(host tool.Host) tool.Tool {
	return tool.Define(tool.Spec{
		Name: toolname.Todos, Description: "Keep the list of steps the user sees while you do something that takes several. Mark each as you begin and complete it. Small tasks need none.",
	}, func(_ context.Context, args todosArgs) (tool.Plan, error) {
		if len(args.Todos) > maxTodos {
			return tool.Plan{}, fmt.Errorf("%d steps are more than %d", len(args.Todos), maxTodos)
		}
		list := make([]agentsapi.Todo, len(args.Todos))
		done := 0
		for i, t := range args.Todos {
			switch {
			case strings.TrimSpace(t.Text) == "" || len(t.Text) > maxTodo:
				return tool.Plan{}, fmt.Errorf("the text of step %d must have from 1 to %d bytes", i+1, maxTodo)
			case !slices.Contains(agentsapi.TodoStatuses(), t.Status):
				return tool.Plan{}, fmt.Errorf("step %d has the unknown status %q; use one of %v", i+1, t.Status, agentsapi.TodoStatuses())
			case t.Status == agentsapi.TodoCompleted:
				done++
			}
			list[i] = agentsapi.Todo(t)
		}
		return tool.Plan{Action: locale.Text("agents-steps"), Run: func(ctx context.Context, _ func(string)) (tool.Output, error) {
			return tool.Output{Text: fmt.Sprintf("%d of %d steps are completed.", done, len(list))}, host.SetTodos(ctx, list)
		}}, nil
	})
}
