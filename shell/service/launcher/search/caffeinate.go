package search

import (
	"context"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/service/idleinhibit/inhibitduration"
	"github.com/stubbedev/lys/shell/internal/clock"
	"github.com/stubbedev/lys/shell/service/idleinhibitipc"
	"github.com/stubbedev/lys/shell/service/launcher"
)

// Inhibitor is the idle-inhibit module's inhibitor (idleinhibit.State):
// whether it keeps the session awake, and turning it on for a length, or
// off.
type Inhibitor interface {
	Status() idleinhibitipc.Status
	Enable(length inhibitduration.Duration)
	Disable()
}

// The icons of the caffeinate rows.
const (
	iconAwake = symbolic.Coffee
	iconSleep = symbolic.Moon
)

// Caffeinate offers keeping the session awake until turned off, or
// stopping a run that keeps it awake.
type Caffeinate struct {
	inhibitor Inhibitor
	now       func() time.Time
}

// NewCaffeinate drives inhibitor, timing what its run has left by now.
func NewCaffeinate(inhibitor Inhibitor, now func() time.Time) *Caffeinate {
	return &Caffeinate{inhibitor: inhibitor, now: now}
}

// Spec implements Provider.
func (*Caffeinate) Spec() Spec { return Spec{Section: SectionCommands, MinQuery: 2} }

// Immediate implements Immediate: the state is in memory.
func (*Caffeinate) Immediate() {}

// keepAwake turns the inhibitor on; stopAwake ends its run.
type (
	keepAwake struct{}
	stopAwake struct{}
)

// caffeinateKeywords find every caffeinate row.
const caffeinateKeywords = "caffeinate awake idle inhibit sleep screen lock keep"

// Load implements Loader.
func (c *Caffeinate) Load(_ context.Context, publish func([]Entry)) {
	const key = string(config.SearchCaffeinate)
	st := c.inhibitor.Status()
	if !st.Active {
		publish([]Entry{{
			ID: key, Learn: key, Title: shelllocale.T("launcher-caffeinate-on"), Keywords: caffeinateKeywords,
			Icon: launcher.IconName(iconAwake), Data: keepAwake{},
		}})
		return
	}
	subtitle := shelllocale.T("launcher-caffeinate-indefinite")
	if !st.Indefinite() {
		subtitle = shelllocale.T("launcher-caffeinate-remaining", i18n.Str("time", clock.FormatDuration(st.Remaining(c.now()))))
	}
	publish([]Entry{{
		ID: key, Learn: key, Title: shelllocale.T("launcher-caffeinate-off"), Subtitle: subtitle, Keywords: caffeinateKeywords,
		Icon: launcher.IconName(iconSleep), Data: stopAwake{},
	}})
}

// Actions implements Provider.
func (c *Caffeinate) Actions(e Entry) []Action {
	switch e.Data.(type) {
	case keepAwake:
		return []Action{{Title: e.Title, Icon: iconAwake, Run: func(context.Context) Outcome {
			c.inhibitor.Enable(inhibitduration.Duration{})
			return Close{}
		}}}
	case stopAwake:
		return []Action{{Title: e.Title, Icon: iconSleep, Run: func(context.Context) Outcome {
			c.inhibitor.Disable()
			return Close{}
		}}}
	}
	return nil
}

// The words a caffeinate answer starts with, before its span.
var caffeinateWords = []string{"caffeinate ", "awake "}

// CaffeinateAnswer answers `for 30m`, `until 17:00`, or either after
// `caffeinate` or `awake`, with keeping the session awake that long. Any
// other query costs a few comparisons and reads nothing.
type CaffeinateAnswer struct {
	inhibitor Inhibitor
	now       func() time.Time
}

// NewCaffeinateAnswer drives inhibitor, timing runs by now.
func NewCaffeinateAnswer(inhibitor Inhibitor, now func() time.Time) *CaffeinateAnswer {
	return &CaffeinateAnswer{inhibitor: inhibitor, now: now}
}

// Spec implements Provider.
func (*CaffeinateAnswer) Spec() Spec { return Spec{Section: SectionAnswer} }

func (*CaffeinateAnswer) prefixes() []string { return []string{"caffeinate", "awake"} }

// awakeFor is the answer's data: the span to keep awake.
type awakeFor struct{ span span }

// Answer implements Answerer.
func (c *CaffeinateAnswer) Answer(query string) []Entry {
	s, ok := caffeinateSpan(query)
	if !ok {
		return nil
	}
	return []Entry{{
		ID: "caffeinate-for", Title: s.title("launcher-caffeinate-for", "launcher-caffeinate-until"),
		Keywords: caffeinateKeywords, Icon: launcher.IconName(iconAwake), Data: awakeFor{span: s},
	}}
}

// caffeinateSpan is the span query asks to keep awake for: one starting
// with `for` or `until`, or any after a caffeinate word.
func caffeinateSpan(query string) (span, bool) {
	for _, word := range caffeinateWords {
		if rest, ok := typedArg(query, word); ok && rest != "" {
			return parseSpan(rest)
		}
	}
	if _, isFor := typedArg(query, spanFor); !isFor {
		if _, isUntil := typedArg(query, spanUntil); !isUntil {
			return span{}, false
		}
	}
	return parseSpan(query)
}

// Actions implements Provider: the run starts when chosen, ending when
// the span does from then.
func (c *CaffeinateAnswer) Actions(e Entry) []Action {
	d, ok := e.Data.(awakeFor)
	if !ok {
		return nil
	}
	return []Action{{Title: e.Title, Icon: iconAwake, Run: func(context.Context) Outcome {
		now := c.now()
		length, err := inhibitduration.Lasting(d.span.End(now).Sub(now))
		if err != nil {
			return failed(e.Title, err)
		}
		c.inhibitor.Enable(length)
		return Close{}
	}}}
}

// DNDTimer is do-not-disturb on for a time (notifications.Service).
type DNDTimer interface {
	SetDNDUntil(until time.Time) error
}

// dndPrefix starts a query turning do-not-disturb on for a time;
// iconQuiet leads its answer.
const (
	dndPrefix = "dnd "
	iconQuiet = symbolic.BellOff
)

// DNDAnswer answers `dnd 1h`, `dnd for 1h` and `dnd until 17:00` with
// do-not-disturb on that long. Any other query costs a comparison.
type DNDAnswer struct {
	dnd DNDTimer
	now func() time.Time
}

// NewDNDAnswer drives dnd, timing by now.
func NewDNDAnswer(dnd DNDTimer, now func() time.Time) *DNDAnswer {
	return &DNDAnswer{dnd: dnd, now: now}
}

// Spec implements Provider.
func (*DNDAnswer) Spec() Spec { return Spec{Section: SectionAnswer} }

func (*DNDAnswer) prefixes() []string { return []string{"dnd"} }

// dndFor is the answer's data: the span to stay quiet for.
type dndFor struct{ span span }

// Answer implements Answerer.
func (a *DNDAnswer) Answer(query string) []Entry {
	rest, ok := typedArg(query, dndPrefix)
	if !ok || rest == "" {
		return nil
	}
	s, ok := parseSpan(rest)
	if !ok {
		return nil
	}
	return []Entry{{
		ID: "dnd-for", Title: s.title("launcher-dnd-for", "launcher-dnd-until"),
		Keywords: "dnd notifications silence quiet focus", Icon: launcher.IconName(iconQuiet), Data: dndFor{span: s},
	}}
}

// Actions implements Provider: quiet from when chosen until the span
// ends.
func (a *DNDAnswer) Actions(e Entry) []Action {
	d, ok := e.Data.(dndFor)
	if !ok {
		return nil
	}
	return []Action{{Title: e.Title, Icon: iconQuiet, Run: func(context.Context) Outcome {
		if err := a.dnd.SetDNDUntil(d.span.End(a.now())); err != nil {
			return failed(e.Title, err)
		}
		return Close{}
	}}}
}
