package session

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/secret"
	"github.com/stubbedev/lys/agents/model"
	"github.com/stubbedev/lys/agents/model/modeltest"
	"github.com/stubbedev/lys/agents/tool"
	"github.com/stubbedev/lys/agents/tool/shell"
)

// asksFor is a tool that has the user type a password.
func asksFor(h **harness) tool.Tool {
	return does("ask", false, 0, func(string) run {
		return func(ctx context.Context, _ func(string)) (tool.Output, error) {
			a, err := (*h).host.AskSecret(ctx, agentsapi.Secret{Command: "sudo ls", Dir: "/lys", Prompt: "Password:"})
			return tool.Output{Text: fmt.Sprint(len(a.Password), " ", a.Reply)}, err
		}
	})
}

func gives(p agentsapi.Password) agentsapi.SecretAnswer {
	return agentsapi.SecretAnswer{Reply: agentsapi.SecretGiven, Password: p}
}

func TestAPasswordIsAnsweredOnceByAnyone(t *testing.T) {
	var h *harness
	with(t, modeltest.New(modeltest.Use(use("a", "ask", "")), modeltest.Use(use("b", "ask", "")), modeltest.Say("ok")), []tool.Tool{asksFor(&h)}, func(t *testing.T, got *harness) {
		h = got
		run := h.prompt("go")
		synctest.Wait()
		one := h.view().Secrets[0]
		if want := (agentsapi.Secret{ID: one.ID, Command: "sudo ls", Dir: "/lys", Prompt: "Password:"}); one != want {
			t.Errorf("asked %+v", one)
		}
		answer := func(a agentsapi.AnswerSecret) error {
			a.Session = h.id
			_, err := h.AnswerSecret(t.Context(), a)
			return err
		}
		if err := answer(agentsapi.AnswerSecret{Ask: one.ID, Answer: gives("a\nb")}); !errors.Is(err, agentsapi.ErrInvalid) {
			t.Errorf("two lines: %v", err)
		}
		if _, err := h.AnswerForm(t.Context(), agentsapi.AnswerForm{Session: h.id, Ask: one.ID, Dismissed: true}); !errors.Is(err, agentsapi.ErrInvalid) {
			t.Errorf("answered as a form: %v", err)
		}
		if err := answer(agentsapi.AnswerSecret{Ask: one.ID, Answer: gives("hunter2")}); err != nil {
			t.Error(err)
		}
		synctest.Wait()
		if err := answer(agentsapi.AnswerSecret{Ask: one.ID, Answer: gives("again")}); !errors.Is(err, agentsapi.ErrAnswered) {
			t.Errorf("a second answer: %v", err)
		}
		if err := answer(agentsapi.AnswerSecret{Ask: h.view().Secrets[0].ID, Answer: agentsapi.SecretAnswer{Reply: agentsapi.SecretSkipped}}); err != nil {
			t.Error(err)
		}
		h.outcome(run)
		v := h.view()
		if a, b := v.Messages[2].Parts[0].(agentsapi.Result).Text, v.Messages[4].Parts[0].(agentsapi.Result).Text; a != "7 given" || b != "0 skipped" || len(v.Secrets) != 0 {
			t.Errorf("answered %q and %q", a, b)
		}
	})
}

func TestNobodyIsAskedForAPassword(t *testing.T) {
	for name, tc := range map[string]struct {
		prepare func(h *harness)
		during  func(h *harness)
		want    string
	}{
		"an unattended session": {func(h *harness) { h.session.Unattended = true }, func(*harness) {}, "a=failed"},
		"a turn that is stopped": {func(*harness) {}, func(h *harness) {
			if _, err := h.Cancel(h.t.Context(), h.id); err != nil {
				h.t.Error(err)
			}
		}, "a=cancelled"},
	} {
		t.Run(name, func(t *testing.T) {
			var h *harness
			with(t, modeltest.New(modeltest.Use(use("a", "ask", "")), modeltest.Say("ok")), []tool.Tool{asksFor(&h)}, func(t *testing.T, got *harness) {
				h = got
				tc.prepare(h)
				run := h.prompt("go")
				synctest.Wait()
				tc.during(h)
				h.outcome(run)
				v := h.view()
				if len(v.Secrets) != 0 || !strings.Contains(shown(v.Messages), tc.want) {
					t.Errorf("%d wait, %s", len(v.Secrets), shown(v.Messages))
				}
			})
		})
	}
}

// TestAPasswordReachesNothingButItsProgram has a program that shows the
// password it was given, and looks for it wherever the service has something.
func TestAPasswordReachesNothingButItsProgram(t *testing.T) {
	const password = "correct horse battery"
	command, err := json.Marshal(`printf 'Password: '; stty -echo; read a; stty echo; echo; echo "said $a"; echo "$a" >../given; read b; echo "$a $b" >&2`)
	if err != nil {
		t.Fatal(err)
	}
	h := &harness{t: t, dir: t.TempDir(), session: agentsapi.NewSession{Title: "Named"}, approvals: agentsapi.ApproveAll}
	h.kit = shell.Kit(homeIn(h.dir), time.Now)
	h.model = modeltest.New(
		modeltest.Use(use("a", "shell", `{"command":`+string(command)+`,"in_terminal":true}`)),
		modeltest.Use(use("b", "type", `{"job":"job-1","text":"bye\n"}`)),
		modeltest.Say("ok"), modeltest.Say("again"),
	)
	h.small = modeltest.Func(func(int, model.Request) modeltest.Answer { return modeltest.Say("in short") })
	h.Service = h.open(t, h.dir, models{large: h.model, small: h.small})

	var told strings.Builder
	followed := make(chan error, 1)
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	secrets := make(chan agentsapi.Secret, 10)
	id := h.start()
	following := make(chan struct{})
	go func() {
		followed <- h.Follow(ctx, agentsapi.Follow{Topic: agentsapi.TopicOf(id)}, func(e agentsapi.Event) error {
			switch what := e.What.(type) {
			case agentsapi.Following:
				close(following)
			case agentsapi.SecretAsked:
				secrets <- what.Secret
			}
			data, err := json.Marshal(e)
			told.Write(data)
			return err
		})
	}()
	<-following
	run := h.prompt("go")
	asked := <-secrets
	if _, err := h.AnswerSecret(t.Context(), agentsapi.AnswerSecret{Session: id, Ask: asked.ID, Answer: gives(password)}); err != nil {
		t.Fatal(err)
	}
	if o := h.outcome(run); o.Error != nil {
		t.Fatal(o.Error)
	}
	h.outcome(h.prompt("and now?"))
	stop()
	if err := <-followed; !errors.Is(err, context.Canceled) {
		t.Error(err)
	}

	given := filepath.Join(h.dir, "given")
	if got, err := os.ReadFile(given); err != nil || string(got) != password+"\n" {
		t.Errorf("the program was given %q, %v", got, err)
	}
	places := map[string]string{"the events": told.String(), "the log": h.logged.String()}
	for name, what := range map[string]any{"the requests to the model": h.model.Requests(), "those to the small one": h.small.Requests(), "the session": h.view()} {
		data, err := json.Marshal(what)
		if err != nil {
			t.Fatal(err)
		}
		places[name] = string(data)
	}
	if err := filepath.WalkDir(h.dir, func(path string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case path == given || !d.Type().IsRegular():
			return nil
		}
		data, err := os.ReadFile(path)
		places[path] = string(data)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if _, ok := places[filepath.Join(h.dir, "agents.db")]; !ok {
		t.Fatal("the store was not looked at")
	}
	for name, text := range places {
		if strings.Contains(text, password) {
			t.Errorf("%s has the password", name)
		}
	}
	if !strings.Contains(places["the requests to the model"], "said "+secret.LeftOut) {
		t.Errorf("the model did not read what the program wrote: %s", places["the requests to the model"])
	}
}
