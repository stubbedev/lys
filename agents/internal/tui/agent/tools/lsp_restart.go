package tools

type (
	LSPRestartParams struct {
		// Name is the optional name of a specific LSP client to restart.
		// If empty, all LSP clients will be restarted.
		Name string `json:"name,omitempty"`
	}
)
