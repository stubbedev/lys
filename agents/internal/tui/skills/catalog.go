package skills

// SourceType describes where a visible skill comes from.
type (
	SourceType string
)

const (
	SourceSystem  SourceType = "system"
	SourceUser    SourceType = "user"
	SourceProject SourceType = "project"
)

// Prefix is the label prefix a skill or command from this source carries,
// e.g. "user:".
func (s SourceType) Prefix() string { return string(s) + ":" }
