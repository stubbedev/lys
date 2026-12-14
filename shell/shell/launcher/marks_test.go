package launcher

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/mail/mailapi"

	"github.com/stubbedev/lys/shell/service/launcher/search"
)

// markStore is a lys-mail holding no messages.
type markStore struct{ search.MailStore }

func (markStore) Accounts(context.Context) ([]mailapi.Account, error) { return nil, nil }

func (markStore) Search(context.Context, string, uint32) ([]mailapi.Summary, error) {
	return nil, nil
}

func (markStore) Unread(context.Context, uint32) ([]mailapi.Summary, error) { return nil, nil }

// markClient is a lys-mail-client recording the files it composes with.
type markClient struct {
	search.MailClient
	mu       sync.Mutex
	composed [][]string
}

func (c *markClient) Compose(_ context.Context, _, paths []string, _ string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.composed = append(c.composed, paths)
	return nil
}

func (c *markClient) sent() [][]string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.composed)
}

// selectTitled selects the row titled title.
func (p *panel) selectTitled(t *testing.T, title string) {
	t.Helper()
	i := slices.IndexFunc(p.frame.Rows, func(r search.Row) bool { return r.Entry != nil && r.Entry.Title == title })
	if i < 0 {
		t.Fatalf("no row %q among %q", title, p.rowTitles())
	}
	p.setSelected(i)
}

// shownBallots are the titles of the rows on show with their ballot.
func (p *panel) shownBallots() []string {
	var out []string
	for _, r := range p.v.list.pool {
		if r.index >= 0 && r.ballot.Visible() {
			out = append(out, p.frame.Rows[r.index].Entry.Title)
		}
	}
	slices.Sort(out)
	return out
}

// Shift+Enter marks file rows, as a session taking several rows does,
// and the actions panel then sends every marked file in one message;
// a folder is not marked, and a second Shift+Enter unmarks a file.
func TestMarkedFilesAreSentByMailInOneMessage(t *testing.T) {
	h := newPanelHarness(t)
	root := t.TempDir()
	for _, name := range []string{"report-a.txt", "report-b.txt"} {
		if err := os.WriteFile(filepath.Join(root, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(root, "report-dir"), 0o700); err != nil {
		t.Fatal(err)
	}
	client := &markClient{}
	deps := h.s.d.Search
	h.s.d.Search = func() search.Deps {
		d := deps()
		d.Mail = &search.Mail{
			Store: markStore{}, Client: client, Zone: nil, After: search.Wait,
			Raise: func(call func(context.Context, string) error) {
				if err := call(context.Background(), "tok"); err != nil {
					t.Error(err)
				}
			},
			Toast: func(string, func()) {},
		}
		return d
	}
	h.cfg.Launcher.Search.FileRoots = []string{root}
	h.cfg.Launcher.Search.Providers = []config.LauncherSearchProvider{config.SearchFiles, config.SearchMail}
	p, reply := h.openPanel()
	h.untilSlow("the file index", func() bool { return h.s.files.index != nil && h.s.files.index.Snapshot().Ready })
	h.typed(p, "report")
	h.until("the three rows", func() bool {
		got := p.rowTitles()
		return slices.Contains(got, "report-a.txt") && slices.Contains(got, "report-b.txt") && slices.Contains(got, "report-dir")
	})

	p.selectTitled(t, "report-dir")
	h.key("Shift+Return")
	if len(p.marks) != 0 || p.selectedTitle() != "report-dir" {
		t.Fatalf("Shift+Enter on a folder marked %d rows and moved to %q", len(p.marks), p.selectedTitle())
	}
	p.selectTitled(t, "report-b.txt")
	h.key("Shift+Return")
	p.selectTitled(t, "report-a.txt")
	h.key("Shift+Return")
	p.selectTitled(t, "report-a.txt")
	h.key("Shift+Return")
	if len(p.marks) != 1 {
		t.Fatalf("a second Shift+Enter left %d marks, want the file unmarked", len(p.marks))
	}
	p.selectTitled(t, "report-a.txt")
	h.key("Shift+Return")
	p.v.root.Arrange(render.Rect{W: renderW, H: renderH})
	if got := p.shownBallots(); !slices.Equal(got, []string{"report-a.txt", "report-b.txt"}) {
		t.Fatalf("ballots on %q, want the marked files'", got)
	}

	h.key("Control+k")
	h.until("the marked files' actions", func() bool {
		return p.frame.Title == i18n.T("launcher-marked-title", i18n.Int("count", 2)) && slices.Equal(p.rowTitles(), []string{i18n.T("launcher-action-send-by-mail")})
	})
	h.key("Return")
	h.frame(reply)
	h.until("the panel gone", func() bool { return h.s.panel == nil })
	h.timers[len(h.timers)-1].fn()
	h.until("the files composed", func() bool { return len(client.sent()) == 1 })
	want := []string{filepath.Join(root, "report-b.txt"), filepath.Join(root, "report-a.txt")}
	if got := client.sent()[0]; !slices.Equal(got, want) {
		t.Fatalf("composed with %q, want the marked files in the order marked %q", got, want)
	}
}
