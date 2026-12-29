package client

import (
	"path/filepath"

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

// follow opens what a link in the note from goes to: a note by its name or its
// path, a file beside it, or an address.
func (c *Client) follow(l richtext.Link, from notesapi.ID) {
	if name, ok := l.Note(); ok {
		c.Find(name)
		return
	}
	file, beside := from.Beside(l.String())
	if !beside {
		c.cfg.Host.OpenURI(l.String())
		return
	}
	if notesapi.HasExtension(file) {
		c.Open(notesapi.ID(file))
		return
	}
	ask(c, c.cfg.Service.Home, func(home string, err error) {
		if err != nil {
			c.failed(locale.T().Get("notes-read-failed"), err, func() { c.follow(l, from) })
			return
		}
		c.cfg.Host.OpenURI(transfer.FileURI(filepath.Join(home, file)))
	})
}
