package agentsapi

import (
	"encoding/json"
	"time"
)

// Topic is what a stream of events is about: one session, or AllSessions.
type Topic string

// AllSessions is the topic that tells of every session what a list of them
// or a notification needs: that it changed or went, that a turn began or
// ended, and what waits for the user. It alone tells of the workspaces.
const AllSessions Topic = ""

// TopicOf is the topic of a session, which has all of its events.
func TopicOf(id SessionID) Topic { return Topic(id) }

// Cursor is a place in the events of a topic. Life is new each time the
// service begins to keep the topic, so a cursor of a former life is known
// for one.
type Cursor struct {
	Life string `json:"life"`
	Seq  uint64 `json:"seq"`
}

// Event is something that happened. Its cursor is one past that of the
// event before it. One of a workspace is of no session.
type Event struct {
	Cursor  Cursor    `json:"cursor"`
	Session SessionID `json:"session"`
	Time    time.Time `json:"time"`
	What    What      `json:"what"`
}

// What is what happened, one of the types below.
type What interface{ EventKind() string }

type (
	// Following is the first event of a stream followed from now on, at the
	// cursor the stream begins at: what is asked for once it came misses no
	// event. It is no event of the topic itself.
	Following struct{}
	// SessionChanged is a session that is new or no longer as it was.
	SessionChanged struct {
		Session Session `json:"session"`
	}
	// SessionDeleted is a session that is gone.
	SessionDeleted struct{}
	// TurnChanged is a turn that began or went on to another phase.
	TurnChanged struct {
		Turn Turn `json:"turn"`
	}
	// TurnEnded is the one last event of each turn.
	TurnEnded struct {
		Outcome Outcome `json:"outcome"`
	}
	// MessageAdded is a message at the end of the session. An answer comes
	// without parts, which then stream.
	MessageAdded struct {
		Message Message `json:"message"`
	}
	// PartSet is the part at Index of a message, new or whole.
	PartSet struct {
		Message MessageID `json:"message"`
		Index   int       `json:"index"`
		Part    Part      `json:"part"`
	}
	// PartGrown is text that a part gained at Offset; Extend adds it.
	PartGrown struct {
		Message MessageID `json:"message"`
		Index   int       `json:"index"`
		Offset  int       `json:"offset"`
		Text    string    `json:"text"`
	}
	// MessageCleared is an answer that begins again, without what it had.
	MessageCleared struct {
		Message MessageID `json:"message"`
	}
	// MessageFinished is an answer that is whole.
	MessageFinished struct {
		Message MessageID `json:"message"`
		Finish  Finish    `json:"finish"`
	}
	// MessagesDropped is a session without the message From and all after it.
	MessagesDropped struct {
		From MessageID `json:"from"`
	}
	// ToolOutput is output of a tool that still runs. Text is all there is
	// from Offset on. The first tells of its Action alone, and of the Command
	// that it runs, "" for none.
	ToolOutput struct {
		Call    CallID `json:"call"`
		Action  string `json:"action,omitempty"`
		Command string `json:"command,omitempty"`
		Offset  int    `json:"offset"`
		Text    string `json:"text"`
	}
	// QueueChanged is the prompts that wait for the turn.
	QueueChanged struct {
		Queue []Queued `json:"queue"`
	}
	// ApprovalAsked is an approval that waits for the user.
	ApprovalAsked struct {
		Approval Approval `json:"approval"`
	}
	// FormAsked is a form that waits for the user.
	FormAsked struct {
		Form Form `json:"form"`
	}
	// SecretAsked is a program that waits for what the user is to type.
	SecretAsked struct {
		Secret Secret `json:"secret"`
	}
	// AskClosed is an approval, a form or a secret that no longer waits.
	AskClosed struct {
		Ask AskID `json:"ask"`
	}
	// AttentionChanged is a session that came before the eyes of the user, or
	// went from them (Attention). AllSessions alone tells of it.
	AttentionChanged struct {
		Attended bool `json:"attended"`
	}
	// JobChanged is a background job that began or ended.
	JobChanged struct {
		Job Job `json:"job"`
	}
	// WorkspaceChanged is a workspace that is trusted or no longer, or in which
	// something else than before is always allowed.
	WorkspaceChanged struct {
		Workspace Workspace `json:"workspace"`
	}
)

const (
	eventFollowing        = "following"
	eventSessionChanged   = "session-changed"
	eventSessionDeleted   = "session-deleted"
	eventTurnChanged      = "turn-changed"
	eventTurnEnded        = "turn-ended"
	eventMessageAdded     = "message-added"
	eventPartSet          = "part-set"
	eventPartGrown        = "part-grown"
	eventMessageCleared   = "message-cleared"
	eventMessageFinished  = "message-finished"
	eventMessagesDropped  = "messages-dropped"
	eventToolOutput       = "tool-output"
	eventQueueChanged     = "queue-changed"
	eventApprovalAsked    = "approval-asked"
	eventFormAsked        = "form-asked"
	eventSecretAsked      = "secret-asked"
	eventAskClosed        = "ask-closed"
	eventAttentionChanged = "attention-changed"
	eventJobChanged       = "job-changed"
	eventWorkspaceChanged = "workspace-changed"
)

// EventKind implements What.
func (Following) EventKind() string { return eventFollowing }

// EventKind implements What.
func (SessionChanged) EventKind() string { return eventSessionChanged }

// EventKind implements What.
func (SessionDeleted) EventKind() string { return eventSessionDeleted }

// EventKind implements What.
func (TurnChanged) EventKind() string { return eventTurnChanged }

// EventKind implements What.
func (TurnEnded) EventKind() string { return eventTurnEnded }

// EventKind implements What.
func (MessageAdded) EventKind() string { return eventMessageAdded }

// EventKind implements What.
func (PartSet) EventKind() string { return eventPartSet }

// EventKind implements What.
func (PartGrown) EventKind() string { return eventPartGrown }

// EventKind implements What.
func (MessageCleared) EventKind() string { return eventMessageCleared }

// EventKind implements What.
func (MessageFinished) EventKind() string { return eventMessageFinished }

// EventKind implements What.
func (MessagesDropped) EventKind() string { return eventMessagesDropped }

// EventKind implements What.
func (ToolOutput) EventKind() string { return eventToolOutput }

// EventKind implements What.
func (QueueChanged) EventKind() string { return eventQueueChanged }

// EventKind implements What.
func (ApprovalAsked) EventKind() string { return eventApprovalAsked }

// EventKind implements What.
func (FormAsked) EventKind() string { return eventFormAsked }

// EventKind implements What.
func (SecretAsked) EventKind() string { return eventSecretAsked }

// EventKind implements What.
func (AskClosed) EventKind() string { return eventAskClosed }

// EventKind implements What.
func (AttentionChanged) EventKind() string { return eventAttentionChanged }

// EventKind implements What.
func (JobChanged) EventKind() string { return eventJobChanged }

// EventKind implements What.
func (WorkspaceChanged) EventKind() string { return eventWorkspaceChanged }

// ForAllSessions reports an event AllSessions has too.
func ForAllSessions(w What) bool {
	switch w.(type) {
	case SessionChanged, SessionDeleted, TurnChanged, TurnEnded, ApprovalAsked, FormAsked, SecretAsked, AskClosed:
		return true
	}
	return false
}

func decodeWhat[W What](data json.RawMessage) (What, error) {
	var w W
	err := json.Unmarshal(data, &w)
	return w, err
}

var whatVariants = variants[What]{
	eventFollowing:      decodeWhat[Following],
	eventSessionChanged: decodeWhat[SessionChanged], eventSessionDeleted: decodeWhat[SessionDeleted],
	eventTurnChanged: decodeWhat[TurnChanged], eventTurnEnded: decodeWhat[TurnEnded],
	eventMessageAdded: decodeWhat[MessageAdded], eventPartSet: decodeWhat[PartSet], eventPartGrown: decodeWhat[PartGrown],
	eventMessageCleared: decodeWhat[MessageCleared], eventMessageFinished: decodeWhat[MessageFinished],
	eventMessagesDropped: decodeWhat[MessagesDropped],
	eventToolOutput:      decodeWhat[ToolOutput], eventQueueChanged: decodeWhat[QueueChanged],
	eventApprovalAsked: decodeWhat[ApprovalAsked], eventFormAsked: decodeWhat[FormAsked], eventSecretAsked: decodeWhat[SecretAsked], eventAskClosed: decodeWhat[AskClosed],
	eventServersChanged:   decodeWhat[ServersChanged],
	eventProvidersChanged: decodeWhat[ProvidersChanged],
	eventAttentionChanged: decodeWhat[AttentionChanged],
	eventJobChanged:       decodeWhat[JobChanged], eventWorkspaceChanged: decodeWhat[WorkspaceChanged],
}

type eventJSON struct {
	Cursor  Cursor          `json:"cursor"`
	Session SessionID       `json:"session"`
	Time    time.Time       `json:"time"`
	What    json.RawMessage `json:"what"`
}

// MarshalJSON implements json.Marshaler.
func (e Event) MarshalJSON() ([]byte, error) {
	what, err := encodeTagged(e.What.EventKind(), e.What)
	if err != nil {
		return nil, err
	}
	return json.Marshal(eventJSON{Cursor: e.Cursor, Session: e.Session, Time: e.Time, What: what})
}

// UnmarshalJSON implements json.Unmarshaler.
func (e *Event) UnmarshalJSON(data []byte) error {
	var j eventJSON
	if err := json.Unmarshal(data, &j); err != nil {
		return err
	}
	what, err := whatVariants.decode("an event", j.What)
	if err != nil {
		return err
	}
	*e = Event{Cursor: j.Cursor, Session: j.Session, Time: j.Time, What: what}
	return nil
}

type partSetJSON struct {
	Message MessageID       `json:"message"`
	Index   int             `json:"index"`
	Part    json.RawMessage `json:"part"`
}

// MarshalJSON implements json.Marshaler.
func (p PartSet) MarshalJSON() ([]byte, error) {
	part, err := MarshalPart(p.Part)
	if err != nil {
		return nil, err
	}
	return json.Marshal(partSetJSON{Message: p.Message, Index: p.Index, Part: part})
}

// UnmarshalJSON implements json.Unmarshaler.
func (p *PartSet) UnmarshalJSON(data []byte) error {
	var j partSetJSON
	if err := json.Unmarshal(data, &j); err != nil {
		return err
	}
	part, err := UnmarshalPart(j.Part)
	if err != nil {
		return err
	}
	*p = PartSet{Message: j.Message, Index: j.Index, Part: part}
	return nil
}
