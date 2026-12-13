package wire

import (
	"strings"
	"testing"
)

func TestAnInterfaceNamesTheOpcodeOfEachMessage(t *testing.T) {
	iface := &Interface{Name: "wl_thing", Requests: []MessageSpec{{Name: "destroy"}, {Name: "set_size"}}, Events: []MessageSpec{{Name: "done"}}}
	if op, err := iface.Request("set_size"); err != nil || op != 1 {
		t.Errorf("request set_size is opcode %d, %v; want 1", op, err)
	}
	if op, err := iface.Event("done"); err != nil || op != 0 {
		t.Errorf("event done is opcode %d, %v; want 0", op, err)
	}
	if _, err := iface.Request("done"); err == nil || !strings.Contains(err.Error(), "wl_thing has no request done") {
		t.Errorf("an event asked for as a request gave %v", err)
	}
	if _, err := iface.Event("resize"); err == nil || !strings.Contains(err.Error(), "wl_thing has no event resize") {
		t.Errorf("a missing event gave %v", err)
	}
}
