package body

import "testing"

// Only the head of a message reads as one: header fields up to a blank
// line, naming a field a message alone has, or From and Date. Text that
// begins like a header but is none is no message.
func TestOnlyAMessagesHeadReadsAsAMessage(t *testing.T) {
	for head, want := range map[string]bool{
		"From: a@example.com\nDate: Mon, 2 Mar 2026 09:30:00 +0100\n\nHi": true,
		"Received: from x\n\tby y\nSubject: s\n\nHi":                      true,
		"Message-ID: <1@x>\n":             true,
		"Notes: buy milk\nFrom: me\n\nHi": false,
		"From: me\nTo: you\n\nHi":         false,
		" Received: from x\n\nHi":         false,
		"Received from x\n\nHi":           false,
		"Received: x\nnot a header\n\nHi": false,
		"":                                false,
	} {
		if got := IsMessage([]byte(head)); got != want {
			t.Errorf("IsMessage(%q) is %v, want %v", head, got, want)
		}
	}
}
