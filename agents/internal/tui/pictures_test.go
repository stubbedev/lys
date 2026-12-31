package tui

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/ansi/kitty"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/servicetest"
	"github.com/stubbedev/lys/agents/internal/tui/common"
)

// drawsPictures has the terminal say that it is one that draws them.
func (c *client) drawsPictures() { c.drawsPicturesAs("xterm-kitty") }

func (c *client) drawsPicturesAs(term string) {
	c.send(tea.EnvMsg{"TERM=" + term}, tea.ColorProfileMsg{Profile: colorprofile.TrueColor}, uv.KittyGraphicsEvent{Options: kitty.Options{ID: common.KittyQueryID}, Payload: []byte("OK")}, uv.CellSizeEvent{Width: 10, Height: 20})
}

// drawn is where the pictures on the screen begin, from the top down.
func (c *client) drawn() (at []tea.Position) {
	inside := false
	for y, line := range strings.Split(ansi.Strip(c.ui.View().Content), "\n") {
		before, _, ok := strings.Cut(line, string(kitty.Placeholder))
		if ok && !inside {
			at = append(at, tea.Position{X: ansi.StringWidth(before), Y: y})
		}
		inside = ok
	}
	return at
}

func (c *client) click(at tea.Position) {
	c.send(tea.MouseClickMsg{X: at.X, Y: at.Y, Button: tea.MouseLeft}, tea.MouseReleaseMsg{X: at.X, Y: at.Y, Button: tea.MouseLeft})
	c.waits(clickSettles)
}

// toggles has a click on the picture at open the lightbox, and another click
// close it.
func (c *client) toggles(at tea.Position) {
	c.t.Helper()
	c.click(at)
	c.shows(lightboxHint)
	in := c.drawn()
	c.click(in[len(in)-1])
	c.hides(lightboxHint)
	if got := c.drawn(); len(got) != 1 {
		c.t.Errorf("a second click leaves %d pictures drawn in\n%s", len(got), c.text())
	}
}

const lightboxHint = "open in viewer"

func onDisk(t *testing.T, name string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, picture(name).Data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestAPictureInTheConversationTogglesTheLightbox(t *testing.T) {
	named, missing := onDisk(t, "chart.png"), "/nowhere/gone.png"
	for name, tc := range map[string]struct {
		says  []agentsapi.What
		drawn int
	}{
		"one that was sent":          {says: []agentsapi.What{servicetest.Prompted(1, agentsapi.Text{Text: "Look."}, picture("a.png"))}, drawn: 1},
		"one that the user names":    {says: []agentsapi.What{servicetest.Prompted(1, agentsapi.Text{Text: "Look at " + named + "."})}, drawn: 1},
		"one that the answer names":  {says: []agentsapi.What{servicetest.Prompted(1, agentsapi.Text{Text: "Draw it."}), servicetest.Finished(2, agentsapi.Text{Text: "It is in `" + named + "`."})}, drawn: 1},
		"one that is not there":      {says: []agentsapi.What{servicetest.Prompted(1, agentsapi.Text{Text: "Draw it."}), servicetest.Finished(2, agentsapi.Text{Text: "It is in `" + missing + "`."})}},
		"nothing but the name of it": {says: []agentsapi.What{servicetest.Prompted(1, agentsapi.Text{Text: "What is a png?"}), servicetest.Finished(2, agentsapi.Text{Text: "A picture, as chart.png."})}},
	} {
		t.Run(name, func(t *testing.T) {
			run(t, func(s *servicetest.Service) {
				projects(s)
				s.Happens(talked, tc.says...)
			}, at(100, 40).open(talked), func(c *client) {
				c.drawsPictures()
				drawn := c.drawn()
				if len(drawn) != tc.drawn {
					t.Fatalf("%d pictures are drawn in\n%s", len(drawn), c.text())
				}
				if tc.drawn == 0 {
					return
				}
				c.toggles(drawn[0])
			})
		})
	}
}

func TestTheTerminalsThatDrawPictures(t *testing.T) {
	for term, drawn := range map[string]int{"xterm-kitty": 1, "xterm-ghostty": 1, "xterm-256color": 0} {
		t.Run(term, func(t *testing.T) {
			run(t, func(s *servicetest.Service) {
				projects(s)
				s.Happens(talked, servicetest.Prompted(1, agentsapi.Text{Text: "Look."}, picture("a.png")))
			}, at(100, 40).open(talked), func(c *client) {
				c.drawsPicturesAs(term)
				got := c.drawn()
				if len(got) != drawn {
					t.Fatalf("%d pictures are drawn in\n%s", len(got), c.text())
				}
				if drawn > 0 {
					c.toggles(got[0])
				}
			})
		})
	}
}

func TestAPastedPictureIsShownAndSent(t *testing.T) {
	path := onDisk(t, "chart.png")
	run(t, projects, at(100, 40), func(c *client) {
		c.drawsPictures()
		c.send(tea.PasteMsg{Content: path})
		drawn := c.drawn()
		if len(drawn) != 1 {
			t.Fatalf("%d pictures are drawn in\n%s", len(drawn), c.text())
		}
		c.toggles(drawn[0])
		c.write("Look")
		c.press(enter)
		if len(c.service.Said) != 1 || len(c.service.Said[0].Files) != 1 || !bytes.Equal(c.service.Said[0].Files[0].Data, picture("").Data) {
			t.Errorf("%+v was sent", c.service.Said)
		}
	})
}
