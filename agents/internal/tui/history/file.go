package history

type (
	File struct {
		ID        string
		SessionID string
		Path      string
		Additions int
		Deletions int
		CreatedAt int64
		UpdatedAt int64
	}
)
