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
// the other program's to judge.
func Check(p Program, args []string) error {
	if p.borrowed(args) != nil {
		return nil
	}
	nowhere := Screen{Writer: io.Discard}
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

	asJSON bool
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
		lines[i] = op.Clean(lines[i])
	}
	fmt.Fprintf(s.Err, "%s %s\n", s.Err.paint(failure, command+":"), strings.Join(lines, "\n"))
	if op.KindOf(err) == op.Misused {
		fmt.Fprintln(s.Err, s.Err.paint(muted, "Run '"+command+" --help' for how to use it."))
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
		a = s.Out.document(result.View())
	}
	if a.notice != "" {
		fmt.Fprintln(s.Err, s.Err.paint(muted, op.Clean(a.notice)))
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
	fmt.Fprintf(s.Err, "%s %s ", s.Err.paint(heading, op.Clean(question)), s.Err.paint(muted, "[y/N]"))
	reply, err := s.input().ReadString('\n')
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
	switch {
	case p.Secret && text != standardInput:
		return fmt.Errorf("%s: a command line is no place for a secret; give %s to be asked for it, or to read it from standard input", p.Label(), standardInput)
	case !p.Stdin || text != standardInput || s.completing || s.checking:
		return p.Set(text)
	case p.Secret:
		return s.setSecret(p)
	case s.typed != nil:
		return fmt.Errorf("%s: standard input was read for another value already", p.Label())
	}
	content, err := io.ReadAll(s.input())
	if err != nil {
		return fmt.Errorf("%s: read standard input: %w", p.Label(), err)
	}
	return p.Set(string(content))
}

// setSecret asks a person for the parameter without showing what they
// type, and takes a script's from standard input. The end of a single
// line is not part of it; that of several is, as a key needs.
func (s *session) setSecret(p *op.Param) error {
	read := io.ReadAll
	if s.HideTyping != nil {
		show, err := s.HideTyping()
		if err != nil {
			return fmt.Errorf("%s: %w", p.Label(), err)
		}
		defer show()
		fmt.Fprint(s.Err, s.Err.paint(heading, "Enter the "+strings.ReplaceAll(p.Name, "-", " ")+":")+" ")
		read = func(io.Reader) ([]byte, error) {
			line, err := s.input().ReadBytes('\n')
			if errors.Is(err, io.EOF) {
				err = nil
			}
			return line, err
		}
	}
	secret, err := read(s.input())
	if err != nil {
		return fmt.Errorf("%s: read standard input: %w", p.Label(), err)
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
