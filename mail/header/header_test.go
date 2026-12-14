package header

import (
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestReferencesReadsAFoldedFieldAndNoOther(t *testing.T) {
	header := []byte("Subject: <not@this>\r\nReferences: <a@x>\r\n <b@x>\t<bad id@x>\r\n\t<c@x>\r\nIn-Reply-To: <d@x>\r\n\r\nReferences: <body@x>\r\n")
	if got := References(header); !slices.Equal(got, []string{"a@x", "b@x", "c@x"}) {
		t.Fatalf("references %q", got)
	}
	for _, h := range []string{"", "\r\n", "References: none\r\n", "Referencesx: <a@x>\r\n", "References: <unterminated\r\n"} {
		if got := References([]byte(h)); len(got) != 0 {
			t.Errorf("references of %q: %q", h, got)
		}
	}
}

func TestReferencesAreBounded(t *testing.T) {
	header := "References: " + strings.Repeat("<a@x> ", maxIDs+50) + "\r\n"
	if got := References([]byte(header)); len(got) > maxIDs {
		t.Fatalf("%d references kept, want at most %d", len(got), maxIDs)
	}
	long := "References: <" + strings.Repeat("a", maxIDLen+1) + ">\r\n"
	if got := References([]byte(long)); len(got) != 0 {
		t.Fatalf("an over-long id was kept: %d bytes", len(got[0]))
	}
}

func FuzzReferences(f *testing.F) {
	for _, seed := range []string{"References: <a@x> <b@x>\r\n", "References:\r\n <a@x>\r\n\r\n", "Subject: x\r\nReferences: <<>>\r\n", "\r\n"} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, header []byte) {
		ids := References(header)
		if len(ids) > maxIDs {
			t.Fatalf("%d ids", len(ids))
		}
		for _, id := range ids {
			if id == "" || len(id) > maxIDLen || strings.ContainsAny(id, "<> \t\r\n") || !utf8.ValidString(id) {
				t.Fatalf("id %q", id)
			}
		}
	})
}
