package asking

import (
	"bytes"
	"context"
	"errors"
	"log"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/desktop/shell/windowtest"
	"github.com/stubbedev/lys/lib/testhome"
	"github.com/stubbedev/lys/ui/widget"
)

func TestMain(m *testing.M) { testhome.Run(m) }

var errTaken = errors.New("taken")

func TestANameIsAskedForUntilOneIsTaken(t *testing.T) {
	h := windowtest.New(t, widget.NewStylesheet("", 0), func() {})
	h.Open()
	h.Use()
	var logged bytes.Buffer
	var answered []string
	done := ""
	h.Run(func() {
		ForName(Asker{Font: treetest.Font(t), Scale: 1, Host: h, Life: t.Context(), Timeout: time.Minute, Log: log.New(&logged, "", 0)}, Name[int]{
			Title: "New Group", Verb: "Create", Was: "Friends",
			Answer: func(_ context.Context, name string) (int, error) {
				answered = append(answered, name)
				if name == "Friends" {
					return 0, errTaken
				}
				return 7, nil
			},
			Refused: func(err error) string { return "it is " + err.Error() },
			Done: func(name string, made int) {
				if made != 7 {
					t.Errorf("made is %d", made)
				}
				done = name
			},
		})
	})
	card := h.Asked().Content
	say := func(name string) {
		t.Helper()
		h.Do(func() {
			entry := treetest.First[*widget.Entry](t, card)
			entry.SetText(name)
			entry.OnActivate(name)
		})
	}
	say("  ")
	if len(answered) != 0 {
		t.Fatalf("no name is answered with %q", answered)
	}
	say("Friends")
	if got := treetest.Labels(card); got[len(got)-1] != "it is taken" || done != "" || len(h.Popovers) != 1 {
		t.Errorf("a refused name leaves %q, done %q, %d popovers", got, done, len(h.Popovers))
	}
	say(" Family ")
	if done != "Family" || len(h.Popovers) != 0 {
		t.Errorf("done is %q with %d popovers open", done, len(h.Popovers))
	}
}
