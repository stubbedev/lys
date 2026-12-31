package hooks

import (
	"fmt"
	"strings"
)

// ParseDecision maps a hook-authored decision string onto a Decision.
// Matching is case-insensitive; "deny" and "block" both deny, "allow"
// allows, and an empty string expresses no opinion. Any other string is
// an error. The vocabulary is shared by shell-hook stdout, the Claude
// Code format, and Lua handlers so the same verdict string means the
// same thing on every path.
func ParseDecision(s string) (Decision, error) {
	switch strings.ToLower(s) {
	case "":
		return DecisionNone, nil
	case "allow":
		return DecisionAllow, nil
	case "deny", "block":
		return DecisionDeny, nil
	default:
		return DecisionNone, fmt.Errorf("unknown hook decision %q", s)
	}
}
