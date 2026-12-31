package bridge

import (
	"reflect"
	"strings"
	"testing"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/servicetest"
	"github.com/stubbedev/lys/agents/internal/tui/question"
)

const asking agentsapi.SessionID = "s"

func TestAnApprovalOffersOnlyWhatItTakes(t *testing.T) {
	grant := []agentsapi.Grant{{Rule: "t", Says: "Run go test"}}
	for name, of := range map[string]struct {
		always []agentsapi.Grant
		want   []string
	}{
		"one that can be allowed for good": {grant, []string{string(agentsapi.AllowOnce), string(agentsapi.AllowAlways), string(agentsapi.Deny)}},
		"one that cannot":                  {nil, []string{string(agentsapi.AllowOnce), string(agentsapi.Deny)}},
	} {
		t.Run(name, func(t *testing.T) {
			form := approvalForm(agentsapi.Approval{ID: "a", Action: "Run", Always: of.always})
			var got []string
			for _, c := range form.Questions[0].Choices {
				got = append(got, c.ID)
			}
			if !reflect.DeepEqual(got, of.want) {
				t.Errorf("offers %q, not %q", got, of.want)
			}
		})
	}
}

func TestAnApprovalIsDeniedUnlessItIsAllowed(t *testing.T) {
	chose := func(ids ...string) []question.Answer { return []question.Answer{{QuestionID: "a", SelectedIDs: ids}} }
	for name, of := range map[string]struct {
		answers []question.Answer
		want    agentsapi.Decision
		refused bool
	}{
		"allowed":               {chose(string(agentsapi.AllowOnce)), agentsapi.AllowOnce, false},
		"closed":                {nil, agentsapi.Deny, false},
		"nothing chosen":        {chose(), agentsapi.Deny, false},
		"two chosen":            {chose(string(agentsapi.AllowOnce), string(agentsapi.Deny)), agentsapi.Deny, false},
		"what is not offered":   {chose(string(agentsapi.AllowAlways)), "", true},
		"what nobody ever says": {chose("perhaps"), "", true},
	} {
		t.Run(name, func(t *testing.T) {
			service := servicetest.New()
			service.Has("/p", asking, "", 0)
			err := answerApproval(agentsapi.Approval{ID: "a", Action: "Run"})(t.Context(), service, asking, of.answers)
			if of.refused {
				if err == nil || len(service.Decided) != 0 {
					t.Fatalf("err %v, and the service was told %v", err, service.Decided)
				}
				return
			}
			want := []agentsapi.AnswerApproval{{Session: asking, Ask: "a", Decision: of.want}}
			if err != nil || !reflect.DeepEqual(service.Decided, want) {
				t.Errorf("told %v, %v, not %v", service.Decided, err, want)
			}
		})
	}
}

func TestACommandCannotEndItsFence(t *testing.T) {
	const command = "echo '```'\n# allowed"
	if got, want := fenced("sh", command), "````sh\n"+command+"\n````"; got != want {
		t.Errorf("got %q, not %q", got, want)
	}
}

func TestAFormIsAnsweredInTheOrderOfItsQuestions(t *testing.T) {
	yes, no := true, false
	form := agentsapi.Form{ID: "f", Questions: []agentsapi.Question{
		{Label: "Push", Kind: agentsapi.QuestionYesNo},
		{Label: "Keep", Kind: agentsapi.QuestionYesNo},
		{Label: "Name", Kind: agentsapi.QuestionText},
		{Label: "Which", Kind: agentsapi.QuestionMultiple, Choices: []agentsapi.Choice{{Label: "One"}, {Label: "Two"}}},
		{Label: "Left", Kind: agentsapi.QuestionText},
	}}
	shown := formOf(form)
	answers := []question.Answer{
		{QuestionID: shown.Questions[3].ID, SelectedIDs: []string{"One", "Two"}, Notes: map[string]string{"Two": "later"}},
		{QuestionID: shown.Questions[2].ID, FillInText: "main"},
		{QuestionID: shown.Questions[1].ID, Yes: &no},
		{QuestionID: shown.Questions[0].ID, Yes: &yes},
	}
	for name, of := range map[string]struct {
		answers []question.Answer
		want    agentsapi.AnswerForm
	}{
		"answered": {answers, agentsapi.AnswerForm{Session: asking, Ask: "f", Replies: []agentsapi.Reply{
			{Chosen: []string{agentsapi.ChoiceYes}}, {Chosen: []string{agentsapi.ChoiceNo}}, {Text: "main"}, {Chosen: []string{"One", "Two"}, Text: "Two: later"}, {},
		}}},
		"closed": {nil, agentsapi.AnswerForm{Session: asking, Ask: "f", Dismissed: true}},
	} {
		t.Run(name, func(t *testing.T) {
			service := servicetest.New()
			service.Has("/p", asking, "", 0)
			err := answerForm(form)(t.Context(), service, asking, of.answers)
			if err != nil || !reflect.DeepEqual(service.Replied, []agentsapi.AnswerForm{of.want}) {
				t.Errorf("told %+v, %v, not %+v", service.Replied, err, of.want)
			}
		})
	}
}

func TestAPasswordGoesOnlyWhereItIsAskedFor(t *testing.T) {
	yes, no := true, false
	typed := question.Answer{QuestionID: "p", FillInText: "hunter2"}
	kind := func(is *bool) question.Answer {
		return question.Answer{QuestionID: string(agentsapi.SecretHarmless), Yes: is}
	}
	for name, of := range map[string]struct {
		answers []question.Answer
		want    agentsapi.SecretAnswer
	}{
		"typed":                 {[]question.Answer{typed}, agentsapi.SecretAnswer{Reply: agentsapi.SecretGiven, Password: "hunter2"}},
		"a password, and typed": {[]question.Answer{kind(&yes), typed}, agentsapi.SecretAnswer{Reply: agentsapi.SecretGiven, Password: "hunter2"}},
		"no password":           {[]question.Answer{kind(&no), typed}, agentsapi.SecretAnswer{Reply: agentsapi.SecretHarmless}},
		"closed":                {nil, agentsapi.SecretAnswer{Reply: agentsapi.SecretSkipped}},
	} {
		t.Run(name, func(t *testing.T) {
			service := servicetest.New()
			service.Has("/p", asking, "", 0)
			err := answerSecret(agentsapi.Secret{ID: "p"})(t.Context(), service, asking, of.answers)
			want := []agentsapi.AnswerSecret{{Session: asking, Ask: "p", Answer: of.want}}
			if err != nil || !reflect.DeepEqual(service.Typed, want) {
				t.Errorf("told %+v, %v, not %+v", service.Typed, err, want)
			}
		})
	}
}

func TestOnlyAGuessedPasswordCanBeCalledHarmless(t *testing.T) {
	for _, guessed := range []bool{true, false} {
		form := secretForm(agentsapi.Secret{ID: "p", Command: "sudo true", Guessed: guessed})
		asked := form.Questions[0].ID == string(agentsapi.SecretHarmless)
		last := form.Questions[len(form.Questions)-1]
		if asked != guessed || !last.Secret || !strings.Contains(last.Description, "sudo true") {
			t.Errorf("guessed %v is asked as %+v", guessed, form.Questions)
		}
	}
}
