package client

import (
	"testing"

	"github.com/stubbedev/lys/ui/app"
)

func TestShortcutsWaitWhileATextFieldHasTheKeys(t *testing.T) {
	hs := newHarness(t, twoAccounts(t))
	hs.start()
	threaded := len(hs.messageSubjects())
	hs.key(hs.c.messages.search, 't', app.ModCtrl)
	if got := hs.messageSubjects(); len(got) != threaded {
		t.Fatalf("Ctrl+T in the search box flipped the list to %q", got)
	}
	hs.key(hs.c.messages.list, 't', app.ModCtrl)
	if got := hs.messageSubjects(); len(got) == threaded {
		t.Fatalf("Ctrl+T in the message list left %q threaded", got)
	}
}
