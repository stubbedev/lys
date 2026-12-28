package accountsapi

import "testing"

func TestTheSecuritiesAreNamedOnceInTheirOrder(t *testing.T) {
	if got := Securities(); len(got) != 2 || got[0] != TLS || got[1] != StartTLS {
		t.Fatalf("securities %v", got)
	}
	if got := SecurityNames(); got != "tls or starttls" {
		t.Fatalf("names %q", got)
	}
	Securities()[0] = "plain"
	if Securities()[0] != TLS {
		t.Fatal("changing a returned list changed the securities")
	}
}
