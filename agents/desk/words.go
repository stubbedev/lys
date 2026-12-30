package desk

import (
	"cmp"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/client/locale"
	"github.com/stubbedev/lys/desktop/i18n"
)

// Title is what a session is called.
func Title(s agentsapi.Session) string {
	if s.Title == "" {
		return locale.T().Get("agents-untitled")
	}
	return s.Title
}

// ApprovalMessages are the words for when a session may ask. With "-detail"
// after it, each says more.
var ApprovalMessages = map[agentsapi.Approvals]string{
	agentsapi.ApproveByRules: "agents-approvals-rules",
	agentsapi.ApproveEdits:   "agents-approvals-edits",
	agentsapi.ApproveAll:     "agents-approvals-all",
}

// EffortMessages are the words for how much a model thinks. With "-detail"
// after it, each says more.
var EffortMessages = map[agentsapi.Effort]string{
	agentsapi.EffortDefault: "agents-effort-default",
	agentsapi.EffortNone:    "agents-effort-none",
	agentsapi.EffortMinimal: "agents-effort-minimal",
	agentsapi.EffortLow:     "agents-effort-low",
	agentsapi.EffortMedium:  "agents-effort-medium",
	agentsapi.EffortHigh:    "agents-effort-high",
	agentsapi.EffortXHigh:   "agents-effort-xhigh",
	agentsapi.EffortMax:     "agents-effort-max",
}

// StateMessages are the words for what a session is at, none for one at rest.
var StateMessages = map[agentsapi.State]string{
	agentsapi.StateWorks:  "agents-works",
	agentsapi.StateWaits:  "agents-waits",
	agentsapi.StateFailed: "agents-failed",
}

// FileName is what a file in a message is called.
func FileName(f agentsapi.File) string {
	t := locale.T()
	if f.IsPicture() {
		return cmp.Or(f.Name, t.Get("agents-picture"))
	}
	return t.Get("agents-file", i18n.Str("name", cmp.Or(f.Name, f.MIME)))
}
