package tui

import (
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/desktop/shell/windowtest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/testhome"
	"github.com/stubbedev/lys/ui/fontfiles"
)

func TestMain(m *testing.M) { testhome.Run(m) }

var now = time.Date(2026, 12, 15, 9, 30, 0, 0, time.UTC)

const (
	lys  = agentsapi.WorkspaceID("lys")
	site = agentsapi.WorkspaceID("site")
)

// served is a service with two projects.
type served struct {
	sessions []agentsapi.Session
	refused  error
	begun    int
}

func (s *served) Workspaces(context.Context, agentsapi.None) ([]agentsapi.Workspace, error) {
	return []agentsapi.Workspace{{ID: lys, Root: "/home/user/lys"}, {ID: site, Root: "/home/user/site"}}, nil
}

func (s *served) OpenWorkspace(context.Context, agentsapi.OpenWorkspace) (agentsapi.Workspace, error) {
	return agentsapi.Workspace{ID: lys, Root: "/home/user/lys"}, s.refused
}

func (s *served) Sessions(context.Context, agentsapi.ListSessions) ([]agentsapi.Session, error) {
	return s.sessions, nil
}

func (s *served) CreateSession(_ context.Context, req agentsapi.NewSession) (agentsapi.Session, error) {
	s.begun++
	return agentsapi.Session{ID: "new", Workspace: req.Workspace, Model: agentsapi.ModelRef{Provider: "claude", Model: "claude-opus-5-6"}, Effort: agentsapi.EffortMedium, Approvals: agentsapi.ApproveByRules}, nil
}

func (s *served) Branches(context.Context, agentsapi.WorkspaceID) (agentsapi.Branches, error) {
	return agentsapi.Branches{Copies: true, Current: "main", Names: []string{"main"}}, nil
}

func talked() *served {
	of := func(id agentsapi.SessionID, in agentsapi.WorkspaceID, title string, ago time.Duration) agentsapi.Session {
		return agentsapi.Session{ID: id, Workspace: in, Title: title, Context: 1, Updated: now.Add(-ago)}
	}
	return &served{sessions: []agentsapi.Session{
		of("l1", lys, "Rounding of the tooltip at 125 %", 4*time.Minute), of("l2", lys, "Retry uploads on 503", 40*time.Minute),
		of("w1", site, "Colors of the new header", 3*time.Hour), of("l3", lys, "Notes of the release", 5*time.Hour),
	}}
}

func shown(t *testing.T, s *served, w, h int) tea.Model {
	t.Helper()
	m := tea.Model(NewStart(Config{
		Service: s, Dir: "/home/user/lys", Environ: func() []string { return nil }, Zone: time.UTC, Now: func() time.Time { return now },
	}))
	read := m.Init()()
	m, _ = m.Update(tea.WindowSizeMsg{Width: w, Height: h})
	m, _ = m.Update(read)
	return m
}

func typed(m tea.Model, keys ...tea.KeyPressMsg) (tea.Model, tea.Msg) {
	var out tea.Msg
	for _, k := range keys {
		var cmd tea.Cmd
		m, cmd = m.Update(k)
		if out = nil; cmd != nil {
			out = cmd()
		}
	}
	return m, out
}

func text(m tea.Model) string { return ansi.Strip(m.View().Content) }

var (
	enter = tea.KeyPressMsg{Code: tea.KeyEnter}
	tab   = tea.KeyPressMsg{Code: tea.KeyTab}
	down  = tea.KeyPressMsg{Code: tea.KeyDown}
	up    = tea.KeyPressMsg{Code: tea.KeyUp}
	line  = tea.KeyPressMsg{Code: tea.KeyEnter, Mod: tea.ModShift}
)

func letter(r rune) tea.KeyPressMsg { return tea.KeyPressMsg{Code: r, Text: string(r)} }

func TestTheFirstScreenFitsEveryTerminal(t *testing.T) {
	for _, size := range [][2]int{{200, 60}, {100, 30}, {60, 24}, {30, 10}, {8, 4}, {1, 1}} {
		m := shown(t, talked(), size[0], size[1])
		lines := strings.Split(m.View().Content, "\n")
		if len(lines) != size[1] {
			t.Errorf("%v has %d lines", size, len(lines))
		}
		if size[0] < 30 {
			continue
		}
		for _, l := range lines {
			if lipgloss.Width(l) > size[0] {
				t.Errorf("%v: %q is %d wide", size, ansi.Strip(l), lipgloss.Width(l))
			}
		}
	}
}

func TestWhatTheFirstScreenTells(t *testing.T) {
	got := text(shown(t, talked(), 100, 30))
	for _, want := range []string{
		"What shall we do in lys?", "Ask for a change in lys, or about it", "Ask First", "Opus 5.6", "Medium", "In lys", "main",
		"Recent", "Rounding of the tooltip", "Colors of the new header", "site", "Enter Send",
	} {
		if !strings.Contains(strings.Map(func(r rune) rune {
			if r == '\u2068' || r == '\u2069' {
				return -1
			}
			return r
		}, got), want) {
			t.Errorf("%q is not in\n%s", want, got)
		}
	}
}

func TestEveryWordOfTheFirstScreenIsThere(t *testing.T) {
	inList, _ := typed(shown(t, talked(), 100, 30), tab)
	for name, m := range map[string]tea.Model{"the field": shown(t, talked(), 100, 30), "the list": inList} {
		if got := text(m); strings.Contains(got, "No localization") {
			t.Errorf("in %s a word is missing:\n%s", name, got)
		}
	}
}

func TestTheKeysOfTheFirstScreen(t *testing.T) {
	for name, tc := range map[string]struct {
		keys []tea.KeyPressMsg
		want tea.Msg
	}{
		"nothing to send":      {[]tea.KeyPressMsg{letter(' '), enter}, nil},
		"a prompt":             {[]tea.KeyPressMsg{letter('a'), line, letter('b'), enter}, Sent{"new", "a\nb"}},
		"the second session":   {[]tea.KeyPressMsg{tab, down, enter}, Opened{"l2"}},
		"from the field":       {[]tea.KeyPressMsg{down, enter}, Opened{"l1"}},
		"back to the field":    {[]tea.KeyPressMsg{tab, up, letter('a'), enter}, Sent{"new", "a"}},
		"writing in the list":  {[]tea.KeyPressMsg{tab, letter('a'), enter}, Sent{"new", "a"}},
		"no further than last": {[]tea.KeyPressMsg{tab, down, down, down, down, down, enter}, Opened{"l3"}},
	} {
		t.Run(name, func(t *testing.T) {
			if _, got := typed(shown(t, talked(), 100, 30), tc.keys...); got != tc.want {
				t.Errorf("there comes %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestASessionWithoutAPromptIsUsedAgain(t *testing.T) {
	s := talked()
	s.sessions = append(s.sessions, agentsapi.Session{ID: "blank", Workspace: lys})
	if _, got := typed(shown(t, s, 100, 30), letter('a'), enter); got != (Sent{"blank", "a"}) || s.begun != 0 {
		t.Errorf("there comes %+v, and %d were begun", got, s.begun)
	}
}

func TestAServiceThatRefusesIsTold(t *testing.T) {
	s := talked()
	s.refused = errors.New("lys-agentd is not running")
	m := shown(t, s, 100, 30)
	if got := text(m); !strings.Contains(got, "lys-agentd is not running") {
		t.Errorf("it shows\n%s", got)
	}
	if _, got := typed(m, letter('a'), enter); got != nil {
		t.Errorf("without a session there is sent %+v", got)
	}
}

// The colors that a terminal with a dark theme gives.
var (
	paper  = color.RGBA{0x1e, 0x1e, 0x2e, 0xff}
	ink    = color.RGBA{0xcd, 0xd6, 0xf4, 0xff}
	colors = map[ansi.BasicColor]color.RGBA{lipgloss.Red: {0xf3, 0x8b, 0xa8, 0xff}, lipgloss.Blue: {0x89, 0xb4, 0xfa, 0xff}, lipgloss.BrightBlack: {0x7f, 0x84, 0x9c, 0xff}}
)

const (
	cellW, cellH = 9, 20
	fontPx       = 15
)

// With LYS_TEST_SHOTS set the first screen is saved to be looked at.
func TestTheFirstScreenIsDrawn(t *testing.T) {
	dir := os.Getenv(windowtest.ShotDir)
	if dir == "" {
		t.Skip("nobody looks")
	}
	img := drawn(t, shown(t, talked(), 110, 32).View(), 110, 32)
	file, err := os.Create(filepath.Join(dir, "terminal-start.png"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	if err := png.Encode(file, img); err != nil {
		t.Fatal(err)
	}
}

func drawn(t *testing.T, v tea.View, cols, rows int) image.Image {
	t.Helper()
	face, err := fontfiles.EmbeddedMono()
	if err != nil {
		t.Fatal(err)
	}
	screen := uv.NewScreenBuffer(cols, rows)
	uv.NewStyledString(v.Content).Draw(screen, screen.Bounds())
	w, h := cols*cellW, rows*cellH
	data := make([]byte, render.Stride(w)*h)
	cv := render.New(data, render.Stride(w), w, h)
	of := func(c color.Color, otherwise color.RGBA) render.Color {
		out := otherwise
		if basic, ok := c.(ansi.BasicColor); ok {
			out = colors[basic]
		}
		return render.RGBA(out.R, out.G, out.B, out.A)
	}
	cv.FillRect(render.Rect{W: w, H: h}, of(nil, paper))
	for y := range rows {
		for x := range cols {
			cell := screen.CellAt(x, y)
			if cell == nil || strings.TrimSpace(cell.Content) == "" {
				continue
			}
			f := face
			if cell.Style.Attrs&uv.AttrBold != 0 {
				f = face.Weighted(700)
			}
			f.Draw(cv, f.Shape(cell.Content, fontPx), x*cellW, y*cellH+15, of(cell.Style.Fg, ink))
		}
	}
	if v.Cursor != nil {
		cv.FillRect(render.Rect{X: v.Cursor.X * cellW, Y: v.Cursor.Y * cellH, W: 2, H: cellH}, of(nil, ink))
	}
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(data); i += 4 {
		out.Pix[i], out.Pix[i+1], out.Pix[i+2], out.Pix[i+3] = data[i+2], data[i+1], data[i], data[i+3]
	}
	return out
}
