package proto

// MCPResourceContents holds the contents of an MCP resource.
type (
	MCPResourceContents struct {
		URI      string `json:"uri"`
		MIMEType string `json:"mime_type,omitempty"`
		Text     string `json:"text,omitempty"`
		Blob     []byte `json:"blob,omitempty"`
	}
)
