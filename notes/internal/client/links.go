package client

import (
	"cmp"
	"context"
	"errors"
	"io/fs"
	"path/filepath"

	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/lib/link"
	"github.com/stubbedev/lys/notes/digest"
	"github.com/stubbedev/lys/notes/internal/client/editing"
	"github.com/stubbedev/lys/notes/internal/client/locale"
	"github.com/stubbedev/lys/notes/notesapi"
	"github.com/stubbedev/lys/ui/transfer"
	"github.com/stubbedev/lys/ui/widget/richtext"
)

// Find lists the notes that have words.
func (c *Client) Find(words string) {
	c.panes.ShowList()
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
		at := ""
		if a, err := link.Parse(l.String()); err == nil {
			at = a.At
		}
		c.goTo(to, name, at)
		return
	}
	file, beside := from.Beside(l.String())
	if !beside {
		if !link.Safe(l.String()) {
			c.cfg.Host.Toast(locale.T().Get("notes-link-refused"), nil)
			return
		}
		c.cfg.Host.OpenURI(l.String())
		return
	}
	c.openFile(file)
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
	real, err := within(home, at)
	if err != nil {
		return "", err
	}
	program, err := c.cfg.IsProgram(real)
	if err == nil && program {
		err = errProgram
	}
	return real, err
}

// within is the file that at leads to, which is in the folder home.
func within(home, at string) (string, error) {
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
	return real, nil
}

// goTo opens the note a link means, or lists those it may mean. Where there is
// none it begins one called name, unless that is "". It goes to the block that
// begins with at.
func (c *Client) goTo(to notesapi.Link, name, at string) {
	ask(c, func(ctx context.Context) ([]notesapi.Entry, error) { return c.cfg.Service.Linked(ctx, to) }, func(found []notesapi.Entry, err error) {
		switch {
		case err != nil:
			c.failed(locale.T().Get("notes-read-failed"), err, func() { c.goTo(to, name, at) })
		case len(found) == 1:
			c.Open(found[0].ID)
			c.page.reveal(at)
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
	c.copyAddress(editing.Called(e.Title), editing.AddressOf(e.ID))
}

// copyBlockLink puts the address of the block of n that begins with text there.
func (c *Client) copyBlockLink(n *editing.Note, text string) {
	n.OnceKept(func() { c.copyAddress(cmp.Or(text, n.Title()), editing.AddressIn(n.ID(), text)) })
}

func (c *Client) copyAddress(title, address string) {
	content, err := widgets.LinkContent(title, address)
	if err == nil {
		err = c.cfg.Host.Copy(content)
	}
	if err != nil {
		c.failed(locale.T().Get("notes-link-not-copied"), err, func() { c.copyAddress(title, address) })
		return
	}
	c.cfg.Host.Toast(locale.T().Get("notes-link-copied"), nil)
}
