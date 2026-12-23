package bluetooth

import (
	"testing"

	"github.com/stubbedev/lys/lib/dbustest"
)

func TestCloseHandsASharedConnectionBack(t *testing.T) {
	f := populated(t)
	conn := f.Bus.Conn(t)
	s, err := New(t.Context(), conn, DefaultAgent)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if at, _, isDefault := f.Registration(); at != "" || isDefault {
		t.Errorf("after Close the agent is still registered at %q (default %v)", at, isDefault)
	}
	if err := dbustest.RoundTrip(conn); err != nil {
		t.Fatalf("Close closed the shared connection: %v", err)
	}
	again, err := New(t.Context(), conn, DefaultAgent)
	if err != nil {
		t.Fatalf("a second service on the same connection: %v", err)
	}
	t.Cleanup(func() { _ = again.Close() })
	if st := again.State(); len(st.Devices) != 2 {
		t.Errorf("the second service sees %d devices, want 2", len(st.Devices))
	}
}
