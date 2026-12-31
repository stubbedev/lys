package session

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/approval"
	"github.com/stubbedev/lys/agents/checkpoint"
	"github.com/stubbedev/lys/agents/hook"
	"github.com/stubbedev/lys/agents/internal/steer"
	"github.com/stubbedev/lys/agents/library"
	"github.com/stubbedev/lys/agents/model"
	"github.com/stubbedev/lys/agents/model/modeltest"
	"github.com/stubbedev/lys/agents/store"
	"github.com/stubbedev/lys/agents/tool"
	"github.com/stubbedev/lys/agents/tool/mcpserver"
	"github.com/stubbedev/lys/agents/tool/peer"
	"github.com/stubbedev/lys/agents/tool/subagent"
	"github.com/stubbedev/lys/agents/trust"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/config/configtest"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/xdg"
)

var (
	large = agentsapi.ModelRef{Provider: "p", Model: "large"}
	small = agentsapi.ModelRef{Provider: "p", Model: "small"}
)

type models map[agentsapi.ModelRef]*modeltest.Model

func (m models) List() []agentsapi.Model {
	return []agentsapi.Model{{Ref: large, Default: true, Efforts: []agentsapi.Effort{agentsapi.EffortLow, agentsapi.EffortHigh}}, {Ref: small}}
}

// chosen are models of which the user chose the small one.
type chosen struct{ models }

func (c chosen) List() []agentsapi.Model {
	all := c.models.List()
	for i := range all {
		all[i].Small = all[i].Ref == small
	}
	return all
}

func (m models) Open(ref agentsapi.ModelRef) (model.Client, error) { return m[ref], nil }

// judge asks about every call that claims more than to read.
type judge struct{}

func (judge) Forget(agentsapi.WorkspaceID) {}

func (judge) Allow(ctx context.Context, call approval.Call, ask approval.Ask) error {
	if !slices.ContainsFunc(call.Plan.Claims, func(c tool.Claim) bool { return c.Effect != op.Read }) {
		return nil
	}
	switch d, err := ask(ctx, agentsapi.Approval{Call: call.ID, Tool: call.Tool, Action: call.Plan.Action, Always: []agentsapi.Grant{{Rule: call.Tool, Says: call.Tool}}}); {
	case err != nil:
		return err
	case d == agentsapi.Deny:
		return fmt.Errorf("the user %w it", approval.ErrDenied)
	}
	return nil
}

type fake struct {
	spec tool.Spec
	plan func(ctx context.Context, args string) (tool.Plan, error)
}

func (f fake) Spec() tool.Spec { return f.spec }

func (f fake) Plan(ctx context.Context, args json.RawMessage) (tool.Plan, error) {
	return f.plan(ctx, string(args))
}

type run func(ctx context.Context, live func(string)) (tool.Output, error)

func does(name string, parallel bool, claims int, do func(args string) run) tool.Tool {
	return fake{tool.Spec{Name: name, Parallel: parallel, Repeatable: parallel}, func(_ context.Context, args string) (tool.Plan, error) {
		return tool.Plan{Action: name + args, Claims: make([]tool.Claim, claims), Run: do(args)}, nil
	}}
}

func says(text string) run {
	return func(context.Context, func(string)) (tool.Output, error) { return tool.Output{Text: text}, nil }
}

// waits runs until it is cancelled or d has passed.
func waits(d time.Duration, text string) run {
	return func(ctx context.Context, _ func(string)) (tool.Output, error) {
		select {
		case <-ctx.Done():
			return tool.Output{Text: "partly"}, ctx.Err()
		case <-time.After(d):
			return tool.Output{Text: text}, nil
		}
	}
}

func echo() tool.Tool {
	return does("echo", true, 0, func(args string) run { return says("echo " + args) })
}

type harness struct {
	*Service
	t       *testing.T
	dir     string
	crashed string
	model   *modeltest.Model
	id      agentsapi.SessionID
	tools   []tool.Tool
	served  []tool.Prompts
	place   tool.Place
	host    tool.Host
	session agentsapi.NewSession
	runs    int
	ids     atomic.Int64
	// leads gives the sessions the tools that start others, and makes one that
	// writes the file "made" where they work.
	leads, makes bool
	// tells gives them the tool that tells others something.
	tells bool
	// judge judges the calls when it is not nil, in place of the one that asks.
	judge Judge
	// approvals is when a new session asks, "" for by the rules.
	approvals agentsapi.Approvals
	defaults  Defaults
	small     *modeltest.Model
	// kit makes the tools when it is not nil, in place of all others.
	kit tool.Kit
	// logged is what the service logged.
	logged logged
	// settings are the configuration of the user.
	settings atomic.Pointer[config.Service]
}

// own is what the settings name as they are now.
func (h *harness) own() trust.Own {
	return trust.Own{
		Hooks:   func() ([]config.AgentHook, error) { return hook.OwnOf(h.settings.Load())() },
		Servers: mcpserver.OwnOf(h.settings.Load()),
	}
}

type logged struct {
	mu   sync.Mutex
	text strings.Builder
}

func (l *logged) add(format string, args ...any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	fmt.Fprintf(&l.text, format+"\n", args...)
}

func (l *logged) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.text.String()
}

// homeIn is a user whose home folder is in dir.
func homeIn(dir string) xdg.Env {
	return func(name string) string { return map[string]string{"HOME": filepath.Join(dir, "home")}[name] }
}

// Allow implements Judge.
func (h *harness) Allow(ctx context.Context, call approval.Call, ask approval.Ask) error {
	if h.judge != nil {
		return h.judge.Allow(ctx, call, ask)
	}
	return judge{}.Allow(ctx, call, ask)
}

func (h *harness) newID() string { return fmt.Sprintf("id%04d", h.ids.Add(1)) }

// Forget implements Judge.
func (h *harness) Forget(id agentsapi.WorkspaceID) {
	if h.judge != nil {
		h.judge.Forget(id)
	}
}

// open begins a service over the database in dir.
func (h *harness) open(t *testing.T, dir string, scripted Models) *Service {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, "work"), 0o700); err != nil {
		t.Fatal(err)
	}
	db, err := store.Open(filepath.Join(dir, "agents.db"))
	if err != nil {
		t.Fatal(err)
	}
	h.settings.CompareAndSwap(nil, configtest.Main(t, ""))
	own := h.own()
	s, err := Open(t.Context(), Deps{
		Store: db, Models: scripted, Judge: h, Library: library.New(homeIn(dir)),
		Defaults: func() Defaults {
			d := h.defaults
			d.Approvals = cmp.Or(h.approvals, agentsapi.ApproveByRules)
			return d
		},
		Kit: func(ctx context.Context, place tool.Place) (tool.Set, error) {
			if h.kit != nil {
				return h.kit(ctx, place)
			}
			tools := slices.Clone(h.tools)
			if h.makes {
				tools = append(tools, does("make", true, 0, func(string) run {
					return func(context.Context, func(string)) (tool.Output, error) {
						return tool.Output{}, os.WriteFile(filepath.Join(place.Root, "made"), nil, 0o600)
					}
				}))
			}
			if h.tells {
				told, err := peer.Kit()(ctx, place)
				if err != nil {
					return told, err
				}
				tools = append(tools, told.Tools...)
			}
			if h.leads {
				led, err := subagent.Kit(library.New(homeIn(dir)))(ctx, place)
				return tool.Set{Tools: append(tools, led.Tools...)}, err
			}
			h.place, h.host = place, place.Host
			return tool.Set{Tools: tools, Prompts: h.served}, nil
		},
		Instructions: func(_ context.Context, in Where, _ bool) ([]string, error) {
			return []string{"work in " + filepath.Base(in.Root)}, nil
		},
		Hooks: hook.New(own.Hooks),
		Brought: func(root string, environ []string) ([]steer.Brought, error) {
			return trust.Brought(homeIn(dir), own, root, environ)
		},
		Environ:     []string{"PATH=" + os.Getenv("PATH")},
		Checkpoints: filepath.Join(dir, "kept"), Home: filepath.Join(dir, "home"), MostKept: MostKept,
		Scratch: filepath.Join(dir, "scratch"), Now: time.Now, Logf: func(format string, args ...any) {
			t.Logf(format, args...)
			h.logged.add(format, args...)
		},
		NewID: h.newID,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := errors.Join(s.Close(), db.Close()); err != nil {
			t.Error(err)
		}
	})
	return s
}

// with runs a test in a bubble of time, against a scripted model.
func with(t *testing.T, m *modeltest.Model, tools []tool.Tool, test func(t *testing.T, h *harness)) {
	t.Helper()
	dir, crashed := t.TempDir(), t.TempDir()
	synctest.Test(t, func(t *testing.T) {
		h := &harness{t: t, dir: dir, crashed: crashed, model: m, tools: tools, session: agentsapi.NewSession{Title: "Named"}}
		h.small = modeltest.Func(func(int, model.Request) modeltest.Answer { return modeltest.Say("in short") })
		h.Service = h.open(t, dir, models{large: m, small: h.small})
		test(t, h)
	})
}

func (h *harness) start() agentsapi.SessionID {
	h.t.Helper()
	if h.id == "" {
		w, err := h.OpenWorkspace(h.t.Context(), agentsapi.OpenWorkspace{Root: filepath.Join(h.dir, "work")})
		if err != nil {
			h.t.Fatal(err)
		}
		h.session.Workspace, h.session.Small = w.ID, small
		s, err := h.CreateSession(h.t.Context(), h.session)
		if err != nil {
			h.t.Fatal(err)
		}
		h.id = s.ID
	}
	return h.id
}

func (h *harness) prompt(text string) agentsapi.RunID {
	h.t.Helper()
	h.runs++
	run := agentsapi.RunID(fmt.Sprintf("run%d", h.runs))
	if a, err := h.Prompt(h.t.Context(), agentsapi.Prompt{Session: h.start(), Text: text, Run: run}); err != nil || a.Run != run {
		h.t.Fatalf("prompt %q: %+v, %v", text, a, err)
	}
	return run
}

func (h *harness) view() agentsapi.View {
	h.t.Helper()
	v, err := h.Snapshot(h.t.Context(), h.start())
	if err != nil {
		h.t.Fatal(err)
	}
	return v
}

// outcome waits until the turn has ended.
func (h *harness) outcome(run agentsapi.RunID) agentsapi.Outcome {
	h.t.Helper()
	enough := errors.New("enough")
	var v agentsapi.View
	var got agentsapi.Outcome
	if err := agentsapi.Keep(h.t.Context(), h, h.start(), &v, func(agentsapi.What) error {
		if o, ok := v.Outcome(run); ok {
			got = o
			return enough
		}
		return nil
	}); !errors.Is(err, enough) {
		h.t.Fatal(err)
	}
	return got
}

func (h *harness) ask(text string) agentsapi.Outcome {
	h.t.Helper()
	return h.outcome(h.prompt(text))
}

func use(id, name, args string) agentsapi.Call {
	return agentsapi.Call{ID: agentsapi.CallID(id), Tool: name, Args: args}
}

// shown is a session in short.
func shown(messages []agentsapi.Message) string {
	var out []string
	for _, m := range messages {
		var parts []string
		for _, p := range m.Parts {
			switch p := p.(type) {
			case agentsapi.Text:
				parts = append(parts, p.Text)
			case agentsapi.Call:
				call := "+" + string(p.ID)
				if p.Incomplete {
					call += "?"
				}
				parts = append(parts, call)
			case agentsapi.Result:
				parts = append(parts, fmt.Sprintf("%s=%s", p.Call, p.Status))
			case agentsapi.File:
				parts = append(parts, p.Name)
			case agentsapi.Ran:
				parts = append(parts, "$"+p.Command)
			}
		}
		line := fmt.Sprintf("%s:%s", m.Kind, strings.Join(parts, ","))
		if m.Finish != nil && m.Finish.Reason != agentsapi.StopDone && m.Finish.Reason != agentsapi.StopTools {
			line += "/" + string(m.Finish.Reason)
		}
		out = append(out, line)
	}
	return strings.Join(out, " | ")
}

func (h *harness) shows(want string) {
	h.t.Helper()
	if got := shown(h.view().Messages); got != want {
		h.t.Errorf("the session shows\n%s\nwant\n%s", got, want)
	}
}

func TestATurnRunsItsToolsUntilTheModelIsDone(t *testing.T) {
	usage := agentsapi.Usage{Input: 10, Output: 5}
	first := modeltest.Use(use("a", "echo", `1`), use("b", "gone", `{}`), use("c", "broken", ``), use("d", "faulty", `{}`))
	first.Parts = append(agentsapi.Parts{agentsapi.Reasoning{Text: "hm"}, agentsapi.Text{Text: "Looking"}}, first.Parts...)
	first.Usage = usage
	last := modeltest.Say("Done.")
	last.Usage = usage
	m := modeltest.New(first, last)
	m.Tells.Price = &agentsapi.Price{Input: agentsapi.Dollar}
	tools := []tool.Tool{
		echo(),
		fake{tool.Spec{Name: "broken"}, func(_ context.Context, args string) (tool.Plan, error) {
			return tool.Plan{}, fmt.Errorf("bad %s", args)
		}},
		does("faulty", false, 0, func(string) run {
			return func(context.Context, func(string)) (tool.Output, error) { panic("oh") }
		}),
	}
	with(t, m, tools, func(t *testing.T, h *harness) {
		o := h.ask("go")
		if o.Text != "Done." || o.Error != nil || o.Cancelled || o.Usage != usage.Plus(usage) || o.Cost != 20_000 {
			t.Errorf("ended as %+v", o)
		}
		v := h.view()
		results := map[agentsapi.CallID]agentsapi.Result{}
		for _, p := range v.Messages[2].Parts {
			r := p.(agentsapi.Result)
			results[r.Call] = r
		}
		for id, want := range map[agentsapi.CallID]struct {
			status agentsapi.Status
			text   string
		}{
			"a": {agentsapi.StatusOK, "echo 1"}, "b": {agentsapi.StatusFailed, `There is no tool "gone"; the tools are echo, broken, faulty`},
			"c": {agentsapi.StatusFailed, "Bad {}"}, "d": {agentsapi.StatusFailed, "This failed by a fault of the tool itself."},
		} {
			if r := results[id]; r.Status != want.status || r.Text != want.text {
				t.Errorf("%s gave %+v, want %+v", id, r, want)
			}
		}
		if v.Turn != nil || v.Messages[3].ID != o.Message || v.Session.Usage != o.Usage || v.Session.Cost != o.Cost || v.Session.Context != usage.Context() {
			t.Errorf("the session ends as %+v", v.Session)
		}
		requests := h.model.Requests()
		if len(requests) != 2 || !reflect.DeepEqual(requests[0].System, []string{"work in work"}) || len(requests[0].Tools) != 3 || requests[1].Messages[1].Sent == nil {
			t.Errorf("asked %+v", requests)
		}
	})
}

func TestToolsRunBesideEachOtherOrInTheirOrder(t *testing.T) {
	var running, most atomic.Int32
	var order []string
	counts := func(d time.Duration) run {
		return func(ctx context.Context, live func(string)) (tool.Output, error) {
			most.Store(max(most.Load(), running.Add(1)))
			defer running.Add(-1)
			return waits(d, "ok")(ctx, live)
		}
	}
	var calls []agentsapi.Call
	for i := range 20 {
		calls = append(calls, use(fmt.Sprint("p", i), "beside", ""))
	}
	calls = append(calls, use("s1", "serial", "1"), use("s2", "serial", "2"))
	tools := []tool.Tool{
		does("beside", true, 0, func(string) run { return counts(time.Second) }),
		does("serial", false, 0, func(args string) run {
			return func(ctx context.Context, live func(string)) (tool.Output, error) {
				order = append(order, "begin"+args)
				defer func() { order = append(order, "end"+args) }()
				return waits(1500*time.Millisecond, "ok")(ctx, live)
			}
		}),
	}
	with(t, modeltest.New(modeltest.Use(calls...), modeltest.Say("ok")), tools, func(t *testing.T, h *harness) {
		began := time.Now()
		h.ask("go")
		if took := time.Since(began); took < 3*time.Second || took >= 4*time.Second || most.Load() != maxParallel || !slices.Equal(order, []string{"begin1", "end1", "begin2", "end2"}) {
			t.Errorf("took %v with %d at once, in order %v", took, most.Load(), order)
		}
	})
}

func TestAPromptDuringATurnJoinsItAtTheNextStep(t *testing.T) {
	m := modeltest.New(modeltest.Use(use("a", "slow", "")), modeltest.Say("first"), modeltest.Say("own"))
	tools := []tool.Tool{does("slow", true, 0, func(string) run { return waits(time.Minute, "ok") })}
	with(t, m, tools, func(t *testing.T, h *harness) {
		one := h.prompt("begin")
		synctest.Wait()
		own := h.prompt("alone")
		for _, text := range []string{"also", "and this"} {
			if a, err := h.Prompt(t.Context(), agentsapi.Prompt{Session: h.id, Text: text}); err != nil || a != (agentsapi.Accepted{Run: one, Queued: true}) {
				t.Errorf("%q is %+v, %v", text, a, err)
			}
		}
		if q := h.view().Queue; len(q) != 3 || q[0].Run != own || q[2].Text != "and this" {
			t.Errorf("queued %+v", q)
		}
		if a, err := h.Prompt(t.Context(), agentsapi.Prompt{Session: h.id, Text: "alone", Run: own}); err != nil || a != (agentsapi.Accepted{Run: own, Queued: true}) {
			t.Errorf("sent again it is %+v, %v", a, err)
		}
		if o := h.outcome(one); o.Text != "first" {
			t.Errorf("the first ends as %+v", o)
		}
		if o := h.outcome(own); o.Text != "own" {
			t.Errorf("the second ends as %+v", o)
		}
		h.shows("prompt:begin | answer:+a | results:a=ok | prompt:also\n\nand this | answer:first | prompt:alone | answer:own")
	})
}

func TestPromptsThatWereDroppedStayDropped(t *testing.T) {
	m := modeltest.New(modeltest.Use(use("a", "slow", "")), modeltest.Say("one"))
	tools := []tool.Tool{does("slow", true, 0, func(string) run { return waits(time.Minute, "ok") })}
	with(t, m, tools, func(t *testing.T, h *harness) {
		h.prompt("begin")
		synctest.Wait()
		file := agentsapi.File{Name: "a.txt", MIME: mediatype.Text, Data: []byte("x")}
		if _, err := h.Prompt(t.Context(), agentsapi.Prompt{Session: h.id, Text: "next", Files: []agentsapi.File{file}}); err != nil {
			t.Fatal(err)
		}
		dropped, err := h.Cancel(t.Context(), h.id)
		if err != nil || len(dropped) != 1 || !reflect.DeepEqual(dropped[0].Files, []agentsapi.File{file}) {
			t.Fatalf("dropped %+v, %v", dropped, err)
		}
		synctest.Wait()
		other := &harness{t: t, dir: h.dir, id: h.id, model: m, runs: 10}
		if err := os.CopyFS(h.crashed, os.DirFS(h.dir)); err != nil {
			t.Fatal(err)
		}
		other.Service = other.open(t, h.crashed, models{large: m})
		if v := other.view(); len(v.Queue) != 0 {
			t.Errorf("%+v waits though it was dropped", v.Queue)
		}
	})
}

func TestWhatWaitsIsNoMoreThanCanBeTakenBackAtOnce(t *testing.T) {
	large := agentsapi.File{Name: "a.txt", MIME: mediatype.Text, Data: bytes.Repeat([]byte("a"), agentsapi.MaxFile)}
	files := slices.Repeat([]agentsapi.File{large}, agentsapi.MaxFiles)
	for name, c := range map[string]struct {
		over    int
		refused bool
	}{"at the bound": {0, false}, "a byte above": {1, true}} {
		t.Run(name, func(t *testing.T) {
			m := modeltest.New(modeltest.Use(use("a", "slow", "")), modeltest.Say("one"))
			tools := []tool.Tool{does("slow", true, 0, func(string) run { return waits(time.Minute, "ok") })}
			with(t, m, tools, func(t *testing.T, h *harness) {
				h.prompt("begin")
				synctest.Wait()
				if _, err := h.Prompt(t.Context(), agentsapi.Prompt{Session: h.id, Files: files}); err != nil {
					t.Fatal(err)
				}
				size := func(w agentsapi.Waiting) int {
					n, err := w.Size()
					if err != nil {
						t.Fatal(err)
					}
					return n
				}
				last := h.view().Queue[0].Order
				left := agentsapi.MaxWaiting - size(agentsapi.Waiting{Order: last, Files: files}) - size(agentsapi.Waiting{Order: last + 1})
				_, err := h.Prompt(t.Context(), agentsapi.Prompt{Session: h.id, Text: strings.Repeat("b", left+c.over)})
				if e, ok := errors.AsType[*agentsapi.Error](err); ok != c.refused || (ok && e.Code != agentsapi.CodeInvalid) || (!ok && err != nil) {
					t.Fatalf("it is answered %v", err)
				}
				want := 2
				if c.refused {
					want = 1
				}
				if dropped, err := h.ClearQueue(t.Context(), h.id); err != nil || len(dropped) != want || len(dropped[0].Files) != len(files) {
					t.Errorf("%d come back, %v", len(dropped), err)
				}
			})
		})
	}
}

func TestASessionOpensHoweverMuchIsAttached(t *testing.T) {
	const above, inEach = 96 << 20, 2
	with(t, modeltest.Func(func(int, model.Request) modeltest.Answer { return modeltest.Say("ok") }), nil, func(t *testing.T, h *harness) {
		picture := agentsapi.File{Name: "a.png", MIME: mediatype.PNG, Data: bytes.Repeat([]byte{7}, agentsapi.MaxFile)}
		files := slices.Repeat([]agentsapi.File{picture}, inEach)
		h.start()
		for said := 0; said <= above; said += inEach * agentsapi.MaxFile {
			m := store.Message{Kind: agentsapi.KindPrompt, Created: time.Now()}
			for _, f := range files {
				m.Parts = append(m.Parts, f)
			}
			if _, err := h.deps.Store.AddMessage(t.Context(), h.id, m); err != nil {
				t.Fatal(err)
			}
		}
		opened := h.open(t, h.dir, models{large: h.model, small: h.model})
		v, err := opened.Snapshot(t.Context(), h.id)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := opened.Prompt(t.Context(), agentsapi.Prompt{Session: h.id, Files: files}); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		later, err := opened.Snapshot(t.Context(), h.id)
		if err != nil || len(later.Messages) != len(v.Messages)+2 {
			t.Fatalf("%d messages after %d, %v", len(later.Messages), len(v.Messages), err)
		}
		if sent, err := json.Marshal(later); err != nil || len(sent) > 1<<20 {
			t.Errorf("the session is sent in %d bytes, %v", len(sent), err)
		}
		for _, m := range []agentsapi.Message{v.Messages[0], later.Messages[len(v.Messages)]} {
			got, err := opened.File(t.Context(), agentsapi.FileRef{Session: h.id, Message: m.ID, Part: 1})
			if err != nil || !reflect.DeepEqual(got, picture) {
				t.Errorf("the file of message %d has %d bytes, %v", m.ID, len(got.Data), err)
			}
		}
	})
}

// TestPromptsOutlastTheService ends the service, and kills it, while one
// prompt is answered and others wait.
func TestPromptsOutlastTheService(t *testing.T) {
	for name, again := range map[string]string{"with another prompt": "new", "with an empty one": ""} {
		t.Run(name, func(t *testing.T) {
			m := modeltest.New(modeltest.Use(use("a", "slow", "")), modeltest.Say("one"), modeltest.Say("two"), modeltest.Say("three"))
			tools := []tool.Tool{does("slow", true, 0, func(string) run { return waits(time.Minute, "ok") })}
			with(t, m, tools, func(t *testing.T, h *harness) {
				h.prompt("begin")
				synctest.Wait()
				own := h.prompt("alone")
				if _, err := h.Prompt(t.Context(), agentsapi.Prompt{Session: h.id, Text: "join", Files: []agentsapi.File{{Name: "f", MIME: mediatype.Text, Data: []byte("x")}}}); err != nil {
					t.Fatal(err)
				}
				if err := os.CopyFS(h.crashed, os.DirFS(h.dir)); err != nil {
					t.Fatal(err)
				}
				other := &harness{t: t, dir: h.crashed, id: h.id, model: m, tools: nil, runs: 10}
				other.Service = other.open(t, h.crashed, models{large: m})
				if v := other.view(); v.Turn != nil || len(v.Queue) != 2 || v.Queue[0].Run != own || v.Queue[1].Text != "join" {
					t.Fatalf("after the crash %+v waits", v.Queue)
				}
				if a, err := other.Prompt(t.Context(), agentsapi.Prompt{Session: h.id, Text: "alone", Run: own}); err != nil || a != (agentsapi.Accepted{Run: own, Queued: true}) {
					t.Errorf("sent again it is %+v, %v", a, err)
				}
				a, err := other.Prompt(t.Context(), agentsapi.Prompt{Session: h.id, Text: again})
				if err != nil {
					t.Fatal(err)
				}
				other.outcome(a.Run)
				synctest.Wait()
				said := []string{}
				for _, m := range other.view().Messages {
					if m.Kind == agentsapi.KindPrompt {
						said = append(said, m.Text())
					}
				}
				want := []string{"begin", "alone", "join"}
				if again != "" {
					want[2] = "join\n\nnew"
				}
				if got := other.view(); !slices.Equal(said, want) || len(got.Queue) != 0 {
					t.Errorf("said %q, and %+v waits", said, got.Queue)
				}
				if _, err := other.Prompt(t.Context(), agentsapi.Prompt{Session: h.id}); !errors.Is(err, &agentsapi.Error{Code: agentsapi.CodeInvalid}) {
					t.Errorf("an empty prompt with nothing waiting: %v", err)
				}
			})
		})
	}
}

func TestAPromptAsTheAnswerEndsIsStillAnswered(t *testing.T) {
	hold, told := make(chan struct{}), make(chan struct{})
	first := modeltest.Say("one")
	first.Hold, first.Told = hold, told
	with(t, modeltest.New(first, modeltest.Say("two")), nil, func(t *testing.T, h *harness) {
		run := h.prompt("a")
		<-told
		if _, err := h.Prompt(t.Context(), agentsapi.Prompt{Session: h.id, Text: "b"}); err != nil {
			t.Fatal(err)
		}
		close(hold)
		if o := h.outcome(run); o.Text != "two" {
			t.Errorf("ended as %+v", o)
		}
		h.shows("prompt:a | answer:one | prompt:b | answer:two")
	})
}

func TestCancelKeepsWhatCameAndDropsWhatWaited(t *testing.T) {
	told := make(chan struct{})
	held := modeltest.Use(use("a", "slow", "{}"))
	held.Parts = append(agentsapi.Parts{agentsapi.Text{Text: "I will"}}, held.Parts...)
	held.Hold, held.Told = make(chan struct{}), told
	with(t, modeltest.New(held, modeltest.Use(use("b", "slow", ""), use("c", "stuck", "")), modeltest.Say("after")), []tool.Tool{
		does("slow", true, 0, func(string) run { return waits(time.Hour, "ok") }),
		does("stuck", true, 0, func(string) run {
			return func(context.Context, func(string)) (tool.Output, error) {
				time.Sleep(time.Hour)
				return tool.Output{}, nil
			}
		}),
	}, func(t *testing.T, h *harness) {
		one := h.prompt("go")
		<-told
		dropped := h.prompt("dropped")
		queued, err := h.Cancel(t.Context(), h.id)
		if err != nil || len(queued) != 1 || queued[0].Run != dropped {
			t.Errorf("dropped %+v, %v", queued, err)
		}
		if o := h.outcome(one); !o.Cancelled || o.Error != nil || o.Text != "I will" {
			t.Errorf("cancelled as %+v", o)
		}
		h.shows("prompt:go | answer:I will,+a?/cancelled | results:a=cancelled")

		two := h.prompt("again")
		synctest.Wait()
		began := time.Now()
		if _, err := h.Cancel(t.Context(), h.id); err != nil {
			t.Fatal(err)
		}
		later, err := h.Prompt(t.Context(), agentsapi.Prompt{Session: h.id, Text: "later"})
		if err != nil || later.Run == two {
			t.Errorf("a prompt after the cancel is %+v, %v", later, err)
		}
		if o := h.outcome(two); !o.Cancelled || time.Since(began) != cancelGrace {
			t.Errorf("cancelled as %+v after %v", o, time.Since(began))
		}
		if o := h.outcome(later.Run); o.Text != "after" {
			t.Errorf("the one after the cancel ends as %+v", o)
		}
		h.shows("prompt:go | answer:I will,+a?/cancelled | results:a=cancelled | prompt:again | answer:+b,+c | results:b=cancelled,c=cancelled | prompt:later | answer:after")
		time.Sleep(time.Hour)
	})
}

func TestARequestIsMadeAgainWhenItsFailurePasses(t *testing.T) {
	broken := modeltest.Say("half an ans")
	broken.Err = model.ErrTruncated
	with(t, modeltest.New(broken, broken, modeltest.Say("whole")), nil, func(t *testing.T, h *harness) {
		run := h.prompt("go")
		synctest.Wait()
		time.Sleep(time.Second)
		if turn := h.view().Turn; turn == nil || turn.Phase != agentsapi.PhaseRetrying || turn.Retry.Attempt != 1 {
			t.Errorf("while it waits the turn is %+v", turn)
		}
		if o := h.outcome(run); o.Text != "whole" || o.Error != nil {
			t.Errorf("ended as %+v", o)
		}
		h.shows("prompt:go | answer:whole")
	})
	with(t, modeltest.Func(func(int, model.Request) modeltest.Answer { return broken }), nil, func(t *testing.T, h *harness) {
		if o := h.ask("go"); o.Error == nil || o.Error.Code != agentsapi.CodeModel || o.Text != broken.Parts[0].(agentsapi.Text).Text {
			t.Errorf("ended as %+v", o)
		}
		h.shows("prompt:go | answer:half an ans/error")
	})
}

func TestHowATurnFails(t *testing.T) {
	fails := func(err error) *modeltest.Model { return modeltest.New(modeltest.Answer{Err: err}) }
	same := modeltest.Func(func(int, model.Request) modeltest.Answer { return modeltest.Use(use("a", "echo", "1")) })
	long := modeltest.Func(func(int, model.Request) modeltest.Answer {
		a := modeltest.Say("x")
		a.Stop = agentsapi.StopLength
		return a
	})
	for name, tc := range map[string]struct {
		model *modeltest.Model
		code  agentsapi.Code
		asked int
	}{
		"no key":         {fails(model.ErrKeyMissing), agentsapi.CodeSignIn, 1},
		"a refused key":  {fails(&model.Error{Status: 401}), agentsapi.CodeSignIn, 1},
		"a bad request":  {fails(&model.Error{Status: 400}), agentsapi.CodeModel, 1},
		"too large":      {fails(&model.Error{Status: 413}), agentsapi.CodeTooLarge, 1},
		"a fault":        {modeltest.New(modeltest.Answer{Panic: true}), agentsapi.CodeInternal, 1},
		"the same again": {same, agentsapi.CodeLoop, 6},
		"never done":     {long, agentsapi.CodeLength, 4},
		"declined":       {modeltest.New(modeltest.Answer{Stop: agentsapi.StopDeclined}), agentsapi.CodeDeclined, 1},
	} {
		t.Run(name, func(t *testing.T) {
			with(t, tc.model, []tool.Tool{echo()}, func(t *testing.T, h *harness) {
				if o := h.ask("go"); o.Error == nil || o.Error.Code != tc.code || len(h.model.Requests()) != tc.asked {
					t.Errorf("ended as %+v after %d requests", o.Error, len(h.model.Requests()))
				}
				v := h.view()
				if v.Turn != nil {
					t.Error("the turn still runs")
				}
				if v.Session.Failed == nil || v.Session.Failed.Code != tc.code {
					t.Errorf("the session failed with %+v", v.Session.Failed)
				}
			})
		})
	}
}

func TestWhatGoesOnInTheSessionsIsTold(t *testing.T) {
	m := modeltest.New(modeltest.Use(use("a", "act", "1")), modeltest.Answer{Err: &model.Error{Status: 400}}, modeltest.Say("ok"))
	with(t, m, []tool.Tool{does("act", false, 1, func(string) run { return waits(time.Minute, "done") })}, func(t *testing.T, h *harness) {
		is := func(when string, want agentsapi.State) {
			t.Helper()
			synctest.Wait()
			all, err := h.Activity(t.Context(), agentsapi.None{})
			if err != nil {
				t.Fatal(err)
			}
			listed, err := h.Sessions(t.Context(), agentsapi.ListSessions{})
			if err != nil || len(listed) != 1 {
				t.Fatalf("%s: %d sessions, %v", when, len(listed), err)
			}
			if got := all.Of(listed[0]); got != want {
				t.Errorf("%s: %d, want %d of %+v", when, got, want, all)
			}
		}
		h.start()
		is("before anything", agentsapi.StateIdle)
		run := h.prompt("go")
		is("while the user is asked", agentsapi.StateWaits)
		if _, err := h.AnswerApproval(t.Context(), agentsapi.AnswerApproval{Session: h.id, Ask: h.view().Approvals[0].ID, Decision: agentsapi.AllowOnce}); err != nil {
			t.Fatal(err)
		}
		is("while the tool runs", agentsapi.StateWorks)
		h.outcome(run)
		is("after it failed", agentsapi.StateFailed)
		h.ask("again")
		is("after it went well", agentsapi.StateIdle)
	})
}

func TestAnAnswerCutOffIsGoneOnWith(t *testing.T) {
	cut := modeltest.Say("one, ")
	cut.Stop = agentsapi.StopLength
	call := modeltest.Answer{Parts: agentsapi.Parts{agentsapi.Text{Text: "two, "}, agentsapi.Call{ID: "a", Tool: "echo", Args: `{"x`, Incomplete: true}}, Stop: agentsapi.StopLength}
	with(t, modeltest.New(cut, call, modeltest.Say("three")), []tool.Tool{echo()}, func(t *testing.T, h *harness) {
		if o := h.ask("count"); o.Text != "one, two, three" || o.Error != nil {
			t.Errorf("ended as %+v", o)
		}
		h.checkCalls(h.Service)
	})
}

func TestTheUserApprovesOrDenies(t *testing.T) {
	m := modeltest.New(modeltest.Use(use("a", "act", "1")), modeltest.Use(use("b", "act", "2")), modeltest.Say("ok"), modeltest.Use(use("c", "act", "3")), modeltest.Say("ok"))
	tools := []tool.Tool{does("act", false, 1, func(args string) run { return says("did " + args) })}
	with(t, m, tools, func(t *testing.T, h *harness) {
		run := h.prompt("go")
		answer := func(id agentsapi.AskID, d agentsapi.Decision) error {
			_, err := h.AnswerApproval(t.Context(), agentsapi.AnswerApproval{Session: h.id, Ask: id, Decision: d})
			return err
		}
		for call, d := range map[int]agentsapi.Decision{1: agentsapi.AllowOnce} {
			synctest.Wait()
			waits := h.view().Approvals
			if len(waits) != 1 || waits[0].Action != fmt.Sprint("act", call) {
				t.Fatalf("waits for %+v", waits)
			}
			if err := answer(waits[0].ID, "maybe"); !errors.Is(err, agentsapi.ErrInvalid) {
				t.Errorf("no decision: %v", err)
			}
			if err := answer(waits[0].ID, d); err != nil {
				t.Error(err)
			}
			if err := answer(waits[0].ID, d); !errors.Is(err, agentsapi.ErrAnswered) {
				t.Errorf("a second answer: %v", err)
			}
		}
		synctest.Wait()
		if err := answer(h.view().Approvals[0].ID, agentsapi.Deny); err != nil {
			t.Error(err)
		}
		h.outcome(run)
		all := agentsapi.ApproveAll
		if _, err := h.ChangeSession(t.Context(), agentsapi.ChangeSession{Session: h.id, Approvals: &all}); err != nil {
			t.Fatal(err)
		}
		h.ask("more")
		h.shows("prompt:go | answer:+a | results:a=ok | answer:+b | results:b=denied | answer:ok | prompt:more | answer:+c | results:c=ok | answer:ok")
	})
}

func TestADenialIsToldAsThatOfOneCall(t *testing.T) {
	for name, tc := range map[string]struct {
		unattended bool
		told       bool
	}{
		"by the user":       {told: true},
		"nobody was to ask": {unattended: true},
	} {
		t.Run(name, func(t *testing.T) {
			m := modeltest.New(modeltest.Use(use("a", "act", "1")), modeltest.Say("ok"))
			with(t, m, []tool.Tool{does("act", false, 1, func(string) run { return says("did it") })}, func(t *testing.T, h *harness) {
				h.session.Unattended = tc.unattended
				run := h.prompt("go")
				synctest.Wait()
				for _, a := range h.view().Approvals {
					if _, err := h.AnswerApproval(t.Context(), agentsapi.AnswerApproval{Session: h.id, Ask: a.ID, Decision: agentsapi.Deny}); err != nil {
						t.Fatal(err)
					}
				}
				h.outcome(run)
				text := h.view().Messages[2].Parts[0].(agentsapi.Result).Text
				for meaning, words := range map[string]string{
					"only this call": "this one call was denied", "others may pass": "others may still be allowed",
					"another way": "another way", "or tell the user": "say what you could not do",
				} {
					if strings.Contains(strings.ToLower(text), words) != tc.told {
						t.Errorf("%s: the model is told %q", meaning, text)
					}
				}
			})
		})
	}
}

func TestNobodyIsAskedInAnUnattendedSession(t *testing.T) {
	asks := fake{tool.Spec{Name: "question", AsksUser: true}, nil}
	with(t, modeltest.New(modeltest.Use(use("a", "act", "")), modeltest.Say("ok")), []tool.Tool{asks, does("act", false, 1, func(string) run { return says("did") })}, func(t *testing.T, h *harness) {
		h.session.Unattended = true
		h.ask("go")
		h.shows("prompt:go | answer:+a | results:a=denied | answer:ok")
		if tools := h.model.Requests()[0].Tools; len(tools) != 1 || tools[0].Name != "act" {
			t.Errorf("offered %+v", tools)
		}
	})
}

func TestAFormIsAnsweredOnceByAnyone(t *testing.T) {
	var h *harness
	question := []agentsapi.Question{{Label: "Color", Question: "Which?", Kind: agentsapi.QuestionSingle, Choices: []agentsapi.Choice{{Label: "red"}, {Label: "blue"}}}}
	ask := does("ask", false, 0, func(string) run {
		return func(ctx context.Context, _ func(string)) (tool.Output, error) {
			replies, answered, err := h.host.Ask(ctx, question)
			return tool.Output{Text: fmt.Sprint(replies, answered)}, err
		}
	})
	with(t, modeltest.New(modeltest.Use(use("a", "ask", "")), modeltest.Use(use("b", "ask", "")), modeltest.Say("ok")), []tool.Tool{ask}, func(t *testing.T, got *harness) {
		h = got
		run := h.prompt("go")
		synctest.Wait()
		form := h.view().Forms[0]
		reply := func(f agentsapi.AnswerForm) error {
			f.Session = h.id
			_, err := h.AnswerForm(t.Context(), f)
			return err
		}
		if form.Call != "a" {
			t.Errorf("asked %+v", form)
		}
		if err := reply(agentsapi.AnswerForm{Ask: form.ID, Replies: []agentsapi.Reply{{Chosen: []string{"green"}}}}); !errors.Is(err, agentsapi.ErrInvalid) {
			t.Errorf("no such choice: %v", err)
		}
		if err := reply(agentsapi.AnswerForm{Ask: form.ID, Replies: []agentsapi.Reply{{Chosen: []string{"blue"}}}}); err != nil {
			t.Error(err)
		}
		synctest.Wait()
		if err := reply(agentsapi.AnswerForm{Ask: h.view().Forms[0].ID, Dismissed: true}); err != nil {
			t.Error(err)
		}
		h.outcome(run)
		v := h.view()
		if a, b := v.Messages[2].Parts[0].(agentsapi.Result).Text, v.Messages[4].Parts[0].(agentsapi.Result).Text; a != "[{[blue] }] true" || b != "[] false" || len(v.Forms) != 0 {
			t.Errorf("answered %q and %q", a, b)
		}
	})
}

func TestALongResultIsPutInAFile(t *testing.T) {
	long := strings.Repeat("ø", maxResult)
	with(t, modeltest.New(modeltest.Use(use("a", "long", "")), modeltest.Say("ok")), []tool.Tool{does("long", true, 0, func(string) run { return says(long) })}, func(t *testing.T, h *harness) {
		h.ask("go")
		r := h.view().Messages[2].Parts[0].(agentsapi.Result)
		if data, err := os.ReadFile(r.Detail.Spilled); err != nil || string(data) != long || !strings.Contains(r.Text, r.Detail.Spilled) || strings.Count(r.Text, "ø") != shownOfSpilled/2 {
			t.Errorf("%d bytes in the file (%v), the model reads %d", len(data), err, len(r.Text))
		}
		if err := h.purge(t.Context(), []agentsapi.SessionID{h.id}); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(r.Detail.Spilled); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("after the session is gone its file is not: %v", err)
		}
	})
}

func TestOutputIsShownWhileAToolRuns(t *testing.T) {
	talks := does("talks", false, 0, func(string) run {
		return func(ctx context.Context, live func(string)) (tool.Output, error) {
			live("one ")
			live("two ")
			time.Sleep(time.Second)
			live(strings.Repeat("ø", agentsapi.MaxLiveOutput))
			return waits(time.Minute, "all")(ctx, live)
		}
	})
	with(t, modeltest.New(modeltest.Use(use("a", "talks", "")), modeltest.Say("ok")), []tool.Tool{talks}, func(t *testing.T, h *harness) {
		run := h.prompt("go")
		time.Sleep(500 * time.Millisecond)
		if o := h.view().Output["a"]; o != (agentsapi.LiveOutput{Action: "talks{}", Text: "one two "}) {
			t.Errorf("shows %+v", o)
		}
		time.Sleep(time.Second)
		if o := h.view().Output["a"]; len(o.Text) != agentsapi.MaxLiveOutput || o.Offset != 8+agentsapi.MaxLiveOutput {
			t.Errorf("shows %d bytes at %d", len(o.Text), o.Offset)
		}
		h.outcome(run)
		if o := h.view().Output; len(o) != 0 {
			t.Errorf("after it ended shows %+v", o)
		}
	})
}

func TestWhatToolsNoteIsToldOnce(t *testing.T) {
	with(t, modeltest.New(modeltest.Use(use("a", "echo", "")), modeltest.Say("ok"), modeltest.Say("ok")), []tool.Tool{echo()}, func(t *testing.T, h *harness) {
		h.ask("go")
		h.host.Note("job-1 ended")
		h.host.Note("job-2 ended")
		h.ask("more")
		h.shows("prompt:go | answer:+a | results:a=ok | answer:ok | note:job-1 ended\n\njob-2 ended | prompt:more | answer:ok")
	})
}

func TestADeferredToolIsOfferedOnceItIsIntroduced(t *testing.T) {
	hidden := echo().(fake)
	hidden.spec.Name, hidden.spec.Deferred = "hidden", true
	find := does("find", true, 0, func(string) run {
		return func(context.Context, func(string)) (tool.Output, error) {
			return tool.Output{Text: "found", Introduces: []string{"hidden"}}, nil
		}
	})
	with(t, modeltest.New(modeltest.Use(use("a", "find", "1")), modeltest.Use(use("b", "hidden", "")), modeltest.Say("ok")), []tool.Tool{find, hidden}, func(t *testing.T, h *harness) {
		h.ask("go")
		var offered []int
		for _, r := range h.model.Requests() {
			offered = append(offered, len(r.Tools))
		}
		if last := h.model.Requests()[1].Messages; !slices.Equal(offered, []int{1, 2, 2}) || !reflect.DeepEqual(last[len(last)-1].Introduced, map[agentsapi.CallID][]string{"a": {"hidden"}}) {
			t.Errorf("offered %v tools", offered)
		}
	})
}

func TestTitles(t *testing.T) {
	with(t, modeltest.New(modeltest.Say("ok"), modeltest.Say("ok")), nil, func(t *testing.T, h *harness) {
		h.session.Title = ""
		h.ask("  Please fix\nthe thing")
		synctest.Wait()
		if s := h.view().Session; s.Title != "in short" || s.Named {
			t.Errorf("called %q", s.Title)
		}
		name := "Mine"
		if s, err := h.ChangeSession(t.Context(), agentsapi.ChangeSession{Session: h.id, Title: &name}); err != nil || !s.Named {
			t.Errorf("renamed %+v, %v", s, err)
		}
		h.ask("more")
		if s := h.view().Session; s.Title != "Mine" {
			t.Errorf("called %q after it was named", s.Title)
		}
	})
	for text, want := range map[string]string{" a  b \nc": "a b", strings.Repeat("ø", 100): strings.Repeat("ø", maxTitle-1) + "…", "": ""} {
		if got := titleOf(text); got != want {
			t.Errorf("%q is called %q", text, got)
		}
	}
}

func TestATitleThatFailsIsLoggedWithoutThePrompt(t *testing.T) {
	with(t, modeltest.New(modeltest.Say("ok")), nil, func(t *testing.T, h *harness) {
		const private = "my private plan"
		var logged []string
		h.deps.Logf = func(format string, args ...any) { logged = append(logged, fmt.Sprintf(format, args...)) }
		h.deps.Models = models{large: h.model, small: modeltest.New(modeltest.Answer{Err: &model.Error{Provider: "openai", Status: 400, Kind: "invalid_prompt", Said: private, Body: private}})}
		h.session.Title = ""
		h.ask(private)
		synctest.Wait()
		if len(logged) != 1 || strings.Contains(logged[0], private) || !strings.Contains(logged[0], "openai: 400 Bad Request (invalid_prompt)") {
			t.Errorf("logged %q, want the provider, the status and the kind", logged)
		}
	})
}

func TestWhatIsRefused(t *testing.T) {
	with(t, modeltest.New(), nil, func(t *testing.T, h *harness) {
		id := h.start()
		wrong, high := agentsapi.ModelRef{Provider: "p", Model: "gone"}, agentsapi.EffortXHigh
		empty := " "
		for name, tc := range map[string]struct {
			do   func() error
			want error
		}{
			"an empty prompt": {func() error { _, err := h.Prompt(t.Context(), agentsapi.Prompt{Session: id, Text: " \n"}); return err }, agentsapi.ErrInvalid},
			"no session": {func() error {
				_, err := h.Prompt(t.Context(), agentsapi.Prompt{Session: "gone", Text: "a"})
				return err
			}, agentsapi.ErrNotFound},
			"a film": {func() error {
				_, err := h.Prompt(t.Context(), agentsapi.Prompt{Session: id, Files: []agentsapi.File{{MIME: mediatype.MP4}}})
				return err
			}, agentsapi.ErrInvalid},
			"a relative root": {func() error { _, err := h.OpenWorkspace(t.Context(), agentsapi.OpenWorkspace{Root: "x"}); return err }, agentsapi.ErrInvalid},
			"no such root": {func() error {
				_, err := h.OpenWorkspace(t.Context(), agentsapi.OpenWorkspace{Root: "/gone/x"})
				return err
			}, agentsapi.ErrNotFound},
			"no workspace": {func() error {
				_, err := h.CreateSession(t.Context(), agentsapi.NewSession{Workspace: "gone"})
				return err
			}, agentsapi.ErrNotFound},
			"no model": {func() error {
				_, err := h.ChangeSession(t.Context(), agentsapi.ChangeSession{Session: id, Model: &wrong})
				return err
			}, &agentsapi.Error{Code: agentsapi.CodeNoModel}},
			"an effort it does not take": {func() error {
				_, err := h.ChangeSession(t.Context(), agentsapi.ChangeSession{Session: id, Effort: &high})
				return err
			}, agentsapi.ErrInvalid},
			"an empty title": {func() error {
				_, err := h.ChangeSession(t.Context(), agentsapi.ChangeSession{Session: id, Title: &empty})
				return err
			}, agentsapi.ErrInvalid},
			"no job": {func() error {
				_, err := h.StopJob(t.Context(), agentsapi.StopJob{Session: id, Job: "job-1"})
				return err
			}, agentsapi.ErrNotFound},
			"no question": {func() error {
				_, err := h.AnswerForm(t.Context(), agentsapi.AnswerForm{Session: id, Ask: "x"})
				return err
			}, agentsapi.ErrAnswered},
			"messages of none": {func() error { _, err := h.Messages(t.Context(), agentsapi.ListMessages{Session: "gone"}); return err }, agentsapi.ErrNotFound},
		} {
			if err := tc.do(); !errors.Is(err, tc.want) {
				t.Errorf("%s: %v, want %v", name, err, tc.want)
			}
		}
		if v := h.view(); len(v.Messages) != 0 || v.Session.Model != large {
			t.Errorf("the session is %+v", v)
		}
	})
}

func TestADeletedSessionEndsWithItsTurnAndItsFollowers(t *testing.T) {
	with(t, modeltest.New(modeltest.Use(use("a", "slow", ""))), []tool.Tool{does("slow", true, 0, func(string) run { return waits(time.Hour, "") })}, func(t *testing.T, h *harness) {
		h.prompt("go")
		synctest.Wait()
		followed := make(chan error, 1)
		var last agentsapi.What
		go func() {
			followed <- h.Follow(t.Context(), agentsapi.Follow{Topic: agentsapi.TopicOf(h.id)}, func(e agentsapi.Event) error { last = e.What; return nil })
		}()
		synctest.Wait()
		if _, err := h.DeleteSession(t.Context(), h.id); err != nil {
			t.Fatal(err)
		}
		if err := <-followed; !errors.Is(err, agentsapi.ErrNotFound) || last != (agentsapi.SessionDeleted{}) {
			t.Errorf("the follower ends with %v after %+v", err, last)
		}
		if _, err := h.Snapshot(t.Context(), h.id); !errors.Is(err, agentsapi.ErrNotFound) {
			t.Errorf("a snapshot of it: %v", err)
		}
	})
}

// results are the calls of messages with the results after them, and
// whether each call has exactly one, right after its answer.
func checkPairs(messages []agentsapi.Message) error {
	for i, m := range messages {
		calls := m.Calls()
		if len(calls) == 0 {
			continue
		}
		if i+1 == len(messages) || messages[i+1].Kind != agentsapi.KindResults {
			return fmt.Errorf("the calls of message %d have no results", m.ID)
		}
		has := map[agentsapi.CallID]int{}
		for _, p := range messages[i+1].Parts {
			has[p.(agentsapi.Result).Call]++
		}
		for _, c := range calls {
			if has[c.ID] != 1 {
				return fmt.Errorf("the call %s of message %d has %d results", c.ID, m.ID, has[c.ID])
			}
		}
		if len(has) != len(calls) {
			return fmt.Errorf("message %d has results of no call", messages[i+1].ID)
		}
	}
	return nil
}

func (h *harness) checkCalls(s *Service) {
	h.t.Helper()
	messages, err := s.Messages(h.t.Context(), agentsapi.ListMessages{Session: h.id, Limit: 1000})
	if err == nil {
		err = checkPairs(messages)
	}
	if err != nil {
		h.t.Errorf("%v in\n%s", err, shown(messages))
	}
	for _, m := range messages {
		if m.Kind == agentsapi.KindAnswer && m.Finish == nil {
			h.t.Errorf("message %d is open", m.ID)
		}
	}
	for n, r := range h.model.Requests() {
		var asked []agentsapi.Message
		for _, m := range r.Messages {
			kind := agentsapi.KindPrompt
			if m.Role == model.RoleAssistant {
				kind = agentsapi.KindAnswer
			} else if len(m.Parts) > 0 && m.Parts[0].PartKind() == (agentsapi.Result{}).PartKind() {
				kind = agentsapi.KindResults
			}
			asked = append(asked, agentsapi.Message{Kind: kind, Parts: m.Parts})
		}
		if err := checkPairs(asked); err != nil {
			h.t.Errorf("request %d: %v", n, err)
		}
	}
}

// TestEveryCallHasOneResult runs random turns that are cancelled, that crash
// or that go through at random moments, and holds the session, the requests
// and the events to what must always be so.
func TestEveryCallHasOneResult(t *testing.T) {
	for seed := range uint64(12) {
		t.Run(strconv.FormatUint(seed, 10), func(t *testing.T) {
			random := rand.New(rand.NewPCG(seed, 1))
			next := 0
			m := modeltest.Func(func(n int, _ model.Request) modeltest.Answer {
				var a modeltest.Answer
				a.Parts = agentsapi.Parts{agentsapi.Text{Text: fmt.Sprint("step ", n)}}
				if n%5 != 4 {
					for range random.IntN(5) {
						next++
						a.Parts = append(a.Parts, use(fmt.Sprint("c", next), []string{"quick", "slow", "serial", "fails", "faulty", "act", "gone"}[random.IntN(7)], strconv.Itoa(next)))
					}
				}
				switch random.IntN(12) {
				case 0:
					a.Err = model.ErrTruncated
				case 1:
					a.Err = &model.Error{Status: 400}
				case 2:
					a.Stop = agentsapi.StopLength
				}
				a.Usage = agentsapi.Usage{Input: int64(n%7) * 2500, Output: 10}
				return a
			})
			m.Tells.Window = 20_000
			tools := []tool.Tool{
				does("quick", true, 0, func(string) run { return says("ok") }),
				does("slow", true, 0, func(string) run { return waits(3*time.Second, strings.Repeat("x", 9000)) }),
				does("serial", false, 0, func(string) run { return waits(time.Second, "ok") }),
				does("act", false, 1, func(string) run { return says("ok") }),
				does("fails", true, 0, func(string) run {
					return func(context.Context, func(string)) (tool.Output, error) { return tool.Output{}, errors.New("no") }
				}),
				does("faulty", false, 0, func(string) run {
					return func(context.Context, func(string)) (tool.Output, error) { panic("no") }
				}),
			}
			moments := make([]time.Duration, 4)
			for i := range moments {
				moments[i] = time.Duration(random.IntN(20_000)) * time.Millisecond
			}
			with(t, m, tools, func(t *testing.T, h *harness) {
				h.start()
				var view agentsapi.View
				ctx, stop := context.WithCancel(t.Context())
				kept := make(chan struct{})
				go func() {
					defer close(kept)
					_ = agentsapi.Keep(ctx, h, h.id, &view, func(w agentsapi.What) error {
						if a, ok := w.(agentsapi.ApprovalAsked); ok {
							go func() {
								time.Sleep(700 * time.Millisecond)
								_, _ = h.AnswerApproval(ctx, agentsapi.AnswerApproval{Session: h.id, Ask: a.Approval.ID, Decision: agentsapi.AllowOnce})
							}()
						}
						return nil
					})
				}()
				for i, at := range moments {
					run := h.prompt(fmt.Sprint("prompt ", i))
					time.Sleep(at)
					if i == 2 {
						synctest.Wait()
						h.crash(t)
					}
					if i%2 == 0 {
						if _, err := h.Cancel(t.Context(), h.id); err != nil {
							t.Fatal(err)
						}
					}
					h.outcome(run)
				}
				h.checkCalls(h.Service)
				synctest.Wait()
				stop()
				<-kept
				if now := h.view(); !reflect.DeepEqual(view.Messages, now.Messages) || view.Cursor != now.Cursor || !reflect.DeepEqual(view.Session, now.Session) {
					t.Errorf("a follower holds\n%s\nwant\n%s", shown(view.Messages), shown(now.Messages))
				}
			})
		})
	}
}

// crash opens what the service has stored by now as another service would
// after this one was killed.
func (h *harness) crash(t *testing.T) {
	t.Helper()
	if err := os.CopyFS(h.crashed, os.DirFS(h.dir)); err != nil {
		t.Fatal(err)
	}
	other := &harness{}
	s := other.open(t, h.crashed, models{large: h.model})
	h.checkCalls(s)
	if v, err := s.Snapshot(t.Context(), h.id); err != nil || v.Turn != nil {
		t.Errorf("after a crash the session is %+v, %v", v, err)
	}
}

func TestARequestBeginsWithTheOneBeforeIt(t *testing.T) {
	m := modeltest.Func(func(n int, _ model.Request) modeltest.Answer {
		if n%3 != 2 {
			return modeltest.Use(use(fmt.Sprint("c", n), "echo", strconv.Itoa(n)))
		}
		return modeltest.Say("ok")
	})
	with(t, m, []tool.Tool{echo()}, func(t *testing.T, h *harness) {
		for range 3 {
			h.ask("go")
			h.host.Note("by the way")
		}
		requests := m.Requests()
		for i, r := range requests[1:] {
			before := requests[i]
			if len(r.Messages) <= len(before.Messages) || !reflect.DeepEqual(r.Messages[:len(before.Messages)], before.Messages) || !reflect.DeepEqual(r.System, before.System) || !reflect.DeepEqual(r.Tools, before.Tools) {
				t.Errorf("request %d does not begin with the one before it", i+1)
			}
		}
	})
}

func TestALongSessionIsFolded(t *testing.T) {
	// The window leaves 7500 tokens for a request.
	sized := func(n int64) modeltest.Answer {
		a := modeltest.Say(strings.Repeat("y", int(n)))
		a.Usage = agentsapi.Usage{Input: n}
		return a
	}
	calls := modeltest.Use(use("a", "echo", "1"))
	calls.Usage = agentsapi.Usage{Input: 6500}
	m := modeltest.New(sized(1000), sized(2000), sized(5700), modeltest.Say("four"), calls, modeltest.Say("six"))
	m.Tells.Window = 10_000
	with(t, m, []tool.Tool{echo()}, func(t *testing.T, h *harness) {
		for _, text := range []string{"one", "two", "three", "four"} {
			h.ask(text)
		}
		last := m.Requests()[3].Messages
		if text := last[0].Parts[0].(agentsapi.Text).Text; !strings.HasSuffix(text, "in short") || len(last) != 4 || last[2].Sent != nil {
			t.Errorf("between turns it is folded to %+v", last)
		}
		if o := h.ask("five"); o.Text != "six" {
			t.Errorf("ended as %+v", o)
		}
		last = m.Requests()[5].Messages
		if text := last[0].Parts[0].(agentsapi.Text).Text; len(last) != 1 || !strings.HasSuffix(text, "word for word:\n\nfive") {
			t.Errorf("within a turn it is folded to %+v", last)
		}
		if n := strings.Count(shown(h.view().Messages), "prompt:"); n != 5 {
			t.Errorf("%d prompts are shown, want all", n)
		}
	})
}

func TestARequestTooLargeIsFoldedAndMadeAgain(t *testing.T) {
	large := modeltest.Answer{Err: &model.Error{Status: 413}}
	with(t, modeltest.New(modeltest.Say("one"), large, modeltest.Say("two"), large, large), nil, func(t *testing.T, h *harness) {
		h.ask("a")
		if o := h.ask("b"); o.Text != "two" {
			t.Errorf("ended as %+v", o)
		}
		if last := h.model.Requests()[2].Messages; len(last) != 2 || last[1].Parts[0].(agentsapi.Text).Text != "b" {
			t.Errorf("asked again with %+v", last)
		}
		if o := h.ask("c"); o.Error == nil || o.Error.Code != agentsapi.CodeTooLarge {
			t.Errorf("a request that stays too large ends as %+v", o)
		}
	})
}

func TestTheUserFoldsASession(t *testing.T) {
	with(t, modeltest.New(modeltest.Say("one"), modeltest.Say("two")), nil, func(t *testing.T, h *harness) {
		h.start()
		if _, err := h.Compact(t.Context(), agentsapi.Compact{Session: h.id}); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if o := h.view().Outcomes; len(o) != 1 || o[0].Error == nil || o[0].Error.Code != agentsapi.CodeInvalid {
			t.Errorf("an empty session is folded as %+v", o)
		}
		run := h.prompt("a")
		if _, err := h.Compact(t.Context(), agentsapi.Compact{Session: h.id}); !errors.Is(err, agentsapi.ErrBusy) {
			t.Errorf("during a turn: %v", err)
		}
		h.outcome(run)
		if _, err := h.Compact(t.Context(), agentsapi.Compact{Session: h.id, Instructions: "keep names"}); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		h.ask("b")
		if last := h.model.Requests()[1].Messages; len(last) != 2 {
			t.Errorf("after the fold the model is sent %+v", last)
		}
		h.shows("prompt:a | answer:one | summary:in short | prompt:b | answer:two")
	})
}

func TestAServiceThatEndsInterruptsItsTurns(t *testing.T) {
	with(t, modeltest.New(modeltest.Use(use("a", "slow", ""))), []tool.Tool{does("slow", true, 0, func(string) run { return waits(time.Hour, "") })}, func(t *testing.T, h *harness) {
		h.prompt("go")
		synctest.Wait()
		view := h.view()
		followed := make(chan error, 1)
		go func() {
			followed <- h.Follow(t.Context(), agentsapi.Follow{Topic: agentsapi.TopicOf(h.id), After: view.Cursor}, view.Apply)
		}()
		synctest.Wait()
		if err := h.Close(); err != nil {
			t.Fatal(err)
		}
		if err := <-followed; !errors.Is(err, agentsapi.ErrClosing) {
			t.Errorf("the follower ends with %v", err)
		}
		if o := view.Outcomes; len(o) != 1 || o[0].Error == nil || o[0].Error.Code != agentsapi.CodeClosing {
			t.Errorf("the turn ended as %+v", o)
		}
		if _, err := h.Prompt(t.Context(), agentsapi.Prompt{Session: h.id, Text: "x"}); !errors.Is(err, agentsapi.ErrClosing) {
			t.Errorf("a prompt afterwards: %v", err)
		}
	})
}

func TestIdleSessionsAreLetGo(t *testing.T) {
	with(t, modeltest.New(), nil, func(t *testing.T, h *harness) {
		h.start()
		first := h.view()
		for range 2 * maxIdle {
			h.id = ""
			h.view()
			time.Sleep(idleFor)
		}
		if n := len(h.sessions); n > maxIdle {
			t.Errorf("%d sessions are held", n)
		}
		if err := h.Follow(t.Context(), agentsapi.Follow{Topic: agentsapi.TopicOf(first.Session.ID), After: first.Cursor}, func(agentsapi.Event) error { return nil }); !errors.Is(err, agentsapi.ErrSnapshotNeeded) {
			t.Errorf("a cursor of a session that was let go: %v", err)
		}
	})
}

func TestAFollowerThatFellBehindNeedsASnapshot(t *testing.T) {
	topic := newTopic("a")
	for range 3 * keptEvents {
		topic.publish("s", time.Time{}, agentsapi.SessionDeleted{})
	}
	stop := errors.New("stop")
	for after, want := range map[agentsapi.Cursor]error{
		{Life: "a", Seq: 1}:                 agentsapi.ErrSnapshotNeeded,
		{Life: "b", Seq: 3 * keptEvents}:    agentsapi.ErrSnapshotNeeded,
		{Life: "a", Seq: 3*keptEvents + 1}:  agentsapi.ErrSnapshotNeeded,
		{Life: "a", Seq: 2*keptEvents + 10}: stop,
		{}:                                  stop,
	} {
		if err := topic.follow(t.Context(), after, func(e agentsapi.Event) error {
			if after != (agentsapi.Cursor{}) && e.Cursor.Seq != after.Seq+1 {
				t.Errorf("after %+v comes %+v", after, e.Cursor)
			}
			return stop
		}); !errors.Is(err, want) {
			t.Errorf("after %+v: %v, want %v", after, err, want)
		}
	}
}

// put writes files of the project.
func (h *harness) put(files map[string]string) {
	h.t.Helper()
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(h.dir, "work", name), []byte(text), 0o600); err != nil {
			h.t.Fatal(err)
		}
	}
}

func (h *harness) holds(name, want string) {
	h.t.Helper()
	got, err := os.ReadFile(filepath.Join(h.dir, "work", name))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		h.t.Fatal(err)
	}
	if string(got) != want {
		h.t.Errorf("%s holds %q, want %q", name, got, want)
	}
}

// prompts are the ids of the prompts of the session, in order.
func (h *harness) prompts() []agentsapi.MessageID {
	h.t.Helper()
	var ids []agentsapi.MessageID
	for _, m := range h.view().Messages {
		if m.Kind == agentsapi.KindPrompt {
			ids = append(ids, m.ID)
		}
	}
	return ids
}

// writes is a tool that writes its arguments to the file a.
func (h *harness) writes() tool.Tool {
	return fake{tool.Spec{Name: "write"}, func(_ context.Context, args string) (tool.Plan, error) {
		return tool.Plan{Action: "write", Run: func(context.Context, func(string)) (tool.Output, error) {
			h.put(map[string]string{"a": args})
			h.place.Wrote(filepath.Join(h.place.Root, "a"), checkpoint.Digest([]byte(args)))
			return tool.Output{Text: "ok"}, nil
		}}, nil
	}}
}

func TestASessionIsPutBackToBeforeAPrompt(t *testing.T) {
	for _, tc := range []struct {
		restore  agentsapi.Restores
		a, shows string
		changed  int
	}{
		{agentsapi.RestoreBoth, "1", "prompt:one | answer:said", 2},
		{agentsapi.RestoreFiles, "1", "prompt:one | answer:said | prompt:two | answer:+c | results:c=ok | answer:done | prompt:three | answer:last", 2},
		{agentsapi.RestoreConversation, `{"n":2}`, "prompt:one | answer:said", 0},
	} {
		t.Run(string(tc.restore), func(t *testing.T) {
			m := modeltest.New(modeltest.Say("said"), modeltest.Use(use("c", "write", `{"n":2}`)), modeltest.Say("done"), modeltest.Say("last"), modeltest.Say("anew"))
			with(t, m, nil, func(t *testing.T, h *harness) {
				h.tools = []tool.Tool{h.writes()}
				h.put(map[string]string{"a": "1", "secret": "x"})
				h.ask("one")
				h.ask("two")
				h.put(map[string]string{"mine": "typed by the user"})
				h.ask("three")
				two := h.prompts()[1]
				followed := h.view()
				past, err := h.LookBack(t.Context(), agentsapi.LookBack{Session: h.id, Prompt: two})
				if err != nil || !past.Kept || past.Count != 2 || past.Others != 1 || !slices.Equal(past.Changes, []agentsapi.FileChange{{Path: "mine", Change: agentsapi.FileDeleted, By: agentsapi.WriterOther}, {Path: "a", Change: agentsapi.FileChanged, By: agentsapi.WriterSession}}) {
					t.Errorf("it would change %+v, %v", past, err)
				}
				h.holds("mine", "typed by the user")
				done, err := h.Rewind(t.Context(), agentsapi.Rewind{Session: h.id, Prompt: two, Restore: tc.restore})
				if err != nil || done.Text != "two" || done.Changed != tc.changed {
					t.Errorf("it did %+v, %v", done, err)
				}
				h.holds("a", tc.a)
				h.shows(tc.shows)
				ended := errors.New("ended")
				if err := h.Follow(t.Context(), agentsapi.Follow{Topic: agentsapi.TopicOf(h.id), After: followed.Cursor}, func(e agentsapi.Event) error {
					if err := followed.Apply(e); err != nil {
						return err
					}
					if _, ok := e.What.(agentsapi.TurnEnded); ok {
						return ended
					}
					return nil
				}); !errors.Is(err, ended) {
					t.Fatal(err)
				}
				if got, want := shown(followed.Messages), shown(h.view().Messages); got != want {
					t.Errorf("a follower holds %s, want %s", got, want)
				}
				if o := h.ask("again"); o.Text != "anew" {
					t.Errorf("afterwards a turn ends as %+v", o)
				}
				last := m.Requests()[4].Messages
				told := strings.Contains(fmt.Sprint(last), "put the files of the project back")
				if whole := len(last) > 3; whole != (tc.restore == agentsapi.RestoreFiles) || told != whole {
					t.Errorf("the model is sent %+v", last)
				}
			})
		})
	}
}

func TestWhatCannotBePutBack(t *testing.T) {
	var hold chan struct{}
	m := modeltest.Func(func(n int, _ model.Request) modeltest.Answer {
		a := modeltest.Say("one")
		if n > 0 {
			a.Hold = hold
		}
		return a
	})
	with(t, m, nil, func(t *testing.T, h *harness) {
		hold = make(chan struct{})
		h.put(map[string]string{"a": "1"})
		h.ask("one")
		one := h.prompts()[0]
		for name, tc := range map[string]struct {
			req  agentsapi.Rewind
			code agentsapi.Code
		}{
			"another session": {agentsapi.Rewind{Session: "none", Prompt: one, Restore: agentsapi.RestoreBoth}, agentsapi.CodeNotFound},
			"an answer":       {agentsapi.Rewind{Session: h.id, Prompt: one + 1, Restore: agentsapi.RestoreBoth}, agentsapi.CodeNotFound},
			"an unknown wish": {agentsapi.Rewind{Session: h.id, Prompt: one, Restore: "all"}, agentsapi.CodeInvalid},
		} {
			if _, err := h.Rewind(t.Context(), tc.req); agentsapi.AsError(err) == nil || agentsapi.AsError(err).Code != tc.code {
				t.Errorf("%s: %v", name, err)
			}
		}
		h.shows("prompt:one | answer:one")
		run := h.prompt("two")
		synctest.Wait()
		if _, err := h.Rewind(t.Context(), agentsapi.Rewind{Session: h.id, Prompt: one, Restore: agentsapi.RestoreBoth}); !errors.Is(err, agentsapi.ErrBusy) {
			t.Errorf("during a turn: %v", err)
		}
		close(hold)
		h.outcome(run)
	})
}

func TestTheFilesOfAHomeFolderAreNotKept(t *testing.T) {
	with(t, modeltest.New(modeltest.Say("one")), nil, func(t *testing.T, h *harness) {
		if err := os.Symlink("work", filepath.Join(h.dir, "home")); err != nil {
			t.Fatal(err)
		}
		h.put(map[string]string{"a": "1"})
		h.ask("one")
		one := h.prompts()[0]
		if past, err := h.LookBack(t.Context(), agentsapi.LookBack{Session: h.id, Prompt: one}); err != nil || past.Kept {
			t.Errorf("they are kept: %+v, %v", past, err)
		}
		if _, err := h.Rewind(t.Context(), agentsapi.Rewind{Session: h.id, Prompt: one, Restore: agentsapi.RestoreFiles}); !errors.Is(err, agentsapi.ErrNotFound) {
			t.Errorf("they are put back: %v", err)
		}
		if _, err := h.Rewind(t.Context(), agentsapi.Rewind{Session: h.id, Prompt: one, Restore: agentsapi.RestoreConversation}); err != nil {
			t.Error(err)
		}
		h.shows("")
		if _, err := os.Stat(filepath.Join(h.dir, "kept")); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("something was kept: %v", err)
		}
	})
}

// keptFiles is how many files are kept.
func (h *harness) keptFiles() (n int) {
	_ = filepath.WalkDir(filepath.Join(h.dir, "kept"), func(_ string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			n++
		}
		return nil
	})
	return n
}

func TestADeletedSessionComesBackUntilItExpires(t *testing.T) {
	with(t, modeltest.New(modeltest.Say("one")), nil, func(t *testing.T, h *harness) {
		h.put(map[string]string{"a": "1"})
		h.ask("one")
		if n := h.keptFiles(); n != 2 {
			t.Errorf("%d files are kept, want the file and the list", n)
		}
		remove := func() {
			t.Helper()
			if _, err := h.DeleteSession(t.Context(), h.id); err != nil {
				t.Fatal(err)
			}
			h.turns.Wait()
			if _, err := h.Snapshot(t.Context(), h.id); !errors.Is(err, agentsapi.ErrNotFound) {
				t.Errorf("a deleted session is shown: %v", err)
			}
		}
		remove()
		time.Sleep(agentsapi.KeptDeleted - time.Hour)
		h.expireLater()
		h.turns.Wait()
		back, err := h.RestoreSession(t.Context(), h.id)
		if err != nil || back.ID != h.id || len(h.view().Messages) != 2 || h.keptFiles() != 2 {
			t.Errorf("there comes back %+v with %d files, %v", back, h.keptFiles(), err)
		}
		if _, err := h.RestoreSession(t.Context(), h.id); !errors.Is(err, agentsapi.ErrNotFound) {
			t.Errorf("one that is there comes back: %v", err)
		}
		remove()
		time.Sleep(agentsapi.KeptDeleted)
		h.expireLater()
		h.turns.Wait()
		if _, err := h.RestoreSession(t.Context(), h.id); !errors.Is(err, agentsapi.ErrNotFound) || h.keptFiles() != 0 {
			t.Errorf("after its time there are %d files, %v", h.keptFiles(), err)
		}
	})
}

// TestAPurgeDuringATidyLeavesNoFiles purges a session while its files are
// measured, which ends after it began.
func TestAPurgeDuringATidyLeavesNoFiles(t *testing.T) {
	with(t, modeltest.New(modeltest.Say("one")), nil, func(t *testing.T, h *harness) {
		h.put(map[string]string{"a": "1"})
		h.ask("one")
		workspace := h.view().Session.Workspace
		if _, err := h.DeleteSession(t.Context(), h.id); err != nil {
			t.Fatal(err)
		}
		h.turns.Wait()
		time.Sleep(agentsapi.KeptDeleted)
		h.tidying.Lock()
		h.expireLater()
		h.mu.Lock()
		h.kept.bytes[workspace] = 1
		h.mu.Unlock()
		h.tidying.Unlock()
		h.turns.Wait()
		if n := h.keptFiles(); n != 0 {
			t.Errorf("%d files are kept", n)
		}
	})
}

func TestTheFilesOfTheLatestPromptsAreKept(t *testing.T) {
	with(t, modeltest.Func(func(int, model.Request) modeltest.Answer { return modeltest.Say("ok") }), nil, func(t *testing.T, h *harness) {
		const asked = keptEach + keptSlack + 1
		for i := range asked {
			h.put(map[string]string{"a": strconv.Itoa(i)})
			h.ask("go")
		}
		if err := h.tidy(t.Context()); err != nil {
			t.Fatal(err)
		}
		messages, err := h.Messages(t.Context(), agentsapi.ListMessages{Session: h.id, Limit: 2 * asked})
		if err != nil || len(messages) != 2*asked {
			t.Fatalf("%d messages, %v", len(messages), err)
		}
		for i, want := range map[int]bool{0: false, asked - keptEach - keptSlack: false, asked - keptEach: true, asked - 1: true} {
			past, err := h.LookBack(t.Context(), agentsapi.LookBack{Session: h.id, Prompt: messages[2*i].ID})
			if err != nil || past.Kept != want || want && past.Count != min(1, asked-1-i) {
				t.Errorf("the files before prompt %d: %+v, %v", i, past, err)
			}
		}
	})
}

func TestWhatIsOldIsSentShortened(t *testing.T) {
	// The window leaves 7500 tokens, 30,000 bytes, for a request.
	picture := agentsapi.File{Name: "a.png", MIME: mediatype.PNG, Data: []byte{1}}
	big := strings.Repeat("x", 9_000)
	m := modeltest.New(
		modeltest.Use(use("c1", "big", "")), modeltest.Say(strings.Repeat("y", longAnswer+1)),
		modeltest.Use(use("c2", "small", "")), modeltest.Use(use("c3", "big", "")), modeltest.Say("three"), modeltest.Say("four"))
	m.Tells.Window = 10_000
	with(t, m, []tool.Tool{does("big", true, 0, func(string) run { return says(big) }), does("small", true, 0, func(string) run { return says("few") })}, func(t *testing.T, h *harness) {
		h.start()
		run := agentsapi.RunID("first")
		if _, err := h.Prompt(t.Context(), agentsapi.Prompt{Session: h.id, Text: "one", Files: []agentsapi.File{picture}, Run: run}); err != nil {
			t.Fatal(err)
		}
		h.outcome(run)
		h.ask("two")
		h.ask("three")
		requests := m.Requests()
		if early := fmt.Sprint(requests[1].Messages); !strings.Contains(early, big) || strings.Contains(early, "no longer shown") {
			t.Error("what is new is shortened")
		}
		last := requests[5].Messages
		sent := fmt.Sprint(last)
		for _, want := range []string{"The picture a.png is no longer shown", "This result, 9000 bytes, is no longer shown", "The rest of this answer, 6001 bytes in all", "few"} {
			if !strings.Contains(sent, want) {
				t.Errorf("the model is not sent %q", want)
			}
		}
		if n := strings.Count(sent, big); n != 1 {
			t.Errorf("it is sent %d long results, want the latest", n)
		}
		before := requests[4].Messages
		if !reflect.DeepEqual(last[:len(before)], before) {
			t.Error("a request does not begin with the one before it, though nothing aged")
		}
		if stored := fmt.Sprint(h.view().Messages); strings.Count(stored, big) != 2 || strings.Contains(stored, "no longer shown") {
			t.Error("what is stored is shortened")
		}
	})
}

func TestASummaryNamesWhatIsOpen(t *testing.T) {
	reads := fake{tool.Spec{Name: "touch", Repeatable: true}, func(_ context.Context, args string) (tool.Plan, error) {
		return tool.Plan{Action: "touch", Run: func(context.Context, func(string)) (tool.Output, error) {
			out := tool.Output{Text: "ok", Detail: agentsapi.Detail{Path: args}}
			if strings.Contains(args, "changed") {
				out.Detail.Added = 1
			}
			return out, nil
		}}, nil
	}}
	with(t, modeltest.New(modeltest.Use(use("a", "touch", `"/changed"`), use("b", "touch", `"/read"`)), modeltest.Say("one"), modeltest.Say("two")), []tool.Tool{reads}, func(t *testing.T, h *harness) {
		h.ask("one")
		if err := h.host.SetTodos(t.Context(), []agentsapi.Todo{{Text: "over", Status: agentsapi.TodoCompleted}, {Text: "to do", Status: agentsapi.TodoPending}}); err != nil {
			t.Fatal(err)
		}
		h.host.JobChanged(agentsapi.Job{ID: "job-1", Command: "serve", Started: time.Now()})
		h.host.JobChanged(agentsapi.Job{ID: "job-2", Command: "make", Started: time.Now(), Ended: time.Now()})
		if _, err := h.Compact(t.Context(), agentsapi.Compact{Session: h.id}); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		h.ask("two")
		text := h.model.Requests()[2].Messages[0].Parts[0].(agentsapi.Text).Text
		for _, want := range []string{"in short", "- to do (pending)", "- job-1: serve", `- "/read"`, `- "/changed" (changed)`} {
			if !strings.Contains(text, want) {
				t.Errorf("the summary lacks %q: %s", want, text)
			}
		}
		for _, not := range []string{"over", "job-2"} {
			if strings.Contains(text, not) {
				t.Errorf("the summary names %q", not)
			}
		}
	})
}

func TestANewSessionBeginsWithWhatTheUserChose(t *testing.T) {
	with(t, modeltest.New(), nil, func(t *testing.T, h *harness) {
		h.start()
		none := models{large: h.model, small: h.model}
		for name, tc := range map[string]struct {
			models    Models
			approvals agentsapi.Approvals
			asked     agentsapi.NewSession
			small     agentsapi.ModelRef
			asks      agentsapi.Approvals
		}{
			"nothing":              {models: none, small: large, asks: agentsapi.ApproveByRules},
			"a small model":        {models: chosen{none}, small: small, asks: agentsapi.ApproveByRules},
			"edits without asking": {models: none, approvals: agentsapi.ApproveEdits, small: large, asks: agentsapi.ApproveEdits},
			"never asking":         {models: none, approvals: agentsapi.ApproveAll, small: large, asks: agentsapi.ApproveAll},
			"but something else is asked for": {
				models: chosen{none}, approvals: agentsapi.ApproveEdits, small: large, asks: agentsapi.ApproveByRules,
				asked: agentsapi.NewSession{Small: large, Approvals: agentsapi.ApproveByRules},
			},
		} {
			h.approvals = tc.approvals
			h.deps.Models = tc.models
			tc.asked.Workspace = h.session.Workspace
			s, err := h.CreateSession(t.Context(), tc.asked)
			if err != nil || s.Model != large || s.Small != tc.small || s.Approvals != tc.asks {
				t.Errorf("%s: %+v, %v", name, s, err)
			}
		}
		change := func(to agentsapi.Approvals) agentsapi.Approvals {
			s, err := h.ChangeSession(t.Context(), agentsapi.ChangeSession{Session: h.id, Approvals: &to})
			if err != nil {
				t.Fatal(err)
			}
			return s.Approvals
		}
		h.approvals = agentsapi.ApproveAll
		if kept, own := h.view().Session.Approvals, change(agentsapi.ApproveEdits); kept != agentsapi.ApproveByRules || own != agentsapi.ApproveEdits {
			t.Errorf("a session that exists has %q, then %q", kept, own)
		}
	})
}

func TestABlankSessionBecomesTheNewOne(t *testing.T) {
	with(t, modeltest.New(modeltest.Say("ok")), nil, func(t *testing.T, h *harness) {
		h.start()
		begin := func(in agentsapi.WorkspaceID) agentsapi.Session {
			t.Helper()
			s, err := h.CreateSession(t.Context(), agentsapi.NewSession{Workspace: in, Blank: h.id})
			if err != nil {
				t.Fatal(err)
			}
			return s
		}
		effort := agentsapi.EffortHigh
		if _, err := h.ChangeSession(t.Context(), agentsapi.ChangeSession{Session: h.id, Effort: &effort, Place: &agentsapi.Place{Copy: true}}); err != nil {
			t.Fatal(err)
		}
		h.approvals, h.defaults.Effort = agentsapi.ApproveAll, agentsapi.EffortLow
		if s := begin(h.session.Workspace); s.ID != h.id || s.Approvals != agentsapi.ApproveAll || s.Effort != agentsapi.EffortLow || s.Place != (agentsapi.Place{}) {
			t.Errorf("it begins as %+v", s)
		}
		other, err := h.OpenWorkspace(t.Context(), agentsapi.OpenWorkspace{Root: t.TempDir()})
		if err != nil {
			t.Fatal(err)
		}
		if s := begin(other.ID); s.ID == h.id || s.Workspace != other.ID {
			t.Errorf("in another project it is %+v", s)
		}
		h.ask("go")
		if s := begin(h.session.Workspace); s.ID == h.id {
			t.Error("a session that something was said in begins anew")
		}
	})
}

func TestEffortAndLengthAreTheOnesTheUserChose(t *testing.T) {
	for chosen, want := range map[agentsapi.Effort]agentsapi.Effort{agentsapi.EffortHigh: agentsapi.EffortHigh, agentsapi.EffortMedium: agentsapi.EffortDefault} {
		m := modeltest.New(modeltest.Say("ok"))
		with(t, m, nil, func(t *testing.T, h *harness) {
			h.defaults, h.session.Title = Defaults{Effort: chosen, Small: agentsapi.EffortLow, MaxOutput: 5_000}, ""
			h.ask("go")
			synctest.Wait()
			for name, asked := range map[agentsapi.Effort]*modeltest.Model{want: m, agentsapi.EffortLow: h.small} {
				if all := asked.Requests(); len(all) != 1 || all[0].Effort != name || all[0].MaxOutput != 5_000 {
					t.Errorf("with %q chosen a model is asked %+v, want effort %q", chosen, all, name)
				}
			}
		})
	}
}

func TestWhatAModelTakes(t *testing.T) {
	for name, tc := range map[string]struct {
		info   model.Info
		most   int
		output int
		effort agentsapi.Effort
	}{
		"nothing is known":        {output: model.DefaultMaxOutput, effort: agentsapi.EffortLow},
		"more than usual":         {most: 64_000, output: 64_000, effort: agentsapi.EffortLow},
		"more than it gives":      {info: model.Info{MaxOutput: 8_000}, most: 64_000, output: 8_000, effort: agentsapi.EffortLow},
		"more than there is room": {info: model.Info{Window: 40_000}, most: 64_000, output: 10_000, effort: agentsapi.EffortLow},
		"no effort":               {info: model.Info{Efforts: []agentsapi.Effort{}}, output: model.DefaultMaxOutput},
		"another effort":          {info: model.Info{Efforts: []agentsapi.Effort{agentsapi.EffortHigh}}, output: model.DefaultMaxOutput},
	} {
		if output, effort := reserved(tc.info, tc.most), taken(tc.info, agentsapi.EffortLow); output != tc.output || effort != tc.effort {
			t.Errorf("%s: %d tokens with effort %q", name, output, effort)
		}
	}
}
