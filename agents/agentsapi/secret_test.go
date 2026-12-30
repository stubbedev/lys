package agentsapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
)

func TestAPasswordIsNotPrinted(t *testing.T) {
	const password = "hunter2 hunter2"
	req := AnswerSecret{Session: "s", Ask: "p", Answer: SecretAnswer{Reply: SecretGiven, Password: password}}
	for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%q"} {
		for _, what := range []any{req, req.Answer.Password, []any{&req.Answer.Password, req}} {
			if got := fmt.Sprintf(verb, what); strings.Contains(got, "hunter") {
				t.Errorf("%s prints %s", verb, got)
			}
		}
	}
	data, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	var got AnswerSecret
	if err := json.Unmarshal(data, &got); err != nil || got != req {
		t.Errorf("it is not sent whole: %v", err)
	}
}

func TestWhatAnswersASecret(t *testing.T) {
	for name, tc := range map[string]struct {
		answer  SecretAnswer
		guessed bool
		ok      bool
	}{
		"a password":              {SecretAnswer{Reply: SecretGiven, Password: "a"}, false, true},
		"two lines":               {SecretAnswer{Reply: SecretGiven, Password: "a\nb"}, false, false},
		"nothing":                 {SecretAnswer{Reply: SecretSkipped}, false, true},
		"none, of a guess":        {SecretAnswer{Reply: SecretHarmless}, true, true},
		"none, of what is hidden": {SecretAnswer{Reply: SecretHarmless}, false, false},
		"no reply":                {SecretAnswer{Password: "a"}, true, false},
	} {
		if err := tc.answer.Check(Secret{Guessed: tc.guessed}); (err == nil) != tc.ok || err != nil && !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestWhatPasswordsAreTyped(t *testing.T) {
	for name, tc := range map[string]struct {
		password Password
		ok       bool
	}{
		"none":          {"", true},
		"any letters":   {"påss wörd ☃", true},
		"the longest":   {Password(strings.Repeat("a", MaxTyped)), true},
		"too long":      {Password(strings.Repeat("a", MaxTyped+1)), false},
		"a second line": {"hunter\nrm", false},
		"an escape":     {"hunter\x1b", false},
	} {
		err := tc.password.Check()
		if (err == nil) != tc.ok || err != nil && (!errors.Is(err, ErrInvalid) || strings.Contains(err.Error(), "hunter")) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestWhatWaitsIsAskedInOrder(t *testing.T) {
	var v View
	for i, w := range []What{SecretAsked{Secret{ID: "p"}}, FormAsked{Form{ID: "f"}}, ApprovalAsked{Approval{ID: "a"}}, SecretAsked{Secret{ID: "q"}}, AskClosed{Ask: "p"}} {
		if err := v.Apply(Event{Cursor: Cursor{Seq: uint64(i + 1)}, What: w}); err != nil {
			t.Fatal(err)
		}
	}
	if got := v.Asked(); !slices.Equal(got, []AskID{"a", "f", "q"}) {
		t.Errorf("asked %v", got)
	}
}
