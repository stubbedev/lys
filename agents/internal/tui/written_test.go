package tui

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/servicetest"
	"github.com/stubbedev/lys/lib/highlight"
)

var (
	inEditor = stroke('g', tea.ModCtrl)
	finds    = stroke('f', tea.ModCtrl)
	goesBack = stroke('r', tea.ModCtrl)
)

// rested is said, with nothing going on.
func rested(s *servicetest.Service) {
	said(s)
	s.Happens(talked, servicetest.Ends)
}

func TestWhatIsWrittenIsEditedInTheUsersEditor(t *testing.T) {
	var at string
	editor := func(text string, failed error) Editor {
		return func(path string, then func(error) tea.Msg) tea.Cmd {
			return func() tea.Msg {
				at = path
				was, err := os.ReadFile(path)
				if err == nil && failed == nil {
					err = os.WriteFile(path, []byte(string(was)+text), 0o600)
				}
				return then(errors.Join(failed, err))
			}
		}
	}
	for name, tc := range map[string]struct {
		editor Editor
		want   string
		says   string
	}{
		"edited":  {editor(" is\nlonger\n", nil), "This is\nlonger", ""},
		"failed":  {editor("", errors.New("exit status 1")), "This", "Could not take the text from your editor: exit status 1"},
		"no such": {nil, "This", "Set $VISUAL or $EDITOR"},
	} {
		t.Run(name, func(t *testing.T) {
			runAs(t, func(cfg *Config) { cfg.Editor = tc.editor }, rested, 100, 44, func(h *harness) {
				h.write("This")
				h.press(inEditor)
				if got := h.c.field.area.Value(); got != tc.want {
					t.Errorf("the field has %q", got)
				}
				h.shows(tc.says)
				if _, err := os.Stat(filepath.Dir(at)); tc.editor != nil && !errors.Is(err, os.ErrNotExist) {
					t.Errorf("the file stays: %v", err)
				}
			})
		})
	}
}

func TestAnAnswerIsEditedInTheUsersEditor(t *testing.T) {
	writes := func(path string, then func(error) tea.Msg) tea.Cmd {
		return func() tea.Msg { return then(os.WriteFile(path, []byte("in full"), 0o600)) }
	}
	runAs(t, func(cfg *Config) { cfg.Editor = writes }, func(s *servicetest.Service) {
		said(s)
		s.Happens(talked, agentsapi.FormAsked{Form: agentsapi.Form{ID: "f", Questions: []agentsapi.Question{{Label: "Name", Question: "What is it called?", Kind: agentsapi.QuestionText}}}})
	}, 100, 44, func(h *harness) {
		h.press(inEditor)
		if got := h.c.ask.entry.Value(); got != "in full" || h.c.field.area.Value() != "" {
			t.Errorf("the answer is %q, the field %q", got, h.c.field.area.Value())
		}
	})
}

func TestTheEditorIsTheOneOfTheEnvironment(t *testing.T) {
	for name, tc := range map[string]struct {
		env  map[string]string
		some bool
	}{
		"both": {map[string]string{"VISUAL": "code --wait", "EDITOR": "vi"}, true},
		"one":  {map[string]string{"EDITOR": "vi"}, true},
		"none": {map[string]string{"VISUAL": " "}, false},
	} {
		if got := EditorOf(func(name string) string { return tc.env[name] }); (got != nil) != tc.some {
			t.Errorf("%s: there is an editor: %v", name, got != nil)
		}
	}
}

func TestTextIsFoundInWhatWasSaid(t *testing.T) {
	run(t, rested, 100, 40, func(h *harness) {
		reversed := func() []string {
			var out []string
			for line := range strings.SplitSeq(h.c.View().Content, "\n") {
				if _, rest, ok := strings.Cut(line, "\x1b[7m"); ok {
					hit, _, _ := strings.Cut(rest, "\x1b[")
					out = append(out, hit)
				}
			}
			return out
		}
		h.press(finds)
		h.shows("Find in Conversation")
		h.write("ROUNDED")
		h.shows("2 of 2")
		if got := reversed(); !slices.Contains(got, "rounded") {
			t.Errorf("%q stand out", got)
		}
		h.press(up)
		h.shows("1 of 2", "Where is the width rounded?")
		h.press(down)
		h.shows("2 of 2")
		h.hides("Where is the width rounded?")

		for range "ROUNDED" {
			h.press(erase)
		}
		h.write("math.Ceil")
		h.shows("1 of 1", "+     return int(math.Ceil(w * scale))")
		h.write("ing")
		h.shows("Nothing found")
		h.hides("math.Ceil(w")
		h.press(escape)
		if h.c.finder != nil || h.c.focus != onField {
			t.Error("it is not closed")
		}
	})
}

func TestTextStandsOut(t *testing.T) {
	for _, tc := range []struct{ line, query, want string }{
		{"a b a", "a", "[a] b [a]"},
		{"Größe", "ö", "Gr[ö]ße"},
		{"nothing", "x", "nothing"},
		{"nothing", "", "nothing"},
		{"世界 x", "界", "世[界] x"},
	} {
		got := strings.NewReplacer("\x1b[7m", "[", "\x1b[m", "]").Replace(lit(tc.line, tc.query))
		if got != tc.want {
			t.Errorf("%q in %q is %q", tc.query, tc.line, got)
		}
	}
	if got := ansi.Strip(lit(strong.Render("one")+" two", "ne t")); got != "one two" {
		t.Errorf("across looks it is %q", got)
	}
}

func TestOneGoesBackAndForth(t *testing.T) {
	kept := agentsapi.Past{Kept: true, Count: 2, Others: 1, Changes: []agentsapi.FileChange{{Path: "ui/tooltip.go", Change: agentsapi.FileChanged, By: agentsapi.WriterOther}, {Path: "new.go", Change: agentsapi.FileDeleted, By: agentsapi.WriterSession}}}
	const asked = "The last letter of a tooltip is cut off at 125 %. Find out why and fix it."
	for name, tc := range map[string]struct {
		past    agentsapi.Past
		says    []string
		keys    []tea.KeyPressMsg
		restore agentsapi.Restores
	}{
		"both":         {kept, []string{"2 files of the project change", "ui/tooltip.go is changed back, not by this session", "new.go is deleted", "You can undo this"}, []tea.KeyPressMsg{down, enter}, agentsapi.RestoreBoth},
		"files":        {kept, nil, []tea.KeyPressMsg{down, down, down, enter}, agentsapi.RestoreFiles},
		"conversation": {agentsapi.Past{}, []string{"were not kept"}, []tea.KeyPressMsg{down, enter}, agentsapi.RestoreConversation},
		"not at all":   {kept, nil, []tea.KeyPressMsg{enter}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			run(t, func(s *servicetest.Service) { rested(s); s.Past = tc.past }, 100, 50, func(h *harness) {
				h.press(goesBack)
				h.shows("Go back to before which message?")
				h.press(enter)
				h.shows(tc.says...)
				h.press(tc.keys...)
				if tc.restore == "" {
					if len(h.service.Rewinds) != 0 {
						t.Errorf("it went back by %+v", h.service.Rewinds)
					}
					return
				}
				if want := []agentsapi.Rewind{{Session: talked, Prompt: 1, Restore: tc.restore}}; !slices.Equal(h.service.Rewinds, want) {
					t.Fatalf("it went back by %+v", h.service.Rewinds)
				}
				text := ""
				if tc.restore.Conversation() {
					text = asked
				}
				if got := h.c.field.area.Value(); got != text {
					t.Errorf("the field has %q", got)
				}
				h.shows("Went back to before")
				h.press(undo)
				if got := h.c.field.area.Value(); got != "" {
					t.Errorf("undone the field has %q", got)
				}
				h.shows("The width is rounded down")
			})
		})
	}
}

func TestNobodyGoesBackWhileItWorks(t *testing.T) {
	run(t, said, 100, 44, func(h *harness) {
		h.press(goesBack)
		if h.c.chooser != nil {
			t.Error("one can go back while it works")
		}
	})
}

func TestCodeIsColored(t *testing.T) {
	const code = "// why\nfunc f() string { return \"x\" }"
	got := colored(code, "go")
	for _, want := range []string{quiet.Render("// why"), codeLooks[highlight.StyleKeyword].Render("func"), codeLooks[highlight.StyleString].Render(`"x"`)} {
		if !strings.Contains(got, want) {
			t.Errorf("%q is not in %q", want, got)
		}
	}
	if ansi.Strip(got) != code {
		t.Errorf("the code became %q", ansi.Strip(got))
	}
	for _, plain := range []string{"nothing that is known", ""} {
		if got := colored(plain, "cobol"); got != plain {
			t.Errorf("%q became %q", plain, got)
		}
	}
}
