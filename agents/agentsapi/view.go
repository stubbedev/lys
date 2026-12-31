package agentsapi

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"slices"
)

// maxOutcomes is how many ended turns a view remembers, for a caller that
// was away when its own ended.
const maxOutcomes = 32

// MaxLiveOutput is how much of the output of a running tool a view keeps:
// its end.
const MaxLiveOutput = 64 << 10

// View is a session as it stands at a cursor. The service gives one as the
// snapshot of a session, and Apply brings it from there to where the events
// after it lead: every client that applied the same events holds the same
// view, however often it had to connect.
type View struct {
	Cursor  Cursor  `json:"cursor"`
	Session Session `json:"session"`
	// Deleted reports a session that is gone.
	Deleted bool `json:"deleted,omitempty"`
	// Messages are the latest messages in order. Earlier reports that the
	// session has more before them.
	Messages []Message `json:"messages"`
	Earlier  bool      `json:"earlier,omitempty"`
	// Turn is the turn that runs, nil for none.
	Turn *Turn `json:"turn,omitempty"`
	// Outcomes are how the latest turns ended, the last one last.
	Outcomes  []Outcome  `json:"outcomes,omitempty"`
	Queue     []Queued   `json:"queue,omitempty"`
	Approvals []Approval `json:"approvals,omitempty"`
	Forms     []Form     `json:"forms,omitempty"`
	Secrets   []Secret   `json:"secrets,omitempty"`
	Jobs      []Job      `json:"jobs,omitempty"`
	// Output is what the tools that run have written, by their calls.
	Output map[CallID]LiveOutput `json:"output,omitempty"`
}

// LiveOutput is the end of what a running tool wrote; Offset is where Text
// begins in all of it. Action is what it does (Detail.Action).
type LiveOutput struct {
	Action  string `json:"action"`
	Command string `json:"command,omitempty"`
	Offset  int    `json:"offset"`
	Text    string `json:"text"`
}

// ErrGap is an event that is not the next one of the view it is applied to.
var ErrGap = errors.New("events are missing between the view and the event")

// Outcome is how the turn run ended, if the view remembers it.
func (v *View) Outcome(run RunID) (Outcome, bool) {
	i := slices.IndexFunc(v.Outcomes, func(o Outcome) bool { return o.Run == run })
	if i < 0 {
		return Outcome{}, false
	}
	return v.Outcomes[i], true
}

// Asked is all that waits for the user, in the order it is put to them.
func (v *View) Asked() []AskID {
	ids := make([]AskID, 0, len(v.Approvals)+len(v.Forms)+len(v.Secrets))
	for _, a := range v.Approvals {
		ids = append(ids, a.ID)
	}
	for _, f := range v.Forms {
		ids = append(ids, f.ID)
	}
	for _, s := range v.Secrets {
		ids = append(ids, s.ID)
	}
	return ids
}

// Clone is a copy that Apply on v does not change.
func (v *View) Clone() View {
	c := *v
	c.Messages = slices.Clone(v.Messages)
	c.Outcomes = slices.Clone(v.Outcomes)
	c.Queue = slices.Clone(v.Queue)
	c.Approvals = slices.Clone(v.Approvals)
	c.Forms = slices.Clone(v.Forms)
	c.Secrets = slices.Clone(v.Secrets)
	c.Jobs = slices.Clone(v.Jobs)
	c.Output = maps.Clone(v.Output)
	return c
}

// Apply brings the view past e. An event it is already past changes
// nothing; one that is not the next is ErrGap.
func (v *View) Apply(e Event) error {
	switch {
	case e.Cursor.Life != v.Cursor.Life:
		return fmt.Errorf("event %d: %w", e.Cursor.Seq, ErrGap)
	case e.Cursor.Seq <= v.Cursor.Seq:
		return nil
	case e.Cursor.Seq != v.Cursor.Seq+1:
		return fmt.Errorf("event %d after %d: %w", e.Cursor.Seq, v.Cursor.Seq, ErrGap)
	}
	if err := v.apply(e.What); err != nil {
		return fmt.Errorf("event %d (%s): %w", e.Cursor.Seq, e.What.EventKind(), err)
	}
	v.Cursor = e.Cursor
	return nil
}

func (v *View) apply(what What) error {
	switch w := what.(type) {
	case SessionChanged:
		v.Session = w.Session
	case SessionDeleted:
		v.Deleted = true
	case TurnChanged:
		v.Turn = &w.Turn
	case TurnEnded:
		v.Turn, v.Output = nil, nil
		v.Outcomes = append(v.Outcomes, w.Outcome)
		v.Outcomes = v.Outcomes[max(0, len(v.Outcomes)-maxOutcomes):]
	case MessageAdded:
		m := w.Message
		m.Parts = slices.Clone(m.Parts)
		v.Messages = append(v.Messages, m)
	case PartSet:
		return v.setPart(w)
	case PartGrown:
		return v.change(w.Message, func(m *Message) error { return m.grow(w) })
	case MessageCleared:
		return v.change(w.Message, func(m *Message) error { m.Parts = nil; return nil })
	case MessageFinished:
		return v.change(w.Message, func(m *Message) error { m.Finish = &w.Finish; return nil })
	case MessagesDropped:
		v.Messages = slices.DeleteFunc(v.Messages, func(m Message) bool { return m.ID >= w.From })
	case ToolOutput:
		v.output(w)
	case ServersChanged:
	case QueueChanged:
		v.Queue = w.Queue
	case ApprovalAsked:
		v.Approvals = append(v.Approvals, w.Approval)
	case FormAsked:
		v.Forms = append(v.Forms, w.Form)
	case SecretAsked:
		v.Secrets = append(v.Secrets, w.Secret)
	case AskClosed:
		v.Approvals = slices.DeleteFunc(v.Approvals, func(a Approval) bool { return a.ID == w.Ask })
		v.Forms = slices.DeleteFunc(v.Forms, func(f Form) bool { return f.ID == w.Ask })
		v.Secrets = slices.DeleteFunc(v.Secrets, func(s Secret) bool { return s.ID == w.Ask })
	case JobChanged:
		if i := slices.IndexFunc(v.Jobs, func(j Job) bool { return j.ID == w.Job.ID }); i >= 0 {
			v.Jobs[i] = w.Job
		} else {
			v.Jobs = append(v.Jobs, w.Job)
		}
	default:
		return errors.New("an event this view does not know")
	}
	return nil
}

// change looks from the end, where the messages that change are. do gives the
// message other parts and never sets one of those it has, which copies of the
// view hold too.
func (v *View) change(id MessageID, do func(*Message) error) error {
	for i := range slices.Backward(v.Messages) {
		if v.Messages[i].ID == id {
			return do(&v.Messages[i])
		}
	}
	return fmt.Errorf("message %d is not in the view", id)
}

func (v *View) setPart(w PartSet) error {
	if r, ok := w.Part.(Result); ok {
		delete(v.Output, r.Call)
	}
	return v.change(w.Message, func(m *Message) error {
		switch {
		case w.Index >= 0 && w.Index < len(m.Parts):
			m.Parts = m.Parts.with(w.Index, w.Part)
		case w.Index == len(m.Parts):
			m.Parts = append(slices.Clip(m.Parts), w.Part)
		default:
			return fmt.Errorf("part %d of a message with %d", w.Index, len(m.Parts))
		}
		return nil
	})
}

func (m *Message) grow(w PartGrown) error {
	if w.Index < 0 || w.Index >= len(m.Parts) {
		return fmt.Errorf("part %d of a message with %d", w.Index, len(m.Parts))
	}
	grown, err := Extend(m.Parts[w.Index], w.Offset, w.Text)
	if err != nil {
		return err
	}
	m.Parts = m.Parts.with(w.Index, grown)
	return nil
}

// with is ps with p at i.
func (ps Parts) with(i int, p Part) Parts {
	out := slices.Clone(ps)
	out[i] = p
	return out
}

// Stands reports whether m is as was, the same message in an earlier copy of
// its view.
func (m Message) Stands(was Message) bool {
	return m.ID == was.ID && m.Finish == was.Finish && len(m.Parts) == len(was.Parts) && (len(m.Parts) == 0 || &m.Parts[0] == &was.Parts[0])
}

func (v *View) output(w ToolOutput) {
	if v.Output == nil {
		v.Output = map[CallID]LiveOutput{}
	}
	have := v.Output[w.Call]
	if w.Offset != have.Offset+len(have.Text) {
		have = LiveOutput{Action: have.Action, Command: have.Command, Offset: w.Offset}
	}
	have.Action, have.Command = cmp.Or(w.Action, have.Action), cmp.Or(w.Command, have.Command)
	have.Text += w.Text
	if over := len(have.Text) - MaxLiveOutput; over > 0 {
		have.Offset, have.Text = have.Offset+over, have.Text[over:]
	}
	v.Output[w.Call] = have
}
