package agent

type (
	WorktreeResult struct {
		Path    string `json:"path"`
		Base    string `json:"base"`
		Removed bool   `json:"removed"`
	}
)
