package client

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"

	"github.com/stubbedev/lys/lib/link"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/urischeme"
	"github.com/stubbedev/lys/notes/digest"
	"github.com/stubbedev/lys/notes/internal/client/editing"
	"github.com/stubbedev/lys/notes/internal/client/locale"
	"github.com/stubbedev/lys/notes/notesapi"
	"github.com/stubbedev/lys/ui/transfer"
	"github.com/stubbedev/lys/ui/widget/richtext"
)

// Find lists the notes that have words.
func (c *Client) Find(words string) {
	c.panes.showList()
	c.list.search.SetText(words)
	c.list.find(words)
}

var (
	errOutside = errors.New("it is outside of the folder of the notes")
	errProgram = errors.New("it is a program")
)

// follow opens what a link in the note from goes to: a note, a file beside it,
// or an address. A note may be from anyone, so of files and addresses only
// those that start nothing are opened.
func (c *Client) follow(l richtext.Link, from notesapi.ID) {
	if to, ok := digest.Leads(l, from); ok {
		name, named := l.Note()
		if !named {
			name = ""
		}
		c.goTo(to, name)
		return
	}
	file, beside := from.Beside(l.String())
	if !beside {
		if !opens(l.String()) {
			c.cfg.Host.Toast(locale.T().Get("notes-link-refused"), nil)
			return
		}
		c.cfg.Host.OpenURI(l.String())
		return
	}
	c.openFile(file)
}

// opens reports an address that a note may open: one of the web, of mail, or of
// something in an app of lys.
func opens(address string) bool {
	_, err := link.Parse(address)
	return err == nil || urischeme.FromStranger(address)
}

// openFile opens a file by its path in the folder of the notes, or offers to
// show it where it is not to be opened.
func (c *Client) openFile(file string) {
	type found struct{ at, real string }
	ask(c, func(ctx context.Context) (found, error) {
		home, err := c.cfg.Service.Home(ctx)
		if err != nil {
			return found{}, err
		}
		at := filepath.Join(home, file)
		real, err := c.fileIn(home, at)
		return found{at, real}, err
	}, func(f found, err error) {
		t := locale.T()
		show := func() { c.cfg.Host.ShowInFiles(f.at) }
		switch {
		case errors.Is(err, errOutside):
			c.cfg.Host.Offer(t.Get("notes-file-outside"), t.Get("notes-show-in-files"), show)
		case errors.Is(err, errProgram):
			c.cfg.Host.Offer(t.Get("notes-file-program"), t.Get("notes-show-in-files"), show)
		case errors.Is(err, fs.ErrNotExist):
			c.cfg.Host.Toast(t.Get("notes-file-gone"), nil)
		case err != nil:
			c.failed(t.Get("notes-file-failed"), err, func() { c.openFile(file) })
		default:
			c.cfg.Host.OpenURI(transfer.FileURI(f.real))
		}
	})
}

// fileIn is the file that at leads to, which is in the folder home and no
// program.
func (c *Client) fileIn(home, at string) (string, error) {
	home, err := filepath.EvalSymlinks(home)
	if err != nil {
		return "", err
	}
	real, err := filepath.EvalSymlinks(at)
	if err != nil {
		return "", err
	}
	in, err := filepath.Rel(home, real)
	if err != nil {
		return "", err
	}
	if !filepath.IsLocal(in) {
		return "", errOutside
	}
	program, err := c.cfg.IsProgram(real)
	if err == nil && program {
		err = errProgram
	}
	return real, err
}

// goTo opens the note a link means, or lists those it may mean. Where there is
// none it begins one called name, unless that is "".
func (c *Client) goTo(to notesapi.Link, name string) {
	ask(c, func(ctx context.Context) ([]notesapi.Entry, error) { return c.cfg.Service.Linked(ctx, to) }, func(found []notesapi.Entry, err error) {
		switch {
		case err != nil:
			c.failed(locale.T().Get("notes-read-failed"), err, func() { c.goTo(to, name) })
		case len(found) == 1:
			c.Open(found[0].ID)
		case len(found) > 1:
			c.Find(to.Name)
		case name != "":
			c.Write("# " + name + "\n\n")
		default:
			c.cfg.Host.Toast(locale.T().Get("notes-gone-elsewhere"), nil)
		}
	})
}

// copyLink puts the address of a note on the clipboard, which pastes into a text
// of Markdown as a link with its title.
func (c *Client) copyLink() {
	e, ok := c.picked()
	if !ok {
		return
	}
	address := editing.AddressOf(e.ID)
	l, err := richtext.LinkTo(address)
	if err != nil {
		c.cfg.Log.Printf("notes: copy the link of the note %s: %v", e.ID, err)
		return
	}
	linked, _ := richtext.New().InsertText(richtext.Pos{}, richtext.Pos{}, editing.Called(e.Title), richtext.Style{Link: l})
	content := transfer.Merge(transfer.Bytes(mediatype.Markdown, []byte(linked.Markdown())), transfer.Text(address))
	if err := c.cfg.Host.Copy(content); err != nil {
		c.failed(locale.T().Get("notes-link-not-copied"), err, c.copyLink)
		return
	}
	c.cfg.Host.Toast(locale.T().Get("notes-link-copied"), nil)
}
