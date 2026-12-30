// Package cli is lysctl's command line over the operations of ctl/op: it
// reads their parameters, runs them and shows what they return.
package cli

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/desktop/i18n"
)

// Program is the command to run: its name, its version and what it can
// do.
type Program struct {
	Name    string
	Summary locale.Text
	Version string
	Nouns   []op.Noun
	// Words is the catalogue in the language of whoever reads the command.
	Words *i18n.Loader
}

const (
	done = 0

	// standardInput is the value that leaves a parameter to standard input.
	standardInput = "-"
)

// Run runs the command args names and returns its exit status: 0 when it
// is done, else the op.Kind of what went wrong. After a noun with a Compat,
// options of the other program return its status.
func Run(ctx context.Context, p Program, streams Streams, args []string) int {
	if other := p.borrowed(args); other != nil {
		return other.Run(ctx, invocation(p.Name+" "+args[0], streams, args[1:]))
	}
	s := &session{Program: p, Streams: streams, completing: completes(args)}
	err := s.execute(ctx, args)
	if err == nil {
		return done
	}
	s.report(err)
	return int(op.KindOf(err))
}

// Check is the error in the command args names, nil for one that Run would
// carry out, without carrying it out. What an argument leaves to standard
// input is not in args, and taken to be there. What follows a noun with a Compat is
// the other program's to judge. What it would print goes nowhere, so it
// speaks English.
func Check(p Program, args []string) error {
	if p.borrowed(args) != nil {
		return nil
	}
	nowhere := Screen{Writer: io.Discard}
	p.Words = locale.English()
	s := &session{Program: p, In: strings.NewReader(""), Out: nowhere, Err: nowhere, checking: true}
	return s.execute(context.Background(), args)
}

func (s *session) execute(ctx context.Context, args []string) error {
	root := s.tree(args)
	root.SetArgs(shieldNumbers(args))
	root.SetIn(s.In)
	root.SetOut(s.Out)
	root.SetErr(s.Err)
	return root.ExecuteContext(ctx)
}

func completes(args []string) bool {
	return len(args) > 0 && (args[0] == cobra.ShellCompRequestCmd || args[0] == cobra.ShellCompNoDescRequestCmd)
}

// session is one run of the program.
type session struct {
	Program
	Streams

	asJSON       bool
	printVersion bool
	// completing is a run that a shell asked for completions, which reads
	// no value from standard input.
	completing bool
	// checking is a run that ends where the operation would begin.
	checking bool
	// typed is In once something read of it, nil before.
	typed *bufio.Reader
}

func (s *session) input() *bufio.Reader {
	if s.typed == nil {
		s.typed = bufio.NewReader(s.In)
	}
	return s.typed
}

// say is a text in the words of whoever reads the command.
func (s *session) say(key locale.Key, args ...locale.Arg) string {
	return locale.Say(key, args...).In(s.Words)
}

// report tells of err on the error stream.
func (s *session) report(err error) {
	command, reason := s.Name, locale.ErrorIn(err, s.Words)
	if e, ok := errors.AsType[*op.Error](err); ok {
		reason = e.ReasonIn(s.Words)
		if e.Operation != "" {
			command += " " + e.Operation
		}
	}
	lines := strings.Split(unshield(reason), "\n")
	for i := range lines {
		lines[i] = op.Clean(lines[i])
	}
	fmt.Fprintf(s.Err, "%s %s\n", s.Err.paint(failure, command+":"), strings.Join(lines, "\n"))
	if op.KindOf(err) == op.Misused {
		fmt.Fprintln(s.Err, s.Err.paint(muted, s.say("ctl-run-help", locale.Str("command", command+" --help"))))
	}
}

func (s *session) run(ctx context.Context, operation op.Operation, call *op.Call, confirmed bool) error {
	if err := call.Check(); err != nil || s.checking {
		return err
	}
	if !confirmed {
		if err := s.confirm(call); err != nil {
			return err
		}
	}
	if !operation.Streams {
		result, err := call.Run(ctx)
		if err != nil {
			return err
		}
		return s.show(result, false)
	}
	for result, err := range call.Watch(ctx) {
		if err != nil {
			return err
		}
		if err := s.show(result, true); err != nil {
			return err
		}
	}
	return nil
}

func (s *session) show(result op.Result, stream bool) error {
	var a answer
	if s.asJSON {
		var err error
		if a, err = s.Out.json(result.Data, stream); err != nil {
			return err
		}
	} else {
		a = s.Out.document(result.View(), s.Words)
	}
	for _, notice := range a.notices {
		if notice != "" {
			fmt.Fprintln(s.Err, s.Err.paint(muted, op.Clean(notice)))
		}
	}
	if len(a.text) == 0 {
		return nil
	}
	if _, err := s.Out.Write(a.text); err != nil {
		return locale.Wrap(err, "ctl-error-write-result")
	}
	return nil
}

func (s *session) confirm(call *op.Call) error {
	question := call.Question()
	if question == nil {
		return nil
	}
	if !s.Interactive {
		return call.Misuse(locale.Fail("ctl-error-nobody-to-ask", locale.Said("question", question), locale.Str("flag", yesFlag)))
	}
	fmt.Fprintf(s.Err, "%s %s ", s.Err.paint(heading, op.Clean(question.In(s.Words))), s.Err.paint(muted, s.say("ctl-confirm-choices")))
	reply, err := s.input().ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return locale.Wrap(err, "ctl-error-read-answer")
	}
	if s.agrees(strings.TrimSpace(reply)) {
		return nil
	}
	return call.Refuse(locale.Fail("ctl-error-cancelled"))
}

// agrees says reply is a yes, in English or in the words of whoever reads
// the command.
func (s *session) agrees(reply string) bool {
	for _, yes := range []string{"y", "yes", s.say("ctl-confirm-yes-short"), s.say("ctl-confirm-yes")} {
		if strings.EqualFold(reply, yes) {
			return true
		}
	}
	return false
}

func (s *session) set(p *op.Param, text string) error {
	text = unshield(text)
	switch {
	case p.Secret && text != standardInput:
		return locale.Fail("ctl-error-secret-on-command-line", locale.Str("name", p.Label()), locale.Str("stdin", standardInput))
	case !p.Stdin || text != standardInput || s.completing || s.checking:
		return p.Set(text)
	case p.Secret:
		return s.setSecret(p)
	case s.typed != nil:
		return locale.Fail("ctl-error-stdin-taken", locale.Str("name", p.Label()))
	}
	content, err := io.ReadAll(s.input())
	if err != nil {
		return locale.Wrap(err, "ctl-error-read-stdin", locale.Str("name", p.Label()))
	}
	return p.Set(string(content))
}

// setSecret asks a person for the parameter without showing what they
// type, and takes a script's from standard input. The end of a single
// line is not part of it; that of several is, as a key needs.
func (s *session) setSecret(p *op.Param) error {
	if s.HideTyping != nil {
		return s.setTypedSecret(p)
	}
	secret, err := io.ReadAll(s.input())
	if err != nil {
		return locale.Wrap(err, "ctl-error-read-stdin", locale.Str("name", p.Label()))
	}
	return p.Set(string(withoutLineEnd(secret)))
}

func (s *session) setTypedSecret(p *op.Param) error {
	show, err := s.HideTyping()
	if err != nil {
		return &locale.Error{Text: locale.Verbatim(p.Label()), Err: err}
	}
	fmt.Fprint(s.Err, s.Err.paint(heading, s.say("ctl-enter-secret", locale.Said("what", p.Help)))+" ")
	secret, err := s.input().ReadBytes('\n')
	hidden := show()
	switch {
	case err != nil && !errors.Is(err, io.EOF):
		return locale.Wrap(errors.Join(err, hidden), "ctl-error-read-stdin", locale.Str("name", p.Label()))
	case hidden != nil:
		return &locale.Error{Text: locale.Verbatim(p.Label()), Err: hidden}
	}
	return p.Set(string(withoutLineEnd(secret)))
}

func withoutLineEnd(text []byte) []byte {
	line, ended := bytes.CutSuffix(text, []byte{'\n'})
	if !ended || bytes.Contains(line, []byte{'\n'}) {
		return text
	}
	return bytes.TrimSuffix(line, []byte{'\r'})
}
