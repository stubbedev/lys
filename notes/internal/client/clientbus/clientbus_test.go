package clientbus_test

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/testhome"
	"github.com/stubbedev/lys/notes/notesapi"
	"github.com/stubbedev/lys/notes/notestest"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

func TestTheWindowIsAskedOverTheBus(t *testing.T) {
	dbustest.Session(t)
	n := notestest.New(t, time.Date(2026, time.March, 4, 12, 0, 0, 0, time.UTC), notestest.Silent{})
	n.Put("bread.md", "bread")
	w := notestest.ServeWindow(t, dbustest.SessionConn(t), n)
	a, ctx := notesapi.NewApp(dbustest.SessionConn(t)), t.Context()
	if err := errors.Join(a.Open(ctx, "bread.md", "t"), a.OpenSmall(ctx, "bread.md", "t"), a.Search(ctx, "rye", "t"), a.Write(ctx, "t"), a.WriteSmall(ctx, "t")); err != nil {
		t.Fatal(err)
	}
	for _, open := range []error{a.Open(ctx, "gone.md", ""), a.OpenSmall(ctx, "gone.md", "")} {
		if !errors.Is(open, notesapi.ErrNoSuchNote) {
			t.Errorf("a note that is gone: %v", open)
		}
	}
	if err := a.Search(ctx, strings.Repeat("x", 5000), ""); err == nil {
		t.Error("a search of any length is taken")
	}
	if got, want := w.Asked(), []string{"open bread.md t", "open small bread.md t", "search rye t", "write t", "write small t"}; !slices.Equal(got, want) {
		t.Errorf("asked %q, want %q", got, want)
	}
}
