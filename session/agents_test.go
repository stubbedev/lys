package session

import (
	"fmt"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/agentsock"
	"github.com/stubbedev/lys/agents/model"
	"github.com/stubbedev/lys/agents/model/modeltest"
	"github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/xdg"
)

// The project an agent works on, what it is asked there and what a model on
// this machine answers.
const (
	project  = "garden"
	question = "when do the tulips bloom"
	answer   = "The tulips bloom in April."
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
	path, err := agentsock.SocketPath(xdg.OS)
	if err != nil {
		t.Fatal(err)
	}
	service := agentsock.NewClient(path)
	var said []string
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
			for _, m := range messages {
				for _, part := range m.Parts {
					if text, ok := part.(agentsapi.Text); ok {
						said = append(said, text.Text)
					}
				}
			}
		}
		return slices.Contains(said, question) && slices.Contains(said, answer)
	}, "the session with the answer", func() string { return fmt.Sprintf("the sessions say %q\n%s", said, w.tree()) })
	w.find("paragraph", answer)
	w.find(listItem, answer)
	return nil
}
