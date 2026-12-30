package shell

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/process"
	"github.com/stubbedev/lys/agents/internal/secret"
)

const password = "correct horse battery"

// wanted is a secret that the user was asked for, and what they answer.
type wanted struct {
	agentsapi.Secret
	ctx    context.Context
	answer chan typed
}

func (h *host) AskSecret(ctx context.Context, s agentsapi.Secret) (agentsapi.Password, bool, error) {
	a := wanted{s, ctx, make(chan typed, 1)}
	h.secrets <- a
	select {
	case <-ctx.Done():
		return "", false, context.Cause(ctx)
	case t := <-a.answer:
		return t.password, t.answered, t.err
	}
}

// read is what the job wrote from now on, up to and with what.
func (s *session) read(job, what string) string {
	s.Helper()
	var all strings.Builder
	for !strings.Contains(all.String(), what) {
		out, err := s.call(s.Context(), "jobs", args{"action": "read", "job": job})
		if err != nil || s.Context().Err() != nil {
			s.Fatalf("%q before it wrote %q: %v", all.String(), what, err)
		}
		all.WriteString(out.Text)
		time.Sleep(time.Millisecond)
	}
	return all.String()
}

func (s *session) types(a args) string {
	s.Helper()
	out, err := s.call(s.Context(), typeName, a)
	if err != nil {
		s.Fatalf("typing %v: %v", a, err)
	}
	return out.Text
}

func TestTypingIntoAProgram(t *testing.T) {
	t.Parallel()
	s := open(t)
	out, err := s.call(t.Context(), "shell", args{"command": `printf 'Name? '; read a; echo "hello $a"; read b; exit 4`, "in_terminal": true})
	if err != nil || out.Text != "Name? \n[It runs on a terminal, as job-1. You are told when it ends.]" || out.Detail.Job != "job-1" {
		t.Fatalf("%+v, %v", out, err)
	}
	if got := s.types(args{"job": "job-1", "text": "wørld\n"}); !strings.Contains(got, "hello wørld") {
		t.Errorf("it wrote %q", got)
	}
	s.types(args{"job": "job-1", "keys": []string{"enter"}})
	if note := <-s.host.notes; !strings.Contains(note, "ended with exit status 4") {
		t.Errorf("noted %q", note)
	}
	if _, err := s.call(t.Context(), typeName, args{"job": "job-1", "text": "more"}); err == nil || err.Error() != "job-1 has ended" {
		t.Errorf("typing after the end: %v", err)
	}
}

func TestACommandOnATerminalThatEndsIsNoJob(t *testing.T) {
	t.Parallel()
	s := open(t)
	out, err := s.call(t.Context(), "shell", args{"command": `cd /; tty >/dev/null && echo "$GIT_TERMINAL_PROMPT"`, "in_terminal": true})
	if err != nil || out.Text != "1\n[The directory is now /.]" || out.Detail.Job != "" {
		t.Errorf("%+v, %v", out, err)
	}
	s.runs(`tty >/dev/null || echo "$GIT_TERMINAL_PROMPT"`, "0")
}

func TestKeys(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		args  typeArgs
		typed string
		shown string
		err   string
	}{
		{args: typeArgs{Text: "yes"}, typed: "yes", shown: "“yes”"},
		{args: typeArgs{Text: "a\r\n\nb", Keys: []string{"enter"}}, typed: "a\r\rb\r", shown: "“a” [enter] [enter] “b” [enter]"},
		{args: typeArgs{Keys: []string{"ctrl-c", "up", "page-down", "delete"}}, typed: "\x03\x1b[A\x1b[6~\x1b[3~", shown: "[ctrl-c] [up] [page-down] [delete]"},
		{args: typeArgs{}, err: "there is nothing to type"},
		{args: typeArgs{Text: "a\x1b[A"}, err: "the text holds control characters; press keys for those"},
		{args: typeArgs{Text: "a\xff"}, err: "the text holds control characters; press keys for those"},
		{args: typeArgs{Keys: []string{"ctrl-"}}, err: `there is no key "ctrl-"`},
		{args: typeArgs{Keys: []string{"ctrl-["}}, err: `there is no key "ctrl-["`},
		{args: typeArgs{Keys: []string{"Enter"}}, err: `there is no key "Enter"`},
		{args: typeArgs{Text: strings.Repeat("a", agentsapi.MaxTyped+1)}, err: "4000 bytes are typed at once at most"},
	} {
		typed, shown, err := tc.args.pressed()
		if string(typed) != tc.typed || shown != tc.shown || (err == nil) != (tc.err == "") || err != nil && err.Error() != tc.err {
			t.Errorf("%+v types %q, shown as %q, %v", tc.args, typed, shown, err)
		}
	}
}

func TestTypingIsAllowedAsTheCommandIs(t *testing.T) {
	t.Parallel()
	s := open(t)
	for i, tc := range []struct {
		command string
		each    bool
	}{{"cat", false}, {"sh -c 'cat'", true}} {
		found, err := s.tools.Find("shell")
		if err != nil {
			t.Fatal(err)
		}
		plan, err := found.Plan(t.Context(), encoded(t, args{"command": tc.command, "in_terminal": true, "run_in_background": true}))
		if err != nil {
			t.Fatal(err)
		}
		out, err := plan.Run(t.Context(), nil)
		if err != nil {
			t.Fatal(err)
		}
		found, err = s.tools.Find(typeName)
		if err != nil {
			t.Fatal(err)
		}
		typing, err := found.Plan(t.Context(), encoded(t, args{"job": out.Detail.Job, "text": "a"}))
		if err != nil {
			t.Fatal(err)
		}
		last := len(typing.Claims) - 1
		if last != len(plan.Claims) || last < 1 {
			t.Fatalf("%d: typing claims %+v, the command %+v", i, typing.Claims, plan.Claims)
		}
		for n, c := range plan.Claims {
			if typing.Claims[n].Rule != c.Rule || typing.Claims[n].EachTime != c.EachTime || c.EachTime != tc.each {
				t.Errorf("%d: typing claims %+v, the command %+v", i, typing.Claims[n], c)
			}
		}
		if own := typing.Claims[last]; own.Rule != exactly(typeName, tc.command, s.root) || own.Allows == "" {
			t.Errorf("%d: typing itself claims %+v", i, own)
		}
		if !strings.Contains(typing.Action, "“a”") || !strings.Contains(typing.Action, tc.command) {
			t.Errorf("%d: the user reads %q", i, typing.Action)
		}
	}
}

func TestWhatHasNoTerminalIsNotTypedInto(t *testing.T) {
	t.Parallel()
	s := open(t)
	if _, err := s.call(t.Context(), "shell", args{"command": "sleep 1000", "run_in_background": true}); err != nil {
		t.Fatal(err)
	}
	for _, a := range []args{{"job": "job-1", "text": "a"}, {"job": "job-2", "text": "a"}, {"text": "a"}} {
		if out, err := s.call(t.Context(), typeName, a); err == nil {
			t.Errorf("%v gives %q", a, out.Text)
		}
	}
}

// asking is a program that asks for a password twice, and shows both, as a bad
// one would.
const asking = `printf 'Password: '; stty -echo; read a; stty echo; echo; echo "wrong: $a"; printf 'Again: '; stty -echo; read a; stty echo; echo; echo "said $a"; read last`

func TestThePasswordGoesToTheProgramAlone(t *testing.T) {
	t.Parallel()
	s := open(t)
	if _, err := s.call(t.Context(), "shell", args{"command": asking, "in_terminal": true, "run_in_background": true}); err != nil {
		t.Fatal(err)
	}
	first := <-s.host.secrets
	if first.Command != asking || first.Dir != s.root || first.Prompt != "Password:" {
		t.Errorf("asked %+v", first.Secret)
	}
	if got := s.read("job-1", "which the user was asked to type"); !strings.Contains(got, "Password:") {
		t.Errorf("the model reads %q", got)
	}
	for _, a := range []args{{"job": "job-1", "text": "guess\n"}, {"job": "job-1", "keys": []string{"ctrl-c"}}} {
		if out, err := s.call(t.Context(), typeName, a); !errors.Is(err, process.ErrHidden) {
			t.Errorf("the model types %v: %q, %v", a, out.Text, err)
		}
	}
	first.answer <- typed{password: password, answered: true}
	second := <-s.host.secrets
	if second.Prompt != "Again:" {
		t.Errorf("asked %+v", second.Secret)
	}
	second.answer <- typed{password: password, answered: true}
	got := s.read("job-1", "said ")
	if !strings.Contains(got, "wrong: "+secret.LeftOut) || !strings.Contains(got, "said "+secret.LeftOut) || strings.Contains(got, "guess") {
		t.Errorf("the model reads %q", got)
	}
	got += s.types(args{"job": "job-1", "text": "bye\n"})
	got += <-s.host.notes
	if strings.Contains(got, password) {
		t.Errorf("the model reads the password: %q", got)
	}
}

func TestThePasswordIsInNoFileOfALongOutput(t *testing.T) {
	t.Parallel()
	s := open(t)
	command := `stty -echo; printf 'Password: '; read a; stty echo; i=0; while [ $i -lt 9000 ]; do echo "$i $a"; i=$((i+1)); done`
	done := make(chan string, 1)
	go func() {
		out, err := s.call(t.Context(), "shell", args{"command": command, "in_terminal": true})
		if err != nil {
			t.Error(err)
		}
		done <- out.Text
	}()
	(<-s.host.secrets).answer <- typed{password: password, answered: true}
	text := <-done
	logs, err := filepath.Glob(filepath.Join(s.scratch, "*.log"))
	if err != nil || len(logs) != 1 {
		t.Fatalf("the logs are %v, %v", logs, err)
	}
	data := string(must(os.ReadFile(logs[0])))
	if !strings.Contains(data, "8999 "+secret.LeftOut) || strings.Contains(data+text+s.live.String(), password) {
		t.Errorf("the password is left in %d bytes, or the output is not whole", len(data))
	}
}

func TestAPasswordThatNobodyGives(t *testing.T) {
	t.Parallel()
	for name, answer := range map[string]typed{"dismissed": {}, "nobody there": {err: errors.New("nobody is there to answer")}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := open(t)
			go func() { (<-s.host.secrets).answer <- answer }()
			out, err := s.call(t.Context(), "shell", args{"command": `stty -echo; printf 'Password: '; read a; echo no`, "in_terminal": true})
			if err != nil || !strings.Contains(out.Text, "which the user did not type") {
				t.Fatalf("%q, %v", out.Text, err)
			}
			if _, err := s.call(t.Context(), typeName, args{"job": "job-1", "text": "guess\n"}); !errors.Is(err, process.ErrHidden) {
				t.Errorf("the model types: %v", err)
			}
			if err := s.tools.StopJob("job-1"); err != nil {
				t.Error(err)
			}
			if len(s.host.secrets) != 0 {
				t.Error("the user is asked again")
			}
		})
	}
}

func TestAQuestionIsWithdrawnWithItsReason(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct{ command, then string }{
		"the program shows again": {`stty -echo; until [ -e go ]; do sleep 0.01; done; stty echo; echo on; read a`, "touch go"},
		"the program ends":        {`stty -echo; until [ -e go ]; do sleep 0.01; done`, "touch go"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := open(t)
			if _, err := s.call(t.Context(), "shell", args{"command": tc.command, "in_terminal": true, "run_in_background": true}); err != nil {
				t.Fatal(err)
			}
			one := <-s.host.secrets
			s.runs(tc.then, "It ended well and wrote nothing.")
			<-one.ctx.Done()
		})
	}
	t.Run("the session ends", func(t *testing.T) {
		t.Parallel()
		s := open(t)
		if _, err := s.call(t.Context(), "shell", args{"command": `stty -echo; read a`, "in_terminal": true, "run_in_background": true}); err != nil {
			t.Fatal(err)
		}
		one := <-s.host.secrets
		if err := s.tools.Close(); err != nil {
			t.Error(err)
		}
		if one.ctx.Err() == nil {
			t.Error("the question outlives the session")
		}
	})
}

func TestEveryKeyIsNamed(t *testing.T) {
	t.Parallel()
	found, err := open(t).tools.Find(typeName)
	if err != nil {
		t.Fatal(err)
	}
	schema := fmt.Sprint(found.Spec().Schema)
	names := make([]string, 0, len(keys))
	for name := range keys {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		if !strings.Contains(schema, name) {
			t.Errorf("the model is not told of the key %s", name)
		}
	}
}
