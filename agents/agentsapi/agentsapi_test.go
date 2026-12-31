package agentsapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/mediatype"
)

var everyWhat = []What{
	Following{},
	SessionChanged{Session: Session{ID: "s", Title: "A title", Approvals: ApproveByRules, Todos: []Todo{{Text: "one", Status: TodoPending}}}},
	SessionDeleted{},
	AttentionChanged{Attended: true},
	TurnChanged{Turn: Turn{Run: "r", Phase: PhaseRetrying, Retry: &Retry{Attempt: 1, Most: 3, Reason: "overloaded"}}},
	TurnEnded{Outcome: Outcome{Run: "r", Error: Errorf(CodeModel, "no")}},
	MessageAdded{Message: Message{ID: 1, Kind: KindPeer, Parts: Parts{Said{By: Peer{Session: "s", Title: "S", Nth: 1}, Text: "hi"}}}},
	MessageAdded{Message: Message{ID: 1, Kind: KindPrompt, Parts: Parts{Text{Text: "hi"}, File{Name: "a.png", MIME: mediatype.PNG, Data: []byte{1, 2}}}}},
	MessageAdded{Message: Message{ID: 1, Kind: KindCommand, Parts: Parts{Ran{Command: "make", Output: "no\n", Exit: 2}}}},
	ServersChanged{},
	PartSet{Message: 2, Index: 1, Part: Call{ID: "c", Tool: "read", Args: `{"a":1}`}},
	PartSet{Message: 3, Part: Result{Call: "c", Status: StatusOK, Text: "x", Files: []File{{MIME: mediatype.PNG, Data: []byte{3}}}, Detail: Detail{Exit: new(int)}}},
	PartSet{Message: 2, Part: Reasoning{Text: "hm", Took: time.Second}},
	PartGrown{Message: 2, Index: 1, Offset: 3, Text: "é"},
	MessageCleared{Message: 2},
	MessageFinished{Message: 2, Finish: Finish{Reason: StopDone, Spending: Spending{Usage: Usage{Input: 3}}}},
	MessagesDropped{From: 2},
	ToolOutput{Call: "c", Offset: 4, Text: "out"},
	QueueChanged{Queue: []Queued{{Order: 1, Text: "later"}}},
	ApprovalAsked{Approval: Approval{ID: "a", Call: "c", Tool: "shell", Action: "make"}},
	FormAsked{Form: Form{ID: "f", Questions: []Question{{Label: "Color", Question: "Which?", Kind: QuestionText}}}},
	SecretAsked{Secret: Secret{ID: "p", Command: "sudo ls", Dir: "/lys", Prompt: "Password:"}},
	AskClosed{Ask: "a"},
	JobChanged{Job: Job{ID: "job-1", Command: "sleep"}},
	WorkspaceChanged{Workspace: Workspace{ID: "w", Root: "/lys", Trusted: true}},
	ProvidersChanged{},
}

func TestEveryEventComesBackAsItWasSent(t *testing.T) {
	kinds := map[string]bool{}
	for _, what := range everyWhat {
		kinds[what.EventKind()] = true
		sent := Event{Cursor: Cursor{Life: "l", Seq: 7}, Session: "s", Time: time.Unix(5, 0).UTC(), What: what}
		data, err := json.Marshal(sent)
		if err != nil {
			t.Fatalf("%s: %v", what.EventKind(), err)
		}
		var got Event
		if err := json.Unmarshal(data, &got); err != nil {
			t.Fatalf("%s: %v", what.EventKind(), err)
		}
		if !reflect.DeepEqual(got, sent) {
			t.Errorf("%s came back as %#v, want %#v", what.EventKind(), got, sent)
		}
	}
	if known := slices.Sorted(maps.Keys(whatVariants)); !slices.Equal(known, slices.Sorted(maps.Keys(kinds))) {
		t.Errorf("events known %v, tested %v", known, slices.Sorted(maps.Keys(kinds)))
	}
}

func TestAnUnknownOrBrokenValueIsAnError(t *testing.T) {
	for _, data := range []string{
		`{"what":{"kind":"party","value":{}}}`,
		`{"what":{"kind":"part-set","value":{"part":{"kind":"smell","value":{}}}}}`,
		`{"what":{"kind":"message-added","value":{"message":{"parts":[{"kind":"text","value":3}]}}}}`,
		`{"what":7}`,
		`[]`,
	} {
		var e Event
		if err := json.Unmarshal([]byte(data), &e); err == nil {
			t.Errorf("%s was read as %#v", data, e)
		}
	}
}

func FuzzEvent(f *testing.F) {
	for i, what := range everyWhat {
		data, err := json.Marshal(Event{Cursor: Cursor{Life: "l", Seq: uint64(i)}, What: what})
		if err != nil {
			f.Fatal(err)
		}
		f.Add(data)
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		var e Event
		if json.Unmarshal(data, &e) != nil {
			return
		}
		again, err := json.Marshal(e)
		if err != nil {
			t.Fatalf("an event read from %q cannot be written: %v", data, err)
		}
		var twice Event
		if err := json.Unmarshal(again, &twice); err != nil {
			t.Fatalf("%q cannot be read back: %v", again, err)
		}
		v := View{Cursor: Cursor{Life: e.Cursor.Life, Seq: e.Cursor.Seq - 1}}
		_ = v.Apply(e)
	})
}

func turnEvents() []Event {
	whats := []What{
		MessageAdded{Message: Message{ID: 1, Kind: KindPrompt, Parts: Parts{Text{Text: "taken back"}}}},
		MessagesDropped{From: 1},
		MessageAdded{Message: Message{ID: 1, Kind: KindPrompt, Parts: Parts{Text{Text: "go"}}}},
		TurnChanged{Turn: Turn{Run: "r", Phase: PhaseAnswering}},
		MessageAdded{Message: Message{ID: 2, Kind: KindAnswer}},
		PartSet{Message: 2, Part: Text{Text: "wrong"}},
		MessageCleared{Message: 2},
		PartSet{Message: 2, Part: Reasoning{}},
		PartGrown{Message: 2, Text: "think"},
		PartGrown{Message: 2, Offset: 5, Text: "ing"},
		PartSet{Message: 2, Index: 1, Part: Call{ID: "c", Tool: "shell"}},
		PartGrown{Message: 2, Index: 1, Text: `{"command":`},
		PartGrown{Message: 2, Index: 1, Offset: 11, Text: `"ls"}`},
		MessageFinished{Message: 2, Finish: Finish{Reason: StopTools}},
		TurnChanged{Turn: Turn{Run: "r", Phase: PhaseTools}},
		ApprovalAsked{Approval: Approval{ID: "a", Call: "c"}},
		AskClosed{Ask: "a"},
		JobChanged{Job: Job{ID: "job-1"}},
		MessageAdded{Message: Message{ID: 3, Kind: KindResults}},
		ToolOutput{Call: "c", Text: "a.txt\n"},
		ToolOutput{Call: "c", Offset: 6, Text: strings.Repeat("b", MaxLiveOutput)},
		QueueChanged{Queue: []Queued{{Order: 4, Text: "more"}}},
		PartSet{Message: 3, Part: Result{Call: "c", Status: StatusOK, Text: "a.txt"}},
		JobChanged{Job: Job{ID: "job-1", Exit: 1}},
		QueueChanged{},
		TurnEnded{Outcome: Outcome{Run: "r", Message: 2}},
	}
	events := make([]Event, len(whats))
	for i, w := range whats {
		events[i] = Event{Cursor: Cursor{Life: "l", Seq: uint64(i + 1)}, Session: "s", What: w}
	}
	return events
}

func TestAViewIsTheSameHoweverOftenItWasTakenAgain(t *testing.T) {
	events := turnEvents()
	whole := View{Cursor: Cursor{Life: "l"}}
	snapshots := []View{whole.Clone()}
	for _, e := range events {
		if err := whole.Apply(e); err != nil {
			t.Fatal(err)
		}
		snapshots = append(snapshots, whole.Clone())
	}
	if whole.Turn != nil || len(whole.Output) != 0 || len(whole.Approvals) != 0 || len(whole.Messages) != 3 {
		t.Fatalf("view after the turn: %+v", whole)
	}
	if got := whole.Messages[1]; !reflect.DeepEqual(got.Parts, Parts{Reasoning{Text: "thinking"}, Call{ID: "c", Tool: "shell", Args: `{"command":"ls"}`}}) {
		t.Errorf("answer %+v", got.Parts)
	}
	if _, ok := whole.Outcome("r"); !ok {
		t.Error("the outcome of the turn is not remembered")
	}
	if _, ok := whole.Outcome("other"); ok {
		t.Error("a turn that never was has an outcome")
	}
	for at, from := range snapshots {
		for _, again := range []int{0, 2, 5} {
			v := from.Clone()
			for _, e := range events[max(0, at-again):] {
				if err := v.Apply(e); err != nil {
					t.Fatalf("from %d, %d again: %v", at, again, err)
				}
			}
			if !reflect.DeepEqual(v, whole) {
				t.Errorf("from event %d with %d told again the view is %+v, want %+v", at, again, v, whole)
			}
		}
	}
}

func TestAMessageStandsUntilItChanges(t *testing.T) {
	v := View{Cursor: Cursor{Life: "l"}, Messages: []Message{{ID: 1, Kind: KindAnswer, Parts: Parts{Text{Text: "ab"}}}, {ID: 2, Kind: KindAnswer}}}
	for name, what := range map[string]What{
		"a part set":    PartSet{Message: 1, Part: Text{Text: "c"}},
		"a part added":  PartSet{Message: 1, Index: 1, Part: Text{Text: "c"}},
		"a part grown":  PartGrown{Message: 1, Offset: 2, Text: "c"},
		"its end":       MessageFinished{Message: 1, Finish: Finish{Reason: StopDone}},
		"its beginning": MessageCleared{Message: 1},
	} {
		is := v.Clone()
		if !is.Messages[0].Stands(v.Messages[0]) || is.Messages[1].Stands(v.Messages[0]) {
			t.Errorf("before %s the messages do not stand as they are", name)
		}
		if err := is.Apply(Event{Cursor: Cursor{Life: "l", Seq: 1}, What: what}); err != nil {
			t.Fatal(err)
		}
		if is.Messages[0].Stands(v.Messages[0]) {
			t.Errorf("the message stands after %s", name)
		}
		if !is.Messages[1].Stands(v.Messages[1]) {
			t.Errorf("another message does not stand after %s", name)
		}
	}
}

func TestAViewRefusesWhatDoesNotFollow(t *testing.T) {
	base := View{Cursor: Cursor{Life: "l", Seq: 4}, Messages: []Message{{ID: 1, Kind: KindAnswer, Parts: Parts{Text{Text: "ab"}, File{}}}}}
	next := Cursor{Life: "l", Seq: 5}
	for name, tc := range map[string]struct {
		event Event
		gap   bool
	}{
		"a missing event":     {Event{Cursor: Cursor{Life: "l", Seq: 6}, What: SessionDeleted{}}, true},
		"another life":        {Event{Cursor: Cursor{Life: "m", Seq: 5}, What: SessionDeleted{}}, true},
		"an unknown message":  {Event{Cursor: next, What: MessageCleared{Message: 9}}, false},
		"a part past the end": {Event{Cursor: next, What: PartSet{Message: 1, Index: 3, Part: Text{}}}, false},
		"text past the end":   {Event{Cursor: next, What: PartGrown{Message: 1, Offset: 3, Text: "x"}}, false},
		"a negative offset":   {Event{Cursor: next, What: PartGrown{Message: 1, Offset: -1, Text: "x"}}, false},
		"text of a picture":   {Event{Cursor: next, What: PartGrown{Message: 1, Index: 1, Text: "x"}}, false},
	} {
		v := base.Clone()
		err := v.Apply(tc.event)
		if err == nil || errors.Is(err, ErrGap) != tc.gap {
			t.Errorf("%s: %v", name, err)
		}
		if !reflect.DeepEqual(v, base) {
			t.Errorf("%s changed the view to %+v", name, v)
		}
	}
}

func TestErrorsAreToldApartByTheirCode(t *testing.T) {
	err := fmt.Errorf("prompt: %w", Errorf(CodeNotFound, "no session %q", "x"))
	if !errors.Is(err, ErrNotFound) || errors.Is(err, ErrBusy) {
		t.Errorf("%v is not told apart", err)
	}
}

func TestUsageIsPricedByKind(t *testing.T) {
	price := &Price{
		Input: 5 * Dollar, Output: 25 * Dollar, CacheRead: Dollar / 2, CacheWrite: 6*Dollar + Dollar/4,
		Above: []RatesAbove{{Tokens: 11_400, Input: 10 * Dollar}, {Tokens: 20_000, Input: 20 * Dollar}},
	}
	u := Usage{Input: 1000, Output: 200, CacheRead: 10_000, CacheWrite: 400, Reasoning: 100}
	more, most := u, u
	more.Input, most.Input = 1001, 50_000
	for name, tc := range map[string]struct {
		price  *Price
		u      Usage
		cost   Money
		priced int64
	}{
		"each kind":      {price, u, 5_000_000 + 5_000_000 + 5_000_000 + 2_500_000, 11_600},
		"a long request": {price, more, 10_010_000, 11_601},
		"the longest":    {price, most, 1_000_000_000, 60_600},
		"a flat rate":    {&Price{}, u, 0, 11_600},
		"unknown":        {nil, u, 0, 0},
	} {
		if got := tc.price.Of(tc.u); got != (Spending{Usage: tc.u, Cost: tc.cost, Priced: tc.priced}) {
			t.Errorf("%s costs %+v", name, got)
		}
	}
	if both := price.Of(u).Plus((*Price)(nil).Of(u)); both.Unpriced() != 11_600 || both.Cost != 17_500_000 {
		t.Errorf("together they cost %+v", both)
	}
	if u.Context() != 11_600 || u.Plus(u).Reasoning != 200 {
		t.Errorf("context %d", u.Context())
	}
}

func TestFormsAreChecked(t *testing.T) {
	choices := []Choice{{Label: "red"}, {Label: "blue"}}
	good := []Question{
		{Label: "Sure", Question: "Are you?", Kind: QuestionYesNo},
		{Label: "Color", Question: "Which?", Kind: QuestionSingle, Choices: choices},
		{Label: "Colors", Question: "Which ones?", Kind: QuestionMultiple, Choices: choices},
		{Label: "Name", Question: "What is it called?", Kind: QuestionText},
		{Label: "Page", Question: "Did you open it?", Kind: QuestionYesNo, Link: "https://a.example/?b"},
	}
	if err := CheckQuestions(good); err != nil {
		t.Fatal(err)
	}
	for name, bad := range map[string][]Question{
		"none":             nil,
		"too many":         slices.Repeat(good[:1], MaxQuestions+1),
		"no label":         {{Question: "q", Kind: QuestionText}},
		"a long question":  {{Label: "l", Question: strings.Repeat("é", LongestQuestion+1), Kind: QuestionText}},
		"one choice":       {{Label: "l", Question: "q", Kind: QuestionSingle, Choices: choices[:1]}},
		"a choice twice":   {{Label: "l", Question: "q", Kind: QuestionSingle, Choices: append(choices[:1:1], choices[0])}},
		"choices for text": {{Label: "l", Question: "q", Kind: QuestionText, Choices: choices}},
		"a link to a file": {{Label: "l", Question: "q", Kind: QuestionYesNo, Link: "file:///etc/passwd"}},
		"a script":         {{Label: "l", Question: "q", Kind: QuestionYesNo, Link: "javascript:alert(1)"}},
		"no host":          {{Label: "l", Question: "q", Kind: QuestionYesNo, Link: "https:///a"}},
		"a long link":      {{Label: "l", Question: "q", Kind: QuestionYesNo, Link: "https://a.example/" + strings.Repeat("a", LongestLink)}},
		"an unknown kind":  {{Label: "l", Question: "q", Kind: "poll"}},
	} {
		if err := CheckQuestions(bad); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}

	form := Form{Questions: good}
	reply := func(change func([]Reply)) []Reply {
		r := []Reply{{Chosen: []string{ChoiceYes}}, {Chosen: []string{"red"}}, {Chosen: []string{"red", "blue"}}, {Text: "lys"}, {Chosen: []string{ChoiceNo}}}
		change(r)
		return r
	}
	if err := form.CheckReplies(reply(func([]Reply) {})); err != nil {
		t.Errorf("good replies: %v", err)
	}
	if err := form.CheckReplies(reply(func(r []Reply) { r[2] = Reply{} })); err != nil {
		t.Errorf("none of several: %v", err)
	}
	for name, replies := range map[string][]Reply{
		"too few":           reply(func([]Reply) {})[:3],
		"no choice":         reply(func(r []Reply) { r[1] = Reply{} }),
		"two of one":        reply(func(r []Reply) { r[1].Chosen = []string{"red", "blue"} }),
		"what is not there": reply(func(r []Reply) { r[0].Chosen = []string{"maybe"} }),
		"a choice for text": reply(func(r []Reply) { r[3].Chosen = []string{"red"} }),
	} {
		if err := form.CheckReplies(replies); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestTheMoreCarefulApprovalsWin(t *testing.T) {
	for _, tc := range []struct{ a, b, want Approvals }{
		{ApproveAll, ApproveAll, ApproveAll},
		{ApproveAll, ApproveEdits, ApproveEdits},
		{ApproveEdits, ApproveByRules, ApproveByRules},
		{ApproveByRules, ApproveAll, ApproveByRules},
		{ApproveAll, "other", ApproveByRules},
	} {
		if got := tc.a.Careful(tc.b); got != tc.want {
			t.Errorf("of %q and %q the more careful is %q, want %q", tc.a, tc.b, got, tc.want)
		}
	}
	if !ApproveEdits.Known() || Approvals("other").Known() {
		t.Error("the approvals that are known are others")
	}
}

func TestModelsAreCalledByTheirNames(t *testing.T) {
	for id, want := range map[string]string{
		"claude-opus-5-6": "Opus 5.6", "claude-haiku-4-5-20251001": "Haiku 4.5", "claude-sonnet-5": "Sonnet 5", "gpt-5.2-codex": "gpt-5.2-codex", "claude-": "", "one": "one",
	} {
		if got := (ModelRef{Model: id}).Name(); got != want {
			t.Errorf("%s is called %q, want %q", id, got, want)
		}
	}
}
