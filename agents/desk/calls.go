package desk

import (
	"cmp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/client/locale"
	"github.com/stubbedev/lys/agents/toolname"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
)

// FewestSteps is how many finished calls in a row have one line stand for
// them.
const FewestSteps = 3

// deed is what the calls of a tool have in common.
type deed struct {
	icon string
	// did is the message that counts what they did, "" for that of anyDeed.
	did string
}

// anyDeed is what a tool does that is not one of deeds.
var anyDeed = deed{icon: symbolic.Plug, did: "agents-did-other"}

// deeds are the tools of the service by their names.
var deeds = map[string]deed{
	toolname.Shell:     {symbolic.SquareTerminal, "agents-did-run"},
	toolname.Jobs:      {icon: symbolic.SquareTerminal},
	toolname.Type:      {icon: symbolic.Keyboard},
	toolname.Read:      {symbolic.FileText, "agents-did-read"},
	toolname.Search:    {symbolic.Search, "agents-did-search"},
	toolname.Edit:      {symbolic.Pencil, "agents-did-edit"},
	toolname.Write:     {symbolic.Pencil, "agents-did-edit"},
	toolname.LSP:       {icon: symbolic.Code},
	toolname.Fetch:     {symbolic.Globe, "agents-did-fetch"},
	toolname.WebSearch: {symbolic.Globe, "agents-did-fetch"},
	toolname.Agent:     {icon: symbolic.Bot},
	toolname.Agents:    {icon: symbolic.Bot},
	toolname.Peers:     {icon: symbolic.MessageCircle},
	toolname.Question:  {icon: symbolic.MessageCircle},
	toolname.Todos:     {icon: symbolic.ListChecks},
	toolname.Memory:    {icon: symbolic.Bookmark},
	toolname.Skill:     {icon: symbolic.FileText},
}

func deedOf(tool string) deed {
	d, ok := deeds[tool]
	if !ok {
		return anyDeed
	}
	d.did = cmp.Or(d.did, anyDeed.did)
	return d
}

// ToolIcon is the icon of what a tool does.
func ToolIcon(tool string) string { return deedOf(tool).icon }

// Called is a tool call as far as it is.
type Called struct {
	Call agentsapi.Call
	// Result is nil until there is one, and Live what it wrote until then.
	Result *agentsapi.Result
	// At is where the result is.
	At   agentsapi.FileRef
	Live agentsapi.LiveOutput
	// Runs is that it is still to have a result, and Waits that the user is
	// asked about it.
	Runs, Waits bool
	// Lost is that the service went away while it ran.
	Lost bool
}

// Ran is a command that the user ran themselves, as a call that ran it would
// show.
func Ran(r agentsapi.Ran) Called {
	return Called{Call: agentsapi.Call{Tool: toolname.Shell}, Result: &agentsapi.Result{
		Status: agentsapi.StatusOK, Text: r.Output, Detail: agentsapi.Detail{Action: r.Command, Command: r.Command, Exit: &r.Exit},
	}}
}

// Done reports a call that went well, which nobody has to look at.
func (c Called) Done() bool {
	return c.Result != nil && c.Result.Status == agentsapi.StatusOK && (c.Result.Detail.Exit == nil || *c.Result.Detail.Exit == 0)
}

// Action is what the call does, as the user is told; the name of the tool
// until that is known.
func (c Called) Action() string {
	action := c.Live.Action
	if c.Result != nil {
		action = c.Result.Detail.Action
	}
	return cmp.Or(action, c.Call.Tool)
}

// Command is the command that the call runs, "" for none.
func (c Called) Command() string {
	if c.Result != nil {
		return c.Result.Detail.Command
	}
	return c.Live.Command
}

// End is how the call went, or what holds it up; "" where there is nothing
// to tell.
func (c Called) End() string {
	t := locale.T()
	switch {
	case c.Lost:
		return t.Get("agents-call-unknown")
	case c.Waits:
		return t.Get("agents-waits")
	case c.Runs:
		return t.Get("agents-call-runs")
	case c.Result == nil:
		return t.Get("agents-call-never")
	}
	switch c.Result.Status {
	case agentsapi.StatusDenied:
		return t.Get("agents-call-denied")
	case agentsapi.StatusCancelled:
		return t.Get("agents-call-cancelled")
	case agentsapi.StatusUnknown:
		return t.Get("agents-call-unknown")
	case agentsapi.StatusOK, agentsapi.StatusFailed:
	}
	switch exit := c.Result.Detail.Exit; {
	case exit != nil && *exit != 0:
		return t.Get("agents-call-exit", i18n.Int("status", int64(*exit)))
	case c.Result.Status == agentsapi.StatusFailed:
		return t.Get("agents-failed")
	}
	return ""
}

// Steps is what finished calls did together.
type Steps struct {
	// Did counts the calls by what they did, in the order in which they first
	// did it, and Icon is that of the first.
	Did, Icon string
	// Added and Removed are the lines that came and went by all of them.
	Added, Removed int
}

// StepsOf is what the finished calls run did.
func StepsOf(run []Called) Steps {
	var order []deed
	var out Steps
	count := map[string]int64{}
	for _, c := range run {
		d := deedOf(c.Call.Tool)
		if count[d.did] == 0 {
			order = append(order, d)
		}
		count[d.did]++
		out.Added, out.Removed = out.Added+c.Result.Detail.Added, out.Removed+c.Result.Detail.Removed
	}
	said := make([]string, len(order))
	for i, d := range order {
		said[i] = locale.T().Get(d.did, i18n.Int("count", count[d.did]))
	}
	text := strings.Join(said, ", ")
	first, size := utf8.DecodeRuneInString(text)
	out.Did, out.Icon = string(unicode.ToUpper(first))+text[size:], order[0].icon
	return out
}

// HookSays is what a hook did, as the user is told.
func HookSays(h agentsapi.HookRun) string {
	return locale.T().Get("agents-hook-"+string(h.Outcome), i18n.Str("hook", h.Name), i18n.Str("text", h.Text))
}

// Seen is a session as far as the service told of it.
type Seen struct {
	agentsapi.View
	// Away is that the service has not answered since.
	Away bool
}

// Calls find what became of the calls of a session.
type Calls struct {
	v       *Seen
	results map[agentsapi.CallID]*agentsapi.Result
	places  map[agentsapi.CallID]agentsapi.FileRef
	waits   map[agentsapi.CallID]bool
}

// CallsIn are those of the session as it stands, with their results among
// messages, which are of it.
func (v *Seen) CallsIn(messages []agentsapi.Message) Calls {
	out := Calls{v: v, results: map[agentsapi.CallID]*agentsapi.Result{}, places: map[agentsapi.CallID]agentsapi.FileRef{}, waits: map[agentsapi.CallID]bool{}}
	for _, m := range messages {
		for i, p := range m.Parts {
			if r, ok := p.(agentsapi.Result); ok {
				out.results[r.Call], out.places[r.Call] = &r, agentsapi.FileRef{Session: v.Session.ID, Message: m.ID, Part: i}
			}
		}
	}
	for _, a := range v.Approvals {
		out.waits[a.Call] = true
	}
	return out
}

// Of is the call c as far as it is.
func (cs Calls) Of(c agentsapi.Call) Called {
	one := Called{Call: c, Result: cs.results[c.ID], At: cs.places[c.ID], Live: cs.v.Output[c.ID], Waits: cs.waits[c.ID]}
	one.Runs = one.Result == nil && cs.v.Turn != nil && !c.Incomplete
	one.Lost = one.Runs && cs.v.Away
	return one
}

// Grows reports whether the part i of m is still written.
func (v *Seen) Grows(m agentsapi.Message, i int) bool {
	return m.Kind == agentsapi.KindAnswer && m.Finish == nil && v.Turn != nil && !v.Away && i == len(m.Parts)-1
}

// Works reports whether the agent is at work, as far as is known.
func (v *Seen) Works() bool { return v.Turn != nil && !v.Away }

// Asks is how many questions wait for the user.
func (v *Seen) Asks() int { return len(v.Asked()) }
