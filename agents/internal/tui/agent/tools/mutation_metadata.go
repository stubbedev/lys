package tools

// FileMutation reports one file a tool call changed: its path and a short
// digest of the content it left.
type (
	FileMutation struct {
		Path    string `json:"path"`
		Version string `json:"version"`
	}
)
