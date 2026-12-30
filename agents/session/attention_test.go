package session

import (
	"context"
	"errors"
	"slices"
	"testing"
	"testing/synctest"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/model/modeltest"
)

func TestASessionIsAttendedWhileAClientShowsIt(t *testing.T) {
	with(t, modeltest.New(), nil, func(t *testing.T, h *harness) {
		id := h.start()
		var told []bool
		ctx, stop := context.WithCancel(t.Context())
		go func() {
			_ = h.Follow(ctx, agentsapi.Follow{Topic: agentsapi.AllSessions}, func(e agentsapi.Event) error {
				if w, ok := e.What.(agentsapi.AttentionChanged); ok && e.Session == id {
					told = append(told, w.Attended)
				}
				return nil
			})
		}()
		synctest.Wait()
		attended := func() bool {
			now, err := h.Activity(t.Context(), agentsapi.None{})
			if err != nil {
				t.Fatal(err)
			}
			return now.Sessions[id].Attended
		}
		window, closeWindow := context.WithCancel(t.Context())
		terminal, closeTerminal := context.WithCancel(t.Context())
		for _, ctx := range []context.Context{window, terminal} {
			go func() { _, _ = h.Attend(ctx, id) }()
		}
		synctest.Wait()
		if !attended() {
			t.Error("a session that is shown is not attended")
		}
		closeWindow()
		synctest.Wait()
		if !attended() {
			t.Error("it is not attended with one client left")
		}
		closeTerminal()
		synctest.Wait()
		if attended() || !slices.Equal(told, []bool{true, false}) {
			t.Errorf("attended %v without clients; told %v", attended(), told)
		}
		if _, err := h.Attend(t.Context(), "none"); !errors.Is(err, agentsapi.ErrNotFound) {
			t.Errorf("a session that is none: %v", err)
		}
		stop()
	})
}
