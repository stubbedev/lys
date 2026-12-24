package search

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/lib/logtest"
	"github.com/stubbedev/lys/lib/waittest"
)

// fakeCalculations is a calculator history in memory.
type fakeCalculations struct {
	mu   sync.Mutex
	list []Calculation
	err  error
}

func (f *fakeCalculations) Record(c Calculation) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.list = append([]Calculation{c}, f.list...)
	return f.err
}

func (f *fakeCalculations) List() ([]Calculation, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.list), f.err
}

func historyCalculator(t *testing.T, h CalculatorHistory) *Calculator {
	return NewCalculator(CalculatorDeps{Loader: loaderIn(t, "en-US"), Now: func() time.Time { return answerClock }, History: h})
}

func TestACopiedAnswerIsKeptInTheHistory(t *testing.T) {
	h := &fakeCalculations{}
	c := historyCalculator(t, h)
	row := c.Answer("1200*3")[0]
	if got := copied(t, c.Actions(row)); got != "3,600" {
		t.Fatalf("Copy Result copies %q", got)
	}
	if want := []Calculation{{Expression: "1200*3", Shown: "3,600", Value: "3600"}}; !slices.Equal(h.list, want) {
		t.Errorf("history %+v, want %+v", h.list, want)
	}
	insert := c.Actions(row)[slices.Index(actionTitles(c.Actions(row)), shelllocale.T("launcher-action-type"))]
	if o, ok := insert.Run(context.Background()).(Type); !ok || o.Text != "3,600" {
		t.Errorf("Insert: %#v", o)
	}
	if len(h.list) != 2 {
		t.Errorf("an inserted answer was not kept: %+v", h.list)
	}
}

func TestContinueKeepsNothing(t *testing.T) {
	h := &fakeCalculations{}
	c := historyCalculator(t, h)
	row := c.Answer("2+2")[0]
	actions := c.Actions(row)
	cont := actions[slices.Index(actionTitles(actions), shelllocale.T("launcher-action-continue"))]
	if o, ok := cont.Run(context.Background()).(SetQuery); !ok || o.Text != "4" {
		t.Errorf("continue: %#v", o)
	}
	if len(h.list) != 0 {
		t.Errorf("continuing kept %+v", h.list)
	}
}

func TestAnAnswerThatCannotBeKeptIsStillCopied(t *testing.T) {
	logtest.Capture(t)
	c := historyCalculator(t, &fakeCalculations{err: os.ErrPermission})
	if got := copied(t, c.Actions(c.Answer("2+2")[0])); got != "4" {
		t.Errorf("copies %q", got)
	}
}

func TestCopyAsOffersEachDifferentReading(t *testing.T) {
	c := historyCalculator(t, nil)
	l := loaderIn(t, "en-US")
	conv := c.Answer("1000 km to m")[0]
	actions := c.Actions(conv)
	want := []string{
		l.Get("launcher-action-copy-result"), l.Get("launcher-action-copy-without-unit"), l.Get("launcher-action-copy-without-separators"),
		l.Get("launcher-action-copy-number"), l.Get("launcher-action-copy-precision"), l.Get("launcher-action-copy-equation"),
		l.Get("launcher-action-type"), l.Get("launcher-action-continue"),
	}
	if got := actionTitles(actions); !slices.Equal(got, want) {
		t.Fatalf("actions %q, want %q", got, want)
	}
	texts := make([]string, 0, 4)
	for _, a := range actions[:4] {
		texts = append(texts, a.Run(context.Background()).(Copy).Text)
	}
	if wantTexts := []string{"1,000,000 m", "1,000,000", "1000000 m", "1000000"}; !slices.Equal(texts, wantTexts) {
		t.Errorf("copies %q, want %q", texts, wantTexts)
	}
	small := c.Actions(c.Answer("2+2")[0])
	if got := actionTitles(small); slices.Contains(got, l.Get("launcher-action-copy-without-unit")) || slices.Contains(got, l.Get("launcher-action-copy-number")) {
		t.Errorf("an answer reading one way offers %q", got)
	}
	date := c.Actions(c.Answer("2026-11-07 + 3 days")[0])
	if slices.Contains(actionTitles(date), l.Get("launcher-action-copy-precision")) {
		t.Error("a date offers a precision")
	}
}

func TestCopyWithPrecisionListsTheRoundings(t *testing.T) {
	h := &fakeCalculations{}
	c := historyCalculator(t, h)
	actions := c.Actions(c.Answer("2/3")[0])
	push, ok := actions[slices.Index(actionTitles(actions), loaderIn(t, "en-US").Get("launcher-action-copy-precision"))].Run(context.Background()).(Push)
	if !ok {
		t.Fatal("Copy with Precision opens no level")
	}
	rows := loaded(t, push.Level.Providers[0].(Loader))
	if got, want := answerTitles(rows), []string{"1", "0.7", "0.67", "0.667", "0.6667", "0.66667", "0.666667"}; !slices.Equal(got, want) {
		t.Fatalf("rows %q, want %q", got, want)
	}
	if got := copied(t, push.Level.Providers[0].Actions(rows[2])); got != "0.67" || len(h.list) != 1 {
		t.Errorf("copies %q, history %+v", got, h.list)
	}
}

func TestTheCalculatorHistoryListsAndReuses(t *testing.T) {
	h := &fakeCalculations{list: []Calculation{{Expression: "6*7", Shown: "42", Value: "42"}, {Expression: "1/4", Shown: "0.25", Value: "0.25"}}}
	s := &sink{}
	e := startLevel(t, s, CalculationsLevel(h), nil)
	e.SetQuery("", 1)
	untilHas(t, s, "42", "0.25")
	row := *rowTitled(t, s.last(), "42").Entry
	if row.LargeType != "42" {
		t.Errorf("a history row's Large Type %q", row.LargeType)
	}
	p := CalculationsLevel(h).Providers[0]
	actions := p.Actions(row)
	if got := actionTitles(actions); !slices.Equal(got, []string{shelllocale.T("launcher-action-copy"), shelllocale.T("launcher-action-use-in-calculation")}) {
		t.Fatalf("actions %q", got)
	}
	if o, ok := actions[1].Run(context.Background()).(RootQuery); !ok || o.Text != "42" {
		t.Errorf("use in a new calculation: %#v", o)
	}
	e.SetQuery("0.2", 2)
	until(t, s, "0.25")
}

func TestUseInNewCalculationReturnsToTheRoot(t *testing.T) {
	h := &fakeCalculations{list: []Calculation{{Expression: "6*7", Shown: "42", Value: "42"}}}
	s := &sink{}
	root := &Level{Providers: []Provider{&fakeProvider{spec: Spec{Section: SectionCommands}, entries: []Entry{entry("history")}, actions: []Action{{Title: "open", Run: func(context.Context) Outcome {
		return Push{Level: CalculationsLevel(h)}
	}}}}}}
	e := startLevel(t, s, root, nil)
	e.SetQuery("history", 1)
	untilHas(t, s, "history")
	e.Activate("history", 0)
	waitFrame(t, s, func(f Frame) bool { return f.Depth == 1 && slices.Contains(titles(f), "42") })
	e.Activate("calculation:0", 1)
	waitFrame(t, s, func(f Frame) bool { return f.Depth == 0 && f.Query == "42" && f.SetField })
}

// waitFrame waits for a frame that holds.
func waitFrame(t *testing.T, s *sink, holds func(Frame) bool) {
	t.Helper()
	waittest.Until(t, func() bool { return holds(s.last()) }, "the frame")
}

func TestAnUnreadableHistoryListsNothing(t *testing.T) {
	logtest.Capture(t)
	if rows := loaded(t, CalculationsLevel(&fakeCalculations{err: os.ErrPermission}).Providers[0].(Loader)); len(rows) != 0 {
		t.Errorf("rows %q", answerTitles(rows))
	}
}

func TestTheCalculatorHistoryFileKeepsTheNewestOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state", calcHistoryFileName)
	now := time.Date(2026, 3, 1, 9, 0, 0, 0, time.UTC)
	h := NewCalcHistory(path, func() time.Time { return now })
	if list, err := h.List(); err != nil || len(list) != 0 {
		t.Fatalf("a missing file lists %+v, %v", list, err)
	}
	for i := range calcHistoryMax + 5 {
		if err := h.Record(Calculation{Expression: strconv.Itoa(i) + "+0", Shown: strconv.Itoa(i), Value: strconv.Itoa(i)}); err != nil {
			t.Fatal(err)
		}
	}
	if err := h.Record(Calculation{Expression: "50+0", Shown: "50", Value: "50"}); err != nil {
		t.Fatal(err)
	}
	again, err := NewCalcHistory(path, time.Now).List()
	if err != nil {
		t.Fatal(err)
	}
	if len(again) != calcHistoryMax || again[0].Shown != "50" || again[1].Shown != strconv.Itoa(calcHistoryMax+4) {
		t.Fatalf("kept %d, first %+v, second %+v", len(again), again[0], again[1])
	}
	if !again[0].At.Equal(now) {
		t.Errorf("stamped %v, want %v", again[0].At, now)
	}
	fifties := 0
	for _, c := range again {
		if c.Shown == "50" {
			fifties++
		}
	}
	if fifties != 1 {
		t.Errorf("a calculation used twice is kept %d times", fifties)
	}
}

func TestACorruptHistoryFileIsAnError(t *testing.T) {
	path := filepath.Join(t.TempDir(), calcHistoryFileName)
	for _, data := range []string{"{", `{"version": 9, "calculations": []}`} {
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
		h := NewCalcHistory(path, time.Now)
		if _, err := h.List(); err == nil || !strings.Contains(err.Error(), path) {
			t.Errorf("%q: %v, want an error naming the file", data, err)
		}
		if err := h.Record(Calculation{Shown: "1"}); err == nil {
			t.Errorf("%q: recording over a corrupt file succeeded", data)
		}
	}
}
