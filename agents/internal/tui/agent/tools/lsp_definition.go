package tools

// DefinitionResponseMetadata carries structured data for the renderer.
type (
	DefinitionResponseMetadata struct {
		FilePath string `json:"file_path"`
		Line     int    `json:"line"`
		Content  string `json:"content"`
	}
)
