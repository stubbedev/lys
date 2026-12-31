package tools

import (
	_ "embed"

	"github.com/stubbedev/lys/agents/internal/tui/toolname"
)

type (
	EditOperation struct {
		OldString  string `json:"old_string" description:"The text to replace"`
		NewString  string `json:"new_string" description:"The text to replace it with"`
		ReplaceAll bool   `json:"replace_all,omitempty" description:"Replace all occurrences of old_string (default false)."`
	}
)

type (
	EditParams struct {
		FilePath string          `json:"file_path" description:"Path to the file to modify, absolute or relative to the working directory"`
		Edits    []EditOperation `json:"edits" description:"Array of edit operations to perform sequentially on the file"`
	}
)

type (
	FailedEdit struct {
		Index int           `json:"index"`
		Error string        `json:"error"`
		Edit  EditOperation `json:"edit"`
	}
)

type (
	EditResponseMetadata struct {
		Additions    int          `json:"additions"`
		Removals     int          `json:"removals"`
		Diff         string       `json:"diff,omitempty"`
		OldContent   string       `json:"old_content,omitempty"`
		NewContent   string       `json:"new_content,omitempty"`
		EditsApplied int          `json:"edits_applied"`
		EditsFailed  []FailedEdit `json:"edits_failed,omitempty"`
		// FileMutations is filled from the content the edit wrote. It is the
		// last field so the JSON is what withFileMutations produced by
		// appending the key to the marshalled metadata, without reading the
		// file back or re-parsing metadata that holds the whole file twice.
		FileMutations []FileMutation `json:"file_mutations,omitempty"`
	}
)

const (
	EditToolName = toolname.Edit
)
