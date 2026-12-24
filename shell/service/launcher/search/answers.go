package search

import (
	"context"
	"math/big"
	"strconv"
	"strings"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/daytime"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/shell/service/launcher/answer"
	"github.com/stubbedev/lys/shell/service/launcher/modes"
)

// Calculator answers arithmetic, unit and currency conversions, times
// across zones and date arithmetic inline, in its loader's language.
type Calculator struct{ d CalculatorDeps }

// CalculatorDeps is what a Calculator answers with: Loader's language
// and formats, Rates for currencies (nil answers none), Currency reading
// "kr" and symbols as a currency, Zones placing times, Now's calendar,
// and History keeping the answers used.
type CalculatorDeps struct {
	Loader   *i18n.Loader
	Rates    *answer.Rates
	Currency answer.CurrencyParser
	Zones    *answer.Zones
	Now      func() time.Time
	// History keeps the answers copied or inserted; nil keeps none.
	History CalculatorHistory
}

// NewCalculator answers over d.
func NewCalculator(d CalculatorDeps) *Calculator { return &Calculator{d: d} }

// Spec implements Provider.
func (*Calculator) Spec() Spec { return Spec{Section: SectionAnswer} }

// Load implements Provider: it reads or fetches the currency rates when
// due, and has the list answered again once they changed. Answer never
// waits for them.
func (c *Calculator) Load(ctx context.Context, publish func([]Entry)) {
	if c.d.Rates != nil && c.d.Rates.Refresh(ctx) {
		publish(nil)
	}
}

// looksCalculable is what makes a query look like something to calculate: a
// lone number is not a question, and neither is a word that happens to
// parse as a constant ("e", "pi").
func looksCalculable(q string) bool {
	if strings.IndexFunc(q, func(r rune) bool { return r >= '0' && r <= '9' }) < 0 {
		return strings.Contains(q, "(") || strings.HasPrefix(q, "pi ") || strings.HasPrefix(q, "e ")
	}
	return strings.ContainsAny(q, "+-*/%^(") || strings.ContainsFunc(q, func(r rune) bool {
		return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z'
	})
}

// Answer implements Answerer.
func (c *Calculator) Answer(query string) []Entry {
	q := strings.TrimSpace(query)
	if e, ok := c.answerCurrency(q); ok {
		return []Entry{e}
	}
	if tq, ok := answer.ParseTime(q); ok {
		if t, ok := c.d.Zones.Eval(tq, c.d.Now()); ok {
			return []Entry{c.timeEntry(q, t)}
		}
	}
	if d, ok := answer.EvalDate(q, c.d.Now()); ok {
		return []Entry{c.dateEntry(q, d)}
	}
	if !looksCalculable(q) {
		return nil
	}
	if conv, ok := modes.Convert(q); ok {
		return []Entry{c.numberEntry(q, conv.Value, conv.Unit, q)}
	}
	v, ok := modes.Eval(q)
	if !ok {
		return nil
	}
	return []Entry{c.numberEntry(q, v, "", q)}
}

// numberEntry is the answer v in unit ("" for none), its digits in the
// locale's separators.
func (c *Calculator) numberEntry(q string, v float64, unit, subtitle string) Entry {
	n := &calcNumber{exact: new(big.Rat).SetFloat64(v), grouped: modes.ShowResult(c.d.Loader, v), unit: unit, withUnit: func(number string) string {
		return modes.WithUnit(c.d.Loader, number, unit)
	}}
	shown := n.grouped
	if unit != "" {
		shown = n.withUnit(n.grouped)
	}
	return calcEntry(calcData{value: modes.FormatResult(v), shown: shown, expr: q, number: n}, subtitle)
}

// calcEntry is the answer row of d.
func calcEntry(d calcData, subtitle string) Entry {
	return Entry{ID: "calc", Title: d.shown, Subtitle: subtitle, Icon: iconCalc, LargeType: d.shown, Data: d}
}

func (c *Calculator) answerCurrency(q string) (Entry, bool) {
	if c.d.Rates == nil {
		return Entry{}, false
	}
	cq, ok := c.d.Currency.Parse(q)
	if !ok {
		return Entry{}, false
	}
	snap, ok := c.d.Rates.Snapshot()
	if !ok {
		return Entry{}, false
	}
	v, ok := snap.Table.Convert(cq.Amount, cq.From, cq.To)
	if !ok {
		return Entry{}, false
	}
	grouped := c.d.Loader.FixedDecimal(v, answer.AmountDecimals(v))
	to := cq.To.String()
	n := &calcNumber{exact: v, grouped: grouped, unit: to, withUnit: func(number string) string { return number + " " + to }}
	now := c.d.Now()
	source := c.d.Loader.Get("launcher-answer-currency-source",
		i18n.Str("amount", cq.Amount), i18n.Str("from", cq.From.String()), i18n.Str("to", cq.To.String()),
		i18n.Str("date", c.d.Loader.Date(snap.Table.Date)))
	if !snap.Fresh(now) {
		source = c.d.Loader.Get("launcher-answer-currency-stale", i18n.Str("source", source), i18n.Int("days", int64(snap.AgeDays(now))))
	}
	return calcEntry(calcData{value: answer.FormatAmount(v), shown: n.withUnit(grouped), expr: q, number: n}, source), true
}

// timeEntry shows the time in the locale's hour cycle with its zone's
// abbreviation; the value a row copies and continues with stays the
// 24-hour clock a query reads back.
func (c *Calculator) timeEntry(q string, t answer.TimeAnswer) Entry {
	clock := daytime.Of(t.At).String()
	shown := c.d.Loader.Time(t.At) + " " + t.At.Format("MST")
	if t.DayOffset != 0 {
		sign, days := "+", t.DayOffset
		if days < 0 {
			sign, days = "−", -days
		}
		shown = c.d.Loader.Get("launcher-answer-day-offset", i18n.Str("time", shown), i18n.Str("sign", sign), i18n.Int("days", int64(days)))
	}
	day := c.d.Loader.WeekdayDate(t.At)
	subtitle := day
	if t.Place != "" {
		subtitle = c.d.Loader.Get("launcher-answer-time-place", i18n.Str("day", day), i18n.Str("place", t.Place))
	}
	return calcEntry(calcData{value: clock, shown: shown, expr: q}, subtitle)
}

// dateEntry shows a day in the locale's words; the value a row copies
// and continues with stays the ISO date a query reads back.
func (c *Calculator) dateEntry(q string, d answer.DateAnswer) Entry {
	if d.Kind == answer.DateIsSpan {
		days := strconv.Itoa(d.Days)
		return calcEntry(calcData{value: days, shown: c.d.Loader.Get("launcher-answer-days", i18n.Int("days", int64(d.Days))), expr: q}, q)
	}
	return calcEntry(calcData{value: d.Day.Format(time.DateOnly), shown: c.d.Loader.WeekdayDate(d.Day), expr: q}, q)
}

// calcData is an answer: value, the plain digits, clock or ISO date a
// query reads back; shown, as the row shows it; expr, what was typed;
// and number, the answer as a number, nil for a time or a date.
type calcData struct {
	value, shown, expr string
	number             *calcNumber
}

// calcNumber is a numeric answer: exact, its digits in the locale's
// separators as grouped, its unit ("" for none) and how a number is
// written with it.
type calcNumber struct {
	exact    *big.Rat
	grouped  string
	unit     string
	withUnit func(number string) string
}

// copyVariant is one way of copying an answer: its title's key and the
// text it copies.
type copyVariant struct{ key, text string }

// calcPrecisions are the decimals Copy with Precision offers.
const calcPrecisions = 6

// Actions implements Provider: Copy Result, then each way of copying it
// that reads differently (without its unit, without separators, the
// number alone), Copy with Precision, the whole equation, Insert and
// Continue with Result. Each copy or insert keeps the answer in the
// calculator history.
func (c *Calculator) Actions(e Entry) []Action {
	d, ok := e.Data.(calcData)
	if !ok {
		return nil
	}
	calc := Calculation{Expression: d.expr, Shown: d.shown, Value: d.value}
	l := c.d.Loader
	variants := []copyVariant{{"launcher-action-copy-result", d.shown}}
	if n := d.number; n != nil && n.unit != "" {
		variants = append(variants,
			copyVariant{"launcher-action-copy-without-unit", n.grouped},
			copyVariant{"launcher-action-copy-without-separators", n.withUnit(d.value)},
		)
	}
	variants = append(variants, copyVariant{"launcher-action-copy-number", d.value})
	var actions []Action
	seen := make(map[string]bool, len(variants))
	for _, v := range variants {
		if seen[v.text] {
			continue
		}
		seen[v.text] = true
		actions = append(actions, recordedCopy(c.d.History, l.Get(v.key), v.text, calc))
	}
	if n := d.number; n != nil {
		actions = append(actions, Action{Title: l.Get("launcher-action-copy-precision"), Icon: symbolic.Copy, Run: func(context.Context) Outcome {
			return Push{Level: c.precisionLevel(n, calc)}
		}})
	}
	return append(actions,
		recordedCopy(c.d.History, l.Get("launcher-action-copy-equation"), d.expr+" = "+d.shown, calc),
		recordedAction(c.d.History, l.Get("launcher-action-type"), symbolic.Keyboard, calc, Type{Text: d.shown}),
		Action{Title: l.Get("launcher-action-continue"), Icon: symbolic.CornerDownLeft, Run: func(context.Context) Outcome {
			return SetQuery{Text: d.value}
		}},
	)
}

// precisionLevel lists n rounded to 0 through calcPrecisions decimals,
// plain digits, each copied on Enter.
func (c *Calculator) precisionLevel(n *calcNumber, calc Calculation) *Level {
	rows := make([]Entry, 0, calcPrecisions+1)
	for places := range calcPrecisions + 1 {
		text := n.exact.FloatString(places)
		rows = append(rows, Entry{
			ID: "precision:" + strconv.Itoa(places), Title: text, Subtitle: c.d.Loader.Get("launcher-answer-decimals", i18n.Int("places", int64(places))),
			Icon: iconCalc, LargeType: text, Data: recordedCopy(c.d.History, c.d.Loader.Get("launcher-action-copy"), text, calc),
		})
	}
	return &Level{Title: c.d.Loader.Get("launcher-action-copy-precision"), Placeholder: c.d.Loader.Get("launcher-placeholder-filter"), Providers: []Provider{&fixedProvider{entries: rows}}}
}

// Web is the web search fallback: search the web for what was typed.
// The template's {query} takes the escaped text.
type Web struct {
	name     string
	template string
}

// NewWeb searches with name's template.
func NewWeb(name, template string) *Web { return &Web{name: name, template: template} }

// Answer is the row searching for query, none for a blank query or a
// template without {query}.
func (w *Web) Answer(query string) []Entry {
	title, target, ok := w.search(query)
	if !ok {
		return nil
	}
	return []Entry{{ID: "web", Title: title, Icon: iconWeb, Data: webSearch{target: target}}}
}

// search is the title and the URL of a search for query, false for a
// blank query or a template without {query}.
func (w *Web) search(query string) (title, target string, ok bool) {
	q := strings.TrimSpace(query)
	if q == "" {
		return "", "", false
	}
	target, ok = config.FillQueryURL(w.template, q)
	if !ok {
		return "", "", false
	}
	return shelllocale.T("launcher-web-search", i18n.Str("engine", w.name), i18n.Str("query", q)), target, true
}

// webSearch is a search on the web: its URL.
type webSearch struct{ target string }

// webActions are a web search's: Open, through env, and Copy URL.
func webActions(env Env, target string) []Action {
	return []Action{
		{Title: shelllocale.T("launcher-action-open"), Icon: symbolic.Open, Run: func(context.Context) Outcome {
			return env.open(shelllocale.T("launcher-action-open"), target)
		}},
		copyAction(shelllocale.T("launcher-action-copy-url"), target),
	}
}

// Shell answers a query led by ">": run the rest as a command.
type Shell struct{ env Env }

// NewShell builds it.
func NewShell(env Env) *Shell { return &Shell{env: env} }

// Spec implements Provider.
func (*Shell) Spec() Spec { return Spec{Section: SectionAnswer} }

func (*Shell) prefixes() []string { return []string{">"} }

// Answer implements Answerer.
func (*Shell) Answer(query string) []Entry {
	cmd, ok := strings.CutPrefix(strings.TrimSpace(query), ">")
	cmd = strings.TrimSpace(cmd)
	if !ok || cmd == "" {
		return nil
	}
	return []Entry{{ID: "shell", Title: cmd, Subtitle: shelllocale.T("launcher-shell-subtitle"), Icon: iconTerminal, Data: cmd}}
}

// Actions implements Provider.
func (s *Shell) Actions(e Entry) []Action {
	cmd, ok := e.Data.(string)
	if !ok {
		return nil
	}
	return []Action{
		{Title: shelllocale.T("launcher-action-run"), Icon: symbolic.Play, Run: func(context.Context) Outcome {
			s.env.SpawnShell(cmd)
			return Close{}
		}},
		{Title: shelllocale.T("launcher-action-run-in-terminal"), Icon: symbolic.Terminal, Run: func(context.Context) Outcome {
			return s.env.inTerminal(cmd, "sh", "-c", cmd)
		}},
		copyAction(shelllocale.T("launcher-action-copy-command"), cmd),
	}
}
