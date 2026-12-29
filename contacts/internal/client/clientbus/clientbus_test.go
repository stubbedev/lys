package clientbus_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/contacts/contactstest"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/testhome"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

func TestTheWindowIsAskedOverTheBus(t *testing.T) {
	dbustest.Session(t)
	ana := contactsapi.Mailbox{Name: "Ana", Address: "ana@example.org"}
	w := contactstest.ServeWindow(t, dbustest.SessionConn(t), "ana")
	a, ctx := contactsapi.NewApp(dbustest.SessionConn(t)), t.Context()
	if err := errors.Join(a.Open(ctx, "ana", "t"), a.Search(ctx, "an", "t"), a.New(ctx, ana, "t")); err != nil {
		t.Fatal(err)
	}
	if err := a.Open(ctx, "gone", ""); !errors.Is(err, contactsapi.ErrNoSuchPerson) {
		t.Errorf("somebody who is gone: %v", err)
	}
	long := strings.Repeat("x", 5000)
	if a.Search(ctx, long, "") == nil || a.New(ctx, contactsapi.Mailbox{Name: long}, "") == nil {
		t.Error("words of any length are taken")
	}
	if got, want := w.Asked(), []string{"open ana t", "search an t", "new Ana ana@example.org t"}; !slices.Equal(got, want) {
		t.Errorf("asked %q, want %q", got, want)
	}
}
