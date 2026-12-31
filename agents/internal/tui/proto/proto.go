package proto

// ShellCommandResponse represents the result of a direct shell command.
type (
	ShellCommandResponse struct {
		Output   string `json:"output"`
		ExitCode int    `json:"exit_code"`
	}
)
