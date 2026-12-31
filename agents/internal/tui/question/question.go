// Package question provides services for asking the user questions
// via the TUI and blocking until an answer is received. It mirrors
// the permission service pattern: publish a request over pubsub,
// block on a channel, and resolve when the UI sends back answers.
//
// Only one question can be pending at a time (the tool blocks until
// answered), so no correlation IDs are needed in the domain model.
package question

// Type identifies the kind of question to present.
type (
	Type string
)

const (
	TypeYesNo        Type = "yes_no"
	TypeSingleChoice Type = "single_choice"
	TypeMultiChoice  Type = "multi_choice"
	TypeFreeText     Type = "free_text"
)

// Choice represents a single selectable option.
type (
	Choice struct {
		ID          string `json:"id"`
		Label       string `json:"label"`
		Description string `json:"description,omitempty"`
	}
)

// Question is a single question definition within a Request.
type (
	Question struct {
		ID          string   `json:"id"`
		Type        Type     `json:"type"`
		Label       string   `json:"label,omitempty"`
		Text        string   `json:"question"`
		Description string   `json:"description,omitempty"`
		Choices     []Choice `json:"choices,omitempty"`
		// Secret renders the answer masked (single line, no echo). Used for
		// passwords: the answer goes to the asker only and must never be
		// displayed in clear text.
		Secret bool `json:"secret,omitempty"`
	}
)

// Answer carries the user's response to a single Question.
type (
	Answer struct {
		QuestionID  string            `json:"question_id"`
		SelectedIDs []string          `json:"selected_ids,omitempty"`
		FillInText  string            `json:"fill_in_text,omitempty"`
		Yes         *bool             `json:"yes,omitempty"`
		Notes       map[string]string `json:"notes,omitempty"`
	}
)

// Request is the service envelope published to the UI. It contains
// one or more Questions. A single question renders without tabs;
// multiple questions render as a tabbed form with confirmation.
type (
	Request struct {
		ID                 string     `json:"id"`
		SessionID          string     `json:"session_id"`
		ToolCallID         string     `json:"tool_call_id"`
		Questions          []Question `json:"questions"`
		ConfirmTitle       string     `json:"confirm_title,omitempty"`
		ConfirmDescription string     `json:"confirm_description,omitempty"`
	}
)

// Notification is published when a question batch is resolved so
// that non-answering clients can dismiss their open forms.
type (
	Notification struct {
		BatchID string `json:"batch_id"`
	}
)
