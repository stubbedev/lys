package dialogqueueipc

import (
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stubbedev/lys/lib/dbusx"
)

func TestAQuestionTakenBackBeforeItIsAskedIsNotAsked(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		q := newQuestions()
		q.takeBack("early")
		q.takeBack("early")
		ctx, answered, err := q.ask("early")
		if err != nil || ctx.Err() == nil {
			t.Fatalf("ask = %v, %v, want a question that was taken back", ctx, err)
		}
		time.Sleep(2 * dbusx.AnswerTimeout)
		if len(q.open) != 1 {
			t.Errorf("%d questions are open, want the one still asked", len(q.open))
		}
		answered()
		if len(q.open) != 0 {
			t.Errorf("%d questions are open after the answer", len(q.open))
		}
	})
}

func TestTakingBackAnAnsweredQuestionIsForgotten(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		q := newQuestions()
		other, answerOther, err := q.ask("other")
		if err != nil {
			t.Fatal(err)
		}
		defer answerOther()
		_, answered, err := q.ask("answered")
		if err != nil {
			t.Fatal(err)
		}
		answered()
		q.takeBack("answered")
		time.Sleep(dbusx.AnswerTimeout)
		synctest.Wait()
		if len(q.open) != 1 || other.Err() != nil {
			t.Errorf("%d questions are open, the other one ended with %v, want it alone and still asked", len(q.open), other.Err())
		}
	})
}

func TestAQuestionIsAskedOnceAtATime(t *testing.T) {
	q := newQuestions()
	_, answered, err := q.ask("one")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := q.ask("one"); !errors.Is(err, dbusx.ErrBusy) {
		t.Errorf("asking it again = %v, want it refused as busy", err)
	}
	answered()
	if _, _, err := q.ask("one"); err != nil {
		t.Errorf("asking it once answered = %v", err)
	}
}
