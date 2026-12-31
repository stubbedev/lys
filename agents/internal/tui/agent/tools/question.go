package tools

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/stubbedev/lys/agents/internal/tui/toolname"
)

const (
	QuestionToolName = toolname.Question
)

// QuestionParams defines the parameters for the question tool.
type (
	QuestionParams struct {
		Questions          []QuestionItem `json:"questions" description:"List of questions to present. Single item = no tabs, multiple = tabbed form."`
		ConfirmTitle       string         `json:"confirm_title,omitempty" description:"Title for the confirmation tab. Required for multi-question batches."`
		ConfirmDescription string         `json:"confirm_description,omitempty" description:"Description for the confirmation tab. Required for multi-question batches."`
	}
)

// UnmarshalJSON handles models that double-serialize the questions field as a
// JSON string instead of a native array.
func (p *QuestionParams) UnmarshalJSON(data []byte) error {
	type Alias QuestionParams
	aux := &struct {
		Questions json.RawMessage `json:"questions"`
		*Alias
	}{
		Alias: (*Alias)(p),
	}
	if err := json.Unmarshal(data, aux); err != nil {
		return err
	}
	if len(aux.Questions) == 0 {
		return nil
	}
	// Try array first.
	if err := json.Unmarshal(aux.Questions, &p.Questions); err != nil {
		// Fall back to string-encoded JSON array.
		var s string
		if err2 := json.Unmarshal(aux.Questions, &s); err2 != nil {
			return err
		}
		if err2 := json.Unmarshal([]byte(strings.TrimSpace(s)), &p.Questions); err2 != nil {
			return fmt.Errorf("questions must be an array: %w", err2)
		}
	}
	return nil
}

// QuestionItem is a single question from the tool input.
type (
	QuestionItem struct {
		Label       string           `json:"label,omitempty" description:"Short tab header label (max 60 characters)."`
		Type        string           `json:"type" enum:"yes_no,single_choice,multi_choice,free_text" description:"The type of question"`
		Question    string           `json:"question" description:"The question text (max 240 characters)"`
		Description string           `json:"description" description:"Required markdown description shown below the question (1-600 characters)"`
		Choices     []QuestionChoice `json:"choices,omitempty" description:"List of choices (2-10 for choice questions)"`
		// Options is an alias for Choices some models send; it is accepted on
		// decode (see UnmarshalJSON) and kept out of the schema.
		Options []QuestionChoice `json:"-"`
	}
)

// UnmarshalJSON accepts `options` as an alias for `choices` without
// advertising the duplicate in the schema.
func (q *QuestionItem) UnmarshalJSON(data []byte) error {
	type Alias QuestionItem
	aux := &struct {
		Options []QuestionChoice `json:"options,omitempty"`
		*Alias
	}{Alias: (*Alias)(q)}
	if err := json.Unmarshal(data, aux); err != nil {
		return err
	}
	q.Options = aux.Options
	return nil
}

// QuestionChoice represents a selectable option.
type (
	QuestionChoice struct {
		ID          string `json:"id" description:"Unique identifier for this choice"`
		Label       string `json:"label" description:"Display text for this choice (max 200 characters)"`
		Description string `json:"description,omitempty" description:"Optional description for this choice (max 200 characters)"`
	}
)
