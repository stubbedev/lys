// Package checkpoints implements per-turn workspace snapshots on top
// of a shadow git repository, so a session can be rewound to an
// earlier turn: the conversation, the files on disk, or both.
//
// The shadow repository is a private GIT_DIR stored inside the
// workspace data directory, pointed at the user's working tree. It
// never touches the user's own git history, index, or refs, and it
// honors the project's .gitignore files, so ignored files (build
// output, node_modules) are neither snapshotted nor removed by a
// restore. Files untracked at snapshot time but not ignored are
// captured, because a restore that skips them would not be a restore.
package checkpoints

import (
	"fmt"

	"github.com/stubbedev/lys/agents/agentsapi"
)

// Mode selects what a rewind restores.
type (
	Mode string
)

const (
	// ModeConversation rewinds the transcript: the selected user
	// message and everything after it is deleted, so the session
	// continues as if the turn had never been sent.
	ModeConversation = Mode(agentsapi.RestoreConversation)
	// ModeFiles rewinds the working tree to the snapshot taken when
	// the selected prompt was submitted.
	ModeFiles = Mode(agentsapi.RestoreFiles)
	// ModeBoth rewinds the transcript and the working tree.
	ModeBoth = Mode(agentsapi.RestoreBoth)
)

// ParseMode converts a wire string into a Mode. An empty string selects
// ModeBoth.
func ParseMode(s string) (Mode, error) {
	switch Mode(s) {
	case "":
		return ModeBoth, nil
	case ModeConversation, ModeFiles, ModeBoth:
		return Mode(s), nil
	default:
		return "", fmt.Errorf("invalid rewind mode %q", s)
	}
}

func (m *Mode) UnmarshalText(text []byte) error {
	parsed, err := ParseMode(string(text))
	if err != nil {
		return err
	}
	*m = parsed
	return nil
}

// Checkpoint maps a user message to the git commit that snapshots the
// working tree at the moment the prompt was submitted.
type (
	Checkpoint struct {
		ID        string `json:"id"`
		SessionID string `json:"session_id"`
		MessageID string `json:"message_id"`
		CreatedAt int64  `json:"created_at"`
	}
)
