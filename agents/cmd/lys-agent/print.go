package main

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/stubbedev/lys/agents/agentsapi"
)

// printer shows a turn as it goes on.
type printer interface {
	session(s agentsapi.Session) error
	// answer is an answer that is whole, with its calls.
	answer(m agentsapi.Message) error
	result(r agentsapi.Result) error
	waits(a agentsapi.Approval) error
	outcome(o agentsapi.Outcome) error
}

// textPrinter writes the answers to stdout, and what the tools do to stderr.
type textPrinter struct {
	stdout, stderr io.Writer
	// quiet prints only the last answer.
	quiet bool
}

const maxShown = 200

func (p *textPrinter) session(agentsapi.Session) error { return nil }

func (p *textPrinter) answer(m agentsapi.Message) error {
	if p.quiet {
		return nil
	}
	for _, c := range m.Calls() {
		if _, err := fmt.Fprintf(p.stderr, "> %s %s\n", c.Tool, short(c.Args)); err != nil {
			return err
		}
	}
	return p.text(m.Text())
}

func (p *textPrinter) text(text string) error {
	if text = strings.TrimRight(text, "\n"); text == "" {
		return nil
	}
	_, err := fmt.Fprintln(p.stdout, text)
	return err
}

func short(text string) string {
	text = strings.Join(strings.Fields(text), " ")
	if runes := []rune(text); len(runes) > maxShown {
		return string(runes[:maxShown]) + "…"
	}
	return text
}

func (p *textPrinter) result(r agentsapi.Result) error {
	if p.quiet || r.Status == agentsapi.StatusOK {
		return nil
	}
	_, err := fmt.Fprintf(p.stderr, "< %s: %s\n", r.Status, short(r.Text))
	return err
}

func (p *textPrinter) waits(a agentsapi.Approval) error {
	_, err := fmt.Fprintf(p.stderr, "? waits for an approval: %s\n", short(a.Action))
	return err
}

func (p *textPrinter) outcome(o agentsapi.Outcome) error {
	if !p.quiet {
		return nil
	}
	return p.text(o.Text)
}

// line is an object of the JSON output: its type says which of the others
// it has.
type line struct {
	Type    string             `json:"type"`
	Session *agentsapi.Session `json:"session,omitempty"`
	Text    string             `json:"text,omitempty"`
	Call    *agentsapi.Call    `json:"call,omitempty"`
	Result  *agentsapi.Result  `json:"result,omitempty"`
	Usage   *agentsapi.Usage   `json:"usage,omitempty"`
	// Cost is left out when it is unknown.
	Cost     *agentsapi.Money    `json:"cost,omitempty"`
	Approval *agentsapi.Approval `json:"approval,omitempty"`
	Outcome  *agentsapi.Outcome  `json:"outcome,omitempty"`
}

// The types of line.
const (
	lineSession  = "session"
	lineText     = "text"
	lineCall     = "tool-call"
	lineResult   = "tool-result"
	lineUsage    = "usage"
	lineApproval = "approval"
	lineOutcome  = "outcome"
)

type jsonPrinter struct{ lines *json.Encoder }

func (p jsonPrinter) session(s agentsapi.Session) error {
	return p.lines.Encode(line{Type: lineSession, Session: &s})
}

func (p jsonPrinter) answer(m agentsapi.Message) error {
	if text := m.Text(); text != "" {
		if err := p.lines.Encode(line{Type: lineText, Text: text}); err != nil {
			return err
		}
	}
	for _, c := range m.Calls() {
		if err := p.lines.Encode(line{Type: lineCall, Call: &c}); err != nil {
			return err
		}
	}
	used := line{Type: lineUsage, Usage: &m.Finish.Usage}
	if m.Finish.Unpriced() == 0 {
		used.Cost = &m.Finish.Cost
	}
	return p.lines.Encode(used)
}

func (p jsonPrinter) result(r agentsapi.Result) error {
	return p.lines.Encode(line{Type: lineResult, Result: &r})
}

func (p jsonPrinter) waits(a agentsapi.Approval) error {
	return p.lines.Encode(line{Type: lineApproval, Approval: &a})
}

func (p jsonPrinter) outcome(o agentsapi.Outcome) error {
	return p.lines.Encode(line{Type: lineOutcome, Outcome: &o})
}
