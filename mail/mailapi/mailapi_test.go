package mailapi

import "testing"

func TestParseRoleRefusesUnknownRoles(t *testing.T) {
	for _, r := range []string{"", "inbox", "archive", "trash", "sent", "drafts", "junk"} {
		if _, err := ParseRole(r); err != nil {
			t.Errorf("role %q: %v", r, err)
		}
	}
	if _, err := ParseRole("spam"); err == nil {
		t.Error("an unknown role was parsed")
	}
}
