package tools

import (
	_ "embed"

	"github.com/stubbedev/lys/agents/internal/tui/toolname"
)

// ViewFileRequest is one file (or one section of one file) inside a
// multi-file view call. It mirrors the single-file parameters.
type (
	ViewFileRequest struct {
		FilePath string `json:"file_path" description:"The path to the file to read"`
		Offset   int    `json:"offset,omitempty" description:"The line number to start reading from (0-based)"`
		Limit    int    `json:"limit,omitempty" description:"The number of lines to read (defaults to 200)"`
	}
)

type (
	ViewParams struct {
		FilePath string `json:"file_path,omitempty" description:"The path to the file to read"`
		Offset   int    `json:"offset,omitempty" description:"The line number to start reading from (0-based)"`
		Limit    int    `json:"limit,omitempty" description:"The number of lines to read (defaults to 200)"`
		// Files reads several files, or several sections of different files,
		// in one call. Set file_path or files, never both.
		Files []ViewFileRequest `json:"files,omitempty" description:"Read several files in one call; each entry takes file_path, offset and limit"`
	}
)

type (
	ViewResourceType string
)

const (
	ViewResourceSkill ViewResourceType = "skill"
)

type (
	ViewResponseMetadata struct {
		FilePath            string           `json:"file_path"`
		Content             string           `json:"content"`
		ResourceType        ViewResourceType `json:"resource_type,omitempty"`
		ResourceName        string           `json:"resource_name,omitempty"`
		ResourceDescription string           `json:"resource_description,omitempty"`
	}
)

const (
	ViewToolName = toolname.View
)
