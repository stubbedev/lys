package lsp

// DiagnosticCounts holds the count of diagnostics by severity.
type (
	DiagnosticCounts struct {
		Error       int
		Warning     int
		Information int
		Hint        int
	}
)

// ServerState represents the state of an LSP server
type (
	ServerState int
)

const (
	StateUnstarted ServerState = iota
	StateStarting
	StateReady
	StateError
	StateStopped
	StateDisabled
)
