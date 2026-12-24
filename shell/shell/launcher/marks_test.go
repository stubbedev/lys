package launcher

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/shell/launcherview"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/shell/service/launcher/search"
	"github.com/stubbedev/lys/shell/service/launcheripc"
	"github.com/stubbedev/lys/shell/service/mail"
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

func (c *markClient) Compose(_ context.Context, m mail.NewMessage, _ string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.composed = append(c.composed, m.Paths)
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

// markableRows opens a panel of opts on two files, report-a.txt and
// report-b.txt, and a folder, report-dir, under the returned root, with
// client as lys-mail-client.
func markableRows(t *testing.T, h *panelHarness, opts launcheripc.SessionOptions, client search.MailClient, tweaks ...func(*search.Deps)) (*panel, <-chan launcheripc.ServerFrame, string) {
	t.Helper()
	root := t.TempDir()
	for _, name := range []string{"report-a.txt", "report-b.txt"} {
		if err := os.WriteFile(filepath.Join(root, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(root, "report-dir"), 0o700); err != nil {
		t.Fatal(err)
	}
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
		for _, tweak := range tweaks {
			tweak(&d)
		}
		return d
	}
	h.cfg.Launcher.Search.FileRoots = []string{root}
	h.cfg.Launcher.Search.Providers = []config.LauncherSearchProvider{config.SearchFiles, config.SearchMail}
	_, reply := h.open(opts, false)
	h.until("the panel", func() bool { return h.s.panel != nil && h.s.panel.win != nil })
	p := h.s.panel
	h.untilSlow("the file index", func() bool { return h.s.files.index != nil && h.s.files.index.Snapshot().Ready })
	h.typed(p, "report")
	h.until("the three rows", func() bool {
		got := p.rowTitles()
		return slices.Contains(got, "report-a.txt") && slices.Contains(got, "report-b.txt") && slices.Contains(got, "report-dir")
	})
	return p, reply, root
}

// Shift+Enter marks file rows, as a session taking several rows does,
// and the actions panel then sends every marked file in one message;
// a folder is not marked, and a second Shift+Enter unmarks a file.
func TestMarkedFilesAreSentByMailInOneMessage(t *testing.T) {
	h := newPanelHarness(t)
	client := &markClient{}
	p, reply, root := markableRows(t, h, searchOptions(), client)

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
		return p.frame.Title == shelllocale.T("launcher-marked-title", i18n.Int("count", 2)) && slices.Equal(p.rowTitles(), []string{shelllocale.T("launcher-action-send-by-mail")})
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

// footerSaysMark reports the footer offering Shift+Enter for does.
func footerSaysMark(p *panel, does string) bool {
	return strings.Contains(p.v.Hints.Markup(), "<b>Shift+Enter</b> "+shelllocale.T(does))
}

// The footer offers Shift+Enter on a row it marks, as Mark or as Unmark
// once marked, and never on a row it cannot mark.
func TestTheFooterOffersShiftEnterOnRowsItMarks(t *testing.T) {
	h := newPanelHarness(t)
	p, _, _ := markableRows(t, h, searchOptions(), &markClient{})

	p.selectTitled(t, "report-a.txt")
	if !footerSaysMark(p, "launcher-footer-mark") {
		t.Fatalf("a file row's footer %q offers no Shift+Enter to mark it", p.v.Hints.Markup())
	}
	h.key("Shift+Return")
	p.selectTitled(t, "report-a.txt")
	if !footerSaysMark(p, "launcher-footer-unmark") || footerSaysMark(p, "launcher-footer-mark") {
		t.Fatalf("a marked file row's footer %q offers no Shift+Enter to unmark it", p.v.Hints.Markup())
	}
	p.selectTitled(t, "report-dir")
	if strings.Contains(p.v.Hints.Markup(), "Shift+Enter") {
		t.Fatalf("a folder's footer %q offers Shift+Enter, which marks nothing there", p.v.Hints.Markup())
	}
}

// A marked row shows the session's -ballot-selected-str, and the
// launcher's own ballot without one.
func TestMarkedRowsShowTheSessionsBallot(t *testing.T) {
	for _, c := range []struct {
		name string
		own  *string
		want string
	}{
		{"the session's own", new("✔ "), "✔ "},
		{"the launcher's", nil, launcherview.BallotMarked},
	} {
		t.Run(c.name, func(t *testing.T) {
			h := newPanelHarness(t)
			opts := searchOptions()
			opts.BallotSelected = c.own
			p, _, _ := markableRows(t, h, opts, &markClient{})
			p.selectTitled(t, "report-b.txt")
			h.key("Shift+Return")
			p.v.root.Arrange(render.Rect{W: renderW, H: renderH})
			var shown []string
			for _, r := range p.v.list.pool {
				if r.index >= 0 && r.ballot.Visible() {
					shown = append(shown, r.ballot.Text())
				}
			}
			if !slices.Equal(shown, []string{c.want}) {
				t.Fatalf("ballots %q, want one %q", shown, c.want)
			}
		})
	}
}

// Alt+Up puts a file in the buffer, and again leaves it there; Alt+Right
// acts on every file in it, and on none while it is empty.
func TestTheFileBufferTakesFilesAndActsOnThemTogether(t *testing.T) {
	h := newPanelHarness(t)
	p, _, _ := markableRows(t, h, searchOptions(), &markClient{})

	if h.key("Alt+Right") {
		t.Fatal("Alt+Right with an empty buffer was taken")
	}
	p.selectTitled(t, "report-dir")
	h.key("Alt+Up")
	p.selectTitled(t, "report-a.txt")
	h.key("Alt+Up")
	h.key("Alt+Up")
	p.selectTitled(t, "report-b.txt")
	h.key("Alt+Up")
	if len(p.marks) != 2 || p.selectedTitle() != "report-b.txt" {
		t.Fatalf("the buffer holds %d files and the selection moved to %q, want both files and the selection kept", len(p.marks), p.selectedTitle())
	}
	if !strings.Contains(p.v.Hints.Markup(), "<b>Alt+Right</b> "+shelllocale.T("launcher-footer-buffer", i18n.Int("count", 2))) {
		t.Errorf("the footer %q does not offer the buffer", p.v.Hints.Markup())
	}
	if !h.key("Alt+Right") {
		t.Fatal("Alt+Right with files in the buffer was not taken")
	}
	h.until("the buffer's actions", func() bool {
		return p.frame.Title == shelllocale.T("launcher-marked-title", i18n.Int("count", 2))
	})
}

// The buffer strip under the field lists the buffered files, and an
// action that leaves the panel open clears it.
func TestTheBufferStripListsTheFilesAndAnActionThatStaysClearsIt(t *testing.T) {
	h := newPanelHarness(t)
	ops := &keepOpenOps{}
	p, _, _ := markableRows(t, h, searchOptions(), &markClient{}, func(d *search.Deps) { d.FileOps = ops })
	p.selectTitled(t, "report-b.txt")
	h.key("Alt+Up")
	p.selectTitled(t, "report-a.txt")
	h.key("Alt+Up")
	if !p.v.Buffer.Visible() {
		t.Fatal("the buffer strip is hidden with files buffered")
	}
	if got := strings.Join(treetest.Labels(p.v.Buffer), " "); !strings.Contains(got, "report-a.txt") || !strings.Contains(got, "report-b.txt") {
		t.Errorf("the buffer strip reads %q, want both buffered files", got)
	}
	if !h.key("Alt+Right") {
		t.Fatal("Alt+Right with files in the buffer was not taken")
	}
	h.until("the buffer's actions", func() bool {
		return p.frame.Title == shelllocale.T("launcher-marked-title", i18n.Int("count", 2))
	})
	if len(p.marks) != 2 || !p.v.Buffer.Visible() {
		t.Fatalf("opening the actions panel cleared %d buffered files", len(p.marks))
	}
	i := slices.Index(p.rowTitles(), shelllocale.T("launcher-files-move-to"))
	if i < 0 {
		t.Fatalf("no Move To… action among %q", p.rowTitles())
	}
	for range i {
		h.key("Down")
	}
	h.key("Return")
	h.until("the folder prompt", func() bool {
		return p.depth == 2 && p.frame.Placeholder == shelllocale.T("launcher-files-folder-placeholder")
	})
	if len(p.marks) != 0 || p.v.Buffer.Visible() {
		t.Errorf("an action that kept the panel open left %d buffered files and strip visible", len(p.marks))
	}
	if strings.Contains(p.v.Hints.Markup(), "Alt+Right") {
		t.Errorf("the footer %q still offers the buffer after it was cleared", p.v.Hints.Markup())
	}
}

// keepOpenOps is FileOps whose actions ask for a folder, leaving the
// panel open while they do.
type keepOpenOps struct{}

func (*keepOpenOps) Move(context.Context, []string, string) error       { return nil }
func (*keepOpenOps) Copy(context.Context, []string, string) error       { return nil }
func (*keepOpenOps) Trash(context.Context, []string) error              { return nil }
func (*keepOpenOps) Compress(context.Context, []string) (string, error) { return "", nil }
