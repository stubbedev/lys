// Package cli is lysctl's command line over the operations of ctl/op: it
// reads their parameters, runs them and shows what they return.
package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/stubbedev/lys/ctl/op"
)

// Program is the command to run: its name, its version and what it can
// do.
type Program struct {
	Name    string
	Summary string
	Version string
	Nouns   []op.Noun
}

const done = 0

// Run runs the command args names and returns its exit status: 0 when it
// is done, else the op.Kind of what went wrong.
func Run(ctx context.Context, p Program, streams Streams, args []string) int {
	s := &session{Program: p, Streams: streams, completing: completes(args)}
	root := s.tree(args)
	root.SetArgs(shieldNumbers(args))
	root.SetIn(streams.In)
	root.SetOut(streams.Out)
	root.SetErr(streams.Err)
	err := root.ExecuteContext(ctx)
	if err == nil {
		return done
	}
	s.report(err)
	return int(op.KindOf(err))
}

func completes(args []string) bool {
	return len(args) > 0 && (args[0] == cobra.ShellCompRequestCmd || args[0] == cobra.ShellCompNoDescRequestCmd)
}

// session is one run of the program.
type session struct {
	Program
	Streams

	asJSON bool
	// completing is a run that a shell asked for completions, which reads
	// no value from standard input.
	completing bool
}

// report tells of err on the error stream.
func (s *session) report(err error) {
	command, reason := s.Name, err.Error()
	if e, ok := errors.AsType[*op.Error](err); ok {
		reason = e.Reason()
		if e.Operation != "" {
			command += " " + e.Operation
		}
	}
	lines := strings.Split(unshield(reason), "\n")
	for i := range lines {
		lines[i] = clean(lines[i])
	}
	fmt.Fprintf(s.Err, "%s %s\n", s.Err.paint(failure, command+":"), strings.Join(lines, "\n"))
	if op.KindOf(err) == op.Misused {
		fmt.Fprintln(s.Err, s.Err.paint(muted, "Run '"+command+" --help' for how to use it."))
	}
}

func (s *session) run(ctx context.Context, operation op.Operation, call *op.Call, confirmed bool) error {
	if err := call.Check(); err != nil {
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
		a = s.Out.document(result.View())
	}
	if a.notice != "" {
		fmt.Fprintln(s.Err, s.Err.paint(muted, clean(a.notice)))
	}
	if len(a.text) == 0 {
		return nil
	}
	if _, err := s.Out.Write(a.text); err != nil {
		return fmt.Errorf("write the result: %w", err)
	}
	return nil
}

func (s *session) confirm(call *op.Call) error {
	question := call.Question()
	if question == "" {
		return nil
	}
	if !s.Interactive {
		return call.Misuse(fmt.Errorf("%s There is nobody to ask; %s says yes", question, yesFlag))
	}
	fmt.Fprintf(s.Err, "%s %s ", s.Err.paint(heading, clean(question)), s.Err.paint(muted, "[y/N]"))
	reply, err := bufio.NewReader(s.In).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return fmt.Errorf("read the answer: %w", err)
	}
	switch strings.ToLower(strings.TrimSpace(reply)) {
	case "y", "yes":
		return nil
	default:
		return call.Refuse(errors.New("cancelled"))
	}
}

func (s *session) set(p *op.Param, text string) error {
	text = unshield(text)
	if !p.Stdin || text != "-" || s.completing {
		return p.Set(text)
	}
	content, err := io.ReadAll(s.In)
	if err != nil {
		return fmt.Errorf("%s: read standard input: %w", p.Label(), err)
	}
	return p.Set(string(content))
}
