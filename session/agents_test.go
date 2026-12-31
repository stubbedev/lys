package session

import (
	"fmt"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/charmbracelet/x/ansi"
	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/agentsock"
	"github.com/stubbedev/lys/agents/model"
	"github.com/stubbedev/lys/agents/model/modeltest"
	"github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/ptytest"
	"github.com/stubbedev/lys/lib/xdg"
)

// The project an agent works on, what it is asked there and what a model on
// this machine answers.
const (
	project  = "garden"
	question = "when do the tulips bloom"
	answer   = "The tulips bloom in April."
	// flower is a word that is in what is asked and in the answer.
	flower = "tulips"
	// more is asked in the terminal, in the same session.
	more = "and the crocuses"
)

// setUpModel has a model that always gives the answer, and the config name it.
func setUpModel(d *desktop) {
	d.t.Helper()
	always := modeltest.Func(func(int, model.Request) modeltest.Answer { return modeltest.Say(answer) })
	server := httptest.NewServer(modeltest.Ollama(map[string]*modeltest.Model{"small": always}))
	d.t.Cleanup(server.Close)
	dir, ok := xdg.OS.ConfigDir(identity.Name)
	if !ok {
		d.t.Fatal("there is no place for the config")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		d.t.Fatal(err)
	}
	config := fmt.Sprintf("launcher:\n  search:\n    ai:\n      provider: local\n      providers:\n        local:\n          type: ollama\n          base-url: %s\n          models: [{id: small}]\n", server.URL)
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte(config), 0o600); err != nil {
		d.t.Fatal(err)
	}
}

func askAgent(w *window) []made {
	t := w.d.t
	t.Helper()
	root := filepath.Join(w.d.prefix, project)
	if err := os.Mkdir(root, 0o700); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.CommandContext(t.Context(), w.app.window, root).CombinedOutput(); err != nil {
		t.Fatalf("open the project %s: %v\n%s", root, err, out)
	}
	w.find("text frame", "Message")
	w.d.until(func() bool { return strings.Contains(w.tree(), project) }, "the project in the window", w.tree)
	w.click("text frame", "Message")
	w.typeText(question)
	w.tap(evdev.KeyEnter)
	sessionsSay(w, question, answer)
	w.find("paragraph", answer)
	w.find(listItem, answer)
	askInTerminal(w, root)
	return nil
}

// sessionsSay waits until the service has a session with each of the texts.
func sessionsSay(w *window, texts ...string) {
	t := w.d.t
	t.Helper()
	path, err := agentsock.SocketPath(xdg.OS)
	if err != nil {
		t.Fatal(err)
	}
	service := agentsock.NewClient(path)
	var said [][]string
	w.d.until(func() bool {
		said = said[:0]
		sessions, err := service.Sessions(t.Context(), agentsapi.ListSessions{})
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range sessions {
			messages, err := service.Messages(t.Context(), agentsapi.ListMessages{Session: s.ID})
			if err != nil {
				t.Fatal(err)
			}
			var in []string
			for _, m := range messages {
				in = append(in, m.Text())
			}
			said = append(said, in)
		}
		return slices.ContainsFunc(said, func(in []string) bool {
			return !slices.ContainsFunc(texts, func(text string) bool { return !slices.Contains(in, text) })
		})
	}, fmt.Sprintf("a session with %q", texts), func() string { return fmt.Sprintf("the sessions say %q\n%s", said, w.tree()) })
}

// askInTerminal goes on with the session of the window in the client in the
// terminal, and the window shows it.
func askInTerminal(w *window, root string) {
	t := w.d.t
	t.Helper()
	person, program := ptytest.Open(t, unix.Winsize{Col: 100, Row: 30})
	client := exec.CommandContext(t.Context(), filepath.Join(w.d.programs(), agentsapi.CLIProgram))
	client.Dir, client.Env = root, append(os.Environ(), "TERM=xterm-256color")
	client.Stdin, client.Stdout, client.Stderr = program, program, program
	if err := client.Start(); err != nil {
		t.Fatal(err)
	}
	if err := program.Close(); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var drawn strings.Builder
	go func() {
		piece := make([]byte, 4<<10)
		for {
			n, err := person.Read(piece)
			mu.Lock()
			drawn.Write(piece[:n])
			mu.Unlock()
			if err != nil {
				return
			}
		}
	}()
	text := func() string {
		mu.Lock()
		defer mu.Unlock()
		return ansi.Strip(drawn.String())
	}
	shows := func(word, typed string) {
		t.Helper()
		before := len(text())
		if _, err := person.WriteString(typed); err != nil {
			t.Fatal(err)
		}
		w.d.until(func() bool { return strings.Contains(text()[before:], word) }, fmt.Sprintf("%q in the terminal", word), text)
	}
	const sessions, enter, interrupt, turnEnds = "\x13", "\r", "\x03", " via local in "
	shows(project, "")
	shows("Filter sessions", sessions)
	shows(question, flower+enter)
	shows(turnEnds, more+enter)
	sessionsSay(w, question, answer, more)
	w.find("paragraph", more)
	shows("again to quit", interrupt)
	if _, err := person.WriteString(interrupt); err != nil {
		t.Fatal(err)
	}
	if err := client.Wait(); err != nil {
		t.Fatalf("the client in the terminal ended: %v\n%s", err, text())
	}
}
