package foldtext

import "testing"

func TestPlainIsSmallAndWithoutAccents(t *testing.T) {
	for in, want := range map[string]string{"": "", "Émilie Ñandú": "emilie nandu", "e\u0301": "e", "Ærø 12": "ærø 12", "Ада": "ада"} {
		if got := Plain(in); got != want {
			t.Errorf("%q is %q, want %q", in, got, want)
		}
	}
}
