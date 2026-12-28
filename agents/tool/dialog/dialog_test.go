package dialog

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/tool"
)

type host struct {
	tool.Host
	asked    []agentsapi.Question
	replies  []agentsapi.Reply
	answered bool
	err      error
	todos    []agentsapi.Todo
}

func (h *host) Ask(_ context.Context, questions []agentsapi.Question) ([]agentsapi.Reply, bool, error) {
	h.asked = questions
	return h.replies, h.answered, h.err
}

func (h *host) SetTodos(_ context.Context, todos []agentsapi.Todo) error {
	h.todos = todos
	return h.err
}

func call(t *testing.T, h *host, name, args string) (string, error) {
	t.Helper()
	set, err := Kit()(t.Context(), tool.Place{Host: h})
	if err != nil {
		t.Fatal(err)
	}
	found, err := set.Find(name)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := found.Plan(t.Context(), json.RawMessage(args))
	if err != nil {
		return "", err
	}
	if len(plan.Claims) > 0 {
		t.Errorf("%s claims %+v", name, plan.Claims)
	}
	out, err := plan.Run(t.Context(), nil)
	return out.Text, err
}

const asks = `{"questions": [{"label": "Color", "question": "Which?", "kind": "single", "choices": [{"label": "red"}, {"label": "blue", "description": "calm"}]}, {"label": "Why", "question": "Why?", "kind": "text"}]}`

func TestQuestion(t *testing.T) {
	h := &host{replies: []agentsapi.Reply{{Chosen: []string{"red"}, Text: "dark"}, {}}, answered: true}
	if got, err := call(t, h, "question", asks); err != nil || got != "Color: red; dark\nWhy: (no answer)\n" {
		t.Errorf("answered %q, %v", got, err)
	}
	if len(h.asked) != 2 || h.asked[0].Choices[1].Description != "calm" || h.asked[1].Kind != agentsapi.QuestionText {
		t.Errorf("asked %+v", h.asked)
	}
	if got, err := call(t, &host{}, "question", asks); err != nil || !strings.Contains(got, "dismissed") {
		t.Errorf("dismissed %q, %v", got, err)
	}
	why := errors.New("why")
	if _, err := call(t, &host{err: why}, "question", asks); !errors.Is(err, why) {
		t.Error(err)
	}
	if _, err := call(t, h, "question", `{"questions": []}`); err == nil {
		t.Error("asked nothing")
	}
}

func TestTodos(t *testing.T) {
	h := &host{}
	if got, err := call(t, h, "todos", `{"todos": [{"text": "a", "status": "completed"}, {"text": "b", "status": "in-progress"}]}`); err != nil || got != "1 of 2 steps are completed." {
		t.Errorf("%q, %v", got, err)
	}
	if !reflect.DeepEqual(h.todos, []agentsapi.Todo{{Text: "a", Status: agentsapi.TodoCompleted}, {Text: "b", Status: agentsapi.TodoInProgress}}) {
		t.Errorf("set %+v", h.todos)
	}
	for _, args := range []string{`{"todos": [{"text": " ", "status": "pending"}]}`, `{"todos": [{"text": "a", "status": "done"}]}`, `{}`} {
		if _, err := call(t, h, "todos", args); err == nil {
			t.Errorf("%s was taken", args)
		}
	}
}

func TestTheSchemasNameEveryKind(t *testing.T) {
	question, _ := reflect.TypeFor[questionArg]().FieldByName("Kind")
	todo, _ := reflect.TypeFor[todoArg]().FieldByName("Status")
	kinds := make([]string, 0)
	for _, k := range agentsapi.QuestionKinds() {
		kinds = append(kinds, string(k))
	}
	statuses := make([]string, 0)
	for _, s := range agentsapi.TodoStatuses() {
		statuses = append(statuses, string(s))
	}
	if !slices.Equal(strings.Split(question.Tag.Get("enum"), ","), kinds) || !slices.Equal(strings.Split(todo.Tag.Get("enum"), ","), statuses) {
		t.Error("a schema misses a value")
	}
}
