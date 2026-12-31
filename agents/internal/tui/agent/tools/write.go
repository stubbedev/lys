package tools

import (
	_ "embed"

	"github.com/stubbedev/lys/agents/internal/tui/toolname"
)

type (
	WriteParams struct {
		FilePath string `json:"file_path" description:"The path to the file to write"`
		Content  string `json:"content" description:"The content to write to the file"`
	}
)

type (
	WriteResponseMetadata struct {
		Diff      string `json:"diff"`
		Additions int    `json:"additions"`
		Removals  int    `json:"removals"`
		// FileMutations is filled from the content the write put on disk, as
		// the last field so the JSON matches what withFileMutations appended.
		FileMutations []FileMutation `json:"file_mutations,omitempty"`
	}
)

const (
	WriteToolName = toolname.Write
)
