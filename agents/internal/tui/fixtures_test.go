package tui

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/servicetest"
	"github.com/stubbedev/lys/agents/internal/tui/bridge"
	"github.com/stubbedev/lys/agents/internal/tui/common"
	"github.com/stubbedev/lys/agents/internal/tui/model"
	"github.com/stubbedev/lys/lib/diff"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/testhome"
)

func TestMain(m *testing.M) { testhome.Run(m) }

const (
	home = "/home/user"
	lys  = home + "/lys"
	site = home + "/site"
	// talked is the session of editing.
	talked = servicetest.Knots
)

var now = servicetest.Now

// client is the client over a service, without a terminal.
type client struct {
	t       *testing.T
	ctx     context.Context
	ui      *model.UI
	ws      *bridge.Workspace
	service *servicetest.Service
	came    chan tea.Msg
	quit    bool
}

// seat is where and how a client is started.
type seat struct {
	dir        string
	begin      Begin
	theme      string
	cols, rows int
	env        []string
}

func at(cols, rows int) seat { return seat{dir: lys, cols: cols, rows: rows} }

func (s seat) open(id agentsapi.SessionID) seat {
	s.begin.Session = string(id)
	return s
}

// run has the client show what fill has the service hold.
func run(t *testing.T, fill func(*servicetest.Service), from seat, test func(c *client)) {
	t.Helper()
	settings := filepath.Join(t.TempDir(), "terminal.json")
	if err := os.WriteFile(settings, fmt.Appendf(nil, `{"options": {"tui": {"git_status": false, "theme": %q}}}`, from.theme), 0o600); err != nil {
		t.Fatal(err)
	}
	synctest.Test(t, func(t *testing.T) {
		time.Sleep(time.Until(now))
		ctx, stop := context.WithCancel(t.Context())
		c := &client{t: t, ctx: ctx, service: servicetest.New(), came: make(chan tea.Msg)}
		fill(c.service)
		ws, err := bridge.Open(ctx, bridge.Config{
			Service: c.service, Dir: from.dir, Home: home, Environ: func() []string { return from.env }, Shell: bridge.POSIXShell{}, Settings: settings,
		})
		if err != nil {
			t.Fatal(err)
		}
		c.ws = ws
		c.ui = model.New(common.DefaultCommon(ws), from.begin.Session, from.begin.Last)
		c.do(c.ui.Init())
		go ws.Follow(c.post)
		c.send(tea.WindowSizeMsg{Width: from.cols, Height: from.rows})
		defer func() {
			c.ui.Close()
			stop()
			time.Sleep(time.Hour)
		}()
		test(c)
	})
}

func (c *client) post(msg tea.Msg) {
	select {
	case c.came <- msg:
	case <-c.ctx.Done():
	}
}

// do has cmd done as a program does it: those of a sequence one after another.
func (c *client) do(cmd tea.Cmd) {
	if cmd != nil {
		go c.perform(cmd)
	}
}

func (c *client) perform(cmd tea.Cmd) {
	msg := cmd()
	v := reflect.ValueOf(msg)
	if _, batch := msg.(tea.BatchMsg); batch || !v.IsValid() || v.Type() != sequence {
		c.post(msg)
		return
	}
	for i := range v.Len() {
		if next := v.Index(i).Interface().(tea.Cmd); next != nil {
			c.perform(next)
		}
	}
}

// sequence is the type of what tea.Sequence gives, which has no name outside.
var sequence = reflect.TypeOf(tea.Sequence(tea.ClearScreen, tea.ClearScreen)())

// settle has everything done that was begun, without the time going on.
func (c *client) settle() {
	for {
		synctest.Wait()
		select {
		case msg := <-c.came:
			switch msg := msg.(type) {
			case nil:
			case tea.BatchMsg:
				for _, cmd := range msg {
					c.do(cmd)
				}
			case tea.QuitMsg:
				c.quit = true
			default:
				_, cmd := c.ui.Update(msg)
				c.ui.View()
				c.do(cmd)
			}
		default:
			return
		}
	}
}

func (c *client) send(msgs ...tea.Msg) {
	for _, msg := range msgs {
		_, cmd := c.ui.Update(msg)
		c.do(cmd)
		c.settle()
	}
}

func (c *client) press(keys ...tea.KeyPressMsg) {
	for _, k := range keys {
		c.send(k)
	}
}

func (c *client) write(text string) {
	for _, r := range text {
		c.press(letter(r))
	}
}

// waits has time go by.
func (c *client) waits(d time.Duration) {
	time.Sleep(d)
	c.settle()
}

// text is what stands on the screen.
func (c *client) text() string { return ansi.Strip(c.ui.View().Content) }

func (c *client) shows(wants ...string) {
	c.t.Helper()
	got := c.text()
	for _, want := range wants {
		if !strings.Contains(got, want) {
			c.t.Errorf("%q is not in\n%s", want, got)
		}
	}
}

func (c *client) hides(wants ...string) {
	c.t.Helper()
	got := c.text()
	for _, want := range wants {
		if strings.Contains(got, want) {
			c.t.Errorf("%q is in\n%s", want, got)
		}
	}
}

func stroke(code rune, mod ...tea.KeyMod) tea.KeyPressMsg {
	k := tea.KeyPressMsg{Code: code}
	for _, m := range mod {
		k.Mod |= m
	}
	return k
}

func letter(r rune) tea.KeyPressMsg { return tea.KeyPressMsg{Code: r, Text: string(r)} }

var enter = stroke(tea.KeyEnter)

// projects are two of them, with sessions to go on with.
func projects(s *servicetest.Service) {
	s.Has(site, "w1", "Colors of the new header", 3*time.Hour)
	s.Has(lys, "l3", "Notes of the release", 5*time.Hour)
	s.Has(lys, "l2", "Retry uploads on 503", 40*time.Minute)
	s.Has(lys, talked, "Rounding of the tooltip at 125 %", 4*time.Minute)
	s.Forks = agentsapi.Branches{Copies: true, Current: "main", Names: []string{"main", "next"}}
	s.Offers = []agentsapi.Model{
		{Ref: agentsapi.ModelRef{Provider: "claude", Model: "claude-opus-5-6"}, Default: true, Window: 200_000, Efforts: []agentsapi.Effort{agentsapi.EffortLow, agentsapi.EffortHigh}},
		{Ref: agentsapi.ModelRef{Provider: "claude", Model: "claude-haiku-5-5"}},
	}
}

var begins = agentsapi.TurnChanged{Turn: agentsapi.Turn{Run: "r", Started: now.Add(-48 * time.Second), Phase: agentsapi.PhaseTools}}

const (
	before125 = "package tooltip\n\nfunc width(text string, scale float64) int {\n\tw := measure(text)\n\treturn int(w * scale)\n}\n"
	after125  = "package tooltip\n\nimport \"math\"\n\nfunc width(text string, scale float64) int {\n\tw := measure(text)\n\treturn int(math.Ceil(w * scale))\n}\n"
)

// said is a session that is asked whether a command may run.
func said(s *servicetest.Service) {
	projects(s)
	s.Change(talked, func(one *agentsapi.Session) {
		one.Model, one.Effort, one.Approvals = agentsapi.ModelRef{Provider: "claude", Model: "claude-opus-5-6"}, agentsapi.EffortHigh, agentsapi.ApproveByRules
		one.Context, one.Window = 68_000, 200_000
	})
	patch := diff.Lines(before125, after125).Unified(2)
	did := func(call agentsapi.CallID, d agentsapi.Detail) agentsapi.Result {
		return agentsapi.Result{Call: call, Status: agentsapi.StatusOK, Text: "found", Detail: d}
	}
	s.Happens(talked, begins,
		servicetest.Prompted(1, agentsapi.Text{Text: "The last letter of a tooltip is cut off at 125 %. Find out why and fix it."}, agentsapi.File{Name: "widths.png", MIME: mediatype.PNG, Data: []byte("png")}),
		servicetest.Finished(2, agentsapi.Reasoning{Text: "Where is the width rounded?", Took: 6 * time.Second}, agentsapi.Text{Text: "I look at how the width is measured."},
			agentsapi.Call{ID: "c1", Tool: "search"}, agentsapi.Call{ID: "c2", Tool: "read"}, agentsapi.Call{ID: "c3", Tool: "edit"}),
		servicetest.Resulted(3, did("c1", agentsapi.Detail{Action: "Search for scale in ui/tooltip"}), did("c2", agentsapi.Detail{Action: "Read ui/tooltip/tooltip.go", Path: lys + "/ui/tooltip/tooltip.go"}),
			did("c3", agentsapi.Detail{Action: "Edit ui/tooltip/tooltip.go", Path: lys + "/ui/tooltip/tooltip.go", Diff: patch, Added: 3, Removed: 1})),
		servicetest.Finished(4, agentsapi.Text{Text: "The width is **rounded down** after it is scaled:\n\n- `measure` gives 82.4 pixels\n- at 125 % that is 103, but the text takes 103.2\n\nIt is rounded up now. I run the tests."},
			agentsapi.Call{ID: "c4", Tool: "shell"}),
	)
}

// editing is said, asked about a command.
func editing(s *servicetest.Service) {
	said(s)
	s.Happens(talked, agentsapi.ApprovalAsked{Approval: approval})
}

var approval = agentsapi.Approval{
	ID: "a", Call: "c4", Tool: "shell", Action: "Run go test ./ui/tooltip", Detail: agentsapi.Detail{Command: "go test ./ui/tooltip", Dir: lys},
	Always: []agentsapi.Grant{{Rule: "shell:go test", Says: "Commands that begin with “go test”"}}, Extent: agentsapi.ExtentProject, Covers: "In every session of this project",
}

// picture is a red one of 64 by 32 pixels.
func picture(name string) agentsapi.File {
	img := image.NewNRGBA(image.Rect(0, 0, 64, 32))
	draw.Draw(img, img.Bounds(), image.NewUniform(color.NRGBA{R: 0xff, A: 0xff}), image.Point{}, draw.Src)
	var data bytes.Buffer
	if err := png.Encode(&data, img); err != nil {
		panic(err)
	}
	return agentsapi.File{Name: name, MIME: mediatype.PNG, Data: data.Bytes()}
}

// clickSettles is longer than a second click of a double click is waited for.
const clickSettles = time.Second
