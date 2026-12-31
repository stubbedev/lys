// Package hooks runs user-defined shell commands that fire on hook events
// (e.g. PreToolUse), returning decisions that control agent behavior.
package hooks

import (
	"encoding/json"

	"github.com/stubbedev/lys/agents/internal/tui/config"
)

// Hook event name constants, re-exported from config, which owns the one
// list of events. See the config.Hook* constants for what each means.
const (
	EventPreToolUse  = config.HookPreToolUse
	EventPostToolUse = config.HookPostToolUse
)

// HookMetadata is embedded in tool response metadata so the UI can
// display a hook indicator.
type (
	HookMetadata struct {
		HookCount    int        `json:"hook_count"`
		Decision     string     `json:"decision"`
		Halt         bool       `json:"halt,omitempty"`
		Reason       string     `json:"reason,omitempty"`
		InputRewrite bool       `json:"input_rewrite,omitempty"`
		Hooks        []HookInfo `json:"hooks,omitempty"`
	}
)

// Failures returns the failures the hooks this metadata records ran
// into, as the typed value the transcript renders as one line.
func (m HookMetadata) Failures() Failures { return collectFailures(m.Hooks) }

// Blocked returns the PreToolUse denial that stopped the call before it
// ran, if a hook blocked it. PostToolUse denials are feedback on a call
// that already ran, so they never count as blocking.
func (m HookMetadata) Blocked() (HookInfo, bool) {
	for _, hi := range m.Hooks {
		if hi.Decision == DecisionDeny && hi.Event == EventPreToolUse {
			return hi, true
		}
	}
	return HookInfo{}, false
}

// HookInfo identifies a single hook that ran and its individual result.
type (
	HookInfo struct {
		Name string `json:"name"`
		// Event is the event the hook answered, so a renderer can tell the
		// events' effects apart (a PreToolUse deny blocks, a PostToolUse one
		// is feedback) without reading prose.
		Event        string   `json:"event,omitempty"`
		Matcher      string   `json:"matcher,omitempty"`
		Decision     Decision `json:"decision"`
		Halt         bool     `json:"halt,omitempty"`
		Reason       string   `json:"reason,omitempty"`
		InputRewrite bool     `json:"input_rewrite,omitempty"`
		// Failure is set when the hook failed to deliver a verdict rather
		// than deciding; the decision then carries no opinion.
		Failure *Failure `json:"failure,omitempty"`
	}
)

// Decision represents the outcome of a single hook execution.
type (
	Decision int
)

const (
	// DecisionNone means the hook expressed no opinion.
	DecisionNone Decision = iota
	// DecisionAllow means the hook explicitly allowed the action.
	DecisionAllow
	// DecisionDeny means the hook blocked the action.
	DecisionDeny
	DecisionInvalid
)

func (d Decision) String() string {
	switch d {
	case DecisionAllow:
		return "allow"
	case DecisionDeny:
		return "deny"
	case DecisionInvalid:
		return "invalid"
	default:
		return "none"
	}
}

// MarshalJSON writes the decision by name, the wire form hook metadata
// has always carried.
func (d Decision) MarshalJSON() ([]byte, error) { return json.Marshal(d.String()) }

// UnmarshalJSON reads a decision name back into the typed value, so no
// consumer has to compare strings. A name lys never writes maps to
// DecisionInvalid rather than failing the whole metadata blob.
func (d *Decision) UnmarshalJSON(data []byte) error {
	var name string
	if err := json.Unmarshal(data, &name); err != nil {
		return err
	}
	switch name {
	case "", "none":
		*d = DecisionNone
	case "invalid":
		*d = DecisionInvalid
	default:
		parsed, err := ParseDecision(name)
		if err != nil {
			// Unparsable output is a decision the hook made badly, not an
			// error of ours: it reports as an invalid decision.
			*d = DecisionInvalid
		} else {
			*d = parsed
		}
	}
	return nil
}
