package bridge

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/desk"
	"github.com/stubbedev/lys/agents/internal/tui/pubsub"
	"github.com/stubbedev/lys/agents/internal/tui/question"
)

// open is something that a session asks the user.
type open struct {
	session agentsapi.SessionID
	form    question.Request
	answer  answering
}

// answering gives the service the answers to a question, nil for a user who
// gives none.
type answering func(ctx context.Context, service agentsapi.Asks, in agentsapi.SessionID, answers []question.Answer) error

// ask has the client put a question to the user, once.
func (w *Workspace) ask(id agentsapi.SessionID, form question.Request, answer answering) {
	form.SessionID = string(id)
	w.mu.Lock()
	for _, o := range w.asks {
		if o.form.ID == form.ID {
			w.mu.Unlock()
			return
		}
	}
	w.asks = append(w.asks, open{session: id, form: form, answer: answer})
	first := len(w.asks) == 1
	w.mu.Unlock()
	if first {
		w.tell(event(pubsub.CreatedEvent, form))
	}
}

// closed has a question that was answered go, and the next one show.
func (w *Workspace) closed(id agentsapi.AskID) {
	w.mu.Lock()
	at := -1
	for i, o := range w.asks {
		if o.form.ID == string(id) {
			at = i
		}
	}
	if at < 0 {
		w.mu.Unlock()
		return
	}
	w.asks = append(w.asks[:at:at], w.asks[at+1:]...)
	var next *question.Request
	if at == 0 && len(w.asks) > 0 {
		next = &w.asks[0].form
	}
	w.mu.Unlock()
	w.tell(event(pubsub.UpdatedEvent, question.Notification{BatchID: string(id)}))
	if next != nil {
		w.tell(event(pubsub.CreatedEvent, *next))
	}
}

// QuestionAnswer implements workspace.Workspace.
func (w *Workspace) QuestionAnswer(ctx context.Context, answers []question.Answer) bool {
	if answers == nil {
		answers = []question.Answer{}
	}
	return w.reply(ctx, answers)
}

// QuestionCancel implements workspace.Workspace.
func (w *Workspace) QuestionCancel(ctx context.Context) bool { return w.reply(ctx, nil) }

func (w *Workspace) reply(ctx context.Context, answers []question.Answer) bool {
	w.mu.Lock()
	if len(w.asks) == 0 {
		w.mu.Unlock()
		return false
	}
	o := w.asks[0]
	w.mu.Unlock()
	if err := o.answer(ctx, w.service, o.session, answers); err != nil {
		w.failed("The answer was not taken", err)
		return false
	}
	w.closed(agentsapi.AskID(o.form.ID))
	return true
}

// approvalForm asks whether a call may run.
func approvalForm(a agentsapi.Approval) question.Request {
	q := question.Question{ID: string(a.ID), Type: question.TypeSingleChoice, Label: "Permission", Text: a.Action}
	var says []string
	says = append(says, desk.AskedBy(a.By, a.Peer)...)
	if a.Detail.Command != "" {
		says = append(says, fenced("sh", a.Detail.Command))
	}
	if a.Detail.Dir != "" {
		says = append(says, "in `"+a.Detail.Dir+"`")
	}
	if a.Detail.Diff != "" {
		says = append(says, fenced("diff", a.Detail.Diff))
	}
	if a.Detail.Note != "" {
		says = append(says, a.Detail.Note)
	}
	q.Choices = []question.Choice{{ID: string(agentsapi.AllowOnce), Label: desk.AnswerName(a, agentsapi.AllowOnce)}}
	if a.Takes(agentsapi.AllowAlways) {
		grants := make([]string, len(a.Always))
		for i, g := range a.Always {
			grants[i] = g.Says
		}
		q.Choices = append(q.Choices, question.Choice{ID: string(agentsapi.AllowAlways), Label: desk.AnswerName(a, agentsapi.AllowAlways), Description: strings.Join(grants, "\n")})
	}
	q.Choices = append(q.Choices, question.Choice{ID: string(agentsapi.Deny), Label: desk.AnswerName(a, agentsapi.Deny)})
	q.Description = strings.Join(says, "\n\n")
	return question.Request{ID: string(a.ID), ToolCallID: string(a.Call), Questions: []question.Question{q}}
}

// fenced is text as code, in a fence that it cannot end.
func fenced(language, text string) string {
	fence := "```"
	for strings.Contains(text, fence) {
		fence += "`"
	}
	return fmt.Sprintf("%s%s\n%s\n%s", fence, language, strings.TrimRight(text, "\n"), fence)
}

// answerApproval gives the answer to a. Whoever gives none denies it.
func answerApproval(a agentsapi.Approval) answering {
	return func(ctx context.Context, service agentsapi.Asks, in agentsapi.SessionID, answers []question.Answer) error {
		decision := agentsapi.Deny
		if len(answers) == 1 && len(answers[0].SelectedIDs) == 1 {
			decision = agentsapi.Decision(answers[0].SelectedIDs[0])
		}
		if !a.Takes(decision) {
			return agentsapi.Errorf(agentsapi.CodeInvalid, "%q is no answer to %s", decision, a.Action)
		}
		_, err := service.AnswerApproval(ctx, agentsapi.AnswerApproval{Session: in, Ask: a.ID, Decision: decision})
		return err
	}
}

func formOf(f agentsapi.Form) question.Request {
	out := question.Request{ID: string(f.ID), ToolCallID: string(f.Call), Questions: make([]question.Question, len(f.Questions))}
	for i, q := range f.Questions {
		one := question.Question{ID: strconv.Itoa(i), Type: questionTypes[q.Kind], Label: q.Label, Text: q.Question, Description: q.Description}
		if q.Link != "" {
			one.Description = strings.TrimSpace(one.Description + "\n\n<" + q.Link + ">")
		}
		for _, c := range q.Choices {
			one.Choices = append(one.Choices, question.Choice{ID: c.Label, Label: c.Label, Description: c.Description})
		}
		out.Questions[i] = one
	}
	if len(f.Questions) > 1 {
		out.ConfirmTitle = "Send these answers?"
	}
	return out
}

func answerForm(f agentsapi.Form) answering {
	return func(ctx context.Context, service agentsapi.Asks, in agentsapi.SessionID, answers []question.Answer) error {
		req := agentsapi.AnswerForm{Session: in, Ask: f.ID, Dismissed: answers == nil}
		if answers != nil {
			given := map[string]question.Answer{}
			for _, a := range answers {
				given[a.QuestionID] = a
			}
			for i, q := range f.Questions {
				req.Replies = append(req.Replies, replyTo(q, given[strconv.Itoa(i)]))
			}
		}
		_, err := service.AnswerForm(ctx, req)
		return err
	}
}

func replyTo(q agentsapi.Question, a question.Answer) agentsapi.Reply {
	r := agentsapi.Reply{Chosen: a.SelectedIDs, Text: a.FillInText}
	if q.Kind == agentsapi.QuestionYesNo && a.Yes != nil {
		r.Chosen = []string{agentsapi.ChoiceNo}
		if *a.Yes {
			r.Chosen = []string{agentsapi.ChoiceYes}
		}
	}
	for _, choice := range q.Choices {
		if note := a.Notes[choice.Label]; note != "" {
			r.Text = strings.TrimSpace(r.Text + "\n" + choice.Label + ": " + note)
		}
	}
	return r
}

func secretForm(s agentsapi.Secret) question.Request {
	asks := s.Prompt
	if asks == "" {
		asks = "Password"
	}
	q := question.Question{ID: string(s.ID), Type: question.TypeFreeText, Label: "Password", Text: asks, Secret: true}
	q.Description = strings.Join(append(desk.AskedBy(s.By, nil), fenced("sh", s.Command), "What you type goes to this program alone. The model does not see it."), "\n\n")
	out := question.Request{ID: string(s.ID), Questions: []question.Question{q}}
	if s.Guessed {
		out.Questions = append([]question.Question{{
			ID: string(agentsapi.SecretHarmless), Type: question.TypeYesNo, Label: "Kind", Text: "Does it ask for a password?",
			Description: "Answer No to let the model type here itself.",
		}}, q)
	}
	return out
}

func answerSecret(s agentsapi.Secret) answering {
	return func(ctx context.Context, service agentsapi.Asks, in agentsapi.SessionID, answers []question.Answer) error {
		answer := agentsapi.SecretAnswer{Reply: agentsapi.SecretSkipped}
		for _, a := range answers {
			switch {
			case a.QuestionID == string(agentsapi.SecretHarmless) && a.Yes != nil && !*a.Yes:
				answer = agentsapi.SecretAnswer{Reply: agentsapi.SecretHarmless}
			case a.QuestionID == string(s.ID) && answer.Reply != agentsapi.SecretHarmless:
				answer = agentsapi.SecretAnswer{Reply: agentsapi.SecretGiven, Password: agentsapi.Password(a.FillInText)}
			}
		}
		_, err := service.AnswerSecret(ctx, agentsapi.AnswerSecret{Session: in, Ask: s.ID, Answer: answer})
		return err
	}
}
