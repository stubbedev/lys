package agentsapi

import (
	"errors"
	"fmt"
	"net/url"
	"slices"
	"unicode/utf8"

	"github.com/stubbedev/lys/lib/urischeme"
	"github.com/stubbedev/lys/shell/service/dialogqueueipc"
)

// Decision is what the user answered an approval: allow it once, allow it from
// now on, or deny it. They are the answers the shell's own dialog gives.
type Decision = dialogqueueipc.Decision

// The decisions.
const (
	AllowOnce   = dialogqueueipc.AllowOnce
	AllowAlways = dialogqueueipc.AllowChat
	Deny        = dialogqueueipc.Deny
)

// Approval asks whether a tool may run.
type Approval struct {
	ID   AskID  `json:"id"`
	Call CallID `json:"call"`
	Tool string `json:"tool"`
	// Action is what it would do, as the user is to judge it.
	Action string `json:"action"`
	// Detail is what exactly it would run or change, where that is known: the
	// command and its folder, or the file and the difference.
	Detail Detail `json:"detail,omitzero"`
	// Always is all that AllowAlways would allow from now on, none for an
	// approval that it does not answer.
	Always []Grant `json:"always,omitempty"`
	// Extent is for whom AllowAlways would allow it, and Covers tells the user
	// so.
	Extent Extent `json:"extent,omitempty"`
	Covers string `json:"covers,omitempty"`
	// By is who asks, nil for the session itself.
	By *Asker `json:"by,omitempty"`
	// Peer is another session whose word led to it, nil for the user's.
	Peer *Peer `json:"peer,omitempty"`
}

// Grant is one thing that is allowed from now on.
type Grant struct {
	// Rule is the name that the rules of the tools know it by.
	Rule string `json:"rule"`
	// Folders are those that it may change files in and below, none for what
	// changes none that are known.
	Folders []string `json:"folders,omitempty"`
	// Says tells the user all that it allows.
	Says string `json:"says"`
}

// Extent is for whom something is allowed from now on.
type Extent string

// The extents. What a project is allowed is kept. What an agent in a worktree
// of its own is, a session in a copy, or a session at the word of another, is so
// while the service runs.
const (
	ExtentProject Extent = "every-session"
	ExtentAgent   Extent = "own-worktree"
	ExtentCopy    Extent = "session-copy"
	ExtentPeer    Extent = "word-of-peer"
)

// AllowanceID names an allowance.
type AllowanceID string

// Allowance is what the user always allows in a workspace.
type Allowance struct {
	ID AllowanceID `json:"id"`
	Grant
}

// Asker is an agent whose question is put to the user in the session that it
// works for.
type Asker struct {
	Session SessionID `json:"session"`
	Title   string    `json:"title"`
	Kind    string    `json:"kind"`
}

// Takes reports whether d answers the approval.
func (a Approval) Takes(d Decision) bool { return d.Known() && (len(a.Always) > 0 || d != AllowAlways) }

// QuestionKind is how a question is answered.
type QuestionKind string

// The kinds of question. A yes or no question is answered ChoiceYes or
// ChoiceNo.
const (
	QuestionYesNo    QuestionKind = "yes-no"
	QuestionSingle   QuestionKind = "single"
	QuestionMultiple QuestionKind = "multiple"
	QuestionText     QuestionKind = "text"

	ChoiceYes = "yes"
	ChoiceNo  = "no"
)

// QuestionKinds are every kind of question.
func QuestionKinds() []QuestionKind {
	return []QuestionKind{QuestionYesNo, QuestionSingle, QuestionMultiple, QuestionText}
}

// Choice is an answer a question offers.
type Choice struct {
	Label       string `json:"label"`
	Description string `json:"description,omitempty"`
}

// Question is one question of a form.
type Question struct {
	// Label is a word or two to know the question by.
	Label       string       `json:"label"`
	Question    string       `json:"question"`
	Description string       `json:"description,omitempty"`
	Kind        QuestionKind `json:"kind"`
	// Choices are what a single or multiple question offers.
	Choices []Choice `json:"choices,omitempty"`
	// Link is a page that the user needs to answer it, "" for none. It is
	// opened only when they want to.
	Link string `json:"link,omitempty"`
}

// Form asks the user one or more questions.
type Form struct {
	ID        AskID      `json:"id"`
	Call      CallID     `json:"call"`
	Questions []Question `json:"questions"`
	// By is who asks, nil for the session itself.
	By *Asker `json:"by,omitempty"`
}

// The bounds of a form. What is long is counted in characters.
const (
	MaxQuestions       = 5
	MinChoices         = 2
	MaxChoices         = 10
	LongestLabel       = 60
	LongestQuestion    = 240
	LongestDescription = 600
	LongestChoice      = 200
	LongestLink        = 8 << 10
)

func within(what, text string, limit int) error {
	switch n := utf8.RuneCountInString(text); {
	case n == 0:
		return fmt.Errorf("%s is empty", what)
	case n > limit:
		return fmt.Errorf("%s is %d characters long, more than %d", what, n, limit)
	}
	return nil
}

// CheckQuestions reports what is wrong with the questions of a form.
func CheckQuestions(questions []Question) error {
	if n := len(questions); n < 1 || n > MaxQuestions {
		return fmt.Errorf("%d questions; ask from 1 to %d", n, MaxQuestions)
	}
	for i, q := range questions {
		if err := q.check(); err != nil {
			return fmt.Errorf("question %d: %w", i+1, err)
		}
	}
	return nil
}

func (q Question) check() error {
	if err := within("its label", q.Label, LongestLabel); err != nil {
		return err
	}
	if err := within("its text", q.Question, LongestQuestion); err != nil {
		return err
	}
	if n := utf8.RuneCountInString(q.Description); n > LongestDescription {
		return fmt.Errorf("its description is %d characters long, more than %d", n, LongestDescription)
	}
	if err := checkLink(q.Link); err != nil {
		return err
	}
	switch q.Kind {
	case QuestionYesNo, QuestionText:
		if len(q.Choices) > 0 {
			return fmt.Errorf("a %s question offers no choices", q.Kind)
		}
	case QuestionSingle, QuestionMultiple:
		if n := len(q.Choices); n < MinChoices || n > MaxChoices {
			return fmt.Errorf("%d choices; offer from %d to %d", n, MinChoices, MaxChoices)
		}
		for i, c := range q.Choices {
			if err := within(fmt.Sprintf("choice %d", i+1), c.Label, LongestChoice); err != nil {
				return err
			}
			if slices.ContainsFunc(q.Choices[:i], func(o Choice) bool { return o.Label == c.Label }) {
				return fmt.Errorf("choice %q is offered twice", c.Label)
			}
		}
	default:
		return fmt.Errorf("unknown kind %q; use one of %v", q.Kind, QuestionKinds())
	}
	return nil
}

func checkLink(link string) error {
	if link == "" {
		return nil
	}
	if len(link) > LongestLink {
		return fmt.Errorf("its link is %d bytes long, more than %d", len(link), LongestLink)
	}
	u, err := url.Parse(link)
	if err != nil {
		return errors.New("its link is no address")
	}
	if u.Host == "" || u.Scheme+"://" != urischeme.HTTPS && u.Scheme+"://" != urischeme.HTTP {
		return errors.New("its link is no page of the web")
	}
	return nil
}

// Reply answers one question: the labels of what was chosen, or text.
type Reply struct {
	Chosen []string `json:"chosen,omitempty"`
	Text   string   `json:"text,omitempty"`
}

func (q Question) offers() []string {
	if q.Kind == QuestionYesNo {
		return []string{ChoiceYes, ChoiceNo}
	}
	labels := make([]string, len(q.Choices))
	for i, c := range q.Choices {
		labels[i] = c.Label
	}
	return labels
}

// CheckReplies reports what is wrong with replies as answers to f, one to
// each question in order.
func (f Form) CheckReplies(replies []Reply) error {
	if len(replies) != len(f.Questions) {
		return Errorf(CodeInvalid, "%d answers to %d questions", len(replies), len(f.Questions))
	}
	for i, q := range f.Questions {
		r := replies[i]
		if q.Kind == QuestionText {
			if len(r.Chosen) > 0 {
				return Errorf(CodeInvalid, "%q is answered with text, not a choice", q.Label)
			}
			continue
		}
		if q.Kind != QuestionMultiple && len(r.Chosen) != 1 {
			return Errorf(CodeInvalid, "%q takes one choice, not %d", q.Label, len(r.Chosen))
		}
		offers := q.offers()
		for _, c := range r.Chosen {
			if !slices.Contains(offers, c) {
				return Errorf(CodeInvalid, "%q does not offer %q", q.Label, c)
			}
		}
	}
	return nil
}
