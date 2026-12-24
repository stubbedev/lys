package notify

import (
	"strings"
	"testing"
	"time"

	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/ui/identity"
)

// TestPortalDict pins the AddNotification vardict: title, body,
// priority always; icon, timeout, default action, and buttons only
// when set, with the double-variant shape the portal spec wants.
func TestPortalDict(t *testing.T) {
	bare := portalDict(Notification{Title: "t", Body: "b", Priority: Normal})
	if got := bare["title"].Value(); got != "t" {
		t.Errorf("title = %v", got)
	}
	if got := bare["priority"].Value(); got != "normal" {
		t.Errorf("priority = %v", got)
	}
	for _, absent := range []string{"icon", "timeout", "default-action", "buttons"} {
		if _, ok := bare[absent]; ok {
			t.Errorf("bare notification carried %q", absent)
		}
	}

	full := portalDict(Notification{
		Title:         "done",
		Body:          "the batch finished",
		Icon:          "document-save",
		Priority:      Critical,
		Timeout:       5 * time.Second,
		DefaultAction: Action{Key: "open", Label: "Show"},
		HasDefault:    true,
		Actions:       []Action{{Key: "retry", Label: "Retry"}},
	})
	if got := full["priority"].Value(); got != "urgent" {
		t.Errorf("critical priority = %v", got)
	}
	if got := full["timeout"].Value(); got != int32(5000) {
		t.Errorf("timeout = %v", got)
	}
	if inner, ok := full["icon"].Value().(interface{ Value() any }); !ok || inner.Value() != "document-save" {
		t.Errorf("icon not the double variant: %v", full["icon"].Value())
	}
	buttons, ok := full["buttons"].Value().([]dbus.Variant)
	if !ok || len(buttons) != 1 {
		t.Fatalf("buttons = %#v", full["buttons"].Value())
	}
	button, ok := buttons[0].Value().(map[string]dbus.Variant)
	if !ok {
		t.Fatalf("button = %#v", buttons[0].Value())
	}
	if got := button["label"].Value(); got != "Retry" {
		t.Errorf("button label = %v", got)
	}
	if got := button["action"].Value(); got != "retry" {
		t.Errorf("button action = %v", got)
	}
}

// TestClassicWire pins the classic tuple: lys-ui as the app, the flat
// action pair list with default first, the urgency hint byte, and the
// timeout as the spec maps it: 0 for the server default is -1, and a
// negative one, never, is 0.
func TestClassicWire(t *testing.T) {
	nf := Notification{
		Title:         "Upload failed",
		Body:          "disk full",
		Icon:          "dialog-error",
		Actions:       []Action{{Key: "retry", Label: "Retry"}},
		DefaultAction: Action{Key: "open", Label: "Show"},
		HasDefault:    true,
		Priority:      Low,
	}
	args := classicMessage(nf).Args()
	if args[0] != identity.Name || args[1] != uint32(0) || args[2] != "dialog-error" || args[3] != "Upload failed" || args[4] != "disk full" {
		t.Errorf("Notify args = %v", args)
	}
	if got := args[5].([]string); strings.Join(got, "|") != "default|Show|retry|Retry" {
		t.Errorf("actions = %v", got)
	}
	if got := args[6].(map[string]dbus.Variant)["urgency"].Value(); got != byte(0) {
		t.Errorf("low urgency hint = %v", got)
	}
	if got := classicMessage(Notification{Priority: Critical}).Args()[6].(map[string]dbus.Variant)["urgency"].Value(); got != byte(2) {
		t.Errorf("critical urgency hint = %v", got)
	}
	for _, c := range []struct {
		timeout time.Duration
		want    int32
	}{{0, -1}, {-1, 0}, {1500 * time.Millisecond, 1500}} {
		if got := classicMessage(Notification{Timeout: c.timeout}).Args()[7]; got != c.want {
			t.Errorf("timeout %v = %v, want %d", c.timeout, got, c.want)
		}
	}
}

// TestCapBody pins the body cap: under-cap bodies pass byte-for-byte,
// rune counting decides the cut, and a capped body ends in an ellipsis.
func TestCapBody(t *testing.T) {
	short := strings.Repeat("x", maxBodyRunes)
	if got := capBody(short); got != short {
		t.Error("a body at the cap was touched")
	}
	long := strings.Repeat("é", maxBodyRunes+10)
	got := capBody(long)
	if n := len([]rune(got)); n != maxBodyRunes {
		t.Errorf("capped body has %d runes, want %d", n, maxBodyRunes)
	}
	if !strings.HasSuffix(got, "…") {
		t.Error("a capped body does not end in an ellipsis")
	}
}

// TestClassicIDMapping pins the classic id routing: the daemon's
// numeric id resolves to lys-ui's string id both ways.
func TestClassicIDMapping(t *testing.T) {
	n := &Notifier{}
	n.rememberClassic(7, "lys-ui-1")
	if got := n.classicID(7); got != "lys-ui-1" {
		t.Errorf("classic 7 routed to %q", got)
	}
	if got := n.classicID(8); got != "" {
		t.Errorf("unknown classic id routed to %q", got)
	}
	if got := n.classicOf["lys-ui-1"]; got != 7 {
		t.Errorf("reverse map = %d", got)
	}
}
