package tools

type (
	ReplaceSymbolMode string
)

// ReplaceSymbolResponseMetadata carries diff data for the renderer.
type (
	ReplaceSymbolResponseMetadata struct {
		FilePath string `json:"file_path"`
		Diff     string `json:"diff,omitempty"`
		// OldContent and NewContent remain for results persisted before the
		// stored diff took over; new results fill them only for small files.
		OldContent string `json:"old_content,omitempty"`
		NewContent string `json:"new_content,omitempty"`
		Action     string `json:"action"`
	}
)
