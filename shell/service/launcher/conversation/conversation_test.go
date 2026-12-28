package conversation

import "testing"

func TestCopiedIsTheTextOfWhatTheTargetNames(t *testing.T) {
	answer, call, growing := ID{Message: 2}, ID{Message: 2, Call: 1}, ID{Message: 4}
	c := Conversation{Items: []Item{
		{ID: ID{Message: 1}, Body: Asked{Text: "question"}},
		{ID: answer, Body: Answered{Text: "answer"}},
		{ID: call, Body: ToolCall{Name: "find", Arguments: "{}", Result: "found"}},
		{ID: ID{Message: 3}, Body: Failed{Reason: "no route"}},
		{ID: growing, Body: Answered{State: Growing}},
	}}
	for name, tc := range map[string]struct {
		target Target
		want   string
	}{
		"the conversation is its last answer": {Target{}, "answer"},
		"a question":                          {Target{Item: ID{Message: 1}}, "question"},
		"a tool's result":                     {Target{Item: call}, "found"},
		"a failure's reason":                  {Target{Item: ID{Message: 3}}, "no route"},
		"an answer without text":              {Target{Item: growing}, ""},
		"an item there is not":                {Target{Item: ID{Message: 9}}, ""},
		"a part rather than its item":         {Target{Item: answer, Part: Code{Text: "x := 1"}}, "x := 1"},
		"a link's address":                    {Target{Item: answer, Part: Link{Address: "https://x.org"}}, "https://x.org"},
	} {
		if got := c.Copied(tc.target); got != tc.want {
			t.Errorf("%s: %q, want %q", name, got, tc.want)
		}
	}
	if got := (Conversation{}).Copied(Target{}); got != "" {
		t.Errorf("an empty conversation copies %q", got)
	}
}
