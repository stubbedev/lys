package servicetest

import (
	"strings"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/lib/diff"
)

const (
	// Weather is the made-up project that the pictures of the manual show.
	Weather = "/home/user/weather"
	// Knots is the session of it that asks whether a command may run.
	Knots agentsapi.SessionID = "l1"
)

// ForTheManual has the service hold what the manual shows.
func ForTheManual(s *Service) {
	const (
		before = "package wind\n\nfunc speed(r Reading) float64 {\n\treturn r.Value\n}\n"
		check  = "go test ./wind"
		commit = "git commit -am 'wind: read knots'"
	)
	after := strings.Replace(before, "r.Value", "r.Value * metres[r.Unit]", 1)
	after = strings.Replace(after, "wind\n", "wind\n\nvar metres = map[Unit]float64{Knots: 0.5144, MetresPerSecond: 1}\n", 1)
	s.Has("/home/user/recipes", "r1", "Print on one page", 3*time.Hour)
	s.Has("/home/user/recipes", "r2", "Sort by season", 26*time.Hour)
	s.Has(Weather, "w4", "Colors for the rain map", 50*time.Hour)
	s.Has(Weather, "w3", "Unnamed stations", 5*time.Hour)
	s.Has(Weather, "w2", "Load the forecast faster", 40*time.Minute)
	s.Has(Weather, Knots, "Wind in knots", 4*time.Minute)
	s.Forks = agentsapi.Branches{Copies: true, Current: "main", Names: []string{"main"}}
	model := agentsapi.ModelRef{Provider: "claude", Model: "claude-opus-5-6"}
	s.Offers = []agentsapi.Model{{Ref: model, Efforts: agentsapi.Efforts()}}
	s.Change(Knots, func(one *agentsapi.Session) {
		one.Model, one.Effort, one.Context, one.Window = model, agentsapi.EffortMedium, 42_000, 200_000
	})
	s.Happens("w2", agentsapi.TurnChanged{Turn: agentsapi.Turn{Run: "f", Started: Now.Add(-time.Minute), Phase: agentsapi.PhaseTools}})
	did := func(call agentsapi.CallID, d agentsapi.Detail) agentsapi.Result {
		return agentsapi.Result{Call: call, Status: agentsapi.StatusOK, Text: "Done.", Detail: d}
	}
	s.Happens(Knots, agentsapi.TurnChanged{Turn: agentsapi.Turn{Run: "k", Started: Now.Add(-48 * time.Second), Phase: agentsapi.PhaseTools}},
		Prompted(1, agentsapi.Text{Text: "The harbour station shows twice the wind of the others. Find out why and fix it."}),
		Answered(2, agentsapi.Reasoning{Text: "Do all stations report in the same unit?", Took: 6 * time.Second}, agentsapi.Text{Text: "I look at how the readings come in."},
			agentsapi.Call{ID: "c1", Tool: "search"}, agentsapi.Call{ID: "c2", Tool: "read"}, agentsapi.Call{ID: "c3", Tool: "edit"}),
		Resulted(3,
			did("c1", agentsapi.Detail{Action: "Search for Unit in wind"}),
			did("c2", agentsapi.Detail{Action: "Read wind/speed.go", Path: Weather + "/wind/speed.go"}),
			did("c3", agentsapi.Detail{Action: "Edit wind/speed.go", Path: Weather + "/wind/speed.go", Diff: diff.Lines(before, after).Unified(3), Added: 3, Removed: 1})),
		Answered(4, agentsapi.Text{Text: "The harbour reports in **knots**, and they were read as metres per second:\n\n- 20 knots are 10.3 m/s, not 20.\n- The other stations stay as they are.\n\nThey are converted now. I run the tests and commit."},
			agentsapi.Call{ID: "c4", Tool: "shell"}),
		agentsapi.ToolOutput{Call: "c4", Action: "Run " + check, Command: check + " && " + commit},
		agentsapi.ApprovalAsked{Approval: agentsapi.Approval{
			ID: "a", Call: "c4", Tool: "shell", Action: "Run", Detail: agentsapi.Detail{Command: check + " && " + commit, Dir: Weather},
			Always: []agentsapi.Grant{{Rule: "t", Says: "Run “go test” with anything after it"}, {Rule: "g", Says: "Run “git commit” with anything after it"}},
			Extent: agentsapi.ExtentProject, Covers: "In every session of the project ~/weather, until you take it back.",
		}},
	)
}
